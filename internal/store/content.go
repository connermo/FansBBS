package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrForumNotEmpty is returned when deleting a forum that still has posts.
var ErrForumNotEmpty = errors.New("forum still has posts")

// ErrInvalidQuote is returned when a reply quotes a comment that is not on
// the same post.
var ErrInvalidQuote = errors.New("quoted comment is not on this post")

// insertEvent appends to the change stream. It runs inside the transaction
// that makes the change, so the two cannot disagree.
const insertEvent = `INSERT INTO events (type, forum_id, post_id, comment_id) VALUES ($1, $2, $3, $4)`

// markRead records that the user has seen the post as it now stands.
const markRead = `INSERT INTO post_reads (user_id, post_id) VALUES ($1, $2)
	ON CONFLICT (user_id, post_id) DO UPDATE SET read_at = now()`

const forumColumns = `id, slug, name, description, position, created_at`

func scanForum(row pgx.Row) (*Forum, error) {
	var f Forum
	err := row.Scan(&f.ID, &f.Slug, &f.Name, &f.Description, &f.Position, &f.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (s *Store) ListForums(ctx context.Context) ([]Forum, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+forumColumns+` FROM forums WHERE deleted_at IS NULL ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	forums := []Forum{}
	for rows.Next() {
		f, err := scanForum(rows)
		if err != nil {
			return nil, err
		}
		forums = append(forums, *f)
	}
	return forums, rows.Err()
}

func (s *Store) GetForum(ctx context.Context, id int64) (*Forum, error) {
	return scanForum(s.pool.QueryRow(ctx, `SELECT `+forumColumns+` FROM forums WHERE id = $1 AND deleted_at IS NULL`, id))
}

func (s *Store) CreateForum(ctx context.Context, slug, name, description string, position int) (*Forum, error) {
	f, err := scanForum(s.pool.QueryRow(ctx,
		`INSERT INTO forums (slug, name, description, position) VALUES ($1, $2, $3, $4) RETURNING `+forumColumns,
		slug, name, description, position))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "slug"}
	}
	return f, err
}

type ForumPatch struct {
	Name        *string
	Description *string
	Position    *int
}

func (s *Store) UpdateForum(ctx context.Context, id int64, p ForumPatch) (*Forum, error) {
	return scanForum(s.pool.QueryRow(ctx,
		`UPDATE forums SET name = COALESCE($2, name), description = COALESCE($3, description),
		        position = COALESCE($4, position)
		 WHERE id = $1 AND deleted_at IS NULL RETURNING `+forumColumns,
		id, p.Name, p.Description, p.Position))
}

// DeleteForum removes an empty forum. Its slug is freed for reuse.
func (s *Store) DeleteForum(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// The lock keeps a post from being added while the forum is checked.
	var exists bool
	err = tx.QueryRow(ctx, `SELECT true FROM forums WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var hasPosts bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM posts WHERE forum_id = $1 AND deleted_at IS NULL)`, id).Scan(&hasPosts); err != nil {
		return err
	}
	if hasPosts {
		return ErrForumNotEmpty
	}
	if _, err := tx.Exec(ctx,
		`UPDATE forums SET deleted_at = now(), slug = slug || '~' || id WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// The selects below join the author and, when present, the agent token so
// that every post and comment carries who wrote it and on whose behalf.
const postSelect = `SELECT p.id, p.forum_id, p.title, p.body_md, p.comment_count, p.like_count, p.pinned, p.featured,
	p.created_at, p.updated_at, p.last_activity_at, p.kb_status,
	u.id, u.username, u.display_name, t.id, t.name
	FROM posts p JOIN users u ON u.id = p.author_id LEFT JOIN tokens t ON t.id = p.agent_token_id`

// A comment also carries the start of the comment it quotes, if any.
const commentSelect = `SELECT c.id, c.post_id, c.body_md, c.like_count, c.created_at, c.updated_at,
	u.id, u.username, u.display_name, t.id, t.name,
	q.id, COALESCE(qt.name, qu.display_name), left(q.body_md, 160), q.deleted_at IS NOT NULL
	FROM comments c JOIN users u ON u.id = c.author_id LEFT JOIN tokens t ON t.id = c.agent_token_id
	LEFT JOIN comments q ON q.id = c.quote_id
	LEFT JOIN users qu ON qu.id = q.author_id
	LEFT JOIN tokens qt ON qt.id = q.agent_token_id`

func agentRef(id *int64, name *string) (string, *AgentRef) {
	if id == nil {
		return AuthorHuman, nil
	}
	ref := &AgentRef{ID: *id}
	if name != nil {
		ref.Name = *name
	}
	return AuthorAgent, ref
}

func scanPost(row pgx.Row) (*Post, error) {
	var p Post
	var agentID *int64
	var agentName *string
	err := row.Scan(&p.ID, &p.ForumID, &p.Title, &p.Body, &p.CommentCount, &p.LikeCount, &p.Pinned, &p.Featured,
		&p.CreatedAt, &p.UpdatedAt, &p.LastActivityAt, &p.KBStatus,
		&p.Author.ID, &p.Author.Username, &p.Author.DisplayName, &agentID, &agentName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.AuthorType, p.Agent = agentRef(agentID, agentName)
	return &p, nil
}

func scanComment(row pgx.Row) (*Comment, error) {
	var c Comment
	var agentID, quoteID *int64
	var agentName, quoteAuthor, quoteExcerpt *string
	var quoteDeleted *bool
	err := row.Scan(&c.ID, &c.PostID, &c.Body, &c.LikeCount, &c.CreatedAt, &c.UpdatedAt,
		&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &agentID, &agentName,
		&quoteID, &quoteAuthor, &quoteExcerpt, &quoteDeleted)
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

func (s *Store) GetPost(ctx context.Context, id int64) (*Post, error) {
	return scanPost(s.pool.QueryRow(ctx, postSelect+` WHERE p.id = $1 AND p.deleted_at IS NULL`, id))
}

const (
	SortNewest = "newest"
	SortActive = "active"
	SortHot    = "hot"
)

// PostPosition is where a keyset-paginated list continues: after the post
// with these ordering values.
type PostPosition struct {
	Pinned   bool
	Activity time.Time // used by SortActive only
	ID       int64
}

type PostQuery struct {
	ForumID int64  // 0 for all forums
	Author  string // username; empty for everyone
	// BookmarkedBy lists that user's bookmarks, most recently added first,
	// instead of applying Sort.
	BookmarkedBy int64
	Sort         string
	// After continues SortNewest and SortActive; Offset continues SortHot and
	// bookmark lists, whose order has no stable key.
	After  *PostPosition
	Offset int
	Limit  int
}

// ListPosts returns one page of posts. Within a single forum pinned posts
// come first, whatever the sort.
func (s *Store) ListPosts(ctx context.Context, q PostQuery) ([]Post, error) {
	var sql strings.Builder
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	sql.WriteString(postSelect)
	if q.BookmarkedBy != 0 {
		sql.WriteString(" JOIN bookmarks b ON b.post_id = p.id AND b.user_id = " + arg(q.BookmarkedBy))
	}
	sql.WriteString(" WHERE p.deleted_at IS NULL")
	pin := "0::int" // a bare 0 in ORDER BY would mean "column zero"
	if q.ForumID != 0 {
		sql.WriteString(" AND p.forum_id = " + arg(q.ForumID))
		pin = "p.pinned::int"
	}
	if q.Author != "" {
		sql.WriteString(" AND lower(u.username) = lower(" + arg(q.Author) + ")")
	}

	// The keyset comparisons below treat pinned as a number, like pin.
	afterPinned := 0
	if q.After != nil && q.After.Pinned {
		afterPinned = 1
	}
	var order string
	switch {
	case q.BookmarkedBy != 0:
		order = "b.id DESC"
	case q.Sort == SortHot:
		order = pin + " DESC, p.like_count * 3 + p.comment_count DESC, p.id DESC"
	case q.Sort == SortActive:
		order = pin + " DESC, p.last_activity_at DESC, p.id DESC"
		if a := q.After; a != nil {
			fmt.Fprintf(&sql, " AND (%s, p.last_activity_at, p.id) < (%s::int, %s, %s)",
				pin, arg(afterPinned), arg(a.Activity), arg(a.ID))
		}
	default:
		order = pin + " DESC, p.id DESC"
		if a := q.After; a != nil {
			fmt.Fprintf(&sql, " AND (%s, p.id) < (%s::int, %s)", pin, arg(afterPinned), arg(a.ID))
		}
	}
	sql.WriteString(" ORDER BY " + order + " LIMIT " + arg(q.Limit))
	if q.Offset > 0 {
		sql.WriteString(" OFFSET " + arg(q.Offset))
	}

	rows, err := s.pool.Query(ctx, sql.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posts := []Post{}
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, *p)
	}
	return posts, rows.Err()
}

// claimIdempotencyKey records key for the user inside tx. If the key was
// already used it returns the ID of the resource created the first time.
func claimIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, key, kind string) (existing int64, err error) {
	tag, err := tx.Exec(ctx,
		`INSERT INTO idempotency_keys (user_id, key, kind) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		userID, key, kind)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 1 {
		return 0, nil
	}
	var gotKind string
	var resourceID *int64
	if err := tx.QueryRow(ctx,
		`SELECT kind, resource_id FROM idempotency_keys WHERE user_id = $1 AND key = $2`,
		userID, key).Scan(&gotKind, &resourceID); err != nil {
		return 0, err
	}
	if gotKind != kind || resourceID == nil {
		return 0, ErrIdempotencyMismatch
	}
	return *resourceID, nil
}

func fulfilIdempotencyKey(ctx context.Context, tx pgx.Tx, userID int64, key string, resourceID int64) error {
	_, err := tx.Exec(ctx,
		`UPDATE idempotency_keys SET resource_id = $3 WHERE user_id = $1 AND key = $2`,
		userID, key, resourceID)
	return err
}

type NewPost struct {
	ForumID      int64
	AuthorID     int64
	AgentTokenID *int64
	Title        string
	Body         string
	// IdempotencyKey, when set, makes a repeated call return the post that
	// the first call created instead of creating another.
	IdempotencyKey string
}

func (s *Store) CreatePost(ctx context.Context, np NewPost) (*Post, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if np.IdempotencyKey != "" {
		existing, err := claimIdempotencyKey(ctx, tx, np.AuthorID, np.IdempotencyKey, "post")
		if err != nil {
			return nil, err
		}
		if existing != 0 {
			p, err := s.GetPost(ctx, existing)
			if errors.Is(err, ErrNotFound) {
				// The original is gone; the key cannot create a replacement.
				return nil, ErrIdempotencyMismatch
			}
			return p, err
		}
	}

	var forumExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forums WHERE id = $1 AND deleted_at IS NULL)`, np.ForumID).Scan(&forumExists); err != nil {
		return nil, err
	}
	if !forumExists {
		return nil, fmt.Errorf("forum: %w", ErrNotFound)
	}

	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO posts (forum_id, author_id, agent_token_id, title, body_md)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		np.ForumID, np.AuthorID, np.AgentTokenID, np.Title, np.Body).Scan(&id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, enqueueKBJob, id); err != nil {
		return nil, err
	}
	// Authors have read what they wrote. What their agent wrote, they have
	// not seen yet.
	if np.AgentTokenID == nil {
		if _, err := tx.Exec(ctx, markRead, np.AuthorID, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, insertEvent, "post.created", np.ForumID, id, nil); err != nil {
		return nil, err
	}
	if np.IdempotencyKey != "" {
		if err := fulfilIdempotencyKey(ctx, tx, np.AuthorID, np.IdempotencyKey, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetPost(ctx, id)
}

type PostPatch struct {
	Title *string
	Body  *string
}

func (s *Store) UpdatePost(ctx context.Context, id int64, p PostPatch) (*Post, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var forumID int64
	err = tx.QueryRow(ctx,
		`UPDATE posts SET title = COALESCE($2, title), body_md = COALESCE($3, body_md),
		        updated_at = now(), kb_status = 'pending'
		 WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id`, id, p.Title, p.Body).Scan(&forumID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, enqueueKBJob, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, insertEvent, "post.updated", forumID, id, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetPost(ctx, id)
}

// PostModeration is what moderators change about a post. None of it alters
// the content, so the post is neither marked as edited nor re-indexed.
type PostModeration struct {
	Pinned   *bool
	Featured *bool
	ForumID  *int64
}

func (s *Store) ModeratePost(ctx context.Context, id int64, m PostModeration) (*Post, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if m.ForumID != nil {
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM forums WHERE id = $1 AND deleted_at IS NULL)`, *m.ForumID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("forum: %w", ErrNotFound)
		}
	}
	var forumID int64
	err = tx.QueryRow(ctx,
		`UPDATE posts SET pinned = COALESCE($2, pinned), featured = COALESCE($3, featured),
		        forum_id = COALESCE($4, forum_id)
		 WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id`, id, m.Pinned, m.Featured, m.ForumID).Scan(&forumID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, insertEvent, "post.updated", forumID, id, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetPost(ctx, id)
}

// DeletePost soft-deletes the post and removes it from the knowledge base in
// the same transaction, so it stops being retrievable at once.
func (s *Store) DeletePost(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var forumID int64
	err = tx.QueryRow(ctx,
		`UPDATE posts SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id`, id).Scan(&forumID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, insertEvent, "post.deleted", forumID, id, nil); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM kb_chunks WHERE post_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM kb_jobs WHERE post_id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) GetComment(ctx context.Context, id int64) (*Comment, error) {
	return scanComment(s.pool.QueryRow(ctx, commentSelect+`
		JOIN posts p ON p.id = c.post_id
		WHERE c.id = $1 AND c.deleted_at IS NULL AND p.deleted_at IS NULL`, id))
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
	tag, err := s.pool.Exec(ctx,
		`UPDATE comments SET body_md = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id, body)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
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
	err = tx.QueryRow(ctx,
		`UPDATE comments SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING post_id`, id).
		Scan(&postID)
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
	return tx.Commit(ctx)
}
