package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *Store) ListTodoLabels(ctx context.Context, viewer int64) ([]Tag, []TagGroup, error) {
	rows, err := s.pool.Query(ctx, `SELECT l.id,l.name,l.description,l.group_id,
 (SELECT count(*) FROM todo_tags tt JOIN forum_todos t ON t.id=tt.todo_id WHERE tt.tag_id=l.id AND `+todoVisible+`)
 FROM todo_labels l ORDER BY lower(l.name)`, viewer)
	if err != nil {
		return nil, nil, err
	}
	labels := []Tag{}
	for rows.Next() {
		var v Tag
		if err := rows.Scan(&v.ID, &v.Name, &v.Description, &v.GroupID, &v.TodoCount); err != nil {
			rows.Close()
			return nil, nil, err
		}
		labels = append(labels, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT id,name,one_per_post FROM todo_label_groups ORDER BY lower(name)`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	groups := []TagGroup{}
	for rows.Next() {
		var g TagGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.OnePerPost); err != nil {
			return nil, nil, err
		}
		groups = append(groups, g)
	}
	return labels, groups, rows.Err()
}
func scanTodoLabel(row pgx.Row) (*Tag, error) {
	var t Tag
	err := row.Scan(&t.ID, &t.Name, &t.Description, &t.GroupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if constraint, ok := uniqueViolation(err); ok && constraint == "todo_labels_name_key" {
		return nil, &ConflictError{Field: "name"}
	}
	if isForeignKeyViolation(err) {
		return nil, fmt.Errorf("tag group: %w", ErrNotFound)
	}
	return &t, err
}

func (s *Store) CreateTodoLabel(ctx context.Context, name, description string, groupID *int64) (*Tag, error) {
	return scanTodoLabel(s.pool.QueryRow(ctx,
		`INSERT INTO todo_labels (name, description, group_id) VALUES ($1, $2, $3) RETURNING id, name, description, group_id`,
		name, description, groupID))
}

func (s *Store) UpdateTodoLabel(ctx context.Context, id int64, p TagPatch) (*Tag, error) {
	return scanTodoLabel(s.pool.QueryRow(ctx,
		`UPDATE todo_labels SET name = COALESCE($2, name), description = COALESCE($3, description),
		        group_id = CASE WHEN $4 THEN $5 ELSE group_id END
		 WHERE id = $1 RETURNING id, name, description, group_id`, id, p.Name, p.Description, p.SetGroup, p.GroupID))
}

// DeleteTodoLabel removes the label from the catalogue and every task.
func (s *Store) DeleteTodoLabel(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM todo_labels WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func scanTodoLabelGroup(row pgx.Row) (*TagGroup, error) {
	var g TagGroup
	err := row.Scan(&g.ID, &g.Name, &g.OnePerPost)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "name"}
	}
	return &g, err
}

func (s *Store) CreateTodoLabelGroup(ctx context.Context, name string, onePerPost bool) (*TagGroup, error) {
	return scanTodoLabelGroup(s.pool.QueryRow(ctx,
		`INSERT INTO todo_label_groups (name, one_per_post) VALUES ($1, $2) RETURNING id, name, one_per_post`, name, onePerPost))
}

func (s *Store) UpdateTodoLabelGroup(ctx context.Context, id int64, name *string, onePerPost *bool) (*TagGroup, error) {
	return scanTodoLabelGroup(s.pool.QueryRow(ctx,
		`UPDATE todo_label_groups SET name = COALESCE($2, name), one_per_post = COALESCE($3, one_per_post)
		 WHERE id = $1 RETURNING id, name, one_per_post`, id, name, onePerPost))
}

// DeleteTodoLabelGroup removes the group and keeps its labels ungrouped.
func (s *Store) DeleteTodoLabelGroup(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM todo_label_groups WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
