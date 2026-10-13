package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ErrForumNotEmpty is returned when deleting a forum that still has posts.
var ErrForumNotEmpty = errors.New("forum still has posts")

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
