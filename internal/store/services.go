package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/model"
)

const serviceSelect = `
	SELECT sv.id, sv.code, sv.customer_id, cu.name, cu.pic_name, cu.pic_phone,
	       sv.kind, sv.bandwidth, sv.location, sv.ip_address, sv.device, sv.notes, sv.active
	FROM services sv JOIN customers cu ON cu.id = sv.customer_id`

func scanService(row pgx.Row) (model.ServiceRef, error) {
	var r model.ServiceRef
	err := row.Scan(&r.ID, &r.Code, &r.CustomerID, &r.Customer, &r.PICName, &r.PICPhone,
		&r.Kind, &r.Bandwidth, &r.Location, &r.IPAddress, &r.Device, &r.Notes, &r.Active)
	return r, err
}

func isUnique(err error) bool {
	var se interface{ SQLState() string }
	return errors.As(err, &se) && se.SQLState() == "23505"
}

// upsertCustomer mencari pelanggan dari nama (tanpa beda huruf besar/kecil), membuatnya bila belum ada.
// PIC hanya menimpa bila diisi.
func upsertCustomer(ctx context.Context, tx pgx.Tx, name, picName, picPhone string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO customers (name, pic_name, pic_phone) VALUES ($1, $2, $3)
		ON CONFLICT (lower(name)) DO UPDATE SET
			pic_name  = CASE WHEN EXCLUDED.pic_name  <> '' THEN EXCLUDED.pic_name  ELSE customers.pic_name  END,
			pic_phone = CASE WHEN EXCLUDED.pic_phone <> '' THEN EXCLUDED.pic_phone ELSE customers.pic_phone END,
			updated_at = now()
		RETURNING id`, strings.TrimSpace(name), picName, picPhone).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("pelanggan: %w", err)
	}
	return id, nil
}

// saveService menyimpan satu layanan (id 0 = buat baru; selain itu ubah). Mengembalikan id dan apakah baru.
func saveService(ctx context.Context, tx pgx.Tx, id int64, in model.ServiceInput) (int64, bool, error) {
	custID, err := upsertCustomer(ctx, tx, in.Customer, in.PICName, in.PICPhone)
	if err != nil {
		return 0, false, err
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	if id == 0 {
		err = tx.QueryRow(ctx, `
			INSERT INTO services (customer_id, code, kind, bandwidth, location, ip_address, device, notes, active)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			custID, in.Code, in.Kind, in.Bandwidth, in.Location, in.IPAddress, in.Device, in.Notes, active).Scan(&id)
		if isUnique(err) {
			return 0, false, model.ErrDuplicateCode
		}
		if err != nil {
			return 0, false, fmt.Errorf("buat layanan: %w", err)
		}
		if err := replaceServiceDevices(ctx, tx, id, in.DeviceHosts); err != nil {
			return 0, false, err
		}
		return id, true, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE services SET customer_id=$2, code=$3, kind=$4, bandwidth=$5, location=$6, ip_address=$7,
		       device=$8, notes=$9, active=$10, updated_at=now() WHERE id=$1`,
		id, custID, in.Code, in.Kind, in.Bandwidth, in.Location, in.IPAddress, in.Device, in.Notes, active)
	if isUnique(err) {
		return 0, false, model.ErrDuplicateCode
	}
	if err != nil {
		return 0, false, fmt.Errorf("ubah layanan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, false, model.ErrNotFound
	}
	if err := replaceServiceDevices(ctx, tx, id, in.DeviceHosts); err != nil {
		return 0, false, err
	}
	return id, false, nil
}

// SaveService membuat (id 0) atau mengubah layanan.
func (s *Store) SaveService(ctx context.Context, id int64, in model.ServiceInput) (*model.ServiceRef, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	sid, _, err := saveService(ctx, tx, id, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetService(ctx, sid)
}

func (s *Store) GetService(ctx context.Context, id int64) (*model.ServiceRef, error) {
	r, err := scanService(s.Pool.QueryRow(ctx, serviceSelect+` WHERE sv.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil layanan: %w", err)
	}
	if err := s.attachServiceDevices(ctx, []*model.ServiceRef{&r}); err != nil {
		return nil, err
	}
	return &r, nil
}

