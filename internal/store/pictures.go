package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"wa-ticketing/internal/model"
)

// PicturesToFetch: JID (kontak dan grup) yang punya picture_url tetapi fotonya belum
// tersimpan atau URL-nya berubah sejak diunduh.
func (s *Store) PicturesToFetch(ctx context.Context, limit int) ([]model.PictureJob, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.jid, u.url FROM (
			SELECT jid, picture_url AS url FROM contacts WHERE picture_url <> ''
			UNION
			SELECT jid, picture_url AS url FROM chats WHERE picture_url <> ''
		) u
		LEFT JOIN pictures p ON p.jid = u.jid
		WHERE p.jid IS NULL OR p.source_url IS DISTINCT FROM u.url
		ORDER BY u.jid
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("daftar foto: %w", err)
	}
	defer rows.Close()
	var out []model.PictureJob
	for rows.Next() {
		var j model.PictureJob
		if err := rows.Scan(&j.JID, &j.URL); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// PersonalJIDsWithoutPicture mengembalikan JID chat personal yang belum punya foto profil di tabel pictures,
// diurutkan dari chat yang paling baru aktif.
func (s *Store) PersonalJIDsWithoutPicture(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT c.jid
		FROM chats c
		LEFT JOIN pictures p ON p.jid = c.jid
		WHERE c.type = 'personal'
		  AND p.jid IS NULL
		ORDER BY c.last_message_at DESC NULLS LAST, c.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("daftar chat tanpa foto: %w", err)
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

func (s *Store) SavePicture(ctx context.Context, jid, mime string, data []byte, sha, sourceURL string) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO pictures (jid, mime, data, sha256, source_url) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (jid) DO UPDATE SET mime = EXCLUDED.mime, data = EXCLUDED.data,
			sha256 = EXCLUDED.sha256, source_url = EXCLUDED.source_url, fetched_at = now()`,
		jid, mime, data, sha, sourceURL)
	return err
}

func (s *Store) GetPicture(ctx context.Context, jid string) (*model.Picture, error) {
	var p model.Picture
	err := s.Pool.QueryRow(ctx, `SELECT mime, sha256, data FROM pictures WHERE jid = $1`, jid).
		Scan(&p.Mime, &p.SHA, &p.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("ambil foto: %w", err)
	}
	return &p, nil
}
