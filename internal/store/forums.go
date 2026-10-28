package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"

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
	// ErrUnknownForumGroup is returned when a forum is put in a group that
	// does not exist.
	ErrUnknownForumGroup = errors.New("unknown forum group")
	// ErrUnknownUser is returned when a username given does not belong to
	// anyone.
	ErrUnknownUser = errors.New("unknown user")
)

const forumColumns = `id, slug, name, description, position, parent_id, group_id, color, icon, kb_excluded, agent_posts, created_at`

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
	return scanForumWith(row)
}

// scanForumWith scans a row of forumColumns followed by extra columns.
func scanForumWith(row pgx.Row, extra ...any) (*Forum, error) {
	f := Forum{Moderators: []Author{}, Permissions: ForumPermissions{View: []string{}, Reply: []string{}, Post: []string{}, Upload: []string{}}}
	err := row.Scan(append([]any{&f.ID, &f.Slug, &f.Name, &f.Description, &f.Position, &f.ParentID, &f.GroupID, &f.Color, &f.Icon,
		&f.KBExcluded, &f.AgentPosts, &f.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f.URL = ForumPath(f.ID)
	return &f, nil
}

// ForumPath and PostPath are where a forum and a post are on the site.
func ForumPath(id int64) string { return "/f/" + strconv.FormatInt(id, 10) }

func PostPath(forumID, id int64) string {
	return ForumPath(forumID) + "/p/" + strconv.FormatInt(id, 10)
}

// ListForums returns the forums the viewer (0 for someone not signed in)
// may read, with what they may do in each.
func (s *Store) ListForums(ctx context.Context, viewer int64) ([]Forum, error) {
	return s.listForums(ctx, viewer, 0)
}

// GetForum returns the forum if the viewer may read it.
func (s *Store) GetForum(ctx context.Context, id, viewer int64) (*Forum, error) {
	forums, err := s.listForums(ctx, viewer, id)
	if err != nil {
		return nil, err
	}
	if len(forums) == 0 {
		return nil, ErrNotFound
	}
	return &forums[0], nil
}

func (s *Store) listForums(ctx context.Context, viewer, id int64) ([]Forum, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+forumColumns+`, a.view, a.reply, a.post, a.upload, a.moderate
		FROM forums f JOIN forum_permits($1) a ON a.forum_id = f.id
		WHERE f.deleted_at IS NULL AND a.view AND ($2::bigint = 0 OR f.id = $2) ORDER BY position, id`, viewer, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	forums := []Forum{}
	for rows.Next() {
		var v ForumViewer
		f, err := scanForumWith(rows, &v.View, &v.Reply, &v.Post, &v.Upload, &v.Moderator)
		if err != nil {
			return nil, err
		}
		f.Viewer = v
		forums = append(forums, *f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillPermissions(ctx, forums); err != nil {
		return nil, err
	}
	return forums, s.fillModerators(ctx, forums)
}

// fillPermissions adds who may do what in each forum.
func (s *Store) fillPermissions(ctx context.Context, forums []Forum) error {
	ids := make([]int64, len(forums))
	at := make(map[int64]int, len(forums))
	for i, f := range forums {
		ids[i] = f.ID
		at[f.ID] = i
	}
	rows, err := s.pool.Query(ctx,
		`SELECT forum_id, action, subject, trust_level, group_id FROM forum_permissions WHERE forum_id = ANY($1)
		 ORDER BY array_position(ARRAY['everyone', 'users', 'trust', 'group'], subject), trust_level, group_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var forumID int64
		var action string
		var sub subject
		if err := rows.Scan(&forumID, &action, &sub.kind, &sub.trust, &sub.group); err != nil {
			return err
		}
		list := forums[at[forumID]].Permissions.list(action)
		*list = append(*list, sub.String())
	}
	return rows.Err()
}

// fillModerators adds each forum's named moderators, in the order they were
// named.
func (s *Store) fillModerators(ctx context.Context, forums []Forum) error {
	ids := make([]int64, len(forums))
	at := make(map[int64]int, len(forums))
	for i, f := range forums {
		ids[i] = f.ID
		at[f.ID] = i
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.forum_id, u.id, u.username, u.display_name, u.avatar_url
		 FROM forum_moderators m JOIN users u ON u.id = m.user_id
		 WHERE m.forum_id = ANY($1) ORDER BY m.created_at, u.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var forumID int64
		var a Author
		if err := rows.Scan(&forumID, &a.ID, &a.Username, &a.DisplayName, &a.AvatarURL); err != nil {
			return err
		}
		f := &forums[at[forumID]]
		f.Moderators = append(f.Moderators, a)
	}
	return rows.Err()
}

// SetForumModerators names the forum's moderators, replacing those named
// before.
func (s *Store) SetForumModerators(ctx context.Context, forumID int64, usernames []string) error {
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
		return fmt.Errorf("forum: %w", ErrNotFound)
	}
	var ids []int64
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(array_agg(id), '{}') FROM users WHERE lower(username) = ANY(SELECT lower(n) FROM unnest($1::text[]) n)`,
		usernames).Scan(&ids); err != nil {
		return err
	}
	if len(ids) != len(usernames) {
		return ErrUnknownUser
	}
	if _, err := tx.Exec(ctx, `DELETE FROM forum_moderators WHERE forum_id = $1 AND user_id <> ALL($2)`, forumID, ids); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO forum_moderators (forum_id, user_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, forumID, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// moderatedBy is the set of forums the user given by arg is named to
// moderate: those named for, and their sub-forums.
func moderatedBy(arg string) string {
	return `(SELECT f.id FROM forums f JOIN forum_moderators m ON m.forum_id = f.id OR m.forum_id = f.parent_id WHERE m.user_id = ` + arg + `)`
}

// ModeratedForums returns the forums the user is named to moderate,
// sub-forums included. Their role is not considered.
func (s *Store) ModeratedForums(ctx context.Context, userID int64) ([]int64, error) {
	var ids []int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(array_agg(DISTINCT id), '{}') FROM `+moderatedBy("$1")+` x`, userID).Scan(&ids)
	return ids, err
}

// ModeratesForum reports whether the user is named to moderate the forum or
// the forum it sits under.
func (s *Store) ModeratesForum(ctx context.Context, userID, forumID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT $2::bigint IN `+moderatedBy("$1"), userID, forumID).Scan(&ok)
	return ok, err
}

type NewForum struct {
	Slug, Name, Description string
	Position                int
	ParentID                *int64
	GroupID                 *int64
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
		`INSERT INTO forums (slug, name, description, position, parent_id, group_id, color, icon) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING `+forumColumns,
		n.Slug, n.Name, n.Description, n.Position, n.ParentID, n.GroupID, n.Color, n.Icon))
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "slug"}
	}
	if isForeignKeyViolation(err) {
		return nil, ErrUnknownForumGroup
	}
	if err != nil {
		return nil, err
	}
	if err := setPermissions(ctx, tx, f.ID, DefaultForumPermissions()); err != nil {
		return nil, err
	}
	f.Permissions = DefaultForumPermissions()
	return f, tx.Commit(ctx)
}

type ForumPatch struct {
	Name        *string
	Description *string
	Position    *int
	// SetParent moves the forum; ParentID nil makes it top-level.
	SetParent bool
	ParentID  *int64
	// SetGroup moves the forum to a group; GroupID nil takes it out.
	SetGroup bool
	GroupID  *int64
	Color    *string
	Icon     *string
	// KBExcluded leaves the forum's posts out of the knowledge base.
	KBExcluded *bool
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
		        color = COALESCE($7, color), icon = COALESCE($8, icon), group_id = CASE WHEN $9 THEN $10 ELSE group_id END,
		        kb_excluded = COALESCE($11, kb_excluded)
		 WHERE id = $1 AND deleted_at IS NULL RETURNING `+forumColumns,
		id, p.Name, p.Description, p.Position, p.SetParent, p.ParentID, p.Color, p.Icon, p.SetGroup, p.GroupID, p.KBExcluded))
	if isForeignKeyViolation(err) {
		return nil, ErrUnknownForumGroup
	}
	if err != nil {
		return nil, err
	}
	return f, tx.Commit(ctx)
}

// SetForumAgentPosts sets whether agents may write in the forum.
func (s *Store) SetForumAgentPosts(ctx context.Context, id int64, policy string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE forums SET agent_posts = $2 WHERE id = $1 AND deleted_at IS NULL`, id, policy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ForumAgentPosts is whether agents may write in the forum: off, review or on.
func (s *Store) ForumAgentPosts(ctx context.Context, id int64) (string, error) {
	var policy string
	err := s.pool.QueryRow(ctx, `SELECT agent_posts FROM forums WHERE id = $1`, id).Scan(&policy)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return policy, err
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

// ForumGroup gathers forums under a heading of their own in the forum list.
type ForumGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position" doc:"Groups are listed in ascending position, after the forums in none."`
}

func scanForumGroup(row pgx.Row) (*ForumGroup, error) {
	var g ForumGroup
	err := row.Scan(&g.ID, &g.Name, &g.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "name"}
	}
	return &g, err
}

// ListForumGroups returns every group in its order.
func (s *Store) ListForumGroups(ctx context.Context) ([]ForumGroup, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, position FROM forum_groups ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []ForumGroup{}
	for rows.Next() {
		g, err := scanForumGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, *g)
	}
	return groups, rows.Err()
}

func (s *Store) CreateForumGroup(ctx context.Context, name string, position int) (*ForumGroup, error) {
	return scanForumGroup(s.pool.QueryRow(ctx,
		`INSERT INTO forum_groups (name, position) VALUES ($1, $2) RETURNING id, name, position`, name, position))
}

func (s *Store) UpdateForumGroup(ctx context.Context, id int64, name *string, position *int) (*ForumGroup, error) {
	return scanForumGroup(s.pool.QueryRow(ctx,
		`UPDATE forum_groups SET name = COALESCE($2, name), position = COALESCE($3, position)
		 WHERE id = $1 RETURNING id, name, position`, id, name, position))
}

// DeleteForumGroup removes the group; its forums stay, in none.
func (s *Store) DeleteForumGroup(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM forum_groups WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ForumPlace is where a forum goes when they are arranged: the group a
// top-level one is listed in, none for no group.
type ForumPlace struct {
	ID      int64
	GroupID *int64
}

// ArrangeForums lists the groups and the forums in the order given, the
// forums each in its group, all at once. Forums and groups left out keep
// their place.
func (s *Store) ArrangeForums(ctx context.Context, groups []int64, forums []ForumPlace) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for i, id := range groups {
		if _, err := tx.Exec(ctx, `UPDATE forum_groups SET position = $2 WHERE id = $1`, id, i); err != nil {
			return err
		}
	}
	for i, f := range forums {
		tag, err := tx.Exec(ctx,
			`UPDATE forums SET position = $2, group_id = $3 WHERE id = $1 AND deleted_at IS NULL`, f.ID, i, f.GroupID)
		if isForeignKeyViolation(err) {
			return ErrUnknownForumGroup
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit(ctx)
}
