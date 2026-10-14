package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// What someone may do in a forum, each level including those before it.
const (
	AccessNone = iota
	AccessRead
	AccessReply
	AccessPost
	AccessModerate
)

// AccessNames are the API's names for the access levels, by level.
var AccessNames = []string{"none", "read", "reply", "post", "moderate"}

// readable is the condition that post p's forum is open to the viewer given
// by arg: 0 for someone not signed in. The forums are worked out once per
// query, into an array, so that the planner still walks an index for the
// posts instead of joining against a function it cannot estimate.
func readable(viewer string) string {
	return `p.forum_id = ANY(ARRAY(SELECT forum_id FROM forum_access(` + viewer + `::bigint) WHERE rank >= 1))`
}

// ForumAccess returns what the viewer may do in the forum: one of the
// Access levels, AccessNone for a forum that does not exist.
func (s *Store) ForumAccess(ctx context.Context, viewer, forumID int64) (int, error) {
	var rank int
	err := s.pool.QueryRow(ctx, `SELECT COALESCE((SELECT rank FROM forum_access($1) WHERE forum_id = $2), 0)`, viewer, forumID).Scan(&rank)
	return rank, err
}

// ReadableForums returns the forums the viewer may read.
func (s *Store) ReadableForums(ctx context.Context, viewer int64) (map[int64]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT forum_id FROM forum_access($1) WHERE rank >= 1`, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	forums := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		forums[id] = true
	}
	return forums, rows.Err()
}

type Group struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MemberCount int    `json:"member_count"`
	Messageable bool   `json:"messageable" doc:"Anyone may send the group a private message; otherwise only its members and staff."`
}

const groupSelect = `SELECT g.id, g.name, g.description, (SELECT count(*) FROM group_members m WHERE m.group_id = g.id), g.messageable FROM groups g`

func scanGroup(row pgx.Row) (*Group, error) {
	var g Group
	err := row.Scan(&g.ID, &g.Name, &g.Description, &g.MemberCount, &g.Messageable)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// ListGroups returns every group by name, or with member set those the user
// is in.
func (s *Store) ListGroups(ctx context.Context, member int64) ([]Group, error) {
	rows, err := s.pool.Query(ctx, groupSelect+`
		WHERE $1::bigint = 0 OR g.id IN (SELECT group_id FROM group_members WHERE user_id = $1)
		ORDER BY lower(g.name)`, member)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, *g)
	}
	return groups, rows.Err()
}

func (s *Store) GetGroup(ctx context.Context, id int64) (*Group, error) {
	return scanGroup(s.pool.QueryRow(ctx, groupSelect+` WHERE g.id = $1`, id))
}

func (s *Store) CreateGroup(ctx context.Context, name, description string, messageable bool) (*Group, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO groups (name, description, messageable) VALUES ($1, $2, $3) RETURNING id`,
		name, description, messageable).Scan(&id)
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "name"}
	}
	if err != nil {
		return nil, err
	}
	return s.GetGroup(ctx, id)
}

func (s *Store) UpdateGroup(ctx context.Context, id int64, name, description *string, messageable *bool) (*Group, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE groups SET name = COALESCE($2, name), description = COALESCE($3, description),
		        messageable = COALESCE($4, messageable) WHERE id = $1`, id, name, description, messageable)
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "name"}
	}
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetGroup(ctx, id)
}

// DeleteGroup removes the group, its members, and what forums gave it.
func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM groups WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GroupMembers returns the group's members in the order they joined.
func (s *Store) GroupMembers(ctx context.Context, groupID int64) ([]Author, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, u.display_name, u.avatar_url FROM group_members m JOIN users u ON u.id = m.user_id
		 WHERE m.group_id = $1 ORDER BY m.created_at, u.id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []Author{}
	for rows.Next() {
		var a Author
		if err := rows.Scan(&a.ID, &a.Username, &a.DisplayName, &a.AvatarURL); err != nil {
			return nil, err
		}
		members = append(members, a)
	}
	return members, rows.Err()
}

func (s *Store) IsGroupMember(ctx context.Context, groupID, userID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM group_members WHERE group_id = $1 AND user_id = $2)`, groupID, userID).Scan(&ok)
	return ok, err
}

// SetGroupMember adds the user to the group or takes them out. Either is
// fine to repeat.
func (s *Store) SetGroupMember(ctx context.Context, groupID int64, username string, in bool) error {
	if _, err := s.GetGroup(ctx, groupID); err != nil {
		return err
	}
	var userID int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(username) = lower($1)`, username).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnknownUser
	}
	if err != nil {
		return err
	}
	if in {
		_, err = s.pool.Exec(ctx, `INSERT INTO group_members (group_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, groupID, userID)
	} else {
		_, err = s.pool.Exec(ctx, `DELETE FROM group_members WHERE group_id = $1 AND user_id = $2`, groupID, userID)
	}
	return err
}

// GroupAccess is what a forum gives one group.
type GroupAccess struct {
	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name" readOnly:"true"`
	Level     string `json:"level" enum:"read,reply,post"`
}

// SetForumAccess replaces who may do what in the forum. Each group is to
// be given once.
func (s *Store) SetForumAccess(ctx context.Context, forumID int64, everyone string, groups []GroupAccess) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE forums SET everyone_access = $2 WHERE id = $1 AND deleted_at IS NULL`, forumID, everyone)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM forum_group_access WHERE forum_id = $1`, forumID); err != nil {
		return err
	}
	for _, g := range groups {
		if _, err := tx.Exec(ctx, `INSERT INTO forum_group_access (forum_id, group_id, level) VALUES ($1, $2, $3)`,
			forumID, g.GroupID, g.Level); err != nil {
			if isForeignKeyViolation(err) {
				return ErrUnknownGroup
			}
			return err
		}
	}
	return tx.Commit(ctx)
}

// ErrUnknownGroup is returned when a group given does not exist.
var ErrUnknownGroup = errors.New("unknown group")
