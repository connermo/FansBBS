package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// CreateReport files a report against a post or a comment. Reporting the
// same thing again while the first report is open returns that report.
func (s *Store) CreateReport(ctx context.Context, reporterID int64, postID, commentID *int64, reason string) (int64, error) {
	var live bool
	var err error
	if commentID != nil {
		err = s.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM comments c JOIN posts p ON p.id = c.post_id
			 WHERE c.id = $1 AND c.deleted_at IS NULL AND p.deleted_at IS NULL)`, *commentID).Scan(&live)
	} else {
		err = s.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM posts WHERE id = $1 AND deleted_at IS NULL)`, *postID).Scan(&live)
	}
	if err != nil {
		return 0, err
	}
	if !live {
		return 0, ErrNotFound
	}
	var id int64
	err = s.pool.QueryRow(ctx,
		`SELECT id FROM reports WHERE reporter_id = $1 AND status = 'open'
		   AND post_id IS NOT DISTINCT FROM $2 AND comment_id IS NOT DISTINCT FROM $3`,
		reporterID, postID, commentID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	err = s.pool.QueryRow(ctx,
		`INSERT INTO reports (reporter_id, post_id, comment_id, reason) VALUES ($1, $2, $3, $4) RETURNING id`,
		reporterID, postID, commentID, reason).Scan(&id)
	return id, err
}

// OpenReporters counts the different people with an open report on the
// post, or on the comment when commentID is set.
func (s *Store) OpenReporters(ctx context.Context, postID int64, commentID *int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(DISTINCT reporter_id) FROM reports WHERE status = 'open'
		   AND (($2::bigint IS NULL AND post_id = $1) OR ($2::bigint IS NOT NULL AND comment_id = $2))`, postID, commentID).Scan(&n)
	return n, err
}

// OpenReportersOf counts the different people with an open report on
// anything the user wrote.
func (s *Store) OpenReportersOf(ctx context.Context, authorID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(DISTINCT r.reporter_id) FROM reports r
		 LEFT JOIN posts p ON p.id = r.post_id LEFT JOIN comments c ON c.id = r.comment_id
		 WHERE r.status = 'open' AND r.reporter_id <> $1 AND (p.author_id = $1 OR c.author_id = $1)`, authorID).Scan(&n)
	return n, err
}

const reportSelect = `SELECT r.id, r.reason, r.status, r.created_at, r.resolved_at,
	u.id, u.username, u.display_name,
	p.id, p.forum_id, p.title, r.comment_id,
	left(COALESCE(c.body_md, p.body_md), 200),
	p.deleted_at IS NOT NULL OR COALESCE(c.deleted_at IS NOT NULL, false)
	FROM reports r
	JOIN users u ON u.id = r.reporter_id
	LEFT JOIN comments c ON c.id = r.comment_id
	JOIN posts p ON p.id = COALESCE(r.post_id, c.post_id)`

func scanReport(row pgx.Row) (*Report, error) {
	var r Report
	err := row.Scan(&r.ID, &r.Reason, &r.Status, &r.CreatedAt, &r.ResolvedAt,
		&r.Reporter.ID, &r.Reporter.Username, &r.Reporter.DisplayName,
		&r.PostID, &r.ForumID, &r.Title, &r.CommentID, &r.Excerpt, &r.Removed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ListReports returns reports with the given status (empty for all), newest
// first, with IDs below before. forums, unless nil, keeps those about posts
// in them.
func (s *Store) ListReports(ctx context.Context, status string, forums []int64, before int64, limit int) ([]Report, error) {
	rows, err := s.pool.Query(ctx, reportSelect+`
		WHERE ($1::text = '' OR r.status = $1) AND ($2::bigint = 0 OR r.id < $2)
		  AND ($4::bigint[] IS NULL OR p.forum_id = ANY($4))
		ORDER BY r.id DESC LIMIT $3`, status, before, limit, forums)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reports := []Report{}
	for rows.Next() {
		r, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		reports = append(reports, *r)
	}
	return reports, rows.Err()
}

func (s *Store) GetReport(ctx context.Context, id int64) (*Report, error) {
	return scanReport(s.pool.QueryRow(ctx, reportSelect+` WHERE r.id = $1`, id))
}

// ResolveReport closes a report as resolved or dismissed, or reopens it.
func (s *Store) ResolveReport(ctx context.Context, id int64, status string, by int64) (*Report, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE reports SET status = $2,
		        resolved_by = CASE WHEN $2 = 'open' THEN NULL ELSE $3::bigint END,
		        resolved_at = CASE WHEN $2 = 'open' THEN NULL ELSE now() END
		 WHERE id = $1`, id, status, by)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetReport(ctx, id)
}
