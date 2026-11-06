package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// insertEvent appends to the change stream. It runs inside the transaction
// that makes the change, so the two cannot disagree.
const insertEvent = `INSERT INTO events (type, forum_id, post_id, comment_id) VALUES ($1, $2, $3, $4)`

// markRead records that the user has seen the post as it now stands.
const markRead = `INSERT INTO post_reads (user_id, post_id) VALUES ($1, $2)
	ON CONFLICT (user_id, post_id) DO UPDATE SET read_at = now(), marked_unread = false`

// Posts and comments are selected with their author and, when present, the agent token so
// that every post and comment carries who wrote it and on whose behalf.
var postSelect = `SELECT p.id, p.forum_id, p.title, p.body_md, p.comment_count, p.like_count,
	` + forumPin + `::bool, ` + globalPin + `::bool, p.pinned_until, p.featured,
	p.closed_at IS NOT NULL OR COALESCE(p.close_at <= now(), false), p.close_at, p.archived_at IS NOT NULL, p.hidden_at IS NOT NULL, p.locked_at IS NOT NULL,
	p.pending_at IS NOT NULL,
	` + postTags + `, COALESCE(p.external_id, ''),
	p.created_at, p.updated_at, p.last_activity_at, p.kb_status, p.kb_excluded,
	u.id, u.username, u.display_name, u.avatar_url, t.id, ` + agentName("t") + `
	FROM posts p JOIN users u ON u.id = p.author_id LEFT JOIN tokens t ON t.id = p.agent_token_id`

// A pin lasts until pinned_until. A post pinned globally is pinned in its
// own forum too. Both are 1 or 0, as the keyset comparisons need numbers.
const (
	pinLasts  = `(p.pinned_until IS NULL OR p.pinned_until > now())`
	forumPin  = `((p.pinned OR p.pinned_globally) AND ` + pinLasts + `)::int`
	globalPin = `(p.pinned_globally AND ` + pinLasts + `)::int`
)

// Listed is the condition for a post to show in lists, search and exports:
// not deleted, hidden or waiting for review.
const Listed = `p.deleted_at IS NULL AND p.hidden_at IS NULL AND p.pending_at IS NULL`

// liveComment is the condition for comment c to count anywhere public: not
// deleted and not waiting for review.
const liveComment = `c.deleted_at IS NULL AND c.pending_at IS NULL`

// agentName is the SQL for what content shows of the agent token given by
// alias: its name, and the picture of the agent the site runs with it, if
// one does, as JSON that agentRef reads.
func agentName(alias string) string {
	return `CASE WHEN ` + alias + `.id IS NULL THEN NULL ELSE json_build_object('name', ` + alias + `.name, 'hosted',
	  (SELECT json_build_object('id', ag.id, 'avatar_url', ag.avatar_url, 'avatar_emoji', ag.avatar_emoji, 'avatar_color', ag.avatar_color,
	          'public', ag.visibility = 'public', 'open', ag.deleted_at IS NULL AND ag.disabled_at IS NULL)
	   FROM agents ag WHERE ag.token_id = ` + alias + `.id))::text END`
}

func agentRef(id *int64, name *string) (string, *AgentRef) {
	if id == nil {
		return AuthorHuman, nil
	}
	ref := &AgentRef{ID: *id}
	if name != nil {
		var shown struct {
			Name   string       `json:"name"`
			Hosted *HostedAgent `json:"hosted"`
		}
		if strings.HasPrefix(*name, "{") && json.Unmarshal([]byte(*name), &shown) == nil {
			ref.Name, ref.Hosted = shown.Name, shown.Hosted
		} else {
			ref.Name = *name
		}
	}
	return AuthorAgent, ref
}

