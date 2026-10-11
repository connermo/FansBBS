package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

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
	rows, err := s.pool.Query(ctx, `SELECT `+forumColumns+` FROM forums ORDER BY position, id`)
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
	return scanForum(s.pool.QueryRow(ctx, `SELECT `+forumColumns+` FROM forums WHERE id = $1`, id))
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
		 WHERE id = $1 RETURNING `+forumColumns,
		id, p.Name, p.Description, p.Position))
}

// The selects below join the author and, when present, the agent token so
// that every post and comment carries who wrote it and on whose behalf.
const postSelect = `SELECT p.id, p.forum_id, p.title, p.body_md, p.comment_count, p.created_at, p.updated_at, p.kb_status,
	u.id, u.username, u.display_name, t.id, t.name
	FROM posts p JOIN users u ON u.id = p.author_id LEFT JOIN tokens t ON t.id = p.agent_token_id`

const commentSelect = `SELECT c.id, c.post_id, c.body_md, c.created_at, c.updated_at,
	u.id, u.username, u.display_name, t.id, t.name
	FROM comments c JOIN users u ON u.id = c.author_id LEFT JOIN tokens t ON t.id = c.agent_token_id`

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
	err := row.Scan(&p.ID, &p.ForumID, &p.Title, &p.Body, &p.CommentCount, &p.CreatedAt, &p.UpdatedAt, &p.KBStatus,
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
	var agentID *int64
	var agentName *string
	err := row.Scan(&c.ID, &c.PostID, &c.Body, &c.CreatedAt, &c.UpdatedAt,
		&c.Author.ID, &c.Author.Username, &c.Author.DisplayName, &agentID, &agentName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.AuthorType, c.Agent = agentRef(agentID, agentName)
	return &c, nil
}

func (s *Store) GetPost(ctx context.Context, id int64) (*Post, error) {
	return scanPost(s.pool.QueryRow(ctx, postSelect+` WHERE p.id = $1 AND p.deleted_at IS NULL`, id))
}

// ListPosts returns up to limit posts, newest first, with IDs below before
// (0 means from the newest). forumID 0 lists across all forums.
func (s *Store) ListPosts(ctx context.Context, forumID, before int64, limit int) ([]Post, error) {
	rows, err := s.pool.Query(ctx, postSelect+`
		WHERE p.deleted_at IS NULL
		  AND ($1::bigint = 0 OR p.forum_id = $1)
		  AND ($2::bigint = 0 OR p.id < $2)
		ORDER BY p.id DESC LIMIT $3`, forumID, before, limit)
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
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forums WHERE id = $1)`, np.ForumID).Scan(&forumExists); err != nil {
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

	tag, err := tx.Exec(ctx,
		`UPDATE posts SET title = COALESCE($2, title), body_md = COALESCE($3, body_md),
		        updated_at = now(), kb_status = 'pending'
		 WHERE id = $1 AND deleted_at IS NULL`, id, p.Title, p.Body)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	if _, err := tx.Exec(ctx, enqueueKBJob, id); err != nil {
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

	tag, err := tx.Exec(ctx, `UPDATE posts SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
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
	PostID         int64
	AuthorID       int64
	AgentTokenID   *int64
	Body           string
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

	tag, err := tx.Exec(ctx,
		`UPDATE posts SET comment_count = comment_count + 1, last_activity_at = now()
		 WHERE id = $1 AND deleted_at IS NULL`, nc.PostID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, fmt.Errorf("post: %w", ErrNotFound)
	}

	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO comments (post_id, author_id, agent_token_id, body_md)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		nc.PostID, nc.AuthorID, nc.AgentTokenID, nc.Body).Scan(&id); err != nil {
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
	if _, err := tx.Exec(ctx, `UPDATE posts SET comment_count = comment_count - 1 WHERE id = $1`, postID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
