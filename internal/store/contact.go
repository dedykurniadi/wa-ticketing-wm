package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/model"
)

// UpsertContacts menyimpan kontak beserta alias @lid (jika ada) dalam satu transaksi.
// Nilai kosong tidak menimpa nilai yang sudah ada. Mengembalikan jumlah kontak unik yang diproses.
func (s *Store) UpsertContacts(ctx context.Context, cs []gateway.Contact) (int, error) {
	seen := make(map[string]bool, len(cs))
	var jids, phones, names, pushes, pics []string
	var aliases []gateway.JIDAlias
	for _, c := range cs {
		if c.JID == "" {
			continue
		}
		if strings.HasSuffix(c.LID, "@lid") && strings.HasSuffix(c.JID, "@s.whatsapp.net") {
			aliases = append(aliases, gateway.JIDAlias{LID: c.LID, Phone: c.JID})
		}
		if seen[c.JID] {
			continue
		}
		seen[c.JID] = true
		phone := c.Phone
		if phone == "" {
			phone = gateway.PhoneFromJID(c.JID)
		}
		jids = append(jids, c.JID)
		phones = append(phones, phone)
		names = append(names, c.Name)
		pushes = append(pushes, c.PushName)
		pics = append(pics, c.PictureURL)
	}
	if len(jids) == 0 {
		return 0, nil
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO contacts (jid, phone, name, push_name, picture_url)
		SELECT t.jid, NULLIF(t.phone, ''), NULLIF(t.name, ''), NULLIF(t.push, ''), NULLIF(t.pic, '')
		FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[])
			AS t(jid, phone, name, push, pic)
		ON CONFLICT (jid) DO UPDATE SET
			phone       = COALESCE(EXCLUDED.phone, contacts.phone),
			name        = CASE WHEN contacts.name_locked THEN contacts.name ELSE COALESCE(EXCLUDED.name, contacts.name) END,
			push_name   = COALESCE(EXCLUDED.push_name, contacts.push_name),
			picture_url = COALESCE(EXCLUDED.picture_url, contacts.picture_url),
			updated_at  = now()`,
		jids, phones, names, pushes, pics)
	if err != nil {
		return 0, fmt.Errorf("simpan kontak: %w", err)
	}
	if err := upsertAliases(ctx, tx, aliases); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(jids), nil
}

// SyncGroup menyimpan info dan daftar anggota satu grup (termasuk alias @lid).
func (s *Store) SyncGroup(ctx context.Context, g gateway.Group) (int, error) {
	return s.syncGroup(ctx, g)
}

// GroupJIDsNeedingSync mengembalikan daftar JID grup di DB yang perlu disinkronkan detailnya,
// memprioritaskan grup yang belum pernah disinkron (mis. hasil restore) atau masih punya anggota @lid.
func (s *Store) GroupJIDsNeedingSync(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT c.jid
		FROM chats c
		WHERE c.type = 'group'
		ORDER BY (c.synced_at IS NOT NULL),
		         EXISTS (SELECT 1 FROM group_members gm WHERE gm.chat_id = c.id AND gm.member_jid LIKE '%@lid') DESC,
		         c.synced_at ASC NULLS FIRST,
		         c.last_message_at DESC NULLS LAST
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("daftar grup untuk sinkron: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var jid string
		if err := rows.Scan(&jid); err != nil {
			return nil, err
		}
		out = append(out, jid)
	}
	return out, rows.Err()
}

// SyncGroups menyimpan info grup dan mengganti daftar anggotanya.
// Daftar anggota hanya diganti jika gateway mengirim anggota (tidak kosong).
// Satu grup yang gagal tidak menghentikan yang lain; galat digabung.
func (s *Store) SyncGroups(ctx context.Context, groups []gateway.Group) (groupsN, membersN int, err error) {
	var errs []error
	joined := make([]string, 0, len(groups))
	for _, g := range groups {
		if g.JID != "" {
			joined = append(joined, g.JID)
		}
		n, e := s.syncGroup(ctx, g)
		if e != nil {
			errs = append(errs, fmt.Errorf("grup %s: %w", g.JID, e))
			continue
		}
		groupsN++
		membersN += n
	}
	if len(joined) > 0 && len(errs) == 0 {
		_, _ = s.Pool.Exec(ctx, `
			UPDATE chats SET is_left = true
			WHERE type = 'group' AND NOT is_left AND NOT (jid = ANY($1))`, joined)
	}
	return groupsN, membersN, errors.Join(errs...)
}

func (s *Store) syncGroup(ctx context.Context, g gateway.Group) (int, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var created *time.Time
	if !g.CreatedAt.IsZero() {
		created = &g.CreatedAt
	}
	count := g.Size
	if len(g.Participants) > 0 {
		count = len(g.Participants)
	}

	var chatID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO chats (jid, type, name, description, owner_jid, wa_created_at,
		                   member_count, picture_url, announce, restrict_edit, is_left, synced_at)
		VALUES ($1, 'group', NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), $5,
		        $6, NULLIF($7, ''), $8, $9, false, now())
		ON CONFLICT (jid) DO UPDATE SET
			name          = COALESCE(EXCLUDED.name, chats.name),
			is_left       = false,
			description   = EXCLUDED.description,
			owner_jid     = EXCLUDED.owner_jid,
			wa_created_at = EXCLUDED.wa_created_at,
			member_count  = EXCLUDED.member_count,
			picture_url   = EXCLUDED.picture_url,
			announce      = EXCLUDED.announce,
			restrict_edit = EXCLUDED.restrict_edit,
			synced_at     = now(),
			updated_at    = now()
		RETURNING id`,
		g.JID, g.Name, g.Description, g.Owner, created,
		count, g.PictureURL, g.Announce, g.Restrict,
	).Scan(&chatID)
	if err != nil {
		return 0, fmt.Errorf("simpan grup: %w", err)
	}

	if len(g.Participants) > 0 {
		jids := make([]string, 0, len(g.Participants))
		roles := make([]string, 0, len(g.Participants))
		for _, p := range g.Participants {
			jids = append(jids, p.JID)
			roles = append(roles, p.Role)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM group_members WHERE chat_id = $1`, chatID); err != nil {
			return 0, fmt.Errorf("hapus anggota lama: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO group_members (chat_id, member_jid, role)
			SELECT $1::bigint, t.jid, t.role FROM unnest($2::text[], $3::text[]) AS t(jid, role)
			ON CONFLICT DO NOTHING`, chatID, jids, roles); err != nil {
			return 0, fmt.Errorf("simpan anggota: %w", err)
		}
	}
	if err := upsertAliases(ctx, tx, g.Aliases); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(g.Participants), nil
}

