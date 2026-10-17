package store

import (
	"context"
	"errors"
	"fmt"
	"time"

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
		        `+unreadCondition+`, `+watchLevel("u.id")+`,
		        EXISTS (SELECT 1 FROM post_watches w WHERE w.post_id = p.id AND w.user_id = u.id)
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
		if err := rows.Scan(&id, &v.Liked, &v.Bookmarked, &v.Unread, &v.WatchLevel, &v.WatchSet); err != nil {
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

// unreadFor is true for a post p that the user row v has not seen in its
// current state. A post is read when the user opened it since its latest
// activity, or when that activity is no later than a read mark of theirs
// ("mark all read") or than their joining: a new member is not handed the
// whole archive as unread. A post marked unread stays so until opened. A
// muted post, or one in a muted forum, is never unread.
func unreadFor(v string) string {
	return `(` + watchLevel(v+".id") + ` <> 'muted' AND (EXISTS (SELECT 1 FROM post_reads r WHERE r.post_id = p.id AND r.user_id = ` + v + `.id AND r.marked_unread)
		OR (p.last_activity_at > GREATEST(` + v + `.created_at,
				(SELECT max(m.read_before) FROM read_marks m WHERE m.user_id = ` + v + `.id AND m.forum_id IN (0, p.forum_id, ` + parentOf("p") + `)))
			AND NOT EXISTS (SELECT 1 FROM post_reads r
				WHERE r.post_id = p.id AND r.user_id = ` + v + `.id AND r.read_at >= p.last_activity_at))))`
}

var unreadCondition = unreadFor("u")

// mayBeUnread narrows posts to those that can be unread for the user given
// by arg, cheaply and along an index: active since the user joined or last
// marked everything read, or marked unread by hand. unreadFor decides.
func mayBeUnread(arg string) string {
	return `(p.last_activity_at > (SELECT GREATEST(v.created_at, COALESCE((SELECT m.read_before FROM read_marks m
	          WHERE m.user_id = v.id AND m.forum_id = 0), v.created_at)) FROM users v WHERE v.id = ` + arg + `)
	  OR p.id IN (SELECT r.post_id FROM post_reads r WHERE r.user_id = ` + arg + ` AND r.marked_unread))`
}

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
		if on {
			var err error
			if counted == "posts" {
				err = notifyLike(ctx, tx, id, nil, userID)
			} else {
				var postID int64
				if err = tx.QueryRow(ctx, `SELECT post_id FROM comments WHERE id = $1`, id).Scan(&postID); err == nil {
					err = notifyLike(ctx, tx, postID, &id, userID)
				}
			}
			if err != nil {
				return 0, err
			}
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
	if _, err := s.pool.Exec(ctx, markRead, userID, postID); err != nil {
		return err
	}
	// Having opened the post, the user has seen the replies it notified of.
	_, err := s.pool.Exec(ctx,
		`UPDATE notifications SET read_at = now() WHERE user_id = $1 AND post_id = $2 AND read_at IS NULL`, userID, postID)
	return err
}

// ReadAll is what marking all read did, and what undoing it needs.
type ReadAll struct {
	ForumID int64 `json:"forum_id" doc:"0 for every forum."`
	// Marked is how many posts were unread before.
	Marked int `json:"marked"`
	// ReadBefore is the read mark the scope had before, if any.
	ReadBefore *time.Time `json:"read_before,omitempty"`
	// PostIDs are the posts that had been marked unread one by one.
	PostIDs []int64 `json:"post_ids"`
}

// MarkAllRead marks every post read, in one forum or (forumID 0) everywhere,
// by moving the scope's read mark to now.
func (s *Store) MarkAllRead(ctx context.Context, userID, forumID int64) (*ReadAll, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	out := &ReadAll{ForumID: forumID, PostIDs: []int64{}}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM posts p JOIN users u ON u.id = $1
		 WHERE `+Listed+` AND `+readable("$1")+` AND ($2::bigint = 0 OR `+inForum("$2")+`) AND `+mayBeUnread("$1")+` AND `+unreadCondition,
		userID, forumID).Scan(&out.Marked); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `SELECT read_before FROM read_marks WHERE user_id = $1 AND forum_id = $2`, userID, forumID).
		Scan(&out.ReadBefore)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO read_marks (user_id, forum_id, read_before) VALUES ($1, $2, now())
		 ON CONFLICT (user_id, forum_id) DO UPDATE SET read_before = now()`, userID, forumID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx,
		`UPDATE post_reads r SET marked_unread = false, read_at = now()
		 FROM posts p WHERE p.id = r.post_id AND r.user_id = $1 AND r.marked_unread
		   AND ($2::bigint = 0 OR `+inForum("$2")+`)
		 RETURNING r.post_id`, userID, forumID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out.PostIDs = append(out.PostIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// UndoReadAll puts back what MarkAllRead changed: the scope's read mark,
// and the posts that had been marked unread.
func (s *Store) UndoReadAll(ctx context.Context, userID int64, r ReadAll) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if r.ReadBefore == nil {
		_, err = tx.Exec(ctx, `DELETE FROM read_marks WHERE user_id = $1 AND forum_id = $2`, userID, r.ForumID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE read_marks SET read_before = $3 WHERE user_id = $1 AND forum_id = $2`,
			userID, r.ForumID, *r.ReadBefore)
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE post_reads SET marked_unread = true WHERE user_id = $1 AND post_id = ANY($2)`, userID, r.PostIDs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MarkUnread makes a post unread for the user until they open it again.
func (s *Store) MarkUnread(ctx context.Context, userID, postID int64) error {
	if err := s.livePost(ctx, postID); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO post_reads (user_id, post_id, marked_unread) VALUES ($1, $2, true)
		 ON CONFLICT (user_id, post_id) DO UPDATE SET marked_unread = true`, userID, postID)
	return err
}

// UnreadCounts returns the number of unread posts per forum, for forums that
// have any.
func (s *Store) UnreadCounts(ctx context.Context, userID int64) (map[int64]int, error) {
	return s.unreadBy(ctx, userID, `SELECT p.forum_id, count(*) FROM posts p JOIN users u ON u.id = $1`, `p.forum_id`)
}

// UnreadTagCounts returns the number of unread posts per tag, for tags that
// have any.
func (s *Store) UnreadTagCounts(ctx context.Context, userID int64) (map[int64]int, error) {
	return s.unreadBy(ctx, userID,
		`SELECT t.tag_id, count(*) FROM posts p JOIN post_tags t ON t.post_id = p.id JOIN users u ON u.id = $1`, `t.tag_id`)
}

func (s *Store) unreadBy(ctx context.Context, userID int64, from, group string) (map[int64]int, error) {
	rows, err := s.pool.Query(ctx,
		from+` WHERE `+Listed+` AND `+readable("$1")+` AND `+mayBeUnread("$1")+` AND `+unreadCondition+`
		 GROUP BY `+group, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}

// PostLikers lists who liked a post, latest first.
func (s *Store) PostLikers(ctx context.Context, postID int64, limit int) ([]Author, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, u.display_name, u.avatar_url
		 FROM post_likes l JOIN users u ON u.id = l.user_id
		 WHERE l.post_id = $1 ORDER BY l.created_at DESC, u.id LIMIT $2`, postID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Author{}
	for rows.Next() {
		var a Author
		if err := rows.Scan(&a.ID, &a.Username, &a.DisplayName, &a.AvatarURL); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
