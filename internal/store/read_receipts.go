package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
)

func defaultSettings() model.AppSettings {
	return model.AppSettings{
		UnreadMode:      "shared",
		ReadReceiptMode: "on_reply",
	}
}

func (s *Store) GetSettings(ctx context.Context) (model.AppSettings, error) {
	out := defaultSettings()
	rows, err := s.Pool.Query(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return out, fmt.Errorf("ambil pengaturan: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, err
		}
		switch k {
		case "unread_mode":
			if v == "shared" || v == "per_agent" {
				out.UnreadMode = v
			}
		case "read_receipt_mode":
			if v == "on_reply" || v == "on_open" || v == "off" {
				out.ReadReceiptMode = v
			}
		case "nav_logo":
			out.NavLogo = v
		}
	}
	return out, rows.Err()
}

func validNavLogo(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > 512*1024 {
		return false
	}
	return strings.HasPrefix(s, "/") ||
		strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "data:image/")
}

func (s *Store) SaveSettings(ctx context.Context, agentID int64, in model.AppSettings) (model.AppSettings, error) {
	in.NavLogo = strings.TrimSpace(in.NavLogo)
	if (in.UnreadMode != "shared" && in.UnreadMode != "per_agent") ||
		(in.ReadReceiptMode != "on_reply" && in.ReadReceiptMode != "on_open" && in.ReadReceiptMode != "off") ||
		!validNavLogo(in.NavLogo) {
		return model.AppSettings{}, model.ErrBadSettings
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.AppSettings{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, kv := range [][2]string{
		{"unread_mode", in.UnreadMode},
		{"read_receipt_mode", in.ReadReceiptMode},
		{"nav_logo", in.NavLogo},
	} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO app_settings (key, value, updated_by, updated_at)
			VALUES ($1, $2, $3, now())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			kv[0], kv[1], agentID); err != nil {
			return model.AppSettings{}, fmt.Errorf("simpan pengaturan: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.AppSettings{}, err
	}
	return in, nil
}

// UpdateMessageStatus menaikkan wa_status pesan secara monoton (tidak pernah mundur).
// Bila pesan masuk (!from_me) berstatus READ/PLAYED (>= 3), batas baca chat ikut dimajukan.
func (s *Store) UpdateMessageStatus(ctx context.Context, chatJID, waMessageID string, status int) (chatID, messageID int64, changed bool, err error) {
	chatJID = gateway.CleanJID(chatJID)
	if status <= 0 || chatJID == "" || waMessageID == "" {
		return 0, 0, false, nil
	}
	var fromMe bool
	err = s.Pool.QueryRow(ctx, `
		UPDATE messages m
		SET wa_status = GREATEST(m.wa_status, $3)
		FROM chats c
		WHERE c.id = m.chat_id
		  AND (c.jid = $1 OR EXISTS (SELECT 1 FROM jid_aliases ja WHERE ja.lid_jid = $1 AND ja.phone_jid = c.jid))
		  AND m.wa_message_id = $2
		  AND m.wa_status < $3
		RETURNING m.chat_id, m.id, m.from_me`, chatJID, waMessageID, status).Scan(&chatID, &messageID, &fromMe)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("ubah status pesan: %w", err)
	}
	if !fromMe && status >= 3 {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE chats
			SET wa_read_id = GREATEST(wa_read_id, $2),
			    shared_read_id = GREATEST(shared_read_id, $2),
			    marked_unread = false
			WHERE id = $1 AND (wa_read_id < $2 OR shared_read_id < $2 OR marked_unread)`, chatID, messageID)
	}
	return chatID, messageID, true, nil
}

// MarkChatReadByJID memajukan batas pesan terbaca chat hingga pesan terakhir saat HP WA membuka chat.
func (s *Store) MarkChatReadByJID(ctx context.Context, chatJID string) (chatID int64, changed bool, err error) {
	chatJID = gateway.CleanJID(chatJID)
	if chatJID == "" {
		return 0, false, nil
	}
	err = s.Pool.QueryRow(ctx, `
		SELECT id FROM chats WHERE jid = $1
		UNION ALL
		SELECT c.id FROM jid_aliases ja JOIN chats c ON c.jid = ja.phone_jid WHERE ja.lid_jid = $1
		LIMIT 1`, chatJID).Scan(&chatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("cari chat dari jid: %w", err)
	}
	var maxID int64
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM messages WHERE chat_id = $1`, chatID).Scan(&maxID); err != nil {
		return 0, false, err
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE chats
		SET wa_read_id = GREATEST(wa_read_id, $2),
		    shared_read_id = GREATEST(shared_read_id, $2),
		    marked_unread = false
		WHERE id = $1 AND (wa_read_id < $2 OR shared_read_id < $2 OR marked_unread)`, chatID, maxID)
	if err != nil {
		return 0, false, fmt.Errorf("tandai baca dari perangkat: %w", err)
	}
	return chatID, tag.RowsAffected() > 0, nil
}

// SyncChatUnreadFromWA menyelaraskan batas baca chat di WATI dengan unreadMessages dari Evolution API.
func (s *Store) SyncChatUnreadFromWA(ctx context.Context, chatJID string, unreadCount int) (chatID int64, changed bool, err error) {
	chatJID = gateway.CleanJID(chatJID)
	if chatJID == "" {
		return 0, false, nil
	}
	err = s.Pool.QueryRow(ctx, `
		SELECT id FROM chats WHERE jid = $1
		UNION ALL
		SELECT c.id FROM jid_aliases ja JOIN chats c ON c.jid = ja.phone_jid WHERE ja.lid_jid = $1
		LIMIT 1`, chatJID).Scan(&chatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("cari chat dari jid: %w", err)
	}

	if unreadCount <= 0 {
		var maxID int64
		if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM messages WHERE chat_id = $1`, chatID).Scan(&maxID); err != nil {
			return 0, false, err
		}
		tag, err := s.Pool.Exec(ctx, `
			UPDATE chats
			SET wa_read_id = GREATEST(wa_read_id, $2),
			    shared_read_id = GREATEST(shared_read_id, $2),
			    marked_unread = false
			WHERE id = $1 AND (wa_read_id < $2 OR shared_read_id < $2 OR marked_unread)`, chatID, maxID)
		if err != nil {
			return 0, false, fmt.Errorf("tandai baca dari perangkat: %w", err)
		}
		return chatID, tag.RowsAffected() > 0, nil
	}

	var targetReadID int64
	err = s.Pool.QueryRow(ctx, `
		WITH unread_rows AS (
			SELECT id FROM messages
			WHERE chat_id = $1 AND NOT from_me AND deleted_at IS NULL
			ORDER BY id DESC
			LIMIT $2
		)
		SELECT COALESCE((
			SELECT max(id) FROM messages
			WHERE chat_id = $1 AND id < COALESCE((SELECT min(id) FROM unread_rows), 0)
		), 0)`, chatID, unreadCount).Scan(&targetReadID)
	if err != nil {
		return 0, false, fmt.Errorf("hitung target read id: %w", err)
	}

	tag, err := s.Pool.Exec(ctx, `
		UPDATE chats
		SET wa_read_id = $2,
		    shared_read_id = $2
		WHERE id = $1 AND (wa_read_id != $2 OR shared_read_id != $2)`, chatID, targetReadID)
	if err != nil {
		return 0, false, fmt.Errorf("update batas unread: %w", err)
	}
	return chatID, tag.RowsAffected() > 0, nil
}