// ListContacts: kontak terurut nama; q mencari nama, nomor, dan JID.
func (s *Store) ListContacts(ctx context.Context, q string, limit, offset int) ([]model.Contact, error) {
	if limit < 1 || limit > 1000 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT jid, COALESCE(phone, ''), COALESCE(NULLIF(CASE WHEN name_locked OR name IS DISTINCT FROM push_name THEN name END, ''), CASE WHEN NULLIF(push_name, '') IS NOT NULL THEN '~ ' || push_name END, ''), COALESCE(picture_url, '')
		FROM contacts
		WHERE ($1 = '' OR name ILIKE '%' || $1 || '%' OR push_name ILIKE '%' || $1 || '%'
		       OR phone ILIKE '%' || $1 || '%' OR jid ILIKE '%' || $1 || '%'
		       OR EXISTS (SELECT 1 FROM jid_aliases sa WHERE sa.phone_jid = contacts.jid AND sa.lid_jid ILIKE '%' || $1 || '%'))
		  -- kontak @lid yang sudah punya kontak nomor telepon (lewat jid_aliases) disembunyikan agar tidak ganda
		  AND NOT EXISTS (
		      SELECT 1 FROM jid_aliases ja JOIN contacts p ON p.jid = ja.phone_jid
		      WHERE ja.lid_jid = contacts.jid)
		ORDER BY lower(COALESCE(NULLIF(name, ''), NULLIF(push_name, ''), jid)), jid
		LIMIT $2 OFFSET $3`, likeEscaper.Replace(strings.TrimSpace(q)), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("daftar kontak: %w", err)
	}
	defer rows.Close()

	out := make([]model.Contact, 0, 64)
	for rows.Next() {
		var c model.Contact
		if err := rows.Scan(&c.JID, &c.Phone, &c.Name, &c.PictureURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetChatDetail: info chat; untuk grup juga daftar anggota (admin dulu).
func (s *Store) GetChatDetail(ctx context.Context, id int64) (*model.ChatDetail, error) {
	var d model.ChatDetail
	err := s.Pool.QueryRow(ctx, `
		SELECT c.id, c.jid, c.type,
		       COALESCE(NULLIF(CASE WHEN ct.name_locked OR ct.name IS DISTINCT FROM ct.push_name THEN ct.name END, ''), CASE WHEN c.type = 'personal' AND NULLIF(ct.push_name, '') IS NOT NULL THEN '~ ' || ct.push_name END, NULLIF(c.name, ''), CASE WHEN NULLIF(ct.push_name, '') IS NOT NULL THEN '~ ' || ct.push_name END, ''),
		       COALESCE(NULLIF(CASE WHEN ct.name_locked OR ct.name IS DISTINCT FROM ct.push_name THEN ct.name END, ''), ''),
		       COALESCE(
		           CASE WHEN ct.push_name IS DISTINCT FROM ct.name THEN NULLIF(ct.push_name, '') END,
		           CASE WHEN c.type = 'personal' AND c.name IS DISTINCT FROM ct.name THEN NULLIF(c.name, '') END,
		           ''
		       ),
		       COALESCE(c.description, ''), COALESCE(c.owner_jid, ''), COALESCE(c.picture_url, ct.picture_url, ''),
		       c.wa_created_at, COALESCE(c.member_count, 0),
		       COALESCE(c.announce, false), COALESCE(c.restrict_edit, false), COALESCE(c.is_left, false), c.synced_at
		FROM chats c
		LEFT JOIN jid_aliases ja ON ja.lid_jid = c.jid
		LEFT JOIN contacts ct ON ct.jid = COALESCE(ja.phone_jid, c.jid)
		WHERE c.id = $1`, id).Scan(
		&d.ID, &d.JID, &d.Type, &d.Name, &d.ContactName, &d.PushName,
		&d.Description, &d.OwnerJID, &d.PictureURL,
		&d.CreatedAt, &d.MemberCount, &d.Announce, &d.RestrictEdit, &d.IsLeft, &d.SyncedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("detail chat: %w", err)
	}

	d.Members = []model.GroupMember{}
	if d.Type != "group" {
		jids := []string{d.JID}
		if p := gateway.PhoneFromJID(d.JID); p != "" {
			norm := p + "@s.whatsapp.net"
			if norm != d.JID {
				jids = append(jids, norm)
			}
		}
		if arows, aerr := s.Pool.Query(ctx, `SELECT lid_jid FROM jid_aliases WHERE phone_jid = ANY($1)`, jids); aerr == nil {
			for arows.Next() {
				var lid string
				if arows.Scan(&lid) == nil && lid != "" {
					jids = append(jids, lid)
				}
			}
			arows.Close()
		}
		// Ambil push name asli dari pesan masuk terbaru di chat ini jika ada (lebih akurat daripada push_name hasil sync isSaved).
		var sn string
		if err := s.Pool.QueryRow(ctx, `
			SELECT COALESCE(sender_name, '') FROM messages
			WHERE chat_id = $1 AND NOT from_me AND COALESCE(sender_name, '') <> ''
			ORDER BY sent_at DESC, id DESC LIMIT 1`, id).Scan(&sn); err == nil && sn != "" {
			d.PushName = sn
		}
		grows, err := s.Pool.Query(ctx, `
			SELECT id, jid, name, role, member_count
			FROM (
				SELECT DISTINCT ON (g.id) g.id, g.jid, COALESCE(NULLIF(g.name, ''), g.jid) AS name,
				       gm.role, COALESCE(g.member_count, 0) AS member_count
				FROM group_members gm
				JOIN chats g ON g.id = gm.chat_id
				WHERE g.type = 'group' AND gm.member_jid = ANY($1)
				ORDER BY g.id, CASE gm.role WHEN 'superadmin' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END
			) sub
			ORDER BY lower(name), id`, jids)
		if err != nil {
			return nil, fmt.Errorf("grup bersama: %w", err)
		}
		defer grows.Close()
		d.CommonGroups = []model.CommonGroup{}
		for grows.Next() {
			var g model.CommonGroup
			if err := grows.Scan(&g.ID, &g.JID, &g.Name, &g.Role, &g.MemberCount); err != nil {
				return nil, err
			}
			d.CommonGroups = append(d.CommonGroups, g)
		}
		if err := grows.Err(); err != nil {
			return nil, err
		}
		if d.PushName == "" && len(d.CommonGroups) > 0 {
			gids := make([]int64, len(d.CommonGroups))
			for i, g := range d.CommonGroups {
				gids[i] = g.ID
			}
			var gsn string
			if err := s.Pool.QueryRow(ctx, `
				SELECT COALESCE(sender_name, '') FROM messages
				WHERE chat_id = ANY($1) AND sender_jid = ANY($2) AND NOT from_me AND COALESCE(sender_name, '') <> ''
				ORDER BY sent_at DESC, id DESC LIMIT 1`, gids, jids).Scan(&gsn); err == nil && gsn != "" {
				d.PushName = gsn
			}
		}
		return &d, nil
	}
	members, err := s.listGroupMembersWithOwner(ctx, id, "", 200, 0, d.OwnerJID, &d.OwnerName)
	if err != nil {
		return nil, err
	}
	d.Members = members
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM group_members WHERE chat_id = $1`, id).Scan(&total); err == nil && total > 0 {
		d.MemberCount = total
	}
	return &d, nil
}

