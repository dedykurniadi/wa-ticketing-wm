package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/media"
	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
)

const maxUploadBytes = media.DefaultMaxBytes

// Hanya tipe ini yang boleh tampil inline; selain itu dipaksa unduh.
var inlineMimes = map[string]bool{
	"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true,
	"video/mp4": true, "video/webm": true, "video/quicktime": true,
	"audio/mpeg": true, "audio/ogg": true, "audio/mp4": true, "audio/webm": true, "audio/aac": true,
	"application/pdf": true,
}

func kindFromMime(m string) string {
	switch {
	case strings.HasPrefix(m, "image/"):
		return "image"
	case strings.HasPrefix(m, "video/"):
		return "video"
	case strings.HasPrefix(m, "audio/"):
		return "audio"
	}
	return "document"
}

func baseMime(m string) string {
	if mt, _, err := mime.ParseMediaType(m); err == nil {
		return mt
	}
	return strings.ToLower(strings.TrimSpace(m))
}

func (s *Server) handleMessage(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		writeErr(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	m, err := s.Store.GetMessage(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "pesan tidak ditemukan")
			return
		}
		s.log().Error("ambil pesan gagal", "id", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if a.Role == model.RoleNOC {
		ok, err := s.Store.MessageVisibleToNOC(r.Context(), m.ChatID, m.ID)
		if err != nil {
			s.log().Error("cek akses pesan gagal", "id", id, "err", err)
			writeErr(w, http.StatusInternalServerError, "kesalahan server")
			return
		}
		if !ok {
			writeErr(w, http.StatusNotFound, "pesan tidak ditemukan")
			return
		}
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		writeErr(w, http.StatusBadRequest, "id tidak valid")
		return
	}
	if a.Role == model.RoleNOC { // NOC hanya boleh membuka lampiran pesan pada tiket yang dieskalasi
		ok, err := s.Store.MediaInEscalatedTicket(r.Context(), id)
		if err != nil {
			s.log().Error("cek akses media gagal", "id", id, "err", err)
			writeErr(w, http.StatusInternalServerError, "kesalahan server")
			return
		}
		if !ok {
			writeErr(w, http.StatusNotFound, "media tidak ditemukan")
			return
		}
	}
	mi, err := s.Store.GetMedia(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "media tidak ditemukan")
			return
		}
		s.log().Error("ambil media gagal", "id", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if mi.Status != "ok" || mi.Path == "" {
		writeErr(w, http.StatusNotFound, "media belum tersedia")
		return
	}
	f, err := s.Disk.Open(mi.Path)
	if err != nil {
		s.log().Error("buka berkas media gagal", "id", id, "err", err)
		writeErr(w, http.StatusNotFound, "berkas media tidak ada")
		return
	}
	defer func() { _ = f.Close() }()

	ctype := baseMime(mi.Mime)
	if r.URL.Query().Get("thumb") == "1" && strings.HasPrefix(ctype, "image/") && ctype != "image/webp" {
		if thumbRel, thumbMime, err := s.Disk.EnsureThumb(mi.Path, ctype, media.DefaultThumbDim); err == nil && thumbRel != mi.Path {
			if tf, err := s.Disk.Open(thumbRel); err == nil {
				_ = f.Close()
				f = tf
				ctype = thumbMime
			}
		}
	}
	disp := "attachment"
	if inlineMimes[ctype] {
		disp = "inline"
	} else {
		ctype = "application/octet-stream"
	}
	name := filepath.Base(strings.ReplaceAll(mi.FileName, "\\", "/"))
	if name == "." || name == "/" || name == "" {
		name = fmt.Sprintf("media-%d", mi.ID)
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": name}))
	h.Set("X-Content-Type-Options", "nosniff")
	if ctype == "application/pdf" {
		// PDF viewer bawaan browser di dalam <iframe> webapp butuh tanpa directive sandbox;
		// nosniff + Content-Type application/pdf mencegah eksekusi sebagai HTML/script.
		h.Set("Content-Security-Policy", "default-src 'none'; object-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	} else {
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; media-src 'self'; img-src 'self'")
	}
	h.Set("Cache-Control", "private, max-age=86400, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
}

func (s *Server) handlePicture(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	jid := r.PathValue("jid")
	p, err := s.Store.GetPicture(r.Context(), jid)
	wantHD := r.URL.Query().Get("hd") == "1"
	if (errors.Is(err, model.ErrNotFound) || (err == nil && wantHD && len(p.Data) < 12000)) && s.Gateway != nil && s.FetchImage != nil {
		if fetcher, ok := s.Gateway.(interface {
			FetchPictureURL(ctx context.Context, jid string) (string, error)
		}); ok {
			fctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			picURL, uerr := fetcher.FetchPictureURL(fctx, jid)
			cancel()
			if uerr == nil && picURL != "" {
				ictx, icancel := context.WithTimeout(r.Context(), 20*time.Second)
				mime, data, ferr := s.FetchImage(ictx, picURL)
				icancel()
				if ferr == nil && len(data) > 0 {
					sum := sha256.Sum256(data)
					sha := hex.EncodeToString(sum[:])
					if saver, ok := s.Store.(interface {
						SavePicture(ctx context.Context, jid, mime string, data []byte, sha, sourceURL string) error
					}); ok {
						_ = saver.SavePicture(r.Context(), jid, mime, data, sha, picURL)
					}
					p = &model.Picture{Mime: mime, SHA: sha, Data: data}
					err = nil
				}
			}
		}
	}
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.log().Error("ambil foto gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	etag := `"` + p.SHA + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "private, no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	ctype := baseMime(p.Mime)
	if !strings.HasPrefix(ctype, "image/") || ctype == "image/svg+xml" {
		ctype = "application/octet-stream"
	}
	h.Set("Content-Type", ctype)
	h.Set("Content-Length", fmt.Sprint(len(p.Data)))
	_, _ = w.Write(p.Data)
}

// handleSendMedia: multipart (file + caption). Header X-Requested-With wajib sebagai
// perlindungan CSRF, karena request multipart tidak dijaga oleh aturan Content-Type JSON.
func (s *Server) handleSendMedia(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	if !s.SendEnabled {
		writeErr(w, http.StatusForbidden, "fitur kirim pesan sedang dinonaktifkan")
		return
	}
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	if r.Header.Get("X-Requested-With") != "fetch" {
		writeErr(w, http.StatusForbidden, "header X-Requested-With wajib")
		return
	}
	if !s.Disk.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, "MEDIA_DIR belum diatur")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "harus multipart/form-data")
		return
	}

	var caption, fileName, replyToRaw, mentionedRaw string
	var data []byte
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, http.StatusRequestEntityTooLarge, "unggahan terlalu besar atau rusak")
			return
		}
		switch part.FormName() {
		case "caption":
			b, _ := io.ReadAll(io.LimitReader(part, 4096))
			caption = strings.TrimSpace(string(b))
		case "reply_to_id":
			b, _ := io.ReadAll(io.LimitReader(part, 32))
			replyToRaw = strings.TrimSpace(string(b))
		case "mentioned":
			b, _ := io.ReadAll(io.LimitReader(part, 4096))
			mentionedRaw = strings.TrimSpace(string(b))
		case "file":
			fileName = filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
			data, err = io.ReadAll(io.LimitReader(part, maxUploadBytes+1))
			if err != nil {
				writeErr(w, http.StatusBadRequest, "gagal membaca berkas")
				return
			}
		}
		part.Close()
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "berkas kosong")
		return
	}
	if int64(len(data)) > maxUploadBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("berkas lebih dari %d MB", maxUploadBytes>>20))
		return
	}
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "berkas"
	}
	// Tipe ditentukan dari ISI, bukan dari klaim klien.
	ctype := baseMime(httpDetect(data))
	kind := kindFromMime(ctype)

	chat, err := s.Store.GetChat(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("ambil chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}

	var replyToID int64
	if replyToRaw != "" {
		replyToID, _ = strconv.ParseInt(replyToRaw, 10, 64)
	}
	var mentioned []string
	if mentionedRaw != "" {
		var list []string
		if strings.HasPrefix(mentionedRaw, "[") {
			_ = json.Unmarshal([]byte(mentionedRaw), &list)
		} else {
			list = strings.Split(mentionedRaw, ",")
		}
		mentioned = parseMentionedJIDs(list)
	}
	quotedKey, quotedText, replyRef, rerr := s.resolveReplyTo(r.Context(), chat, replyToID)
	if rerr != nil {
		writeErr(w, http.StatusBadRequest, "pesan yang dibalas tidak valid")
		return
	}

	waID, err := s.Gateway.SendMedia(r.Context(), chat.JID, gateway.MediaUpload{
		Kind: kind, Mime: ctype, FileName: fileName, Caption: caption, Data: data,
		Quoted: quotedKey, QuotedText: quotedText, Mentioned: mentioned,
	})
	if err != nil {
		s.log().Error("kirim media gagal", "chat", id, "agent", a.Username, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal mengirim lewat WhatsApp: "+err.Error())
		return
	}
	if waID == "" {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
		return
	}

	chatType := gateway.ChatPersonal
	if chat.Type == string(gateway.ChatGroup) {
		chatType = gateway.ChatGroup
	}
	sv, err := s.Store.SaveOutgoing(r.Context(), gateway.Message{
		ChatJID: chat.JID, ChatType: chatType, WAMessageID: waID, FromMe: true,
		Type: kind, Body: caption, MentionedJIDs: mentioned, Reply: replyRef,
		SentAt: time.Now().UTC(), Raw: json.RawMessage(`{"source":"app"}`),
	}, a.ID)
	if err != nil {
		s.log().Error("simpan pesan keluar gagal", "chat", id, "err", err)
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
		return
	}
	sha, size, rel, err := s.Disk.Save(bytes.NewReader(data), maxUploadBytes)
	if err == nil {
		if kind == "image" {
			if _, _, terr := s.Disk.EnsureThumb(rel, ctype, media.DefaultThumbDim); terr != nil {
				s.log().Debug("buat thumbnail lampiran keluar gagal", "message", sv.ID, "err", terr)
			}
		}
		_, err = s.Store.AttachMedia(r.Context(), sv.ID, kind, ctype, fileName, size, sha, rel)
	}
	if err != nil {
		s.log().Error("simpan lampiran keluar gagal", "message", sv.ID, "err", err)
	}
	s.Hub.Publish(realtime.Event{Type: "message", ChatID: sv.ChatID, MessageID: sv.ID})
	s.afterCSReply(r.Context(), id, a.ID, sv.ID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "message_id": sv.ID})
}

func httpDetect(b []byte) string { return http.DetectContentType(b) }
