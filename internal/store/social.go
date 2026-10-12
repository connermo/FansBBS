package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// FillPostViewer sets Viewer on each post: whether the user liked or
// bookmarked it, and whether it has activity they have not seen.
func (s *Store) FillPostViewer(ctx context.Context, userID int64, posts []Post) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]int64, len(posts))
	for i := range posts {
		ids[i] = posts[i].ID
	}
	rows, err := s.pool.Query(ctx,
		`SELECT p.id,
		        EXISTS (SELECT 1 FROM post_likes l WHERE l.post_id = p.id AND l.user_id = u.id),
		        EXISTS (SELECT 1 FROM bookmarks b WHERE b.post_id = p.id AND b.user_id = u.id),
		        `+unreadCondition+`
		 FROM posts p JOIN users u ON u.id = $1
		 WHERE p.id = ANY($2)`, userID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	state := make(map[int64]*PostViewer, len(posts))
	for rows.Next() {
		var id int64
		v := &PostViewer{}
		if err := rows.Scan(&id, &v.Liked, &v.Bookmarked, &v.Unread); err != nil {
			return err
		}
		state[id] = v
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range posts {
		posts[i].Viewer = state[posts[i].ID]
	}
	return nil
}

// unreadCondition is true for a post p that user u has not seen in its
// current state. Posts that were already quiet when the account was created
// do not count: a new member is not handed the whole archive as unread.
const unreadCondition = `(p.last_activity_at > u.created_at AND NOT EXISTS (
	SELECT 1 FROM post_reads r WHERE r.post_id = p.id AND r.user_id = u.id AND r.read_at >= p.last_activity_at))`

func (s *Store) FillCommentViewer(ctx context.Context, userID int64, comments []Comment) error {
	if len(comments) == 0 {
		return nil
	}
	ids := make([]int64, len(comments))
	for i := range comments {
		ids[i] = comments[i].ID
	}
	rows, err := s.pool.Query(ctx,
		`SELECT comment_id FROM comment_likes WHERE user_id = $1 AND comment_id = ANY($2)`, userID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	liked := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		liked[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range comments {
		comments[i].Viewer = &CommentViewer{Liked: liked[comments[i].ID]}
	}
	return nil
}

// setLike adds or removes the user's like and returns the new total. Doing
// either twice changes nothing.
func (s *Store) setLike(ctx context.Context, live, likes, column, counted string, id, userID int64, on bool) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var count int
	err = tx.QueryRow(ctx, live, id).Scan(&count)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	change := fmt.Sprintf(`INSERT INTO %s (%s, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, likes, column)
	delta := 1
	if !on {
		change = fmt.Sprintf(`DELETE FROM %s WHERE %s = $1 AND user_id = $2`, likes, column)
		delta = -1
	}
	tag, err := tx.Exec(ctx, change, id, userID)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 1 {
		if err := tx.QueryRow(ctx,
			fmt.Sprintf(`UPDATE %s SET like_count = like_count + $2 WHERE id = $1 RETURNING like_count`, counted),
			id, delta).Scan(&count); err != nil {
			return 0, err
		}
	}
	return count, tx.Commit(ctx)
}

func (s *Store) SetPostLike(ctx context.Context, postID, userID int64, on bool) (int, error) {
	return s.setLike(ctx, `SELECT like_count FROM posts WHERE id = $1 AND deleted_at IS NULL`,
		"post_likes", "post_id", "posts", postID, userID, on)
}

func (s *Store) SetCommentLike(ctx context.Context, commentID, userID int64, on bool) (int, error) {
	return s.setLike(ctx,
		`SELECT c.like_count FROM comments c JOIN posts p ON p.id = c.post_id
		 WHERE c.id = $1 AND c.deleted_at IS NULL AND p.deleted_at IS NULL`,
		"comment_likes", "comment_id", "comments", commentID, userID, on)
}

func (s *Store) livePost(ctx context.Context, postID int64) error {
	var live bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM posts WHERE id = $1 AND deleted_at IS NULL)`, postID).Scan(&live); err != nil {
		return err
	}
	if !live {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetBookmark(ctx context.Context, postID, userID int64, on bool) error {
	if err := s.livePost(ctx, postID); err != nil {
		return err
	}
	sql := `INSERT INTO bookmarks (user_id, post_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`
	if !on {
		sql = `DELETE FROM bookmarks WHERE user_id = $1 AND post_id = $2`
	}
	_, err := s.pool.Exec(ctx, sql, userID, postID)
	return err
}

func (s *Store) MarkRead(ctx context.Context, userID, postID int64) error {
	if err := s.livePost(ctx, postID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, markRead, userID, postID)
	return err
}

// MarkAllRead marks every unread post as read, in one forum or (forumID 0)
// everywhere.
func (s *Store) MarkAllRead(ctx context.Context, userID, forumID int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO post_reads (user_id, post_id)
		 SELECT u.id, p.id FROM posts p JOIN users u ON u.id = $1
		 WHERE p.deleted_at IS NULL AND ($2::bigint = 0 OR p.forum_id = $2) AND `+unreadCondition+`
		 ON CONFLICT (user_id, post_id) DO UPDATE SET read_at = now()`, userID, forumID)
	return err
}

// UnreadCounts returns the number of unread posts per forum, for forums that
// have any.
func (s *Store) UnreadCounts(ctx context.Context, userID int64) (map[int64]int, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT p.forum_id, count(*) FROM posts p JOIN users u ON u.id = $1
		 WHERE p.deleted_at IS NULL AND `+unreadCondition+`
		 GROUP BY p.forum_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]int{}
	for rows.Next() {
		var forumID int64
		var n int
		if err := rows.Scan(&forumID, &n); err != nil {
			return nil, err
		}
		counts[forumID] = n
	}
	return counts, rows.Err()
}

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
// first, with IDs below before.
func (s *Store) ListReports(ctx context.Context, status string, before int64, limit int) ([]Report, error) {
	rows, err := s.pool.Query(ctx, reportSelect+`
		WHERE ($1::text = '' OR r.status = $1) AND ($2::bigint = 0 OR r.id < $2)
		ORDER BY r.id DESC LIMIT $3`, status, before, limit)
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
