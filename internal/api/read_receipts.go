package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
)

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		s.log().Error("ambil pengaturan gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	var in model.AppSettings
	if !readJSON(w, r, &in) {
		return
	}
	saved, err := s.Store.SaveSettings(r.Context(), a.ID, in)
	if err != nil {
		if errors.Is(err, model.ErrBadSettings) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.log().Error("simpan pengaturan gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	s.Hub.Publish(realtime.Event{Type: "chats"})
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleChatRead(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	var in struct {
		UpToID  int64 `json:"up_to_id"`
		ForceWA bool  `json:"force_wa"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	changed, err := s.Store.MarkChatRead(r.Context(), id, a.ID, in.UpToID)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("tandai chat dibaca gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	var sentWA bool
	if st, err := s.Store.GetSettings(r.Context()); err == nil && s.SendEnabled && (in.ForceWA || st.ReadReceiptMode == "on_open") {
		sentWA = s.sendReadReceipts(r.Context(), id)
	}
	if in.ForceWA && !sentWA {
		if _, keys, err := s.Store.UnreadIncomingForWA(r.Context(), id); err == nil && len(keys) > 0 {
			var maxID int64
			for _, k := range keys {
				if k.ID > maxID {
					maxID = k.ID
				}
			}
			_ = s.Store.MarkWAReadDone(r.Context(), id, maxID)
			changed = true
		}
	}
	if changed || sentWA {
		s.Hub.Publish(realtime.Event{Type: "chats", ChatID: id})
	}
	var waReadID int64
	if chat, cerr := s.Store.GetChat(r.Context(), id); cerr == nil {
		waReadID = chat.WAReadID
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"wa_sent":    sentWA,
		"wa_read_id": waReadID,
	})
}

// afterCSReply menandai chat telah dibaca CS dan mengirim read receipt ke WA secara asinkron sesuai pengaturan.
func (s *Server) afterCSReply(ctx context.Context, chatID, agentID, replyMsgID int64) {
	changed, err := s.Store.MarkChatRead(ctx, chatID, agentID, replyMsgID)
	if err != nil {
		s.log().Debug("tandai baca setelah balas gagal", "chat", chatID, "err", err)
	}
	if changed {
		s.Hub.Publish(realtime.Event{Type: "chats", ChatID: chatID})
	}
	if !s.SendEnabled || s.Gateway == nil {
		return
	}
	st, err := s.Store.GetSettings(ctx)
	if err != nil || (st.ReadReceiptMode != "on_reply" && st.ReadReceiptMode != "on_open") {
		return
	}
	// Kirim read receipt ke WA di latar belakang agar respons HTTP kirim pesan tidak tertahan round-trip Evolution.
	go func() {
		rctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if s.sendReadReceipts(rctx, chatID) {
			s.Hub.Publish(realtime.Event{Type: "chats", ChatID: chatID})
		}
	}()
}

func (s *Server) sendReadReceipts(ctx context.Context, chatID int64) bool {
	if s.Gateway == nil {
		return false
	}
	jid, keys, err := s.Store.UnreadIncomingForWA(ctx, chatID)
	if err != nil || len(keys) == 0 {
		return false
	}
	gwKeys := make([]gateway.MessageKey, 0, len(keys))
	var maxID int64
	for _, k := range keys {
		if k.ID > maxID {
			maxID = k.ID
		}
		gwKeys = append(gwKeys, gateway.MessageKey{
			ChatJID:     jid,
			WAMessageID: k.WAMessageID,
			FromMe:      false,
			SenderJID:   k.SenderJID,
		})
	}
	if err := s.Gateway.MarkRead(ctx, gwKeys); err != nil {
		s.log().Warn("kirim read receipt WA gagal", "chat", chatID, "err", err)
		return false
	}
	if err := s.Store.MarkWAReadDone(ctx, chatID, maxID); err != nil {
		s.log().Warn("catat batas read receipt WA gagal", "chat", chatID, "err", err)
		return false
	}
	return true
}