// MarkChatRead menandai pesan di chat sudah dibaca oleh agen (shared dan/atau per agen).
func (s *Store) MarkChatRead(ctx context.Context, chatID, agentID, upToID int64) (sharedChanged bool, err error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM chats WHERE id = $1)`, chatID).Scan(&exists); err != nil {
		return false, err
	}
	if !exists {
		return false, model.ErrNotFound
	}

	tagClear, err := tx.Exec(ctx, `UPDATE chats SET marked_unread = false WHERE id = $1 AND marked_unread`, chatID)
	if err != nil {
		return false, err
	}
	cleared := tagClear.RowsAffected() > 0

	target := upToID
	if target <= 0 {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM messages WHERE chat_id = $1`, chatID).Scan(&target); err != nil {
			return false, err
		}
	}
	if target <= 0 {
		return cleared, tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO chat_reads (chat_id, agent_id, last_read_id, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (chat_id, agent_id) DO UPDATE SET
			last_read_id = GREATEST(chat_reads.last_read_id, EXCLUDED.last_read_id),
			updated_at = now()`, chatID, agentID, target); err != nil {
		return false, fmt.Errorf("tandai baca chat: %w", err)
	}

	var mode string
	_ = tx.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = 'unread_mode'`).Scan(&mode)
	if mode != "per_agent" {
		tag, err := tx.Exec(ctx, `
			UPDATE chats SET shared_read_id = GREATEST(shared_read_id, $2)
			WHERE id = $1 AND shared_read_id < $2`, chatID, target)
		if err != nil {
			return false, err
		}
		sharedChanged = tag.RowsAffected() > 0
	}
	return sharedChanged || cleared, tx.Commit(ctx)
}

// UnreadIncomingForWA mengembalikan pesan masuk yang belum dikirim read-receipt-nya ke WhatsApp.
func (s *Store) UnreadIncomingForWA(ctx context.Context, chatID int64) (chatJID string, keys []model.ReadMessageKey, err error) {
	var waReadID int64
	err = s.Pool.QueryRow(ctx, `SELECT jid, wa_read_id FROM chats WHERE id = $1`, chatID).Scan(&chatJID, &waReadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, model.ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, wa_message_id, COALESCE(sender_jid, '')
		FROM messages
		WHERE chat_id = $1 AND NOT from_me AND deleted_at IS NULL AND msg_type <> 'system' AND id > $2 AND wa_message_id != ''
		ORDER BY id DESC
		LIMIT 50`, chatID, waReadID)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k model.ReadMessageKey
		if err := rows.Scan(&k.ID, &k.WAMessageID, &k.SenderJID); err != nil {
			return "", nil, err
		}
		keys = append(keys, k)
	}
	return chatJID, keys, rows.Err()
}

func (s *Store) MarkWAReadDone(ctx context.Context, chatID, maxMsgID int64) error {
	if maxMsgID <= 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE chats SET wa_read_id = GREATEST(wa_read_id, $2) WHERE id = $1`, chatID, maxMsgID)
	return err
}
