package store

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// publishPost does what follows a post being seen by others: those who
// follow are told, and the change stream hears of it. It runs when the post
// is made, or when a moderator approves it.
func publishPost(ctx context.Context, tx pgx.Tx, id, forumID, authorID int64, body string) error {
	if err := notifyNewPost(ctx, tx, id, authorID, body); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, insertEvent, "post.created", forumID, id, nil)
	return err
}

// publishComment is publishPost for a comment, which also goes into the
// knowledge base when long enough.
func publishComment(ctx context.Context, tx pgx.Tx, id, postID, forumID int64, quoteID *int64, authorID int64, body string) error {
	if err := notifyReply(ctx, tx, postID, id, quoteID, authorID, body); err != nil {
		return err
	}
	if utf8.RuneCountInString(body) >= KBReplyMinRunes {
		if _, err := tx.Exec(ctx, enqueueKBJob, postID); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, insertEvent, "comment.created", forumID, postID, id)
	return err
}

// ApprovePost publishes a post that was waiting for review, as if it had
// just been made.
func (s *Store) ApprovePost(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var forumID, authorID int64
	var body string
	err = tx.QueryRow(ctx,
		`UPDATE posts SET pending_at = NULL, last_activity_at = now()
		 WHERE id = $1 AND pending_at IS NOT NULL AND deleted_at IS NULL RETURNING forum_id, author_id, body_md`, id).
		Scan(&forumID, &authorID, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := publishPost(ctx, tx, id, forumID, authorID, body); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ApproveComment publishes a comment that was waiting for review: it is
// counted and told of now.
func (s *Store) ApproveComment(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var postID, authorID int64
	var quoteID *int64
	var body string
	err = tx.QueryRow(ctx,
		`UPDATE comments SET pending_at = NULL WHERE id = $1 AND pending_at IS NOT NULL AND deleted_at IS NULL
		 RETURNING post_id, author_id, quote_id, body_md`, id).Scan(&postID, &authorID, &quoteID, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var forumID int64
	if err := tx.QueryRow(ctx,
		`UPDATE posts SET comment_count = comment_count + 1, last_activity_at = now() WHERE id = $1 RETURNING forum_id`, postID).
		Scan(&forumID); err != nil {
		return err
	}
	if err := publishComment(ctx, tx, id, postID, forumID, quoteID, authorID, body); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ReviewItem is a post or comment waiting for review.
type ReviewItem struct {
	Kind       string      `json:"kind" enum:"post,comment"`
	ID         int64       `json:"id" doc:"The post's or comment's ID."`
	Post       CommentPost `json:"post" doc:"The post, or the post commented on."`
	Excerpt    string      `json:"excerpt"`
	Reason     string      `json:"reason" doc:"Why it waits: a new account, or the watched words found."`
	AuthorType string      `json:"author_type" enum:"human,agent"`
	Author     Author      `json:"author"`
	Agent      *AgentRef   `json:"agent,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
}

const reviewSelect = `SELECT * FROM (
	SELECT 'post' AS kind, p.id, p.id AS post_id, p.forum_id, p.title, left(p.body_md, 300) AS excerpt,
	       p.author_id, p.agent_token_id, p.created_at, p.pending_reason AS reason, p.pending_at
	FROM posts p WHERE p.pending_at IS NOT NULL AND p.deleted_at IS NULL
	UNION ALL
	SELECT 'comment', c.id, p.id, p.forum_id, p.title, left(c.body_md, 300), c.author_id, c.agent_token_id, c.created_at, c.pending_reason, c.pending_at
	FROM comments c JOIN posts p ON p.id = c.post_id
	WHERE c.pending_at IS NOT NULL AND c.deleted_at IS NULL AND p.deleted_at IS NULL) r`

// ListPending returns what waits for review in the given forums (nil for
// all), oldest first.
func (s *Store) ListPending(ctx context.Context, forums []int64, limit int) ([]ReviewItem, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.kind, r.id, r.post_id, r.forum_id, r.title, r.excerpt, r.created_at, r.reason,
		        u.id, u.username, u.display_name, u.avatar_url, t.id, `+agentName("t")+`
		 FROM (`+reviewSelect+`) r JOIN users u ON u.id = r.author_id LEFT JOIN tokens t ON t.id = r.agent_token_id
		 WHERE $1::bigint[] IS NULL OR r.forum_id = ANY($1)
		 ORDER BY r.created_at, r.id LIMIT $2`, forums, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReviewItem{}
	for rows.Next() {
		var it ReviewItem
		var agentID *int64
		var agentName *string
		if err := rows.Scan(&it.Kind, &it.ID, &it.Post.ID, &it.Post.ForumID, &it.Post.Title, &it.Excerpt, &it.CreatedAt, &it.Reason,
			&it.Author.ID, &it.Author.Username, &it.Author.DisplayName, &it.Author.AvatarURL, &agentID, &agentName); err != nil {
			return nil, err
		}
		it.AuthorType, it.Agent = agentRef(agentID, agentName)
		out = append(out, it)
	}
	return out, rows.Err()
}

// CountPending counts what waits for review in the given forums (nil for
// all).
func (s *Store) CountPending(ctx context.Context, forums []int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM (`+reviewSelect+`) r WHERE $1::bigint[] IS NULL OR r.forum_id = ANY($1)`, forums).Scan(&n)
	return n, err
}

// PromoteTrust raises trust levels people have earned: 1 after a day with
// something published, 2 after fifteen days with 20 posts and replies and
// 10 likes received. Levels set by hand, and the higher ones, stay.
func (s *Store) PromoteTrust(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`WITH stats AS (
			SELECT u.id, u.trust_level, u.created_at,
			       (SELECT count(*) FROM posts p WHERE p.author_id = u.id AND `+Listed+`)
			     + (SELECT count(*) FROM comments c WHERE c.author_id = u.id AND `+liveComment+`) AS written,
			       (SELECT count(*) FROM post_likes l JOIN posts p ON p.id = l.post_id WHERE p.author_id = u.id)
			     + (SELECT count(*) FROM comment_likes l JOIN comments c ON c.id = l.comment_id WHERE c.author_id = u.id) AS liked
			FROM users u
			WHERE u.trust_level < 2 AND NOT u.trust_level_locked AND u.anonymized_at IS NULL)
		 UPDATE users u SET trust_level = CASE
				WHEN s.created_at < now() - interval '15 days' AND s.written >= 20 AND s.liked >= 10 THEN 2
				ELSE 1 END
		 FROM stats s
		 WHERE u.id = s.id AND s.created_at < now() - interval '1 day' AND s.written >= 1
		   AND CASE WHEN s.created_at < now() - interval '15 days' AND s.written >= 20 AND s.liked >= 10 THEN 2 ELSE 1 END > s.trust_level`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