func scanPost(row pgx.Row) (*Post, error) {
	var p Post
	var agentID *int64
	var agentName *string
	err := row.Scan(&p.ID, &p.ForumID, &p.Title, &p.Body, &p.CommentCount, &p.LikeCount,
		&p.Pinned, &p.PinnedGlobally, &p.PinnedUntil, &p.Featured,
		&p.Closed, &p.CloseAt, &p.Archived, &p.Hidden, &p.Locked, &p.Pending, &p.Tags, &p.ExternalID,
		&p.CreatedAt, &p.UpdatedAt, &p.LastActivityAt, &p.KBStatus, &p.KBExcluded,
		&p.Author.ID, &p.Author.Username, &p.Author.DisplayName, &p.Author.AvatarURL, &agentID, &agentName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.AuthorType, p.Agent = agentRef(agentID, agentName)
	p.URL = PostPath(p.ForumID, p.ID)
	return &p, nil
}

func (s *Store) GetPost(ctx context.Context, id int64) (*Post, error) {
	return scanPost(s.pool.QueryRow(ctx, postSelect+` WHERE p.id = $1 AND p.deleted_at IS NULL`, id))
}

// GetPostMetadata avoids fetching/decompressing the potentially large Markdown
// column when validating a reader's cached representation.
func (s *Store) GetPostMetadata(ctx context.Context, id int64) (*Post, error) {
	query := strings.Replace(postSelect, "p.body_md", "''::text", 1)
	return scanPost(s.pool.QueryRow(ctx, query+` WHERE p.id = $1 AND p.deleted_at IS NULL`, id))
}

func (s *Store) PostBodyVersion(ctx context.Context, id int64, version time.Time) (string, error) {
	var body string
	err := s.pool.QueryRow(ctx, `SELECT body_md FROM posts WHERE id = $1 AND updated_at = $2 AND deleted_at IS NULL`, id, version).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return body, err
}

func (s *Store) GetPostByExternalID(ctx context.Context, externalID string) (*Post, error) {
	return scanPost(s.pool.QueryRow(ctx, postSelect+` WHERE p.external_id = $1 AND p.deleted_at IS NULL`, externalID))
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
	// Viewer is who the list is for, 0 for someone not signed in: only
	// forums they may read are listed.
	Viewer  int64
	ForumID int64  // 0 for all forums
	Author  string // username; empty for everyone
	Tag     string // tag name; empty for any
	// Since keeps posts published after it; zero for all time.
	Since time.Time
	// BookmarkedBy lists that user's bookmarks, most recently added first,
	// instead of applying Sort.
	BookmarkedBy int64
	// UnreadFor keeps only posts that user has not read.
	UnreadFor int64
	// FollowedBy keeps only posts by the users that user follows.
	FollowedBy int64
	// WithHidden includes hidden posts, for staff; ModeratorID includes
	// those in the forums that user is named to moderate.
	WithHidden  bool
	ModeratorID int64
	Sort        string
	// After continues SortNewest and SortActive; Offset continues SortHot and
	// bookmark lists, whose order has no stable key.
	After  *PostPosition
	Offset int
	Limit  int
}

// ListPosts returns one page of posts. Pinned posts come first, whatever
// the sort: those pinned in the forum within a forum, those pinned globally
// across all forums.
//
// Whether a post is pinned depends on the time, so no index orders by it.
// Pinned posts are few: they are fetched on their own, and the rest follow
// along an index in the sort's order instead of every post being sorted.
func (s *Store) ListPosts(ctx context.Context, q PostQuery) ([]Post, error) {
	if q.BookmarkedBy != 0 {
		return s.queryPosts(ctx, q, pinAny, q.After, q.Offset, q.Limit)
	}
	posts := []Post{}
	offset := q.Offset
	// A cursor past the pinned posts skips them.
	if q.After == nil || q.After.Pinned {
		pinned, err := s.queryPosts(ctx, q, pinOnly, q.After, 0, offset+q.Limit)
		if err != nil {
			return nil, err
		}
		if len(pinned) > offset {
			posts = pinned[offset:]
		}
		// Fewer than asked for means these were all of them.
		offset = max(0, offset-len(pinned))
	}
	if len(posts) >= q.Limit {
		return posts[:q.Limit], nil
	}
	var after *PostPosition
	if q.After != nil && !q.After.Pinned {
		after = q.After
	}
	rest, err := s.queryPosts(ctx, q, pinNot, after, offset, q.Limit-len(posts))
	if err != nil {
		return nil, err
	}
	return append(posts, rest...), nil
}

const (
	pinAny = iota
	pinOnly
	pinNot
)

// queryPosts lists the posts q selects that are pinned or not, as pinning
// says, in the order of q's sort, after the given position.
func (s *Store) queryPosts(ctx context.Context, q PostQuery, pinning int, after *PostPosition, offset, limit int) ([]Post, error) {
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
	switch {
	case q.WithHidden:
		sql.WriteString(" WHERE p.deleted_at IS NULL")
	case q.ModeratorID != 0:
		sql.WriteString(" WHERE p.deleted_at IS NULL AND (p.hidden_at IS NULL AND p.pending_at IS NULL OR p.forum_id IN " + moderatedBy(arg(q.ModeratorID)) + ")")
	default:
		sql.WriteString(" WHERE " + Listed)
	}
	sql.WriteString(" AND " + readable(arg(q.Viewer)))
	pin := globalPin
	if q.ForumID != 0 {
		sql.WriteString(" AND " + inForum(arg(q.ForumID)))
		pin = forumPin
	}
	switch pinning {
	case pinOnly:
		// Spelled out so that the index of pinned posts serves it.
		sql.WriteString(" AND (p.pinned OR p.pinned_globally) AND " + pin + " = 1")
	case pinNot:
		sql.WriteString(" AND " + pin + " = 0")
	}
	if q.Author != "" {
		sql.WriteString(" AND lower(u.username) = lower(" + arg(q.Author) + ")")
	}
	if q.Tag != "" {
		sql.WriteString(" AND " + hasTag(arg(q.Tag)))
	}
	if !q.Since.IsZero() {
		sql.WriteString(" AND p.created_at >= " + arg(q.Since))
	}
	if q.FollowedBy != 0 {
		sql.WriteString(" AND p.author_id IN (SELECT followee_id FROM follows WHERE follower_id = " + arg(q.FollowedBy) + ")")
	}
	if q.UnreadFor != 0 {
		who := arg(q.UnreadFor)
		sql.WriteString(" AND " + mayBeUnread(who) + " AND EXISTS (SELECT 1 FROM users v WHERE v.id = " + who + " AND " + unreadFor("v") + ")")
	}

	var order string
	switch {
	case q.BookmarkedBy != 0:
		order = "b.id DESC"
	case q.Sort == SortHot:
		order = "p.like_count * 3 + p.comment_count DESC, p.id DESC"
	case q.Sort == SortActive:
		order = "p.last_activity_at DESC, p.id DESC"
		if after != nil {
			fmt.Fprintf(&sql, " AND (p.last_activity_at, p.id) < (%s, %s)", arg(after.Activity), arg(after.ID))
		}
	default:
		order = "p.id DESC"
		if after != nil {
			sql.WriteString(" AND p.id < " + arg(after.ID))
		}
	}
	sql.WriteString(" ORDER BY " + order + " LIMIT " + arg(limit))
	if offset > 0 {
		sql.WriteString(" OFFSET " + arg(offset))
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

type NewPost struct {
	ForumID      int64
	AuthorID     int64
	AgentTokenID *int64
	Title        string
	Body         string
	Tags         []string
	// ExternalID, when set, makes importing the same post again return the
	// one already made, if the same user made it.
	ExternalID string
	// IdempotencyKey, when set, makes a repeated call return the post that
	// the first call created instead of creating another.
	IdempotencyKey string
	// Pending holds the post for a moderator: nobody is told of it and it
	// is not listed until approved. PendingReason says why, for them.
	Pending       bool
	PendingReason string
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

	if np.ExternalID != "" {
		var existing, author int64
		err := tx.QueryRow(ctx, `SELECT id, author_id FROM posts WHERE external_id = $1 AND deleted_at IS NULL`, np.ExternalID).
			Scan(&existing, &author)
		if err == nil {
			if author != np.AuthorID {
				return nil, &ConflictError{Field: "external_id"}
			}
			return s.GetPost(ctx, existing)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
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
		`INSERT INTO posts (forum_id, author_id, agent_token_id, title, body_md, external_id, pending_at, pending_reason)
		 VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), CASE WHEN $7 THEN now() END, $8) RETURNING id`,
		np.ForumID, np.AuthorID, np.AgentTokenID, np.Title, np.Body, np.ExternalID, np.Pending, np.PendingReason).Scan(&id); err != nil {
		if _, ok := uniqueViolation(err); ok {
			return nil, &ConflictError{Field: "external_id"}
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, enqueueKBJob, id); err != nil {
		return nil, err
	}
	if len(np.Tags) > 0 {
		if err := setPostTags(ctx, tx, id, np.Tags); err != nil {
			return nil, err
		}
	}
	// Authors have read what they wrote. What their agent wrote, they have
	// not seen yet.
	if np.AgentTokenID == nil {
		if _, err := tx.Exec(ctx, markRead, np.AuthorID, id); err != nil {
			return nil, err
		}
	}
	if !np.Pending {
		if err := publishPost(ctx, tx, id, np.ForumID, np.AuthorID, np.Body); err != nil {
			return nil, err
		}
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
	// Tags, when set, replace the post's tags. Changing only them is not an
	// edit of the content.
	Tags *[]string
}

func (s *Store) UpdatePost(ctx context.Context, id int64, p PostPatch) (*Post, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	content := p.Title != nil || p.Body != nil
	var forumID, authorID int64
	err = tx.QueryRow(ctx,
		`UPDATE posts SET title = COALESCE($2, title), body_md = COALESCE($3, body_md),
		        updated_at = CASE WHEN $4 THEN now() ELSE updated_at END,
		        kb_status = CASE WHEN $4 THEN 'pending' ELSE kb_status END
		 WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id, author_id`, id, p.Title, p.Body, content).Scan(&forumID, &authorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if content {
		if _, err := tx.Exec(ctx, enqueueKBJob, id); err != nil {
			return nil, err
		}
	}
	if p.Tags != nil {
		if err := setPostTags(ctx, tx, id, *p.Tags); err != nil {
			return nil, err
		}
	}
	// Someone newly mentioned in an edit is told; who was already, is not
	// told again.
	if p.Body != nil {
		if err := notifyMentions(ctx, tx, id, nil, authorID, *p.Body); err != nil {
			return nil, err
		}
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
	// Pinned false also ends a global pin; PinnedGlobally true also pins
	// the post in its forum.
	Pinned         *bool
	PinnedGlobally *bool
	// SetPinnedUntil changes when the pin ends; PinnedUntil nil then lasts.
	SetPinnedUntil bool
	PinnedUntil    *time.Time
	Featured       *bool
	ForumID        *int64
	// KBExcluded keeps the post out of the knowledge base, whatever its
	// length and forum.
	KBExcluded *bool
	// Closed false also cancels a timed close.
	Closed     *bool
	SetCloseAt bool
	CloseAt    *time.Time
	Archived   *bool
	Hidden     *bool
	Locked     *bool
}

// stamp sets a timestamp column from an on/off switch, keeping the time it
// was first switched on.
func stamp(column string, n int) string {
	return fmt.Sprintf("%[1]s = CASE WHEN $%[2]d::bool IS NULL THEN %[1]s WHEN $%[2]d THEN COALESCE(%[1]s, now()) END", column, n)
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
		`UPDATE posts SET
		        pinned = CASE WHEN $6 THEN true ELSE COALESCE($2, pinned) END,
		        pinned_globally = CASE WHEN $2 = false THEN false ELSE COALESCE($6, pinned_globally) END,
		        pinned_until = CASE WHEN $7 THEN $8 ELSE pinned_until END,
		        featured = COALESCE($3, featured), kb_excluded = COALESCE($14, kb_excluded),
		        forum_id = COALESCE($4, forum_id),
		        `+stamp("closed_at", 5)+`,
		        close_at = CASE WHEN $9 THEN $10 WHEN $5 = false THEN NULL ELSE close_at END,
		        `+stamp("archived_at", 11)+`, `+stamp("hidden_at", 12)+`, `+stamp("locked_at", 13)+`
		 WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id`,
		id, m.Pinned, m.Featured, m.ForumID, m.Closed, m.PinnedGlobally, m.SetPinnedUntil, m.PinnedUntil,
		m.SetCloseAt, m.CloseAt, m.Archived, m.Hidden, m.Locked, m.KBExcluded).Scan(&forumID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, insertEvent, "post.updated", forumID, id, nil); err != nil {
		return nil, err
	}
	// Each of these decides whether the post is in the knowledge base.
	if m.Featured != nil || m.ForumID != nil || m.KBExcluded != nil {
		if _, err := tx.Exec(ctx, enqueueKBJob, id); err != nil {
			return nil, err
		}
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
	var pending bool
	err = tx.QueryRow(ctx,
		`UPDATE posts SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL RETURNING forum_id, pending_at IS NOT NULL`, id).
		Scan(&forumID, &pending)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	// Nobody was told of a post still waiting for review.
	if !pending {
		if _, err := tx.Exec(ctx, insertEvent, "post.deleted", forumID, id, nil); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM kb_chunks WHERE post_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM kb_jobs WHERE post_id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ExportPosts returns a forum's posts with their bodies, oldest first, with
// IDs above after.
func (s *Store) ExportPosts(ctx context.Context, forumID, after int64, limit int) ([]Post, error) {
	rows, err := s.pool.Query(ctx, postSelect+`
		WHERE p.forum_id = $1 AND `+Listed+` AND p.id > $2 ORDER BY p.id LIMIT $3`, forumID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, *p)
	}
	return posts, rows.Err()
}
