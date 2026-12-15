package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	StorageDB = "db"
	StorageS3 = "s3"
)

type NewUpload struct {
	UserID       int64
	AgentTokenID *int64
	// SHA256 is the content's hash, or for a file sent straight to object
	// storage a random key of the same form.
	SHA256      string
	ContentType string
	// Filename is kept for files other than images, which are downloaded
	// under it.
	Filename string
	Size     int64
	// Data is the content when it is kept here; Storage says where it is.
	Data    []byte
	Storage string
	// Pending records a file that is still on its way to object storage.
	Pending bool
}

const insertUploadSQL = `INSERT INTO uploads (sha256, user_id, agent_token_id, content_type, size, data, filename, storage, completed_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $9 THEN NULL ELSE now() END) ON CONFLICT (sha256) DO NOTHING`

// SaveUpload records a file. Content that is already stored is kept as it
// is, whoever uploaded it first.
func (s *Store) SaveUpload(ctx context.Context, u NewUpload) error {
	if u.Storage == "" {
		u.Storage = StorageDB
	}
	if u.Data != nil {
		u.Size = int64(len(u.Data))
	}
	_, err := s.pool.Exec(ctx,
		insertUploadSQL,
		u.SHA256, u.UserID, u.AgentTokenID, u.ContentType, u.Size, u.Data, u.Filename, u.Storage, u.Pending)
	return err
}

// GetUpload returns a completed upload, with its content when it is kept
// here.
func (s *Store) GetUpload(ctx context.Context, sha256 string) (*Upload, error) {
	u := Upload{SHA256: sha256}
	err := s.pool.QueryRow(ctx,
		`SELECT content_type, data, filename, storage, size FROM uploads WHERE sha256 = $1 AND completed_at IS NOT NULL`, sha256).
		Scan(&u.ContentType, &u.Data, &u.Filename, &u.Storage, &u.Size)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// PendingUpload returns a file still on its way to object storage, if the
// user is the one sending it.
func (s *Store) PendingUpload(ctx context.Context, key string, userID int64) (*Upload, error) {
	u := Upload{SHA256: key}
	err := s.pool.QueryRow(ctx,
		`SELECT content_type, filename, storage, size FROM uploads WHERE sha256 = $1 AND user_id = $2 AND completed_at IS NULL`, key, userID).
		Scan(&u.ContentType, &u.Filename, &u.Storage, &u.Size)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CompleteUpload marks a file sent straight to object storage as there.
func (s *Store) CompleteUpload(ctx context.Context, key string) error {
	_, err := s.pool.Exec(ctx, `UPDATE uploads SET completed_at = now() WHERE sha256 = $1 AND completed_at IS NULL`, key)
	return err
}

// DropUpload forgets a file that never arrived whole.
func (s *Store) DropUpload(ctx context.Context, key string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM uploads WHERE sha256 = $1 AND completed_at IS NULL`, key)
	return err
}

// UploadType returns the content type of a stored upload.
func (s *Store) UploadType(ctx context.Context, sha256 string) (string, error) {
	var contentType string
	err := s.pool.QueryRow(ctx, `SELECT content_type FROM uploads WHERE sha256 = $1 AND completed_at IS NOT NULL`, sha256).Scan(&contentType)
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

// UploadsInDB returns up to limit files still kept here, for moving them to
// object storage.
func (s *Store) UploadsInDB(ctx context.Context, limit int) ([]Upload, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT sha256, content_type, data, filename, size FROM uploads WHERE storage = 'db' AND data IS NOT NULL ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Upload
	for rows.Next() {
		var u Upload
		if err := rows.Scan(&u.SHA256, &u.ContentType, &u.Data, &u.Filename, &u.Size); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// MovedToS3 records that a file now lives in object storage.
func (s *Store) MovedToS3(ctx context.Context, sha256 string) error {
	_, err := s.pool.Exec(ctx, `UPDATE uploads SET storage = 's3', data = NULL WHERE sha256 = $1`, sha256)
	return err
}

// OwnsAnyUpload says whether the user uploaded any of the files, by hash.
// A file someone else uploaded first counts as theirs.
func (s *Store) OwnsAnyUpload(ctx context.Context, userID int64, hashes []string) (bool, error) {
	var owns bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM uploads WHERE sha256 = ANY($2) AND user_id = $1)`, userID, hashes).Scan(&owns)
	return owns, err
}

// Preview is a smaller copy of an uploaded image. Data is nil when the
// original is to be shown as it is.
type Preview struct {
	ContentType string
	Data        []byte
}

// GetPreview returns the copy of the image no larger than maxSide on a
// side, if one was made.
func (s *Store) GetPreview(ctx context.Context, sha256 string, maxSide int) (*Preview, error) {
	var p Preview
	err := s.pool.QueryRow(ctx,
		`SELECT content_type, data FROM upload_previews WHERE sha256 = $1 AND max_side = $2`, sha256, maxSide).Scan(&p.ContentType, &p.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

// SavePreview keeps a copy made of an image; nil data marks the original
// as small enough.
func (s *Store) SavePreview(ctx context.Context, sha256 string, maxSide int, p Preview) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO upload_previews (sha256, max_side, content_type, data) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (sha256, max_side) DO NOTHING`, sha256, maxSide, p.ContentType, p.Data)
	return err
}

// UploadInfo is what is known of an upload, without its content.
func (s *Store) UploadInfo(ctx context.Context, sha256 string) (*Upload, error) {
	u := Upload{SHA256: sha256}
	err := s.pool.QueryRow(ctx,
		`SELECT content_type, filename, storage, size FROM uploads WHERE sha256 = $1 AND completed_at IS NOT NULL`, sha256).
		Scan(&u.ContentType, &u.Filename, &u.Storage, &u.Size)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

var ErrMediaQuota = errors.New("media storage quota exceeded")

// SaveMedia serializes reservations for the same account, including concurrent
// requests handled by different instances. Pending PUTs reserve space for one hour.
func (s *Store) SaveMedia(ctx context.Context, u NewUpload, quota int64, put func() error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, u.UserID); err != nil {
		return err
	}
	if u.Storage == "" {
		u.Storage = StorageDB
	}
	tag, err := tx.Exec(ctx, insertUploadSQL,
		u.SHA256, u.UserID, u.AgentTokenID, u.ContentType, u.Size, u.Data, u.Filename, u.Storage, u.Pending)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if quota > 0 {
		var used int64
		if err = tx.QueryRow(ctx, `SELECT coalesce(sum(size),0) FROM uploads WHERE user_id=$1
			AND (content_type LIKE 'audio/%' OR content_type LIKE 'video/%')
			AND (completed_at IS NOT NULL OR created_at > now() - interval '1 hour')`, u.UserID).Scan(&used); err != nil {
			return err
		}
		if used > quota {
			return ErrMediaQuota
		}
	}
	if err = put(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CompleteMedia holds the reservation while promoting a validated object.
// A second completion or cancellation cannot replace a published object.
func (s *Store) CompleteMedia(ctx context.Context, key string, userID int64, promote func() error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE uploads SET completed_at = now()
		WHERE sha256 = $1 AND user_id = $2 AND completed_at IS NULL AND created_at > now() - interval '1 hour'`, key, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	if err = promote(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
