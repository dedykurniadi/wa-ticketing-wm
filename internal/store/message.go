package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
)

// SaveMessage menyimpan pesan dari webhook (chat di-upsert dalam satu transaksi).
// Aman dipanggil ulang untuk pesan yang sama: Inserted=false untuk duplikat.
func (s *Store) SaveMessage(ctx context.Context, m gateway.Message) (model.SavedMessage, error) {
	return s.save(ctx, m, nil)
}

// SaveOutgoing menyimpan pesan yang dikirim agent lewat aplikasi. Jika webhook
// sudah lebih dulu menyimpan pesan yang sama, agent_id dilengkapi.
func (s *Store) SaveOutgoing(ctx context.Context, m gateway.Message, agentID int64) (model.SavedMessage, error) {
	return s.save(ctx, m, &agentID)
}

func (s *Store) save(ctx context.Context, m gateway.Message, agentID *int64) (model.SavedMessage, error) {
	var out model.SavedMessage

	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return out, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Simpan alias JID lebih dulu agar pemetaan @lid -> @s.whatsapp.net langsung tersedia
	if len(m.Aliases) > 0 {
		if err := upsertAliases(ctx, tx, m.Aliases); err != nil {
			return out, err
		}
	}

	// 2. Jika chatJID berakhiran @lid, cari apakah sudah terdaftar nomor teleponnya di jid_aliases
	if strings.HasSuffix(m.ChatJID, "@lid") {
		var phoneJID string
		if err := tx.QueryRow(ctx, `SELECT phone_jid FROM jid_aliases WHERE lid_jid = $1`, m.ChatJID).Scan(&phoneJID); err == nil && phoneJID != "" {
			m.ChatJID = phoneJID
		}
	}

	var chatName *string
	err = tx.QueryRow(ctx, `
		INSERT INTO chats (jid, type, name, last_message_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (jid) DO UPDATE SET
			name            = COALESCE(EXCLUDED.name, chats.name),
			last_message_at = GREATEST(chats.last_message_at, EXCLUDED.last_message_at),
			updated_at      = now()
		RETURNING id, name`,
		m.ChatJID, string(m.ChatType), nullable(m.ChatName), m.SentAt,
	).Scan(&out.ChatID, &chatName)
	if err != nil {
		return out, fmt.Errorf("upsert chat: %w", err)
	}

	// 3. Jika chat berupa nomor telepon, satukan pesan dari chat @lid lama (jika ada) yang terlanjur terpisah
	if strings.HasSuffix(m.ChatJID, "@s.whatsapp.net") {
		_, _ = tx.Exec(ctx, `
			WITH lid_chat AS (
				SELECT c.id AS lid_chat_id
				FROM chats c
				JOIN jid_aliases ja ON ja.lid_jid = c.jid
				WHERE ja.phone_jid = $1 AND c.id != $2
			),
			moved_msg AS (
				UPDATE messages m
				SET chat_id = $2
				FROM lid_chat
				WHERE m.chat_id = lid_chat.lid_chat_id
			),
			moved_tickets AS (
				UPDATE tickets t
				SET chat_id = $2
				FROM lid_chat
				WHERE t.chat_id = lid_chat.lid_chat_id
			)
			DELETE FROM chats
			WHERE id IN (SELECT lid_chat_id FROM lid_chat)`,
			m.ChatJID, out.ChatID)
	}
	if m.SenderJID != "" && m.SenderName != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO contacts (jid, phone, push_name) VALUES ($1, $2, $3)
			ON CONFLICT (jid) DO UPDATE SET push_name = EXCLUDED.push_name, updated_at = now()`,
			m.SenderJID, nullable(gateway.PhoneFromJID(m.SenderJID)), m.SenderName); err != nil {
			return out, fmt.Errorf("simpan kontak pengirim: %w", err)
		}
	}
	out.ChatJID = m.ChatJID
	out.ChatType = string(m.ChatType)
	if chatName != nil {
		out.ChatName = *chatName
	}

	if m.Edit != nil {
		if err := upsertAliases(ctx, tx, m.Aliases); err != nil {
			return out, err
		}
		tid, edited, err := applyMessageEditTx(ctx, tx, out.ChatID, m.SentAt, m.Edit)
		if err != nil {
			return out, err
		}
		out.ID = tid
		out.Edited = edited
		if err := tx.Commit(ctx); err != nil {
			return out, fmt.Errorf("commit edit: %w", err)
		}
		return out, nil
	}
	if m.DeleteTargetWAID != "" {
		if err := upsertAliases(ctx, tx, m.Aliases); err != nil {
			return out, err
		}
		tid, deleted, err := markMessageDeletedTx(ctx, tx, out.ChatID, m.DeleteTargetWAID, m.SentAt)
		if err != nil {
			return out, err
		}
		out.ID = tid
		out.Deleted = deleted
		if err := tx.Commit(ctx); err != nil {
			return out, fmt.Errorf("commit delete: %w", err)
		}
		return out, nil
	}
	if m.Reaction != nil {
		if err := upsertAliases(ctx, tx, m.Aliases); err != nil {
			return out, err
		}
		tid, changed, err := applyReactionTx(ctx, tx, out.ChatID, m.Reaction, m.SentAt)
		if err != nil {
			return out, err
		}
		out.ID = tid
		out.Reaction = changed
		if err := tx.Commit(ctx); err != nil {
			return out, fmt.Errorf("commit reaction: %w", err)
		}
		return out, nil
	}
	if m.HDUpgradeTargetWAID != "" {
		if err := upsertAliases(ctx, tx, m.Aliases); err != nil {
			return out, err
		}
		tid, upgraded, err := applyHDMediaUpgradeTx(ctx, tx, out.ChatID, m.HDUpgradeTargetWAID, m.Type, m.Raw)
		if err != nil {
			return out, err
		}
		out.ID = tid
		out.Edited = upgraded
		if err := tx.Commit(ctx); err != nil {
			return out, fmt.Errorf("commit hd upgrade: %w", err)
		}
		return out, nil
	}

	waStatus := m.WAStatus
	if agentID != nil && waStatus < 1 {
		waStatus = 1
	}
	var replyWAID, replySenderJID, replyType, replyBody string
	if m.Reply != nil {
		replyWAID = m.Reply.WAID
		replySenderJID = m.Reply.SenderJID
		replyType = m.Reply.Type
		replyBody = m.Reply.Body
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO messages
			(chat_id, wa_message_id, from_me, sender_jid, sender_name, msg_type, body, album_id, mentioned_jids, reply_to_wa_id, reply_sender_jid, reply_type, reply_body, wa_status, sent_at, raw, agent_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::jsonb, $17)
		ON CONFLICT (chat_id, wa_message_id) DO UPDATE SET
			agent_id         = COALESCE(messages.agent_id, EXCLUDED.agent_id),
			album_id         = COALESCE(messages.album_id, EXCLUDED.album_id),
			mentioned_jids   = CASE WHEN cardinality(EXCLUDED.mentioned_jids) > 0 THEN EXCLUDED.mentioned_jids ELSE messages.mentioned_jids END,
			reply_to_wa_id   = COALESCE(messages.reply_to_wa_id, EXCLUDED.reply_to_wa_id),
			reply_sender_jid = COALESCE(messages.reply_sender_jid, EXCLUDED.reply_sender_jid),
			reply_type       = COALESCE(messages.reply_type, EXCLUDED.reply_type),
			reply_body       = COALESCE(messages.reply_body, EXCLUDED.reply_body),
			wa_status        = GREATEST(messages.wa_status, EXCLUDED.wa_status)
		RETURNING id, (xmax = 0)`,
		out.ChatID, m.WAMessageID, m.FromMe, nullable(m.SenderJID), nullable(m.SenderName),
		m.Type, m.Body, nullable(m.AlbumID), nonNilStrings(m.MentionedJIDs),
		nullable(replyWAID), nullable(replySenderJID), nullable(replyType), nullable(replyBody),
		waStatus, m.SentAt, string(m.Raw), agentID,
	).Scan(&out.ID, &out.Inserted)
	if err != nil {
		return out, fmt.Errorf("simpan pesan: %w", err)
	}
	if err := upsertAliases(ctx, tx, m.Aliases); err != nil {
		return out, err
	}

	if out.Inserted && agentID == nil && isMediaType(m.Type) {
		tag, err := tx.Exec(ctx, `
			INSERT INTO media (message_id, kind, status) VALUES ($1, $2, 'pending')
			ON CONFLICT (message_id) DO NOTHING`, out.ID, m.Type)
		if err != nil {
			return out, fmt.Errorf("antrekan media: %w", err)
		}
		out.MediaPending = tag.RowsAffected() > 0
	}

	if err := tx.Commit(ctx); err != nil {
		return out, fmt.Errorf("commit: %w", err)
	}
	return out, nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// UpsertAliases menyimpan pemetaan JID @lid -> @s.whatsapp.net ke tabel jid_aliases.
