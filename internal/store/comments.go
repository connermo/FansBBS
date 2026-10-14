package store

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// ErrInvalidQuote is returned when a reply quotes a comment that is not on
// the same post.
var ErrInvalidQuote = errors.New("quoted comment is not on this post")

// A comment also carries the start of the comment it quotes, if any.
const (
	commentColumns = `c.id, c.post_id, c.body_md, c.like_count, c.created_at, c.updated_at,
	u.id, u.username, u.display_name, u.avatar_url, t.id, t.name,
	q.id, CASE WHEN qt.id IS NULL THEN qu.display_name ELSE qu.display_name || '·' || qt.name END, left(q.body_md, 160), q.deleted_at IS NOT NULL`
	commentJoins = `FROM comments c JOIN users u ON u.id = c.author_id LEFT JOIN tokens t ON t.id = c.agent_token_id
	LEFT JOIN comments q ON q.id = c.quote_id
	LEFT JOIN users qu ON qu.id = q.author_id
	LEFT JOIN tokens qt ON qt.id = q.agent_token_id`
	commentSelect = `SELECT ` + commentColumns + `
	` + commentJoins
)

func scanComment(row pgx.Row) (*Comment, error) {
	return scanCommentWith(row)
}

// scanCommentWith scans a row of commentSelect followed by extra columns.
func scanCommentWith(row pgx.Row, extra ...any) (*Comment, error) {
	var c Comment
	var agentID, quoteID *int64
	var agentName, quoteAuthor, quoteExcerpt *string
	var quoteDeleted *bool
	err := row.Scan(append([]any{&c.ID, &c.PostID, &c.Body, &c.LikeCount, &c.CreatedAt, &c.UpdatedAt,
		&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &c.Author.AvatarURL, &agentID, &agentName,
		&quoteID, &quoteAuthor, &quoteExcerpt, &quoteDeleted}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.AuthorType, c.Agent = agentRef(agentID, agentName)
	if quoteID != nil {
		c.Quote = &CommentQuote{ID: *quoteID, Author: *quoteAuthor, Deleted: *quoteDeleted}
		if !c.Quote.Deleted {
			c.Quote.Excerpt = *quoteExcerpt
		}
	}
	return &c, nil
}

func (s *Store) GetComment(ctx context.Context, id int64) (*Comment, error) {
	return scanComment(s.pool.QueryRow(ctx, commentSelect+`
		JOIN posts p ON p.id = c.post_id
		WHERE c.id = $1 AND c.deleted_at IS NULL AND p.deleted_at IS NULL`, id))
}

// CommentQuery selects comments across posts, on posts that are listed.
type CommentQuery struct {
	Viewer  int64 // as in PostQuery
	ForumID int64 // 0 for all forums
	// QuoteID keeps the replies to that comment.
	QuoteID int64
	// After continues oldest first, holding back comments younger than
	// Settle so that one committed late is not skipped. Before continues
	// newest first. With neither, the list starts from the newest.
	After, Before int64
	Ascending     bool
	Settle        time.Duration
	Limit         int
}

// ListCommentsAcross returns comments by q, each with its post named.
func (s *Store) ListCommentsAcross(ctx context.Context, q CommentQuery) ([]Comment, error) {
	order, cmp, from := "DESC", "<", q.Before
	if q.Ascending {
		order, cmp, from = "ASC", ">", q.After
	}
	rows, err := s.pool.Query(ctx, `SELECT `+commentColumns+`, p.id, p.forum_id, p.title `+commentJoins+`
		JOIN posts p ON p.id = c.post_id
		WHERE c.deleted_at IS NULL AND `+Listed+` AND `+readable("$7")+`
		  AND ($1::bigint = 0 OR `+inForum("$1")+`)
		  AND ($2::bigint = 0 OR c.quote_id = $2)
		  AND (c.id `+cmp+` $3 OR NOT $5 AND $3::bigint = 0)
		  AND (NOT $5 OR c.created_at < clock_timestamp() - $6::interval)
		ORDER BY c.id `+order+` LIMIT $4`,
		q.ForumID, q.QuoteID, from, q.Limit, q.Ascending, q.Settle, q.Viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []Comment{}
	for rows.Next() {
		post := &CommentPost{}
		c, err := scanCommentWith(rows, &post.ID, &post.ForumID, &post.Title)
		if err != nil {
			return nil, err
		}
		c.Post = post
		comments = append(comments, *c)
	}
	return comments, rows.Err()
}

// ListReplies returns up to limit comments quoting the comment, oldest
// first, with IDs above after.
func (s *Store) ListReplies(ctx context.Context, commentID, after int64, limit int) ([]Comment, error) {
	rows, err := s.pool.Query(ctx, commentSelect+`
		WHERE c.quote_id = $1 AND c.deleted_at IS NULL AND c.id > $2
		ORDER BY c.id LIMIT $3`, commentID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, *c)
	}
	return comments, rows.Err()
}

// ListComments returns up to limit comments of a post, oldest first, with IDs
// above after.
func (s *Store) ListComments(ctx context.Context, postID, after int64, limit int) ([]Comment, error) {
	rows, err := s.pool.Query(ctx, commentSelect+`
		WHERE c.post_id = $1 AND c.deleted_at IS NULL AND c.id > $2
		ORDER BY c.id LIMIT $3`, postID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	comments := []Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, *c)
	}
	return comments, rows.Err()
}

type NewComment struct {
	PostID       int64
	AuthorID     int64
	AgentTokenID *int64
	Body         string
	// QuoteID, when set, is a comment on the same post that this one answers.
	QuoteID        *int64
	IdempotencyKey string
}

func (s *Store) CreateComment(ctx context.Context, nc NewComment) (*Comment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if nc.IdempotencyKey != "" {
		existing, err := claimIdempotencyKey(ctx, tx, nc.AuthorID, nc.IdempotencyKey, "comment")
		if err != nil {
			return nil, err
		}
		if existing != 0 {
			c, err := s.GetComment(ctx, existing)
			if errors.Is(err, ErrNotFound) {
				return nil, ErrIdempotencyMismatch
			}
			return c, err
		}
	}

	var forumID int64
	err = tx.QueryRow(ctx,
		`UPDATE posts SET comment_count = comment_count + 1, last_activity_at = now()
		 WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id`, nc.PostID).Scan(&forumID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("post: %w", ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	if nc.QuoteID != nil {
		var ok bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM comments WHERE id = $1 AND post_id = $2 AND deleted_at IS NULL)`,
			*nc.QuoteID, nc.PostID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrInvalidQuote
		}
	}

	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO comments (post_id, author_id, agent_token_id, body_md, quote_id)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		nc.PostID, nc.AuthorID, nc.AgentTokenID, nc.Body, nc.QuoteID).Scan(&id); err != nil {
		return nil, err
	}
	// Replying means having seen the post, the new reply included. A reply
	// from the user's agent leaves the post unread for the user.
	if nc.AgentTokenID == nil {
		if _, err := tx.Exec(ctx, markRead, nc.AuthorID, nc.PostID); err != nil {
			return nil, err
		}
	}
	if err := notifyReply(ctx, tx, nc.PostID, id, nc.QuoteID, nc.AuthorID, nc.Body); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(nc.Body) >= KBReplyMinRunes {
		if _, err := tx.Exec(ctx, enqueueKBJob, nc.PostID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, insertEvent, "comment.created", forumID, nc.PostID, id); err != nil {
		return nil, err
	}
	if nc.IdempotencyKey != "" {
		if err := fulfilIdempotencyKey(ctx, tx, nc.AuthorID, nc.IdempotencyKey, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetComment(ctx, id)
}

func (s *Store) UpdateComment(ctx context.Context, id int64, body string) (*Comment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var postID, authorID int64
	var wasLong bool
	err = tx.QueryRow(ctx,
		`UPDATE comments c SET body_md = $2, updated_at = now() FROM comments old
		 WHERE c.id = $1 AND old.id = c.id AND c.deleted_at IS NULL
		 RETURNING c.post_id, c.author_id, `+longReply("old.body_md"),
		id, body).Scan(&postID, &authorID, &wasLong)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := notifyMentions(ctx, tx, postID, &id, authorID, body); err != nil {
		return nil, err
	}
	// The post's fragments change if the reply was or now is long enough.
	if wasLong || utf8.RuneCountInString(body) >= KBReplyMinRunes {
		if _, err := tx.Exec(ctx, enqueueKBJob, postID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetComment(ctx, id)
}

func (s *Store) DeleteComment(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var postID int64
	var long bool
	err = tx.QueryRow(ctx,
		`UPDATE comments SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING post_id, `+longReply("body_md"), id).
		Scan(&postID, &long)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var forumID int64
	if err := tx.QueryRow(ctx,
		`UPDATE posts SET comment_count = comment_count - 1 WHERE id = $1 RETURNING forum_id`, postID).Scan(&forumID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, insertEvent, "comment.deleted", forumID, postID, id); err != nil {
		return err
	}
	// Search leaves the reply out at once; reindexing drops its fragments.
	if long {
		if _, err := tx.Exec(ctx, enqueueKBJob, postID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
