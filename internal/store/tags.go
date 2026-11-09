package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// MaxPostTags bounds how many tags one post carries.
const MaxPostTags = 5

// TagError reports a tag that cannot be put on a post.
type TagError struct {
	Name   string
	Reason string // "unknown" or "one_per_group"
	Group  string
}

func (e *TagError) Error() string {
	if e.Reason == "one_per_group" {
		return fmt.Sprintf("only one tag of group %q per post", e.Group)
	}
	return fmt.Sprintf("no tag named %q", e.Name)
}

type Tag struct {
	TodoCount   int    `json:"todo_count,omitempty"`
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	GroupID     *int64 `json:"group_id,omitempty"`
	PostCount   int    `json:"post_count" doc:"Listed posts carrying the tag."`
}

type TagGroup struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	OnePerPost bool   `json:"one_per_post" doc:"A post may carry only one tag of the group."`
}

// postTags is the expression for the names of the tags on post p.
const postTags = `ARRAY(SELECT tg.name FROM post_tags pt JOIN tags tg ON tg.id = pt.tag_id WHERE pt.post_id = p.id ORDER BY lower(tg.name))`

// hasTag is the condition that post p carries the tag named by the argument.
func hasTag(arg string) string {
	return `EXISTS (SELECT 1 FROM post_tags pt JOIN tags tg ON tg.id = pt.tag_id WHERE pt.post_id = p.id AND lower(tg.name) = lower(` + arg + `))`
}

// ListTags returns every tag and group. Posts are counted in the forums the
// viewer may read.
func (s *Store) ListTags(ctx context.Context, viewer int64) ([]Tag, []TagGroup, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT tg.id, tg.name, tg.description, tg.group_id,
		        (SELECT count(*) FROM post_tags pt JOIN posts p ON p.id = pt.post_id
		         WHERE pt.tag_id = tg.id AND `+Listed+` AND `+readable("$1")+`)
		 FROM tags tg ORDER BY lower(tg.name)`, viewer)
	if err != nil {
		return nil, nil, err
	}
	tags := []Tag{}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.GroupID, &t.PostCount); err != nil {
			rows.Close()
			return nil, nil, err
		}
		tags = append(tags, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT id, name, one_per_post FROM tag_groups ORDER BY lower(name)`)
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
	return tags, groups, rows.Err()
}

func scanTag(row pgx.Row) (*Tag, error) {
	var t Tag
	err := row.Scan(&t.ID, &t.Name, &t.Description, &t.GroupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if constraint, ok := uniqueViolation(err); ok && constraint == "tags_name_key" {
		return nil, &ConflictError{Field: "name"}
	}
	if isForeignKeyViolation(err) {
		return nil, fmt.Errorf("tag group: %w", ErrNotFound)
	}
	return &t, err
}

func (s *Store) CreateTag(ctx context.Context, name, description string, groupID *int64) (*Tag, error) {
	return scanTag(s.pool.QueryRow(ctx,
		`INSERT INTO tags (name, description, group_id) VALUES ($1, $2, $3) RETURNING id, name, description, group_id`,
		name, description, groupID))
}

// TagPatch changes what is set. SetGroup with GroupID nil takes the tag out
// of its group.
type TagPatch struct {
	Name, Description *string
	SetGroup          bool
	GroupID           *int64
}

func (s *Store) UpdateTag(ctx context.Context, id int64, p TagPatch) (*Tag, error) {
	return scanTag(s.pool.QueryRow(ctx,
		`UPDATE tags SET name = COALESCE($2, name), description = COALESCE($3, description),
		        group_id = CASE WHEN $4 THEN $5 ELSE group_id END
		 WHERE id = $1 RETURNING id, name, description, group_id`, id, p.Name, p.Description, p.SetGroup, p.GroupID))
}

// DeleteTag removes the tag, and with it from every post.
func (s *Store) DeleteTag(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM tags WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func scanTagGroup(row pgx.Row) (*TagGroup, error) {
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

func (s *Store) CreateTagGroup(ctx context.Context, name string, onePerPost bool) (*TagGroup, error) {
	return scanTagGroup(s.pool.QueryRow(ctx,
		`INSERT INTO tag_groups (name, one_per_post) VALUES ($1, $2) RETURNING id, name, one_per_post`, name, onePerPost))
}

func (s *Store) UpdateTagGroup(ctx context.Context, id int64, name *string, onePerPost *bool) (*TagGroup, error) {
	return scanTagGroup(s.pool.QueryRow(ctx,
		`UPDATE tag_groups SET name = COALESCE($2, name), one_per_post = COALESCE($3, one_per_post)
		 WHERE id = $1 RETURNING id, name, one_per_post`, id, name, onePerPost))
}

// DeleteTagGroup removes the group; its tags stay, ungrouped.
func (s *Store) DeleteTagGroup(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM tag_groups WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// setPostTags replaces the post's tags with the named ones, which must
// exist, and of a one-per-post group at most one each.
func setPostTags(ctx context.Context, tx pgx.Tx, postID int64, names []string) error {
	return setContentTags(ctx, tx, postID, names, "post_tags", "post_id")
}

// table and key are internal constants, never user input.
func setContentTags(ctx context.Context, tx pgx.Tx, contentID int64, names []string, table, key string) error {
	catalogue, groupTable := "tags", "tag_groups"
	if table == "todo_tags" {
		catalogue, groupTable = "todo_labels", "todo_label_groups"
	}
	ids := make([]int64, 0, len(names))
	groups := map[int64]string{}
	for _, name := range names {
		var id int64
		var groupID *int64
		var groupName *string
		var one *bool
		err := tx.QueryRow(ctx,
			`SELECT t.id, t.group_id, g.name, g.one_per_post FROM `+catalogue+` t LEFT JOIN `+groupTable+` g ON g.id = t.group_id
			 WHERE lower(t.name) = lower($1)`, strings.TrimSpace(name)).Scan(&id, &groupID, &groupName, &one)
		if errors.Is(err, pgx.ErrNoRows) {
			return &TagError{Name: name, Reason: "unknown"}
		}
		if err != nil {
			return err
		}
		if groupID != nil && *one {
			if _, taken := groups[*groupID]; taken {
				return &TagError{Name: name, Reason: "one_per_group", Group: *groupName}
			}
			groups[*groupID] = name
		}
		ids = append(ids, id)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE `+key+` = $1`, contentID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO `+table+` (`+key+`, tag_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, contentID, ids)
	return err
}