func (s *Store) UpsertAliases(ctx context.Context, aliases []gateway.JIDAlias) error {
	if len(aliases) == 0 {
		return nil
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := upsertAliases(ctx, tx, aliases); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func upsertAliases(ctx context.Context, tx pgx.Tx, aliases []gateway.JIDAlias) error {
	if len(aliases) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(aliases))
	lids := make([]string, 0, len(aliases))
	phones := make([]string, 0, len(aliases))
	for _, a := range aliases {
		if a.LID == "" || a.Phone == "" || seen[a.LID] {
			continue
		}
		seen[a.LID] = true
		lids = append(lids, a.LID)
		phones = append(phones, a.Phone)
	}
	if len(lids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO jid_aliases (lid_jid, phone_jid)
		SELECT t.lid, t.phone FROM unnest($1::text[], $2::text[]) AS t(lid, phone)
		ON CONFLICT (lid_jid) DO UPDATE SET phone_jid = EXCLUDED.phone_jid, updated_at = now()`,
		lids, phones); err != nil {
		return fmt.Errorf("simpan alias lid: %w", err)
	}
	return nil
}

func isMediaType(t string) bool {
	switch t {
	case "image", "video", "audio", "document", "sticker":
		return true
	}
	return false
}

func applyMessageEditTx(ctx context.Context, tx pgx.Tx, chatID int64, editAt time.Time, edit *gateway.MessageEdit) (targetID int64, changed bool, err error) {
	if edit == nil || edit.TargetWAID == "" {
		return 0, false, nil
	}
	var targetBody string
	var targetRaw json.RawMessage
	var targetEditedAt *time.Time
	var targetOriginalBody *string
	err = tx.QueryRow(ctx, `
		SELECT id, body, raw, edited_at, original_body
		FROM messages
		WHERE chat_id = $1 AND wa_message_id = $2
		FOR UPDATE`, chatID, edit.TargetWAID).Scan(&targetID, &targetBody, &targetRaw, &targetEditedAt, &targetOriginalBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("cari target edit: %w", err)
	}

	var newBody string
	var newMentions []string
	if edit.HasBody {
		newBody, newMentions = edit.Body, edit.MentionedJIDs
	} else {
		secret, targetJIDs := gateway.ExtractTargetSecret(targetRaw)
		var derr error
		newBody, newMentions, derr = gateway.DecryptSecretEdit(secret, targetJIDs, edit)
		if derr != nil {
			return 0, false, nil
		}
	}
	if targetEditedAt != nil && !editAt.After(*targetEditedAt) && targetBody == newBody {
		return targetID, false, nil
	}
	origBody := targetBody
	if targetOriginalBody != nil && *targetOriginalBody != "" {
		origBody = *targetOriginalBody
	}
	if _, err := tx.Exec(ctx, `
		UPDATE messages
		SET body           = $2,
		    original_body  = COALESCE(original_body, $3),
		    mentioned_jids = CASE WHEN cardinality($4::text[]) > 0 THEN $4 ELSE mentioned_jids END,
		    edited_at      = GREATEST(COALESCE(edited_at, $5), $5)
		WHERE id = $1`,
		targetID, newBody, origBody, nonNilStrings(newMentions), editAt,
	); err != nil {
		return 0, false, fmt.Errorf("perbarui pesan edit: %w", err)
	}
	return targetID, true, nil
}

func markMessageDeletedTx(ctx context.Context, tx pgx.Tx, chatID int64, targetWAID string, deletedAt time.Time) (targetID int64, changed bool, err error) {
	if targetWAID == "" {
		return 0, false, nil
	}
	if deletedAt.IsZero() {
		deletedAt = time.Now().UTC()
	}
	err = tx.QueryRow(ctx, `
		UPDATE messages
		SET deleted_at = COALESCE(deleted_at, $3)
		WHERE chat_id = $1 AND wa_message_id = $2 AND deleted_at IS NULL
		RETURNING id`, chatID, targetWAID, deletedAt).Scan(&targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			UPDATE messages
			SET deleted_at = COALESCE(deleted_at, $2)
			WHERE wa_message_id = $1 AND deleted_at IS NULL
			RETURNING id`, targetWAID, deletedAt).Scan(&targetID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("tandai pesan dihapus: %w", err)
	}
	if chatID > 0 {
		advanceReadIfNoActiveUnreadTx(ctx, tx, chatID)
	}
	return targetID, true, nil
}

func advanceReadIfNoActiveUnreadTx(ctx context.Context, tx pgx.Tx, chatID int64) {
	_, _ = tx.Exec(ctx, `
		WITH active_unread AS (
			SELECT min(id) AS first_unread
			FROM messages
			WHERE chat_id = $1 AND NOT from_me AND deleted_at IS NULL
			  AND id > (SELECT wa_read_id FROM chats WHERE id = $1)
		),
		latest_msg AS (
			SELECT COALESCE(max(id), 0) AS max_id
			FROM messages
			WHERE chat_id = $1
		)
		UPDATE chats
		SET wa_read_id = CASE
		        WHEN (SELECT first_unread FROM active_unread) IS NULL
		        THEN (SELECT max_id FROM latest_msg)
		        ELSE wa_read_id
		    END,
		    shared_read_id = CASE
		        WHEN (SELECT first_unread FROM active_unread) IS NULL
		        THEN (SELECT max_id FROM latest_msg)
		        ELSE shared_read_id
		    END,
		    marked_unread = CASE
		        WHEN (SELECT first_unread FROM active_unread) IS NULL THEN false
		        ELSE marked_unread
		    END
		WHERE id = $1 AND (SELECT first_unread FROM active_unread) IS NULL`, chatID)
}

func (s *Store) AdvanceReadIfNoActiveUnread(ctx context.Context, chatID int64) {
	_, _ = s.Pool.Exec(ctx, `
		WITH active_unread AS (
			SELECT min(id) AS first_unread
			FROM messages
			WHERE chat_id = $1 AND NOT from_me AND deleted_at IS NULL
			  AND id > (SELECT wa_read_id FROM chats WHERE id = $1)
		),
		latest_msg AS (
			SELECT COALESCE(max(id), 0) AS max_id
			FROM messages
			WHERE chat_id = $1
		)
		UPDATE chats
		SET wa_read_id = CASE
		        WHEN (SELECT first_unread FROM active_unread) IS NULL
		        THEN (SELECT max_id FROM latest_msg)
		        ELSE wa_read_id
		    END,
		    shared_read_id = CASE
		        WHEN (SELECT first_unread FROM active_unread) IS NULL
		        THEN (SELECT max_id FROM latest_msg)
		        ELSE shared_read_id
		    END,
		    marked_unread = CASE
		        WHEN (SELECT first_unread FROM active_unread) IS NULL THEN false
		        ELSE marked_unread
		    END
		WHERE id = $1 AND (SELECT first_unread FROM active_unread) IS NULL`, chatID)
}

// MarkMessageDeleted menandai pesan yang dihapus di WhatsApp tanpa menghapus isi pesannya.
func (s *Store) MarkMessageDeleted(ctx context.Context, chatJID, waMessageID string, deletedAt time.Time) (chatID, messageID int64, changed bool, err error) {
	if waMessageID == "" {
		return 0, 0, false, nil
	}
	if deletedAt.IsZero() {
		deletedAt = time.Now().UTC()
	}
	if chatJID == "" {
		err = s.Pool.QueryRow(ctx, `
			UPDATE messages
			SET deleted_at = COALESCE(deleted_at, $2)
			WHERE wa_message_id = $1 AND deleted_at IS NULL
			RETURNING chat_id, id`, waMessageID, deletedAt).Scan(&chatID, &messageID)
	} else {
		err = s.Pool.QueryRow(ctx, `
			UPDATE messages m
			SET deleted_at = COALESCE(m.deleted_at, $3)
			FROM chats c
			WHERE c.id = m.chat_id
			  AND (c.jid = $1 OR EXISTS (SELECT 1 FROM jid_aliases ja WHERE ja.lid_jid = $1 AND ja.phone_jid = c.jid))
			  AND m.wa_message_id = $2
			  AND m.deleted_at IS NULL
			RETURNING m.chat_id, m.id`, chatJID, waMessageID, deletedAt).Scan(&chatID, &messageID)
		if errors.Is(err, pgx.ErrNoRows) {
			err = s.Pool.QueryRow(ctx, `
				UPDATE messages
				SET deleted_at = COALESCE(deleted_at, $2)
				WHERE wa_message_id = $1 AND deleted_at IS NULL
				RETURNING chat_id, id`, waMessageID, deletedAt).Scan(&chatID, &messageID)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("tandai pesan dihapus: %w", err)
	}
	if chatID > 0 {
		s.AdvanceReadIfNoActiveUnread(ctx, chatID)
	}
	return chatID, messageID, true, nil
}

// ApplyPendingSecretEdits memproses pesan secretEncryptedMessage yang terlanjur tersimpan
// di DB sebelum dukungan dekripsi edit aktif, memperbarui pesan asli lalu membersihkan baris editnya.
func (s *Store) ApplyPendingSecretEdits(ctx context.Context) (applied, removed int, err error) {
	type pendingEdit struct {
		id     int64
		chatID int64
		raw    json.RawMessage
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, chat_id, raw
		FROM messages
		WHERE msg_type = 'secretEncryptedMessage' OR raw->'message' ? 'secretEncryptedMessage'
		ORDER BY id ASC`)
	if err != nil {
		return 0, 0, fmt.Errorf("daftar secret edit: %w", err)
	}
	var list []pendingEdit
	for rows.Next() {
		var p pendingEdit
		if err := rows.Scan(&p.id, &p.chatID, &p.raw); err != nil {
			rows.Close()
			return 0, 0, err
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, err
	}
	rows.Close()

	for _, p := range list {
		_, sentAt, edit, ok := gateway.ParseSecretEdit(p.raw)
		if !ok {
			continue
		}
		tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return applied, removed, err
		}
		tid, changed, err := applyMessageEditTx(ctx, tx, p.chatID, sentAt, edit)
		if err != nil {
			_ = tx.Rollback(ctx)
			return applied, removed, err
		}
		if changed {
			applied++
		}
		if tid > 0 {
			if tag, derr := tx.Exec(ctx, `
				DELETE FROM messages m
				WHERE m.id = $1
				  AND NOT EXISTS (SELECT 1 FROM ticket_messages tm WHERE tm.message_id = m.id)
				  AND NOT EXISTS (SELECT 1 FROM tickets t WHERE t.end_message_id = m.id)`, p.id); derr != nil {
				_ = tx.Rollback(ctx)
				return applied, removed, derr
			} else if tag.RowsAffected() > 0 {
				removed++
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, removed, err
		}
	}
	return applied, removed, nil
}

func applyHDMediaUpgradeTx(ctx context.Context, tx pgx.Tx, chatID int64, targetWAID, kind string, raw json.RawMessage) (int64, bool, error) {
	if targetWAID == "" || len(raw) == 0 {
		return 0, false, nil
	}
	var msgID int64
	err := tx.QueryRow(ctx, `
		UPDATE messages
		SET raw = $3
		WHERE chat_id = $1 AND wa_message_id = $2 AND deleted_at IS NULL
		RETURNING id`, chatID, targetWAID, []byte(raw)).Scan(&msgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("update raw media HD: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE media
		SET status = 'pending', attempts = 0, last_error = '',
		    sha256 = '', storage_path = '', mime = '', file_name = '', size_bytes = 0
		WHERE message_id = $1`, msgID)
	if err != nil {
		return 0, false, fmt.Errorf("reset antrean media HD: %w", err)
	}
	if tag.RowsAffected() == 0 && (kind == "image" || kind == "video") {
		if _, err := tx.Exec(ctx, `
			INSERT INTO media (message_id, kind, status)
			VALUES ($1, $2, 'pending')
			ON CONFLICT (message_id) DO NOTHING`, msgID, kind); err != nil {
			return 0, false, fmt.Errorf("sisip antrean media HD: %w", err)
		}
	}
	return msgID, true, nil
}

func applyReactionTx(ctx context.Context, tx pgx.Tx, chatID int64, r *gateway.MessageReaction, at time.Time) (targetID int64, changed bool, err error) {
	if r == nil || r.TargetWAID == "" {
		return 0, false, nil
	}
	err = tx.QueryRow(ctx, `SELECT id FROM messages WHERE chat_id = $1 AND wa_message_id = $2`, chatID, r.TargetWAID).Scan(&targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("cari target reaksi: %w", err)
	}
	sender := r.SenderJID
	if r.FromMe || sender == "" {
		sender = "me"
	}
	if err := setMessageReactionTx(ctx, tx, targetID, sender, r.Emoji, at); err != nil {
		return 0, false, err
	}
	return targetID, true, nil
}

func setMessageReactionTx(ctx context.Context, tx pgx.Tx, messageID int64, senderJID, emoji string, at time.Time) error {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if emoji == "" {
		_, err := tx.Exec(ctx, `DELETE FROM message_reactions WHERE message_id = $1 AND sender_jid = $2`, messageID, senderJID)
		if err != nil {
			return fmt.Errorf("hapus reaksi: %w", err)
		}
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO message_reactions (message_id, sender_jid, emoji, updated_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (message_id, sender_jid) DO UPDATE SET
			emoji = EXCLUDED.emoji,
			updated_at = EXCLUDED.updated_at`,
		messageID, senderJID, emoji, at)
	if err != nil {
		return fmt.Errorf("simpan reaksi: %w", err)
	}
	return nil
}

// SetMessageReaction menyimpan atau menghapus (jika emoji=="") reaksi emoji pada pesan.
func (s *Store) SetMessageReaction(ctx context.Context, messageID int64, senderJID, emoji string) error {
	if senderJID == "" {
		senderJID = "me"
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM messages WHERE id = $1)`, messageID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return model.ErrNotFound
	}
	if err := setMessageReactionTx(ctx, tx, messageID, senderJID, emoji, time.Now().UTC()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// EditOutgoingMessage memperbarui isi teks pesan keluar yang sudah diedit ke WhatsApp.
func (s *Store) EditOutgoingMessage(ctx context.Context, messageID int64, newBody string, mentioned []string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE messages
		SET original_body  = COALESCE(original_body, body),
		    body           = $2,
		    mentioned_jids = CASE WHEN cardinality($3::text[]) > 0 THEN $3 ELSE mentioned_jids END,
		    edited_at      = now()
		WHERE id = $1 AND deleted_at IS NULL`,
		messageID, newBody, nonNilStrings(mentioned),
	)
	if err != nil {
		return fmt.Errorf("edit pesan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

// MarkMessageDeletedByID menandai pesan sebagai terhapus berdasarkan ID lokal database.
func (s *Store) MarkMessageDeletedByID(ctx context.Context, messageID int64) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE messages
		SET deleted_at = COALESCE(deleted_at, now())
		WHERE id = $1`, messageID)
	if err != nil {
		return fmt.Errorf("tandai pesan dihapus: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}