// ListServices: q mencari kode, pelanggan, lokasi, IP. inactive=true menyertakan yang nonaktif.
func (s *Store) ListServices(ctx context.Context, q string, customerID int64, inactive bool, limit int) ([]model.ServiceRef, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	args := []any{}
	where := []string{"true"}
	if !inactive {
		where = append(where, "sv.active")
	}
	if customerID > 0 {
		args = append(args, customerID)
		where = append(where, fmt.Sprintf("sv.customer_id = $%d", len(args)))
	}
	if qs := strings.TrimSpace(q); qs != "" {
		args = append(args, likeEscaper.Replace(qs))
		n := len(args)
		where = append(where, fmt.Sprintf(`(sv.code ILIKE '%%' || $%[1]d || '%%' OR cu.name ILIKE '%%' || $%[1]d || '%%'
			OR sv.location ILIKE '%%' || $%[1]d || '%%' OR sv.ip_address ILIKE '%%' || $%[1]d || '%%')`, n))
	}
	args = append(args, limit)
	rows, err := s.Pool.Query(ctx, serviceSelect+" WHERE "+strings.Join(where, " AND ")+
		fmt.Sprintf(" ORDER BY lower(cu.name), lower(sv.code) LIMIT $%d", len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("daftar layanan: %w", err)
	}
	defer rows.Close()
	out := []model.ServiceRef{}
	for rows.Next() {
		r, err := scanService(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachServiceDevices(ctx, slicePtrs(out)); err != nil {
		return nil, err
	}
	return out, nil
}

// Customers untuk autocomplete.
func (s *Store) Customers(ctx context.Context, q string) ([]model.CustomerRef, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, name FROM customers
		WHERE $1 = '' OR name ILIKE '%' || $1 || '%' ORDER BY lower(name) LIMIT 50`, likeEscaper.Replace(strings.TrimSpace(q)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.CustomerRef{}
	for rows.Next() {
		var c model.CustomerRef
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ImportServices memasukkan baris hasil parse: kode sudah ada = diubah, belum = dibuat.
// dryRun menjalankan semuanya lalu membatalkan transaksi (hitungan tetap akurat).
// Baris yang gagal di database dilaporkan dan dilewati (SAVEPOINT per baris).
func (s *Store) ImportServices(ctx context.Context, rows []model.ServiceInput, lines []int, dryRun bool) (model.ImportResult, error) {
	res := model.ImportResult{DryRun: dryRun, Errors: []model.ImportRowError{}}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for i, in := range rows {
		line := 0
		if i < len(lines) {
			line = lines[i]
		}
		sp, err := tx.Begin(ctx) // savepoint
		if err != nil {
			return res, err
		}
		var existing int64
		err = sp.QueryRow(ctx, `SELECT id FROM services WHERE lower(code) = lower($1)`, in.Code).Scan(&existing)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			_ = sp.Rollback(ctx)
			return res, err
		}
		_, created, err := saveService(ctx, sp, existing, in)
		if err != nil {
			_ = sp.Rollback(ctx)
			res.Errors = append(res.Errors, model.ImportRowError{Line: line, Msg: err.Error()})
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return res, err
		}
		if created {
			res.Created++
		} else {
			res.Updated++
		}
	}
	if dryRun {
		return res, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	return res, nil
}

// ---- chat <-> layanan ----

func (s *Store) ChatServices(ctx context.Context, chatID int64) ([]model.ServiceRef, error) {
	rows, err := s.Pool.Query(ctx, serviceSelect+`
		JOIN chat_services cs ON cs.service_id = sv.id WHERE cs.chat_id = $1 ORDER BY cs.linked_at, sv.id`, chatID)
	if err != nil {
		return nil, fmt.Errorf("layanan chat: %w", err)
	}
	defer rows.Close()
	out := []model.ServiceRef{}
	for rows.Next() {
		r, err := scanService(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachServiceDevices(ctx, slicePtrs(out)); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) LinkChatService(ctx context.Context, chatID, serviceID, agentID int64) error {
	var ok bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE id = $1 AND active)`, serviceID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return model.ErrBadService
	}
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO chat_services (chat_id, service_id, linked_by)
		SELECT c.id, $2, $3 FROM chats c WHERE c.id = $1
		ON CONFLICT DO NOTHING`, chatID, serviceID, agentID)
	if err != nil {
		return fmt.Errorf("tautkan layanan: %w", err)
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM chats WHERE id = $1)`, chatID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return model.ErrNotFound
		}
	}
	return nil
}

