package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
)

var (
	bodyMentionIDRe = regexp.MustCompile(`@(\d{7,20})`)
	anyMentionIDRe  = regexp.MustCompile(`@(\d+)`)
)

// collectMentionTargets mengumpulkan JID mention dari mentioned_jids (atau inferensi @<angka>
// pada isi pesan bila mentioned_jids kosong) ke dst, dan mengembalikan ID hasil inferensi.
func collectMentionTargets(mentionedJIDs []string, body string, dst *[]string) []string {
	if len(mentionedJIDs) > 0 {
		*dst = append(*dst, mentionedJIDs...)
		return nil
	}
	if !strings.Contains(body, "@") {
		return nil
	}
	matches := bodyMentionIDRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil
	}
	seenID := make(map[string]bool, len(matches))
	ids := make([]string, 0, len(matches))
	for _, mm := range matches {
		id := mm[1]
		if seenID[id] {
			continue
		}
		seenID[id] = true
		ids = append(ids, id)
		*dst = append(*dst, id+"@lid", id+"@s.whatsapp.net")
	}
	return ids
}

func buildMentionsMap(mentionedJIDs, inferred []string, byRaw map[string]string) map[string]string {
	if len(byRaw) == 0 {
		return nil
	}
	if len(mentionedJIDs) > 0 {
		m := make(map[string]string, len(mentionedJIDs))
		for _, j := range mentionedJIDs {
			disp, ok := byRaw[j]
			if !ok {
				continue
			}
			bare, _, _ := strings.Cut(j, "@")
			if bare != "" {
				m[bare] = disp
				if base, _, hasDev := strings.Cut(bare, ":"); hasDev && base != "" {
					m[base] = disp
				}
			}
		}
		if len(m) > 0 {
			return m
		}
		return nil
	}
	if len(inferred) == 0 {
		return nil
	}
	m := make(map[string]string, len(inferred))
	for _, id := range inferred {
		disp := byRaw[id+"@lid"]
		if disp == "" {
			disp = byRaw[id+"@s.whatsapp.net"]
		}
		// Hanya pakai hasil inferensi jika benar-benar ter-resolve ke alias/nama (bukan sekadar "+" + angka sama).
		if disp != "" && disp != "+"+id {
			m[id] = disp
		}
	}
	if len(m) > 0 {
		return m
	}
	return nil
}

func applyMentionsToText(text string, mentions map[string]string) string {
	if len(mentions) == 0 || !strings.Contains(text, "@") {
		return text
	}
	return anyMentionIDRe.ReplaceAllStringFunc(text, func(tok string) string {
		if name, ok := mentions[tok[1:]]; ok && name != "" {
			return "@" + name
		}
		return tok
	})
}

// messageSelect: kolom pesan + metadata media (LEFT JOIN). Dipakai daftar dan GetMessage.
const messageSelect = `
	SELECT m.id, m.chat_id, m.wa_message_id, m.from_me,
	       COALESCE(m.sender_jid, ''),
	       COALESCE(NULLIF(CASE WHEN ct.name_locked OR ct.name IS DISTINCT FROM ct.push_name THEN ct.name END, ''), CASE WHEN NOT m.from_me AND COALESCE(NULLIF(m.sender_name, ''), NULLIF(ct.push_name, '')) IS NOT NULL THEN '~ ' || COALESCE(NULLIF(m.sender_name, ''), NULLIF(ct.push_name, '')) END, NULLIF(m.sender_name, ''), NULLIF(ct.push_name, ''), ''),
	       m.msg_type, m.body, m.original_body, COALESCE(m.album_id, ''), m.mentioned_jids,
	       COALESCE(m.reply_to_wa_id, ''), COALESCE(m.reply_sender_jid, ''), COALESCE(m.reply_type, ''), COALESCE(m.reply_body, ''),
	       m.wa_status, m.sent_at, m.edited_at, m.deleted_at, m.agent_id, COALESCE(a.name, ''),
	       md.id, md.kind, md.status, md.mime, md.file_name, md.size_bytes
	FROM messages m
	LEFT JOIN agents a ON a.id = m.agent_id
	LEFT JOIN jid_aliases mja ON mja.lid_jid = m.sender_jid
	LEFT JOIN contacts ct ON ct.jid = COALESCE(mja.phone_jid, m.sender_jid)
	LEFT JOIN media md ON md.message_id = m.id`

