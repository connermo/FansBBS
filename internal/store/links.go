package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// LinkPreview is what a link leads to, as the server last fetched it.
type LinkPreview struct {
	ID          int64
	URL         string
	Status      string // pending, ok or failed
	Kind        string
	SiteName    string
	Title       string
	Description string
	Details     map[string]any
	HasImage    bool
	FetchedAt   *time.Time
	RefreshAt   time.Time
}

// Link preview states.
const (
	LinkPending = "pending"
	LinkOK      = "ok"
	LinkFailed  = "failed"
)

// LinkPreviews returns what is known of the links, by URL; a link never
// asked for is not in the map.
func (s *Store) LinkPreviews(ctx context.Context, urls []string) (map[string]*LinkPreview, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, url, status, kind, site_name, title, description, details, image IS NOT NULL, fetched_at, refresh_at
		 FROM link_previews WHERE url = ANY($1)`, urls)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*LinkPreview{}
	for rows.Next() {
		var p LinkPreview
		var details []byte
		if err := rows.Scan(&p.ID, &p.URL, &p.Status, &p.Kind, &p.SiteName, &p.Title, &p.Description, &details,
			&p.HasImage, &p.FetchedAt, &p.RefreshAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(details, &p.Details); err != nil {
			return nil, err
		}
		out[p.URL] = &p
	}
	return out, rows.Err()
}

// ClaimLinkPreview reports whether the caller is to fetch the link now: it
// was never asked for, or is due to be fetched again, and no one else is
// fetching it. A claim holds for lease.
func (s *Store) ClaimLinkPreview(ctx context.Context, url string, lease time.Duration) (bool, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO link_previews (url, refresh_at) VALUES ($1, now() + make_interval(secs => $2))
		 ON CONFLICT (url) DO UPDATE SET refresh_at = now() + make_interval(secs => $2)
		 WHERE link_previews.refresh_at <= now()
		 RETURNING id`, url, lease.Seconds()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// FetchedLink is what a fetch of a link found.
type FetchedLink struct {
	Kind        string
	SiteName    string
	Title       string
	Description string
	Details     map[string]any
	ImageType   string
	Image       []byte
}

// SaveLinkPreview keeps what a fetch found, until refresh.
func (s *Store) SaveLinkPreview(ctx context.Context, url string, f FetchedLink, refresh time.Time) error {
	details, err := json.Marshal(f.Details)
	if err != nil {
		return err
	}
	if f.Details == nil {
		details = []byte("{}")
	}
	var image []byte
	if len(f.Image) > 0 {
		image = f.Image
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE link_previews SET status = 'ok', kind = $2, site_name = $3, title = $4, description = $5, details = $6,
		        image_type = $7, image = $8, error = '', failures = 0, fetched_at = now(), refresh_at = $9
		 WHERE url = $1`, url, f.Kind, f.SiteName, f.Title, f.Description, details, f.ImageType, image, refresh)
	return err
}

// FailLinkPreview notes a fetch that failed. What an earlier fetch found
// is still shown; the link is tried again later, the later the more often
// it failed.
func (s *Store) FailLinkPreview(ctx context.Context, url, reason string, retry func(failures int) time.Duration) error {
	var failures int
	if err := s.pool.QueryRow(ctx, `SELECT failures FROM link_previews WHERE url = $1`, url).Scan(&failures); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE link_previews SET status = CASE WHEN status = 'ok' THEN 'ok' ELSE 'failed' END,
		        error = $2, failures = failures + 1, refresh_at = now() + make_interval(secs => $3)
		 WHERE url = $1`, url, reason, retry(failures+1).Seconds())
	return err
}

// LinkPreviewImage returns a link's image.
func (s *Store) LinkPreviewImage(ctx context.Context, id int64) (contentType string, data []byte, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT image_type, image FROM link_previews WHERE id = $1 AND image IS NOT NULL`, id).Scan(&contentType, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return contentType, data, err
}
