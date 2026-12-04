package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/model"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likePattern(q string) string {
	t := strings.TrimSpace(q)
	if t == "" {
		return ""
	}
	return "%" + likeEscaper.Replace(t) + "%"
}

// ListChats mengembalikan chat terbaru lebih dulu (chat ter-pin di paling atas), dengan pesan terakhir dan jumlah unread.
// q mencari di nama, JID, atau layanan/pelanggan tertaut; chatType ("personal" | "group" | "") memfilter jenis chat.
func (s *Store) ListChats(ctx context.Context, agentID int64, q, chatType string, archived, unreadOnly bool, limit int) ([]model.ChatSummary, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	if chatType != "personal" && chatType != "group" {
		chatType = ""
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id, c.jid, c.type,
		       COALESCE(NULLIF(CASE WHEN ct.name_locked OR ct.name IS DISTINCT FROM ct.push_name THEN ct.name END, ''), CASE WHEN c.type = 'personal' AND NULLIF(ct.push_name, '') IS NOT NULL THEN '~ ' || ct.push_name END, NULLIF(c.name, ''), CASE WHEN NULLIF(ct.push_name, '') IS NOT NULL THEN '~ ' || ct.push_name END, ''),
		       c.last_message_at,
		       COALESCE(lm.body, ''), COALESCE(lm.msg_type, ''), COALESCE(lm.from_me, false),
		       COALESCE(lm.mentioned_jids, '{}'::text[]),
		       COALESCE((
		           SELECT count(*)::int FROM messages um
		           WHERE um.chat_id = c.id AND NOT um.from_me AND um.deleted_at IS NULL AND um.msg_type <> 'system'
		             AND um.id > CASE
		                 WHEN umode.mode = 'per_agent'
		                 THEN COALESCE(cr.last_read_id, c.shared_read_id)
		                 ELSE c.shared_read_id
		             END
		       ), 0),
		       COALESCE((
		           SELECT count(*)::int FROM messages wu
		           WHERE wu.chat_id = c.id AND NOT wu.from_me AND wu.deleted_at IS NULL AND wu.msg_type <> 'system'
		             AND wu.id > GREATEST(
		                 c.wa_read_id,
		                 COALESCE((SELECT max(fm.id) FROM messages fm WHERE fm.chat_id = c.id AND fm.from_me), 0)
		             )
		       ), 0),
		       c.pinned_at, c.is_archived, c.is_muted, c.marked_unread, COALESCE(c.is_left, false)
		FROM chats c
		CROSS JOIN (SELECT COALESCE((SELECT value FROM app_settings WHERE key = 'unread_mode'), 'shared') AS mode) umode
		LEFT JOIN jid_aliases ja ON ja.lid_jid = c.jid
		LEFT JOIN contacts ct ON ct.jid = COALESCE(ja.phone_jid, c.jid)
		LEFT JOIN chat_reads cr ON cr.chat_id = c.id AND cr.agent_id = $3
		LEFT JOIN LATERAL (
			SELECT m.body, m.msg_type, m.from_me, m.mentioned_jids
			FROM messages m
			WHERE m.chat_id = c.id
			ORDER BY m.sent_at DESC, m.id DESC
			LIMIT 1
		) lm ON true
		WHERE ($4 = '' OR c.type = $4)
		  AND c.is_archived = $5
		  AND (NOT $6 OR c.marked_unread OR EXISTS (
		      SELECT 1 FROM messages wu
		      WHERE wu.chat_id = c.id AND NOT wu.from_me AND wu.deleted_at IS NULL
		        AND wu.id > GREATEST(
		            c.wa_read_id,
		            COALESCE((SELECT max(fm.id) FROM messages fm WHERE fm.chat_id = c.id AND fm.from_me), 0)
		        )
		  ))
		  AND ($1 = '' OR c.name ILIKE '%' || $1 || '%' OR c.jid ILIKE '%' || $1 || '%'
		       OR ct.name ILIKE '%' || $1 || '%' OR ct.push_name ILIKE '%' || $1 || '%'
		       OR EXISTS (SELECT 1 FROM chat_services xs JOIN services xv ON xv.id = xs.service_id
		                  JOIN customers xc ON xc.id = xv.customer_id
		                  WHERE xs.chat_id = c.id AND (xv.code ILIKE '%' || $1 || '%' OR xc.name ILIKE '%' || $1 || '%')))
		ORDER BY c.pinned_at DESC NULLS LAST, c.last_message_at DESC NULLS LAST, c.id DESC
		LIMIT $2`, likeEscaper.Replace(strings.TrimSpace(q)), limit, agentID, chatType, archived, unreadOnly)
	if err != nil {
		return nil, fmt.Errorf("daftar chat: %w", err)
	}
	defer rows.Close()

	out := make([]model.ChatSummary, 0, 64)
	lastMentioned := make([][]string, 0, 64)
	var mentionJIDs []string
	for rows.Next() {
		var c model.ChatSummary
		var mj []string
		if err := rows.Scan(&c.ID, &c.JID, &c.Type, &c.Name, &c.LastMessageAt,
			&c.LastBody, &c.LastType, &c.LastFromMe, &mj, &c.Unread, &c.WAUnread,
			&c.PinnedAt, &c.IsArchived, &c.IsMuted, &c.MarkedUnread, &c.IsLeft); err != nil {
			return nil, fmt.Errorf("baca chat: %w", err)
		}
		out = append(out, c)
		lastMentioned = append(lastMentioned, mj)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	inferred := make([][]string, len(out))
	for i := range out {
		inferred[i] = collectMentionTargets(lastMentioned[i], out[i].LastBody, &mentionJIDs)
	}
	if len(mentionJIDs) > 0 {
		byRaw, err := s.resolveNamesByJID(ctx, mentionJIDs, nil)
		if err != nil {
			return nil, err
		}
		for i := range out {
			if mmap := buildMentionsMap(lastMentioned[i], inferred[i], byRaw); len(mmap) > 0 {
				out[i].LastBody = applyMentionsToText(out[i].LastBody, mmap)
			}
		}
	}
	if err := s.attachChatServices(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) GetChat(ctx context.Context, id int64) (*model.Chat, error) {
	var c model.Chat
	err := s.Pool.QueryRow(ctx, `
		SELECT id, jid, type, COALESCE(name, ''),
		       GREATEST(wa_read_id, COALESCE((SELECT max(m.id) FROM messages m WHERE m.chat_id = chats.id AND m.from_me), 0))
		FROM chats WHERE id = $1`, id,
	).Scan(&c.ID, &c.JID, &c.Type, &c.Name, &c.WAReadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil chat: %w", err)
	}
	return &c, nil
}

// UpdateChatFlags memperbarui status pin, arsip, atau mute milik chat secara parsial.
func (s *Store) UpdateChatFlags(ctx context.Context, chatID int64, p model.ChatFlagsPatch) (*model.ChatFlags, error) {
	var out model.ChatFlags
	err := s.Pool.QueryRow(ctx, `
		UPDATE chats
		SET pinned_at = CASE
		        WHEN $2::boolean IS NULL THEN pinned_at
		        WHEN $2 THEN COALESCE(pinned_at, now())
		        ELSE NULL
		    END,
		    is_archived = COALESCE($3::boolean, is_archived),
		    is_muted    = COALESCE($4::boolean, is_muted),
		    updated_at  = now()
		WHERE id = $1
		RETURNING id, pinned_at, is_archived, is_muted`,
		chatID, p.Pinned, p.Archived, p.Muted,
	).Scan(&out.ID, &out.PinnedAt, &out.IsArchived, &out.IsMuted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ubah penanda chat: %w", err)
	}
	return &out, nil
}

// MarkChatUnread menandai chat sebagai belum dibaca secara manual oleh agen.
func (s *Store) MarkChatUnread(ctx context.Context, chatID int64) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE chats SET marked_unread = true, updated_at = now() WHERE id = $1`, chatID)
	if err != nil {
		return fmt.Errorf("tandai belum dibaca: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func buildMessageFilters(q model.MessageQuery) ([]string, []any) {
	args := []any{q.ChatID}
	where := []string{"m.chat_id = $1"}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if q.From != nil {
		add("m.sent_at >= ?", *q.From)
	}
	if q.To != nil {
		add("m.sent_at < ?", *q.To)
	}
	if q.BeforeID > 0 {
		add("(m.sent_at, m.id) < (SELECT sent_at, id FROM messages WHERE id = ?)", q.BeforeID)
	}
	if q.AfterID > 0 {
		add("(m.sent_at, m.id) > (SELECT sent_at, id FROM messages WHERE id = ?)", q.AfterID)
	}
	if pat := likePattern(q.Query); pat != "" {
		add("(m.body ILIKE ? OR COALESCE(md.file_name, '') ILIKE ?)", pat)
	}
	return where, args
}

func (s *Store) queryMessageSlice(ctx context.Context, where []string, args []any, order string, limit int) ([]model.Message, bool, error) {
	qArgs := append(append([]any{}, args...), limit+1)
	sql := fmt.Sprintf(`%s
		WHERE %s
		ORDER BY %s
		LIMIT $%d`, messageSelect, strings.Join(where, " AND "), order, len(qArgs))
	rows, err := s.Pool.Query(ctx, sql, qArgs...)
	if err != nil {
		return nil, false, fmt.Errorf("ambil pesan: %w", err)
	}
	defer rows.Close()

	out := make([]model.Message, 0, limit+1)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, false, fmt.Errorf("baca pesan: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return out, hasMore, nil
}

func reverseMessages(msgs []model.Message) {
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
}

// Messages mengembalikan pesan terurut naik (lama -> baru) dan hasMore.
//   - default / BeforeID: halaman TERBARU dalam rentang (atau sebelum kursor); hasMore = ada yang lebih lama
//   - AfterID atau Ascending: dari yang terlama; hasMore = ada yang lebih baru
func (s *Store) Messages(ctx context.Context, q model.MessageQuery) ([]model.Message, bool, error) {
	where, args := buildMessageFilters(q)
	asc := q.Ascending || q.AfterID > 0
	order := "m.sent_at DESC, m.id DESC"
	if asc {
		order = "m.sent_at ASC, m.id ASC"
	}
	limit := q.Limit
	if limit < 1 {
		limit = 100
	}
	if limit > 5000 {
		limit = 5000
	}
	out, hasMore, err := s.queryMessageSlice(ctx, where, args, order, limit)
	if err != nil {
		return nil, false, err
	}
	if err := s.attachTickets(ctx, out); err != nil {
		return nil, false, err
	}
	if !asc {
		reverseMessages(out)
	}
	return out, hasMore, nil
}

// MessagesAround mengembalikan jendela pesan di sekitar q.AroundID (terurut lama -> baru),
// beserta status apakah masih ada pesan lebih lama (hasMore) dan lebih baru (hasNewer).
func (s *Store) MessagesAround(ctx context.Context, q model.MessageQuery) (msgs []model.Message, hasMore, hasNewer bool, err error) {
	var targetAt time.Time
	err = s.Pool.QueryRow(ctx, `SELECT sent_at FROM messages WHERE id = $1 AND chat_id = $2`, q.AroundID, q.ChatID).Scan(&targetAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return []model.Message{}, false, false, nil
	}
	if err != nil {
		return nil, false, false, fmt.Errorf("ambil target pesan: %w", err)
	}

	limit := q.Limit
	if limit < 2 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	halfOlder := limit / 2
	halfNewer := limit - halfOlder

	q.BeforeID, q.AfterID = 0, 0
	baseWhere, baseArgs := buildMessageFilters(q)
	atPos := len(baseArgs) + 1
	idPos := len(baseArgs) + 2
	cursorArgs := append(append([]any{}, baseArgs...), targetAt, q.AroundID)

	olderWhere := append(append([]string{}, baseWhere...), fmt.Sprintf("(m.sent_at, m.id) <= ($%d, $%d)", atPos, idPos))
	older, hasMore, err := s.queryMessageSlice(ctx, olderWhere, cursorArgs, "m.sent_at DESC, m.id DESC", halfOlder)
	if err != nil {
		return nil, false, false, err
	}
	reverseMessages(older)

	newerWhere := append(append([]string{}, baseWhere...), fmt.Sprintf("(m.sent_at, m.id) > ($%d, $%d)", atPos, idPos))
	newer, hasNewer, err := s.queryMessageSlice(ctx, newerWhere, cursorArgs, "m.sent_at ASC, m.id ASC", halfNewer)
	if err != nil {
		return nil, false, false, err
	}

	out := append(older, newer...)
	if err := s.attachTickets(ctx, out); err != nil {
		return nil, false, false, err
	}
	return out, hasMore, hasNewer, nil
}

// SearchMessages mencari pesan di seluruh chat berdasarkan isi teks atau nama berkas lampiran.
func (s *Store) SearchMessages(ctx context.Context, q, chatType string, limit int) ([]model.MessageHit, error) {
	pat := likePattern(q)
	if pat == "" {
		return []model.MessageHit{}, nil
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if chatType != "personal" && chatType != "group" {
		chatType = ""
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT m.id, m.chat_id, m.wa_message_id, m.from_me,
		       COALESCE(m.sender_jid, ''),
		       COALESCE(NULLIF(CASE WHEN ct.name_locked OR ct.name IS DISTINCT FROM ct.push_name THEN ct.name END, ''), CASE WHEN NOT m.from_me AND COALESCE(NULLIF(m.sender_name, ''), NULLIF(ct.push_name, '')) IS NOT NULL THEN '~ ' || COALESCE(NULLIF(m.sender_name, ''), NULLIF(ct.push_name, '')) END, NULLIF(m.sender_name, ''), NULLIF(ct.push_name, ''), ''),
		       m.msg_type, m.body, COALESCE(m.mentioned_jids, '{}'::text[]), m.sent_at, m.agent_id, COALESCE(a.name, ''),
		       md.id, md.kind, md.status, md.mime, md.file_name, md.size_bytes,
		       COALESCE(NULLIF(CASE WHEN cct.name_locked OR cct.name IS DISTINCT FROM cct.push_name THEN cct.name END, ''), CASE WHEN c.type = 'personal' AND NULLIF(cct.push_name, '') IS NOT NULL THEN '~ ' || cct.push_name END, NULLIF(c.name, ''), CASE WHEN NULLIF(cct.push_name, '') IS NOT NULL THEN '~ ' || cct.push_name END, ''),
		       c.jid, c.type
		FROM messages m
		JOIN chats c ON c.id = m.chat_id
		LEFT JOIN jid_aliases cja ON cja.lid_jid = c.jid
		LEFT JOIN contacts cct ON cct.jid = COALESCE(cja.phone_jid, c.jid)
		LEFT JOIN agents a ON a.id = m.agent_id
		LEFT JOIN jid_aliases mja ON mja.lid_jid = m.sender_jid
		LEFT JOIN contacts ct ON ct.jid = COALESCE(mja.phone_jid, m.sender_jid)
		LEFT JOIN media md ON md.message_id = m.id
		WHERE ($3 = '' OR c.type = $3)
		  AND (m.body ILIKE $1 OR COALESCE(md.file_name, '') ILIKE $1)
		ORDER BY m.sent_at DESC, m.id DESC
		LIMIT $2`, pat, limit, chatType)
	if err != nil {
		return nil, fmt.Errorf("cari pesan: %w", err)
	}
	defer rows.Close()

	out := make([]model.MessageHit, 0, limit)
	for rows.Next() {
		var h model.MessageHit
		var mid *int64
		var kind, status, mime, fname *string
		var size *int64
		if err := rows.Scan(&h.ID, &h.ChatID, &h.WAMessageID, &h.FromMe, &h.SenderJID, &h.SenderName,
			&h.Type, &h.Body, &h.MentionedJIDs, &h.SentAt, &h.AgentID, &h.AgentName,
			&mid, &kind, &status, &mime, &fname, &size,
			&h.ChatName, &h.ChatJID, &h.ChatType); err != nil {
			return nil, fmt.Errorf("baca hasil cari pesan: %w", err)
		}
		if mid != nil {
			ref := &model.MediaRef{ID: *mid}
			if kind != nil {
				ref.Kind = *kind
			}
			if status != nil {
				ref.Status = *status
			}
			if mime != nil {
				ref.Mime = *mime
			}
			if fname != nil {
				ref.FileName = *fname
			}
			if size != nil {
				ref.Size = *size
			}
			h.Media = ref
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(out) > 0 {
		msgs := make([]model.Message, len(out))
		for i := range out {
			msgs[i] = out[i].Message
		}
		if err := s.attachMentions(ctx, msgs); err != nil {
			return nil, err
		}
		for i := range out {
			out[i].Mentions = msgs[i].Mentions
		}
	}
	return out, nil
}

func (s *Store) SetChatName(ctx context.Context, chatID int64, name string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE chats SET name = $2, updated_at = now() WHERE id = $1`, chatID, name)
	return err
}

// UnnamedGroups: grup yang namanya belum diketahui.
func (s *Store) UnnamedGroups(ctx context.Context) ([]model.Chat, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, jid, type, '' FROM chats
		WHERE type = 'group' AND (name IS NULL OR name = '')
		ORDER BY id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Chat
	for rows.Next() {
		var c model.Chat
		if err := rows.Scan(&c.ID, &c.JID, &c.Type, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ChatDailyCounts mengembalikan jumlah pesan per tanggal (YYYY-MM-DD pada zona tz) untuk kalender aktivitas chat.
func (s *Store) ChatDailyCounts(ctx context.Context, chatID int64, tz string) ([]model.CountRow, error) {
	return s.countRows(ctx, `
		SELECT to_char(sent_at AT TIME ZONE $2, 'YYYY-MM-DD') AS day, count(*)::int
		FROM messages
		WHERE chat_id = $1
		GROUP BY 1
		ORDER BY 1`, chatID, tz)
}
