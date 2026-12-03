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

func (s *Store) resolveContactJIDs(ctx context.Context, rawJID string) (primary string, lid string, all []string) {
	rawJID = strings.TrimSpace(rawJID)
	seen := map[string]bool{}
	add := func(j string) {
		j = strings.TrimSpace(j)
		if j != "" && !seen[j] {
			seen[j] = true
			all = append(all, j)
		}
	}
	primary = rawJID
	add(rawJID)
	if strings.HasSuffix(rawJID, "@lid") {
		lid = rawJID
		var phoneJID string
		if s.Pool.QueryRow(ctx, `SELECT phone_jid FROM jid_aliases WHERE lid_jid = $1`, rawJID).Scan(&phoneJID) == nil && phoneJID != "" {
			primary = phoneJID
			add(phoneJID)
		}
	} else if p := gateway.PhoneFromJID(rawJID); p != "" {
		norm := p + "@s.whatsapp.net"
		primary = norm
		add(norm)
	}
	if rows, err := s.Pool.Query(ctx, `SELECT lid_jid FROM jid_aliases WHERE phone_jid = ANY($1)`, all); err == nil {
		for rows.Next() {
			var l string
			if rows.Scan(&l) == nil && l != "" {
				if lid == "" {
					lid = l
				}
				add(l)
			}
		}
		rows.Close()
	}
	return primary, lid, all
}