func scanMessage(row pgx.Row) (model.Message, error) {
	var m model.Message
	var mid *int64
	var kind, status, mime, fname *string
	var size *int64
	var replyWAID, replySenderJID, replyType, replyBody string
	if err := row.Scan(&m.ID, &m.ChatID, &m.WAMessageID, &m.FromMe, &m.SenderJID, &m.SenderName,
		&m.Type, &m.Body, &m.OriginalBody, &m.AlbumID, &m.MentionedJIDs,
		&replyWAID, &replySenderJID, &replyType, &replyBody,
		&m.WAStatus, &m.SentAt, &m.EditedAt, &m.DeletedAt, &m.AgentID, &m.AgentName,
		&mid, &kind, &status, &mime, &fname, &size); err != nil {
		return m, err
	}
	if replyWAID != "" || replyType != "" || replyBody != "" {
		m.Reply = &model.ReplyInfo{
			WAID:      replyWAID,
			SenderJID: replySenderJID,
			Type:      replyType,
			Body:      replyBody,
		}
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
		m.Media = ref
	}
	return m, nil
}

func (s *Store) GetMessage(ctx context.Context, id int64) (*model.Message, error) {
	m, err := scanMessage(s.Pool.QueryRow(ctx, messageSelect+` WHERE m.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil pesan: %w", err)
	}
	one := []model.Message{m}
	if err := s.attachTickets(ctx, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// resolveNamesByJID menyelesaikan daftar JID (termasuk @lid lewat jid_aliases) menjadi nama tampil.
func (s *Store) resolveNamesByJID(ctx context.Context, jids []string, msgs []model.Message) (map[string]string, error) {
	seen := make(map[string]bool, len(jids))
	uniq := make([]string, 0, len(jids))
	for _, j := range jids {
		if j != "" && !seen[j] {
			seen[j] = true
			uniq = append(uniq, j)
		}
	}
	if len(uniq) == 0 {
		return nil, nil
	}

	rows, err := s.Pool.Query(ctx, `
		WITH u AS (SELECT DISTINCT x AS raw_jid FROM unnest($1::text[]) AS t(x)),
		resolved AS (
			SELECT u.raw_jid,
			       COALESCE(ja.phone_jid, u.raw_jid) AS target_jid,
			       CASE
			           WHEN COALESCE(ja.phone_jid, u.raw_jid) LIKE '%@s.whatsapp.net'
			           THEN regexp_replace(split_part(COALESCE(ja.phone_jid, u.raw_jid), '@', 1), ':.*$', '') || '@s.whatsapp.net'
			           ELSE COALESCE(ja.phone_jid, u.raw_jid)
			       END AS norm_jid
			FROM u
			LEFT JOIN jid_aliases ja ON ja.lid_jid = u.raw_jid
		)
		SELECT r.raw_jid,
		       r.target_jid,
		       COALESCE(
		           NULLIF(ct.name, ''),
		           NULLIF(ct2.name, ''),
		           NULLIF(ct.push_name, ''),
		           NULLIF(ct2.push_name, ''),
		           NULLIF(ch.name, ''),
		           ''
		       )
		FROM resolved r
		LEFT JOIN contacts ct  ON ct.jid = r.target_jid
		LEFT JOIN contacts ct2 ON ct2.jid = r.norm_jid
		LEFT JOIN chats ch     ON ch.jid = r.norm_jid AND ch.type = 'personal'`, uniq)
	if err != nil {
		return nil, fmt.Errorf("selesaikan nama jid: %w", err)
	}
	defer rows.Close()

	// Juga kumpulkan nama pengirim yang kebetulan sudah tampil di batch pesan ini sebagai cadangan.
	localNames := make(map[string]string)
	for i := range msgs {
		if msgs[i].SenderJID != "" && msgs[i].SenderName != "" {
			localNames[msgs[i].SenderJID] = msgs[i].SenderName
		}
	}

	byRaw := make(map[string]string, len(uniq))
	for rows.Next() {
		var rawJID, targetJID, disp string
		if err := rows.Scan(&rawJID, &targetJID, &disp); err != nil {
			return nil, err
		}
		if disp == "" {
			disp = localNames[targetJID]
		}
		if disp == "" {
			disp = localNames[rawJID]
		}
		if disp == "" {
			if p := gateway.PhoneFromJID(targetJID); p != "" {
				disp = "+" + p
			}
		}
		if disp != "" {
			byRaw[rawJID] = disp
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return byRaw, nil
}

// attachMentions menyelesaikan JID pada mentioned_jids (termasuk @lid lewat jid_aliases)
// menjadi map[id_angka]nama_tampil sehingga UI dan transkrip menampilkan @Nama bukan @2644...
// Untuk pesan lama/hasil restore yang mentioned_jids-nya kosong, pola @<angka> pada isi pesan
// juga dicek ke jid_aliases / contacts jika benar-benar terdaftar di DB.
func (s *Store) attachMentions(ctx context.Context, msgs []model.Message) error {
	var jids []string
	inferred := make([][]string, len(msgs))
	for i := range msgs {
		inferred[i] = collectMentionTargets(msgs[i].MentionedJIDs, msgs[i].Body, &jids)
	}
	byRaw, err := s.resolveNamesByJID(ctx, jids, msgs)
	if err != nil || len(byRaw) == 0 {
		return err
	}
	for i := range msgs {
		if m := buildMentionsMap(msgs[i].MentionedJIDs, inferred[i], byRaw); len(m) > 0 {
			msgs[i].Mentions = m
		}
	}
	return nil
}

type replyKey struct {
	chatID int64
	waID   string
}

type replyOrig struct {
	id            int64
	fromMe        bool
	senderJID     string
	senderName    string
	msgType       string
	body          string
	mentionedJIDs []string
}

// attachReplies melengkapi metadata pesan yang dibalas: ID pesan lokal di DB (untuk lompat ke pesan asli),
// nama pengirim ter-resolve (termasuk @lid), cadangan tipe/isi, serta mention di dalam isi kutipan.
func (s *Store) attachReplies(ctx context.Context, msgs []model.Message) error {
	seenOrig := make(map[replyKey]bool)
	var chatIDs []int64
	var waIDs []string
	var needJIDs []string
	hasReplies := false
	for i := range msgs {
		r := msgs[i].Reply
		if r == nil {
			continue
		}
		hasReplies = true
		if r.WAID != "" {
			k := replyKey{msgs[i].ChatID, r.WAID}
			if !seenOrig[k] {
				seenOrig[k] = true
				chatIDs = append(chatIDs, msgs[i].ChatID)
				waIDs = append(waIDs, r.WAID)
			}
		}
	}
	if !hasReplies {
		return nil
	}

	origMap := make(map[replyKey]replyOrig, len(seenOrig))
	if len(chatIDs) > 0 {
		rows, err := s.Pool.Query(ctx, `
			WITH q AS (
				SELECT DISTINCT chat_id, wa_id
				FROM unnest($1::bigint[], $2::text[]) AS t(chat_id, wa_id)
			)
			SELECT m.chat_id, m.wa_message_id, m.id, m.from_me,
			       COALESCE(m.sender_jid, ''),
			       COALESCE(
			           NULLIF(a.name, ''),
			           NULLIF(ct.name, ''),
			           NULLIF(m.sender_name, ''),
			           NULLIF(ct.push_name, ''),
			           CASE WHEN NOT m.from_me AND ch.type = 'personal' THEN NULLIF(ch.name, '') ELSE NULL END,
			           ''
			       ),
			       m.msg_type, m.body, COALESCE(m.mentioned_jids, '{}'::text[])
			FROM q
			JOIN messages m ON m.chat_id = q.chat_id AND m.wa_message_id = q.wa_id
			LEFT JOIN chats ch    ON ch.id = m.chat_id
			LEFT JOIN agents a    ON a.id = m.agent_id
			LEFT JOIN jid_aliases mja ON mja.lid_jid = m.sender_jid
			LEFT JOIN contacts ct ON ct.jid = COALESCE(mja.phone_jid, m.sender_jid)`, chatIDs, waIDs)
		if err != nil {
			return fmt.Errorf("ambil pesan balasan: %w", err)
		}
		for rows.Next() {
			var k replyKey
			var o replyOrig
			if err := rows.Scan(&k.chatID, &k.waID, &o.id, &o.fromMe, &o.senderJID, &o.senderName, &o.msgType, &o.body, &o.mentionedJIDs); err != nil {
				rows.Close()
				return err
			}
			origMap[k] = o
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}

	qMentioned := make([][]string, len(msgs))
	qInferred := make([][]string, len(msgs))
	origRef := make([]*replyOrig, len(msgs))
	for i := range msgs {
		r := msgs[i].Reply
		if r == nil {
			continue
		}
		if o, hasOrig := origMap[replyKey{msgs[i].ChatID, r.WAID}]; hasOrig {
			origRef[i] = &o
			r.ID = o.id
			if r.SenderJID == "" {
				r.SenderJID = o.senderJID
			}
			if r.Type == "" {
				r.Type = o.msgType
			}
			if r.Body == "" {
				r.Body = o.body
			}
			qMentioned[i] = o.mentionedJIDs
		}
		if r.SenderJID != "" {
			needJIDs = append(needJIDs, r.SenderJID)
		}
		qInferred[i] = collectMentionTargets(qMentioned[i], r.Body, &needJIDs)
	}

	byJID, err := s.resolveNamesByJID(ctx, needJIDs, msgs)
	if err != nil {
		return err
	}

	for i := range msgs {
		r := msgs[i].Reply
		if r == nil {
			continue
		}
		o := origRef[i]
		hasOrig := o != nil
		switch {
		case hasOrig && o.fromMe:
			if o.senderName != "" {
				r.Sender = o.senderName
			} else {
				r.Sender = "Anda"
			}
		case r.SenderJID != "" && byJID[r.SenderJID] != "" && !strings.HasPrefix(byJID[r.SenderJID], "+"):
			r.Sender = byJID[r.SenderJID]
		case hasOrig && o.senderName != "":
			r.Sender = o.senderName
		case r.SenderJID != "" && byJID[r.SenderJID] != "":
			r.Sender = byJID[r.SenderJID]
		}
		if rm := buildMentionsMap(qMentioned[i], qInferred[i], byJID); len(rm) > 0 {
			r.Mentions = rm
		}
	}
	return nil
}

// attachReactions mengisi Message.Reactions untuk sekumpulan pesan (satu query agregasi).
func (s *Store) attachReactions(ctx context.Context, msgs []model.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	ids := make([]int64, len(msgs))
	idx := make(map[int64][]int, len(msgs))
	for i := range msgs {
		ids[i] = msgs[i].ID
		idx[msgs[i].ID] = append(idx[msgs[i].ID], i)
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT message_id, emoji, count(*)::int, bool_or(sender_jid = 'me')
		FROM message_reactions
		WHERE message_id = ANY($1)
		GROUP BY message_id, emoji
		ORDER BY message_id, min(updated_at), emoji`, ids)
	if err != nil {
		return fmt.Errorf("reaksi pada pesan: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var mid int64
		var rc model.ReactionCount
		if err := rows.Scan(&mid, &rc.Emoji, &rc.Count, &rc.Mine); err != nil {
			return err
		}
		for _, i := range idx[mid] {
			msgs[i].Reactions = append(msgs[i].Reactions, rc)
		}
	}
	return rows.Err()
}

// GetMessageRaw mengambil payload JSON mentah (raw) satu pesan berdasarkan chat_jid dan wa_message_id.
func (s *Store) GetMessageRaw(ctx context.Context, chatJID, waMessageID string) (json.RawMessage, error) {
	chatJID = gateway.CleanJID(chatJID)
	var raw []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT m.raw
		FROM messages m
		JOIN chats c ON c.id = m.chat_id
		WHERE (c.jid = $1 OR EXISTS (SELECT 1 FROM jid_aliases ja WHERE ja.lid_jid = $1 AND ja.phone_jid = c.jid))
		  AND m.wa_message_id = $2
		LIMIT 1`, chatJID, waMessageID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil raw pesan: %w", err)
	}
	return json.RawMessage(raw), nil
}
