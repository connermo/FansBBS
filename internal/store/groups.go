package store

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// readable is the condition that post p's forum is open to the viewer given
// by arg: 0 for someone not signed in. The forums are worked out once per
// query, into an array, so that the planner still walks an index for the
// posts instead of joining against a function it cannot estimate.
func readable(viewer string) string {
	return `p.forum_id = ANY(ARRAY(SELECT forum_id FROM forum_permits(` + viewer + `::bigint) WHERE view))`
}

// ForumAccess returns what the viewer may do in the forum; nothing for a
// forum that does not exist.
func (s *Store) ForumAccess(ctx context.Context, viewer, forumID int64) (ForumViewer, error) {
	var v ForumViewer
	err := s.pool.QueryRow(ctx, `SELECT view, reply, post, upload, moderate FROM forum_permits($1) WHERE forum_id = $2`, viewer, forumID).
		Scan(&v.View, &v.Reply, &v.Post, &v.Upload, &v.Moderator)
	if errors.Is(err, pgx.ErrNoRows) {
		return ForumViewer{}, nil
	}
	return v, err
}

// ReadableForums returns the forums the viewer may view.
func (s *Store) ReadableForums(ctx context.Context, viewer int64) (map[int64]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT forum_id FROM forum_permits($1) WHERE view`, viewer)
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

// Forum actions that can be given, in the order they are shown.
var ForumActions = []string{"view", "reply", "post", "upload"}

// ForumPermissions say who may do each action in a forum. Each is a list
// of subjects: "everyone", "users" (signed in), "trust:N" (trust level N
// or above) or "group:ID".
type ForumPermissions struct {
	View   []string `json:"view" doc:"Who may see the forum and read its posts."`
	Reply  []string `json:"reply" doc:"Who may reply to posts."`
	Post   []string `json:"post" doc:"Who may publish posts."`
	Upload []string `json:"upload" doc:"Who may attach files and images of their own to what they write here."`
}

func (p *ForumPermissions) list(action string) *[]string {
	switch action {
	case "view":
		return &p.View
	case "reply":
		return &p.Reply
	case "post":
		return &p.Post
	default:
		return &p.Upload
	}
}

// DefaultForumPermissions are those of a new forum: anyone views it, and
// those signed in do everything else.
func DefaultForumPermissions() ForumPermissions {
	return ForumPermissions{View: []string{"everyone"}, Reply: []string{"users"}, Post: []string{"users"}, Upload: []string{"users"}}
}

// ErrBadSubject is returned for a subject that is none of those described
// at ForumPermissions.
var ErrBadSubject = errors.New("bad subject")

type subject struct {
	kind  string
	trust *int
	group *int64
}

func parseSubject(s string) (subject, error) {
	switch {
	case s == "everyone" || s == "users":
		return subject{kind: s}, nil
	case strings.HasPrefix(s, "trust:"):
		n, err := strconv.Atoi(strings.TrimPrefix(s, "trust:"))
		if err != nil || n < 0 || n > 4 {
			return subject{}, ErrBadSubject
		}
		return subject{kind: "trust", trust: &n}, nil
	case strings.HasPrefix(s, "group:"):
		n, err := strconv.ParseInt(strings.TrimPrefix(s, "group:"), 10, 64)
		if err != nil || n < 1 {
			return subject{}, ErrBadSubject
		}
		return subject{kind: "group", group: &n}, nil
	}
	return subject{}, ErrBadSubject
}

func (sub subject) String() string {
	switch sub.kind {
	case "trust":
		return "trust:" + strconv.Itoa(*sub.trust)
	case "group":
		return "group:" + strconv.FormatInt(*sub.group, 10)
	}
	return sub.kind
}

// setPermissions replaces who may do what in the forum.
func setPermissions(ctx context.Context, tx pgx.Tx, forumID int64, perms ForumPermissions) error {
	if _, err := tx.Exec(ctx, `DELETE FROM forum_permissions WHERE forum_id = $1`, forumID); err != nil {
		return err
	}
	for _, action := range ForumActions {
		for _, raw := range *perms.list(action) {
			sub, err := parseSubject(raw)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO forum_permissions (forum_id, action, subject, trust_level, group_id) VALUES ($1, $2, $3, $4, $5)
				 ON CONFLICT DO NOTHING`, forumID, action, sub.kind, sub.trust, sub.group); err != nil {
				if isForeignKeyViolation(err) {
					return ErrUnknownGroup
				}
				return err
			}
		}
	}
	return nil
}

// SetForumPermissions replaces who may do what in the forum.
func (s *Store) SetForumPermissions(ctx context.Context, forumID int64, perms ForumPermissions) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forums WHERE id = $1 AND deleted_at IS NULL)`, forumID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if err := setPermissions(ctx, tx, forumID, perms); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ErrUnknownGroup is returned when a group given does not exist.
var ErrUnknownGroup = errors.New("unknown group")
