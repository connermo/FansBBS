package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// ErrInvalidQuote is returned when a reply quotes a comment that is not on
// the same post.
var ErrInvalidQuote = errors.New("quoted comment is not on this post")

// ErrInvalidQuoteText is returned when the text a reply quotes is not in the
// comment it quotes.
var ErrInvalidQuoteText = errors.New("quoted text is not in the quoted comment")

// A comment also carries the start of the comment it quotes, if any, or
// the part of it the reply quotes, and how many published replies quote
// it in turn.
var (
	commentColumns = `c.id, c.post_id, c.body_md, c.like_count, c.pending_at IS NOT NULL, c.created_at, c.updated_at,
	u.id, u.username, u.display_name, u.avatar_url, t.id, ` + agentName("t") + `,
	q.id, CASE WHEN qt.id IS NULL THEN qu.display_name ELSE qu.display_name || ' · ' || qt.name END, COALESCE(c.quote_text, left(q.body_md, 160)), q.deleted_at IS NOT NULL,
	(SELECT count(*) FROM comments r WHERE r.quote_id = c.id AND r.deleted_at IS NULL AND r.pending_at IS NULL)`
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
	err := row.Scan(append([]any{&c.ID, &c.PostID, &c.Body, &c.LikeCount, &c.Pending, &c.CreatedAt, &c.UpdatedAt,
		&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &c.Author.AvatarURL, &agentID, &agentName,
		&quoteID, &quoteAuthor, &quoteExcerpt, &quoteDeleted, &c.ReplyCount}, extra...)...)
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
		WHERE `+liveComment+` AND `+Listed+` AND `+readable("$7")+`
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
		WHERE c.quote_id = $1 AND `+liveComment+` AND c.id > $2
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
// above after. Comments waiting for review are among them for their author
// (viewer) and, with moderator, for the forum's moderators.
func (s *Store) ListComments(ctx context.Context, postID, after int64, limit int, viewer int64, moderator bool) ([]Comment, error) {
	rows, err := s.pool.Query(ctx, commentSelect+`
		WHERE c.post_id = $1 AND c.deleted_at IS NULL AND c.id > $2
		  AND (c.pending_at IS NULL OR $5 OR c.author_id = $4)
		ORDER BY c.id LIMIT $3`, postID, after, limit, viewer, moderator)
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
	QuoteID *int64
	// QuoteText, when set, is the part of the quoted comment quoted.
	QuoteText      string
	IdempotencyKey string
	// Pending holds the comment for a moderator, as NewPost.Pending;
	// PendingReason says why.
	Pending       bool
	PendingReason string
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

	// A comment waiting for review does not count yet.
	var forumID int64
	err = tx.QueryRow(ctx,
		`UPDATE posts SET comment_count = comment_count + CASE WHEN $2 THEN 0 ELSE 1 END,
		        last_activity_at = CASE WHEN $2 THEN last_activity_at ELSE now() END
		 WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id`, nc.PostID, nc.Pending).Scan(&forumID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("post: %w", ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	var quoteText *string
	if nc.QuoteID != nil {
		var quoted string
		err := tx.QueryRow(ctx,
			`SELECT body_md FROM comments WHERE id = $1 AND post_id = $2 AND deleted_at IS NULL`,
			*nc.QuoteID, nc.PostID).Scan(&quoted)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidQuote
		}
		if err != nil {
			return nil, err
		}
		if nc.QuoteText != "" {
			if !quotes(quoted, nc.QuoteText) {
				return nil, ErrInvalidQuoteText
			}
			quoteText = &nc.QuoteText
		}
	} else if nc.QuoteText != "" {
		return nil, ErrInvalidQuoteText
	}

	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO comments (post_id, author_id, agent_token_id, body_md, quote_id, quote_text, pending_at, pending_reason)
		 VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $7 THEN now() END, $8) RETURNING id`,
		nc.PostID, nc.AuthorID, nc.AgentTokenID, nc.Body, nc.QuoteID, quoteText, nc.Pending, nc.PendingReason).Scan(&id); err != nil {
		return nil, err
	}
	// Replying means having seen the post, the new reply included. A reply
	// from the user's agent leaves the post unread for the user.
	if nc.AgentTokenID == nil {
		if _, err := tx.Exec(ctx, markRead, nc.AuthorID, nc.PostID); err != nil {
			return nil, err
		}
	}
	if !nc.Pending {
		if err := publishComment(ctx, tx, id, nc.PostID, forumID, nc.QuoteID, nc.AuthorID, nc.Body); err != nil {
			return nil, err
		}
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
	var long, pending bool
	err = tx.QueryRow(ctx,
		`UPDATE comments SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL
		 RETURNING post_id, `+longReply("body_md")+`, pending_at IS NOT NULL`, id).
		Scan(&postID, &long, &pending)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	// One still waiting for review was never counted or told of.
	if pending {
		return tx.Commit(ctx)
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

// Link and image targets are not part of what a reader sees and selects.
var markdownTarget = regexp.MustCompile(`\]\([^)]*\)`)

// quotes tells whether text, as selected on the page, is in the Markdown
// source: only letters and digits are compared, as the page shows the
// source without its markup.
func quotes(source, text string) bool {
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	want := letters(text)
	return want != "" && strings.Contains(letters(markdownTarget.ReplaceAllString(source, "]")), want)
}

// HoldComment takes a published comment back to wait for review, with the
// reason, and reports whether it was not waiting already. Approving it
// publishes it again.
func (s *Store) HoldComment(ctx context.Context, id int64, reason string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var postID int64
	err = tx.QueryRow(ctx,
		`UPDATE comments SET pending_at = now(), pending_reason = $2
		 WHERE id = $1 AND pending_at IS NULL AND deleted_at IS NULL RETURNING post_id`, id, reason).Scan(&postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE posts SET comment_count = greatest(comment_count - 1, 0) WHERE id = $1`, postID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
