package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	// ErrForumNotEmpty is returned when deleting a forum that still has
	// posts or sub-forums.
	ErrForumNotEmpty = errors.New("forum still has posts")
	// ErrInvalidParent is returned when a forum cannot go under the one
	// named: it is itself, is a sub-forum, or the forum has sub-forums of
	// its own. Forums nest one level deep.
	ErrInvalidParent = errors.New("invalid parent forum")
)

const forumColumns = `id, slug, name, description, position, parent_id, color, icon, created_at`

// inForum is the condition that post p is in the forum given by arg, or in
// one of its sub-forums.
func inForum(arg string) string {
	return `p.forum_id IN (SELECT f.id FROM forums f WHERE f.id = ` + arg + ` OR f.parent_id = ` + arg + `)`
}

// parentOf is the parent forum of post alias's forum, or null.
func parentOf(alias string) string {
	return `(SELECT f.parent_id FROM forums f WHERE f.id = ` + alias + `.forum_id)`
}

func scanForum(row pgx.Row) (*Forum, error) {
	var f Forum
	err := row.Scan(&f.ID, &f.Slug, &f.Name, &f.Description, &f.Position, &f.ParentID, &f.Color, &f.Icon, &f.CreatedAt)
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

type NewForum struct {
	Slug, Name, Description string
	Position                int
	ParentID                *int64
	Color, Icon             string
}

// checkParent makes sure forum id (0 for a new one) may go under parent.
func checkParent(ctx context.Context, tx pgx.Tx, id, parent int64) error {
	var ok bool
	err := tx.QueryRow(ctx,
		`SELECT $1::bigint <> $2::bigint
		    AND EXISTS (SELECT 1 FROM forums WHERE id = $2 AND parent_id IS NULL AND deleted_at IS NULL)
		    AND NOT EXISTS (SELECT 1 FROM forums WHERE parent_id = $1 AND deleted_at IS NULL)`, id, parent).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidParent
	}
	return nil
}

func (s *Store) CreateForum(ctx context.Context, n NewForum) (*Forum, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if n.ParentID != nil {
		if err := checkParent(ctx, tx, 0, *n.ParentID); err != nil {
			return nil, err
		}
	}
	f, err := scanForum(tx.QueryRow(ctx,
		`INSERT INTO forums (slug, name, description, position, parent_id, color, icon) VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING `+forumColumns,
		n.Slug, n.Name, n.Description, n.Position, n.ParentID, n.Color, n.Icon))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "slug"}
	}
	if err != nil {
		return nil, err
	}
	return f, tx.Commit(ctx)
}

type ForumPatch struct {
	Name        *string
	Description *string
	Position    *int
	// SetParent moves the forum; ParentID nil makes it top-level.
	SetParent bool
	ParentID  *int64
	Color     *string
	Icon      *string
}

func (s *Store) UpdateForum(ctx context.Context, id int64, p ForumPatch) (*Forum, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if p.SetParent && p.ParentID != nil {
		if err := checkParent(ctx, tx, id, *p.ParentID); err != nil {
			return nil, err
		}
	}
	f, err := scanForum(tx.QueryRow(ctx,
		`UPDATE forums SET name = COALESCE($2, name), description = COALESCE($3, description),
		        position = COALESCE($4, position), parent_id = CASE WHEN $5 THEN $6 ELSE parent_id END,
		        color = COALESCE($7, color), icon = COALESCE($8, icon)
		 WHERE id = $1 AND deleted_at IS NULL RETURNING `+forumColumns,
		id, p.Name, p.Description, p.Position, p.SetParent, p.ParentID, p.Color, p.Icon))
	if err != nil {
		return nil, err
	}
	return f, tx.Commit(ctx)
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
		`SELECT EXISTS (SELECT 1 FROM posts WHERE forum_id = $1 AND deleted_at IS NULL)
		     OR EXISTS (SELECT 1 FROM forums WHERE parent_id = $1 AND deleted_at IS NULL)`, id).Scan(&hasPosts); err != nil {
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