func (s *Store) UnlinkChatService(ctx context.Context, chatID, serviceID int64) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM chat_services WHERE chat_id = $1 AND service_id = $2`, chatID, serviceID)
	return err
}

// attachChatServices mengisi ChatSummary.Services (satu query).
func (s *Store) attachChatServices(ctx context.Context, cs []model.ChatSummary) error {
	if len(cs) == 0 {
		return nil
	}
	ids := make([]int64, len(cs))
	idx := make(map[int64]int, len(cs))
	for i := range cs {
		ids[i] = cs[i].ID
		idx[cs[i].ID] = i
		cs[i].Services = []model.ServiceRef{}
	}
	rows, err := s.Pool.Query(ctx, `SELECT x.chat_id, sv.id, sv.code, sv.customer_id, cu.name, cu.pic_name, cu.pic_phone,
			sv.kind, sv.bandwidth, sv.location, sv.ip_address, sv.device, sv.notes, sv.active
		FROM chat_services x JOIN services sv ON sv.id = x.service_id JOIN customers cu ON cu.id = sv.customer_id
		WHERE x.chat_id = ANY($1) ORDER BY x.linked_at, sv.id`, ids)
	if err != nil {
		return fmt.Errorf("layanan chat: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int64
		var r model.ServiceRef
		if err := rows.Scan(&cid, &r.ID, &r.Code, &r.CustomerID, &r.Customer, &r.PICName, &r.PICPhone,
			&r.Kind, &r.Bandwidth, &r.Location, &r.IPAddress, &r.Device, &r.Notes, &r.Active); err != nil {
			return err
		}
		cs[idx[cid]].Services = append(cs[idx[cid]].Services, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var refs []*model.ServiceRef
	for i := range cs {
		for j := range cs[i].Services {
			refs = append(refs, &cs[i].Services[j])
		}
	}
	return s.attachServiceDevices(ctx, refs)
}

// ---- tiket <-> layanan ----

func (s *Store) attachTicketServices(ctx context.Context, ts []model.Ticket) error {
	if len(ts) == 0 {
		return nil
	}
	ids := make([]int64, len(ts))
	idx := make(map[int64]int, len(ts))
	for i := range ts {
		ids[i] = ts[i].ID
		idx[ts[i].ID] = i
		ts[i].Services = []model.ServiceRef{}
	}
	rows, err := s.Pool.Query(ctx, `SELECT x.ticket_id, sv.id, sv.code, sv.customer_id, cu.name, cu.pic_name, cu.pic_phone,
			sv.kind, sv.bandwidth, sv.location, sv.ip_address, sv.device, sv.notes, sv.active
		FROM ticket_services x JOIN services sv ON sv.id = x.service_id JOIN customers cu ON cu.id = sv.customer_id
		WHERE x.ticket_id = ANY($1) ORDER BY x.added_at, sv.id`, ids)
	if err != nil {
		return fmt.Errorf("layanan tiket: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var r model.ServiceRef
		if err := rows.Scan(&tid, &r.ID, &r.Code, &r.CustomerID, &r.Customer, &r.PICName, &r.PICPhone,
			&r.Kind, &r.Bandwidth, &r.Location, &r.IPAddress, &r.Device, &r.Notes, &r.Active); err != nil {
			return err
		}
		ts[idx[tid]].Services = append(ts[idx[tid]].Services, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var refs []*model.ServiceRef
	for i := range ts {
		for j := range ts[i].Services {
			refs = append(refs, &ts[i].Services[j])
		}
	}
	return s.attachServiceDevices(ctx, refs)
}

// addTicketServices menautkan layanan aktif ke tiket dan mencatat riwayat. Mengembalikan jumlah yang baru ditambah.
func addTicketServices(ctx context.Context, tx pgx.Tx, ticketID, agentID int64, ids []int64) (int, error) {
	u := uniqueIDs(ids)
	if len(u) == 0 {
		return 0, nil
	}
	list := make([]int64, 0, len(u))
	for id := range u {
		list = append(list, id)
	}
	var ok int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM services WHERE id = ANY($1) AND active`, list).Scan(&ok); err != nil {
		return 0, err
	}
	if ok != len(list) {
		return 0, model.ErrBadService
	}
	rows, err := tx.Query(ctx, `
		INSERT INTO ticket_services (ticket_id, service_id, added_by)
		SELECT $1, id, $3 FROM services WHERE id = ANY($2)
		ON CONFLICT DO NOTHING RETURNING service_id`, ticketID, list, agentID)
	if err != nil {
		return 0, fmt.Errorf("tautkan layanan: %w", err)
	}
	var added []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		added = append(added, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range added {
		var code, cust string
		if err := tx.QueryRow(ctx, `SELECT sv.code, cu.name FROM services sv JOIN customers cu ON cu.id = sv.customer_id WHERE sv.id = $1`, id).
			Scan(&code, &cust); err != nil {
			return 0, err
		}
		if err := recordEvent(ctx, tx, ticketID, agentID, "service_added", map[string]any{"service": id, "code": code, "customer": cust}); err != nil {
			return 0, err
		}
	}
	return len(added), nil
}

