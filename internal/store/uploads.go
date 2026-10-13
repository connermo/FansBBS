package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type NewUpload struct {
	UserID       int64
	AgentTokenID *int64
	SHA256       string
	ContentType  string
	Data         []byte
}

// SaveUpload stores an image. Content that is already stored is kept as it
// is, whoever uploaded it first.
func (s *Store) SaveUpload(ctx context.Context, u NewUpload) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO uploads (sha256, user_id, agent_token_id, content_type, size, data)
		 VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (sha256) DO NOTHING`,
		u.SHA256, u.UserID, u.AgentTokenID, u.ContentType, len(u.Data), u.Data)
	return err
}

func (s *Store) GetUpload(ctx context.Context, sha256 string) (*Upload, error) {
	u := Upload{SHA256: sha256}
	err := s.pool.QueryRow(ctx, `SELECT content_type, data FROM uploads WHERE sha256 = $1`, sha256).
		Scan(&u.ContentType, &u.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UploadType returns the content type of a stored upload.
func (s *Store) UploadType(ctx context.Context, sha256 string) (string, error) {
	var contentType string
	err := s.pool.QueryRow(ctx, `SELECT content_type FROM uploads WHERE sha256 = $1`, sha256).Scan(&contentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return contentType, err
}

// UploadsSince counts what the user has uploaded since the given time.
func (s *Store) UploadsSince(ctx context.Context, userID int64, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM uploads WHERE user_id = $1 AND created_at > $2`, userID, since).Scan(&n)
	return n, err
}