// ListGroupMembers mengembalikan anggota grup dengan pencarian & paginasi di sisi server.
func (s *Store) ListGroupMembers(ctx context.Context, chatID int64, q string, limit, offset int) ([]model.GroupMember, error) {
	return s.listGroupMembersWithOwner(ctx, chatID, q, limit, offset, "", nil)
}

func (s *Store) listGroupMembersWithOwner(ctx context.Context, chatID int64, q string, limit, offset int, ownerJID string, ownerName *string) ([]model.GroupMember, error) {
	if limit < 1 || limit > 1000 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	pat := likeEscaper.Replace(strings.TrimSpace(q))
	rows, err := s.Pool.Query(ctx, `
		WITH resolved AS (
			SELECT gm.member_jid,
			       gm.role,
			       COALESCE(ja.phone_jid, gm.member_jid) AS target_jid,
			       CASE
			           WHEN COALESCE(ja.phone_jid, gm.member_jid) LIKE '%@s.whatsapp.net'
			           THEN regexp_replace(split_part(COALESCE(ja.phone_jid, gm.member_jid), '@', 1), ':.*$', '') || '@s.whatsapp.net'
			           ELSE COALESCE(ja.phone_jid, gm.member_jid)
			       END AS norm_jid
			FROM group_members gm
			LEFT JOIN jid_aliases ja ON ja.lid_jid = gm.member_jid
			WHERE gm.chat_id = $1
		)
		SELECT r.member_jid,
		       r.target_jid,
		       COALESCE(NULLIF(ct.phone, ''), NULLIF(ct2.phone, ''), ''),
		       COALESCE(NULLIF(ct.name, ''), NULLIF(ct2.name, ''), NULLIF(ct.push_name, ''), NULLIF(ct2.push_name, ''), NULLIF(ch.name, ''), ''),
		       r.role,
		       COALESCE(NULLIF(ct.picture_url, ''), NULLIF(ct2.picture_url, ''), '')
		FROM resolved r
		LEFT JOIN contacts ct  ON ct.jid = r.target_jid
		LEFT JOIN contacts ct2 ON ct2.jid = r.norm_jid
		LEFT JOIN chats ch     ON ch.jid = r.norm_jid AND ch.type = 'personal'
		WHERE ($2 = ''
		       OR ct.name ILIKE '%' || $2 || '%'
		       OR ct2.name ILIKE '%' || $2 || '%'
		       OR ct.push_name ILIKE '%' || $2 || '%'
		       OR ct2.push_name ILIKE '%' || $2 || '%'
		       OR ct.phone ILIKE '%' || $2 || '%'
		       OR ch.name ILIKE '%' || $2 || '%'
		       OR r.target_jid ILIKE '%' || $2 || '%'
		       OR r.member_jid ILIKE '%' || $2 || '%')
		ORDER BY CASE r.role WHEN 'superadmin' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END,
		         lower(COALESCE(NULLIF(ct.name, ''), NULLIF(ct2.name, ''), NULLIF(ct.push_name, ''), NULLIF(ct2.push_name, ''), NULLIF(ch.name, ''), r.target_jid)),
		         r.member_jid
		LIMIT $3 OFFSET $4`, chatID, pat, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("anggota grup: %w", err)
	}
	defer rows.Close()
	out := make([]model.GroupMember, 0, limit)
	for rows.Next() {
		var m model.GroupMember
		var targetJID string
		if err := rows.Scan(&m.JID, &targetJID, &m.Phone, &m.Name, &m.Role, &m.PictureURL); err != nil {
			return nil, err
		}
		if m.Phone == "" {
			m.Phone = gateway.PhoneFromJID(targetJID)
		}
		if ownerName != nil && ownerJID != "" && (m.JID == ownerJID || targetJID == ownerJID) {
			*ownerName = m.Name
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