// GetContactDetail mengembalikan profil lengkap kontak, grup bersama, tiket, layanan, catatan, dan media.
func (s *Store) GetContactDetail(ctx context.Context, rawJID string, viewerID int64) (*model.ContactDetail, error) {
	if strings.TrimSpace(rawJID) == "" {
		return nil, model.ErrNotFound
	}
	primary, lid, jids := s.resolveContactJIDs(ctx, rawJID)
	d := &model.ContactDetail{
		JID:          primary,
		LID:          lid,
		Phone:        gateway.PhoneFromJID(primary),
		CommonGroups: []model.CommonGroup{},
		Tickets:      []model.Ticket{},
		Services:     []model.ServiceRef{},
		Notes:        []model.ContactNote{},
		Media:        []model.ContactMediaItem{},
		Tags:         []string{},
	}

	var contactFound bool
	var dbJID, dbPhone, dbName, dbPush, dbPic string
	var custName string
	err := s.Pool.QueryRow(ctx, `
		SELECT ct.jid,
		       COALESCE(ct.phone, ''),
		       COALESCE(ct.name, ''),
		       COALESCE(ct.push_name, ''),
		       COALESCE(ct.picture_url, ''),
		       ct.email, ct.city, ct.bio,
		       ct.customer_id, COALESCE(cu.name, ''),
		       COALESCE(ct.tags, '{}'::text[]),
		       ct.created_at, ct.updated_at
		FROM contacts ct
		LEFT JOIN customers cu ON cu.id = ct.customer_id
		WHERE ct.jid = ANY($1)
		ORDER BY (ct.jid = $2) DESC, ct.updated_at DESC
		LIMIT 1`, jids, primary).Scan(
		&dbJID, &dbPhone, &dbName, &dbPush, &dbPic,
		&d.Email, &d.City, &d.Bio,
		&d.CustomerID, &custName,
		&d.Tags, &d.CreatedAt, &d.UpdatedAt,
	)
	if err == nil {
		contactFound = true
		d.JID = dbJID
		if dbPhone != "" {
			d.Phone = dbPhone
		}
		d.Name = dbName
		d.PushName = dbPush
		d.PictureURL = dbPic
		d.CustomerName = custName
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("detail kontak: %w", err)
	}

	var chatID int64
	var chatName string
	var chatCreated, chatUpdated time.Time
	var chatLast *time.Time
	err = s.Pool.QueryRow(ctx, `
		SELECT id, COALESCE(name, ''), created_at, updated_at, last_message_at
		FROM chats
		WHERE jid = ANY($1) AND type = 'personal'
		ORDER BY (jid = $2) DESC, last_message_at DESC NULLS LAST
		LIMIT 1`, jids, d.JID).Scan(&chatID, &chatName, &chatCreated, &chatUpdated, &chatLast)
	if err == nil {
		d.ChatID = &chatID
		d.LastActiveAt = chatLast
		if !contactFound {
			d.CreatedAt = chatCreated
			d.UpdatedAt = chatUpdated
		}
		if d.PushName == "" && chatName != "" && chatName != d.Name {
			d.PushName = chatName
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("chat kontak: %w", err)
	}

	if !contactFound && d.ChatID == nil {
		var inGroup bool
		_ = s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM group_members WHERE member_jid = ANY($1))`, jids).Scan(&inGroup)
		if !inGroup {
			return nil, model.ErrNotFound
		}
		d.CreatedAt = time.Now().UTC()
		d.UpdatedAt = d.CreatedAt
	}

	// Push name dari pesan masuk terbaru + aktivitas terakhir lintas chat (personal maupun grup).
	var latestMsgAt *time.Time
	var latestPush string
	if err := s.Pool.QueryRow(ctx, `
		SELECT max(sent_at),
		       COALESCE((SELECT sender_name FROM messages WHERE sender_jid = ANY($1) AND NOT from_me AND COALESCE(sender_name, '') <> '' ORDER BY sent_at DESC, id DESC LIMIT 1), '')
		FROM messages
		WHERE sender_jid = ANY($1)`, jids).Scan(&latestMsgAt, &latestPush); err == nil {
		if latestMsgAt != nil && (d.LastActiveAt == nil || latestMsgAt.After(*d.LastActiveAt)) {
			d.LastActiveAt = latestMsgAt
		}
		if latestPush != "" {
			d.PushName = latestPush
		}
	}

	switch {
	case d.Name != "":
		d.DisplayName = d.Name
	case d.PushName != "":
		d.DisplayName = d.PushName
	case d.Phone != "":
		d.DisplayName = "+" + d.Phone
	default:
		d.DisplayName = d.JID
	}

	// Grup bersama
	if grows, err := s.Pool.Query(ctx, `
		SELECT id, jid, name, role, member_count
		FROM (
			SELECT DISTINCT ON (g.id) g.id, g.jid, COALESCE(NULLIF(g.name, ''), g.jid) AS name,
			       gm.role, COALESCE(g.member_count, 0) AS member_count
			FROM group_members gm
			JOIN chats g ON g.id = gm.chat_id
			WHERE g.type = 'group' AND gm.member_jid = ANY($1)
			ORDER BY g.id, CASE gm.role WHEN 'superadmin' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END
		) sub
		ORDER BY lower(name), id`, jids); err == nil {
		for grows.Next() {
			var g model.CommonGroup
			if grows.Scan(&g.ID, &g.JID, &g.Name, &g.Role, &g.MemberCount) == nil {
				d.CommonGroups = append(d.CommonGroups, g)
			}
		}
		grows.Close()
	}

	// Tiket terkait (dari chat personal atau layanan milik pelanggan kontak ini)
	tArgs := []any{}
	var tConds []string
	if d.ChatID != nil {
		tArgs = append(tArgs, *d.ChatID)
		tConds = append(tConds, fmt.Sprintf("t.chat_id = $%d", len(tArgs)))
	}
	if d.CustomerID != nil {
		tArgs = append(tArgs, *d.CustomerID)
		tConds = append(tConds, fmt.Sprintf("EXISTS (SELECT 1 FROM ticket_services ts JOIN services sv ON sv.id = ts.service_id WHERE ts.ticket_id = t.id AND sv.customer_id = $%d)", len(tArgs)))
	}
	if len(tConds) > 0 {
		trows, terr := s.Pool.Query(ctx, ticketSelect+" WHERE ("+strings.Join(tConds, " OR ")+") ORDER BY t.updated_at DESC, t.id DESC LIMIT 30", tArgs...)
		if terr == nil {
			for trows.Next() {
				if t, serr := scanTicket(trows); serr == nil {
					d.Tickets = append(d.Tickets, t)
				}
			}
			trows.Close()
			_ = s.enrichTickets(ctx, d.Tickets, viewerID)
		}
	}

	// Layanan tertaut ke pelanggan atau chat personal
	sArgs := []any{}
	var sConds []string
	if d.CustomerID != nil {
		sArgs = append(sArgs, *d.CustomerID)
		sConds = append(sConds, fmt.Sprintf("sv.customer_id = $%d", len(sArgs)))
	}
	if d.ChatID != nil {
		sArgs = append(sArgs, *d.ChatID)
		sConds = append(sConds, fmt.Sprintf("EXISTS (SELECT 1 FROM chat_services cs WHERE cs.service_id = sv.id AND cs.chat_id = $%d)", len(sArgs)))
	}
	if len(sConds) > 0 {
		srows, serr := s.Pool.Query(ctx, serviceSelect+" WHERE ("+strings.Join(sConds, " OR ")+") ORDER BY sv.active DESC, sv.code LIMIT 30", sArgs...)
		if serr == nil {
			for srows.Next() {
				if sv, err := scanService(srows); err == nil {
					d.Services = append(d.Services, sv)
				}
			}
			srows.Close()
		}
	}

	// Catatan internal kontak
	if nrows, nerr := s.Pool.Query(ctx, `
		SELECT cn.id, cn.contact_jid, cn.agent_id, a.name, cn.body, cn.created_at
		FROM contact_notes cn
		JOIN agents a ON a.id = cn.agent_id
		WHERE cn.contact_jid = $1
		ORDER BY cn.id DESC
		LIMIT 100`, d.JID); nerr == nil {
		for nrows.Next() {
			var n model.ContactNote
			if nrows.Scan(&n.ID, &n.ContactJID, &n.AgentID, &n.AgentName, &n.Body, &n.CreatedAt) == nil {
				d.Notes = append(d.Notes, n)
			}
		}
		nrows.Close()
	}

	// Media yang pernah dikirim kontak ini (dari chat personal maupun grup)
	var mrows pgx.Rows
	var merr error
	if d.ChatID != nil {
		mrows, merr = s.Pool.Query(ctx, `
			SELECT md.id, m.id, m.chat_id, md.kind, COALESCE(md.mime, ''), COALESCE(md.file_name, ''), COALESCE(md.size_bytes, 0), m.sent_at
			FROM media md
			JOIN messages m ON m.id = md.message_id
			WHERE md.status = 'ok' AND md.kind <> 'sticker' AND (m.sender_jid = ANY($1) OR (m.chat_id = $2 AND NOT m.from_me))
			ORDER BY m.sent_at DESC, md.id DESC
			LIMIT 60`, jids, *d.ChatID)
	} else {
		mrows, merr = s.Pool.Query(ctx, `
			SELECT md.id, m.id, m.chat_id, md.kind, COALESCE(md.mime, ''), COALESCE(md.file_name, ''), COALESCE(md.size_bytes, 0), m.sent_at
			FROM media md
			JOIN messages m ON m.id = md.message_id
			WHERE md.status = 'ok' AND md.kind <> 'sticker' AND m.sender_jid = ANY($1)
			ORDER BY m.sent_at DESC, md.id DESC
			LIMIT 60`, jids)
	}
	if merr == nil {
		for mrows.Next() {
			var mi model.ContactMediaItem
			if mrows.Scan(&mi.ID, &mi.MessageID, &mi.ChatID, &mi.Kind, &mi.Mime, &mi.FileName, &mi.Size, &mi.SentAt) == nil {
				d.Media = append(d.Media, mi)
			}
		}
		mrows.Close()
	}

	return d, nil
}

// UpdateContact menyimpan pembaruan manual admin terhadap kontak (termasuk name_locked agar tidak tertimpa sync).
func (s *Store) UpdateContact(ctx context.Context, rawJID string, p model.ContactPatch) (*model.ContactDetail, error) {
	primary, _, _ := s.resolveContactJIDs(ctx, rawJID)
	if primary == "" {
		return nil, model.ErrNotFound
	}
	name := strings.TrimSpace(p.Name)
	phone := strings.TrimSpace(strings.TrimPrefix(p.Phone, "+"))
	if phone == "" {
		phone = gateway.PhoneFromJID(primary)
	}
	email := strings.TrimSpace(p.Email)
	city := strings.TrimSpace(p.City)
	bio := strings.TrimSpace(p.Bio)
	var custID *int64
	if p.CustomerID != nil && *p.CustomerID > 0 {
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customers WHERE id = $1)`, *p.CustomerID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%w: pelanggan tidak ditemukan", model.ErrBadContact)
		}
		v := *p.CustomerID
		custID = &v
	}
	tags := cleanTags(p.Tags)

	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO contacts (jid, phone, name, name_locked, email, city, bio, customer_id, tags)
		VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), $4, $5, $6, $7, $8, $9)
		ON CONFLICT (jid) DO UPDATE SET
			phone       = COALESCE(NULLIF($2, ''), contacts.phone),
			name        = NULLIF($3, ''),
			name_locked = $4,
			email       = $5,
			city        = $6,
			bio         = $7,
			customer_id = $8,
			tags        = $9,
			updated_at  = now()`,
		primary, phone, name, name != "", email, city, bio, custID, tags,
	); err != nil {
		return nil, fmt.Errorf("perbarui kontak: %w", err)
	}
	return s.GetContactDetail(ctx, primary, 0)
}

// DeleteContact menghapus entri kontak dari buku kontak (riwayat chat/tiket tetap aman).
func (s *Store) DeleteContact(ctx context.Context, rawJID string) error {
	primary, _, jids := s.resolveContactJIDs(ctx, rawJID)
	if primary == "" {
		return model.ErrNotFound
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM contacts WHERE jid = ANY($1)`, jids)
	if err != nil {
		return fmt.Errorf("hapus kontak: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

// AddContactNote menambah catatan internal untuk kontak.
func (s *Store) AddContactNote(ctx context.Context, rawJID string, agentID int64, body string) (*model.ContactNote, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, fmt.Errorf("%w: catatan kosong", model.ErrBadContact)
	}
	primary, _, _ := s.resolveContactJIDs(ctx, rawJID)
	if primary == "" {
		return nil, model.ErrNotFound
	}
	// Pastikan baris kontak ada agar FK contact_notes terpenuhi (mis. kontak baru dari grup).
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO contacts (jid, phone) VALUES ($1, NULLIF($2, ''))
		ON CONFLICT (jid) DO NOTHING`, primary, gateway.PhoneFromJID(primary)); err != nil {
		return nil, err
	}
	var n model.ContactNote
	if err := s.Pool.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO contact_notes (contact_jid, agent_id, body)
			VALUES ($1, $2, $3)
			RETURNING id, contact_jid, agent_id, body, created_at
		)
		SELECT ins.id, ins.contact_jid, ins.agent_id, a.name, ins.body, ins.created_at
		FROM ins JOIN agents a ON a.id = ins.agent_id`, primary, agentID, body).Scan(
		&n.ID, &n.ContactJID, &n.AgentID, &n.AgentName, &n.Body, &n.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("tambah catatan kontak: %w", err)
	}
	return &n, nil
}

