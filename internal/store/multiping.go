package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/model"
)

func slicePtrs(items []model.ServiceRef) []*model.ServiceRef {
	refs := make([]*model.ServiceRef, len(items))
	for i := range items {
		refs[i] = &items[i]
	}
	return refs
}

func replaceServiceDevices(ctx context.Context, tx pgx.Tx, serviceID int64, hosts *[]string) error {
	if hosts == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM service_devices WHERE service_id = $1`, serviceID); err != nil {
		return fmt.Errorf("hapus perangkat layanan: %w", err)
	}
	seen := make(map[string]bool, len(*hosts))
	unique := make([]string, 0, len(*hosts))
	for _, h := range *hosts {
		h = strings.TrimSpace(h)
		if h == "" || seen[h] {
			continue
		}
		seen[h] = true
		unique = append(unique, h)
	}
	if len(unique) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO service_devices (service_id, host)
		SELECT $1, md.host FROM multiping_devices md WHERE md.host = ANY($2)
		ON CONFLICT DO NOTHING`, serviceID, unique); err != nil {
		return fmt.Errorf("simpan perangkat layanan: %w", err)
	}
	return nil
}

func (s *Store) attachServiceDevices(ctx context.Context, refs []*model.ServiceRef) error {
	if len(refs) == 0 {
		return nil
	}
	idSet := make(map[int64][]*model.ServiceRef, len(refs))
	ids := make([]int64, 0, len(refs))
	for _, r := range refs {
		if _, ok := idSet[r.ID]; !ok {
			ids = append(ids, r.ID)
		}
		idSet[r.ID] = append(idSet[r.ID], r)
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT sd.service_id, md.host, md.device, md.status, md.down_since, md.updated_at
		FROM service_devices sd
		JOIN multiping_devices md ON md.host = sd.host
		WHERE sd.service_id = ANY($1)
		ORDER BY lower(md.device), md.host`, ids)
	if err != nil {
		return fmt.Errorf("perangkat layanan: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		var d model.MultiPingDevice
		if err := rows.Scan(&sid, &d.Host, &d.Device, &d.Status, &d.DownSince, &d.UpdatedAt); err != nil {
			return err
		}
		for _, r := range idSet[sid] {
			r.Devices = append(r.Devices, d)
			if strings.EqualFold(d.Status, "down") {
				r.IsDown = true
			}
		}
	}
	return rows.Err()
}

// ListMultiPingDevices mengembalikan semua perangkat MultiPing yang tersimpan untuk pilihan dropdown layanan.
func (s *Store) ListMultiPingDevices(ctx context.Context) ([]model.MultiPingDevice, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT host, device, status, down_since, updated_at
		FROM multiping_devices
		ORDER BY lower(device), host`)
	if err != nil {
		return nil, fmt.Errorf("daftar perangkat multiping: %w", err)
	}
	defer rows.Close()
	out := []model.MultiPingDevice{}
	for rows.Next() {
		var d model.MultiPingDevice
		if err := rows.Scan(&d.Host, &d.Device, &d.Status, &d.DownSince, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SyncMultiPingDevices menyinkronkan seluruh daftar perangkat yang dipantau oleh MultiPing.
func (s *Store) SyncMultiPingDevices(ctx context.Context, devices []model.MultiPingDevice) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	hosts := make([]string, 0, len(devices))
	seen := make(map[string]bool, len(devices))
	for _, d := range devices {
		host := strings.TrimSpace(d.Host)
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		hosts = append(hosts, host)

		status := normalizeDeviceStatus(d.Status)
		var downSince *time.Time
		if status == "down" {
			downSince = d.DownSince
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO multiping_devices (host, device, status, down_since, updated_at)
			VALUES ($1, $2, $3, $4, now())
			ON CONFLICT (host) DO UPDATE SET
				device     = EXCLUDED.device,
				status     = EXCLUDED.status,
				down_since = EXCLUDED.down_since,
				updated_at = now()`,
			host, strings.TrimSpace(d.Device), status, downSince); err != nil {
			return fmt.Errorf("sinkron perangkat multiping %s: %w", host, err)
		}
	}

	if len(hosts) == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM multiping_devices`); err != nil {
			return fmt.Errorf("bersihkan perangkat multiping: %w", err)
		}
	} else {
		if _, err := tx.Exec(ctx, `DELETE FROM multiping_devices WHERE NOT (host = ANY($1))`, hosts); err != nil {
			return fmt.Errorf("hapus perangkat multiping lama: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// UpdateMultiPingDeviceStatus memperbarui status satu perangkat MultiPing (dan memasukkannya jika belum ada).
func (s *Store) UpdateMultiPingDeviceStatus(ctx context.Context, host, device, status string, downSince *time.Time) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil
	}
	status = normalizeDeviceStatus(status)
	if status != "down" {
		downSince = nil
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO multiping_devices (host, device, status, down_since, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (host) DO UPDATE SET
			device     = CASE WHEN EXCLUDED.device <> '' THEN EXCLUDED.device ELSE multiping_devices.device END,
			status     = EXCLUDED.status,
			down_since = EXCLUDED.down_since,
			updated_at = now()`,
		host, strings.TrimSpace(device), status, downSince)
	if err != nil {
		return fmt.Errorf("update status perangkat multiping: %w", err)
	}
	return nil
}

func normalizeDeviceStatus(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "down") {
		return "down"
	}
	return "up"
}