func (s *Store) AddTicketService(ctx context.Context, ticketID, serviceID, agentID int64) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var one int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM tickets WHERE id = $1 FOR UPDATE`, ticketID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		return err
	}
	n, err := addTicketServices(ctx, tx, ticketID, agentID, []int64{serviceID})
	if err != nil {
		return err
	}
	if n > 0 {
		if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = now() WHERE id = $1`, ticketID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) RemoveTicketService(ctx context.Context, ticketID, serviceID, agentID int64) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var code, cust string
	err = tx.QueryRow(ctx, `
		WITH d AS (DELETE FROM ticket_services WHERE ticket_id = $1 AND service_id = $2 RETURNING service_id)
		SELECT sv.code, cu.name FROM d JOIN services sv ON sv.id = d.service_id JOIN customers cu ON cu.id = sv.customer_id`,
		ticketID, serviceID).Scan(&code, &cust)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := recordEvent(ctx, tx, ticketID, agentID, "service_removed", map[string]any{"service": serviceID, "code": code, "customer": cust}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = now() WHERE id = $1`, ticketID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// pickServices: bila tidak ada pilihan eksplisit dan chat tepat punya satu layanan aktif, pakai itu.
func pickServices(ctx context.Context, tx pgx.Tx, chatID int64, explicit []int64) ([]int64, error) {
	if len(explicit) > 0 {
		return explicit, nil
	}
	rows, err := tx.Query(ctx, `SELECT cs.service_id FROM chat_services cs JOIN services sv ON sv.id = cs.service_id
		WHERE cs.chat_id = $1 AND sv.active`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 1 {
		return ids, nil
	}
	return nil, nil
}