// DeleteContactNote menghapus catatan kontak (admin atau pembuat catatan).
func (s *Store) DeleteContactNote(ctx context.Context, rawJID string, noteID, actorID int64, isAdmin bool) error {
	primary, _, _ := s.resolveContactJIDs(ctx, rawJID)
	var ownerID int64
	if err := s.Pool.QueryRow(ctx, `SELECT agent_id FROM contact_notes WHERE id = $1 AND contact_jid = $2`, noteID, primary).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		return err
	}
	if !isAdmin && ownerID != actorID {
		return model.ErrForbiddenNote
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM contact_notes WHERE id = $1`, noteID)
	return err
}

// EnsureContactChat mencari atau membuat ruang chat personal untuk kontak agar tombol "Kirim pesan" langsung berfungsi.
func (s *Store) EnsureContactChat(ctx context.Context, rawJID string) (*model.Chat, error) {
	primary, _, jids := s.resolveContactJIDs(ctx, rawJID)
	if primary == "" {
		return nil, model.ErrNotFound
	}
	var c model.Chat
	err := s.Pool.QueryRow(ctx, `
		SELECT id, jid, type, COALESCE(name, '')
		FROM chats
		WHERE jid = ANY($1) AND type = 'personal'
		ORDER BY (jid = $2) DESC, last_message_at DESC NULLS LAST
		LIMIT 1`, jids, primary).Scan(&c.ID, &c.JID, &c.Type, &c.Name)
	if err == nil {
		return &c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var dispName string
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(name, ''), NULLIF(push_name, ''), '') FROM contacts WHERE jid = $1`, primary).Scan(&dispName)
	if err := s.Pool.QueryRow(ctx, `
		INSERT INTO chats (jid, type, name)
		VALUES ($1, 'personal', NULLIF($2, ''))
		ON CONFLICT (jid) DO UPDATE SET updated_at = now()
		RETURNING id, jid, type, COALESCE(name, '')`, primary, dispName).Scan(&c.ID, &c.JID, &c.Type, &c.Name); err != nil {
		return nil, fmt.Errorf("buat chat kontak: %w", err)
	}
	return &c, nil
}

func cleanTags(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if len(t) > 40 {
			t = t[:40]
		}
		low := strings.ToLower(t)
		if seen[low] {
			continue
		}
		seen[low] = true
		out = append(out, t)
		if len(out) >= 20 {
			break
		}
	}
	return out
}
