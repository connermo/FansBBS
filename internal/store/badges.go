package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type Badge struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Tier        string `json:"tier" enum:"gold,silver,bronze"`
	// Rule and Threshold give the badge by themselves; an empty rule is
	// given by hand only.
	Rule       string    `json:"rule" enum:",posts,replies,likes_received,days" doc:"What gives the badge by itself: posts, replies or likes received reaching threshold, or threshold days since joining. Empty: given by hand only."`
	Threshold  int       `json:"threshold"`
	Enabled    bool      `json:"enabled" doc:"A disabled badge is not given by its rule any more; those who have it keep it."`
	GrantCount int       `json:"grant_count" doc:"How many people have it."`
	CreatedAt  time.Time `json:"created_at"`
}

// UserBadge is a badge someone has.
type UserBadge struct {
	Badge
	GrantedAt time.Time `json:"granted_at"`
	Reason    string    `json:"reason,omitempty"`
}

const badgeSelect = `SELECT b.id, b.name, b.description, b.tier, b.rule, b.threshold, b.enabled,
	(SELECT count(*) FROM user_badges g JOIN users u ON u.id = g.user_id WHERE g.badge_id = b.id AND u.anonymized_at IS NULL), b.created_at
	FROM badges b`

func scanBadge(row pgx.Row, extra ...any) (*Badge, error) {
	var b Badge
	err := row.Scan(append([]any{&b.ID, &b.Name, &b.Description, &b.Tier, &b.Rule, &b.Threshold, &b.Enabled, &b.GrantCount, &b.CreatedAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

var tierOrder = `CASE b.tier WHEN 'gold' THEN 0 WHEN 'silver' THEN 1 ELSE 2 END`

func (s *Store) ListBadges(ctx context.Context) ([]Badge, error) {
	rows, err := s.pool.Query(ctx, badgeSelect+` ORDER BY `+tierOrder+`, b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Badge{}
	for rows.Next() {
		b, err := scanBadge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func (s *Store) GetBadge(ctx context.Context, id int64) (*Badge, error) {
	return scanBadge(s.pool.QueryRow(ctx, badgeSelect+` WHERE b.id = $1`, id))
}

type BadgePatch struct {
	Name, Description, Tier, Rule *string
	Threshold                     *int
	Enabled                       *bool
}

func (s *Store) CreateBadge(ctx context.Context, b Badge) (*Badge, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO badges (name, description, tier, rule, threshold, enabled) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		b.Name, b.Description, b.Tier, b.Rule, b.Threshold, b.Enabled).Scan(&id)
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "name"}
	}
	if err != nil {
		return nil, err
	}
	return s.GetBadge(ctx, id)
}

func (s *Store) UpdateBadge(ctx context.Context, id int64, p BadgePatch) (*Badge, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE badges SET name = COALESCE($2, name), description = COALESCE($3, description), tier = COALESCE($4, tier),
		        rule = COALESCE($5, rule), threshold = COALESCE($6, threshold), enabled = COALESCE($7, enabled)
		 WHERE id = $1`, id, p.Name, p.Description, p.Tier, p.Rule, p.Threshold, p.Enabled)
	if _, ok := uniqueViolation(err); ok {
		return nil, &ConflictError{Field: "name"}
	}
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetBadge(ctx, id)
}

func (s *Store) DeleteBadge(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM badges WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GrantBadge gives the badge to the user; giving it again changes nothing.
func (s *Store) GrantBadge(ctx context.Context, badgeID int64, username string, by int64, reason string) error {
	if _, err := s.GetBadge(ctx, badgeID); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO user_badges (badge_id, user_id, granted_by, reason)
		 SELECT $1, id, $3, $4 FROM users WHERE lower(username) = lower($2) AND anonymized_at IS NULL
		 ON CONFLICT DO NOTHING`, badgeID, username, by, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.UserByName(ctx, username); err != nil {
			return ErrUnknownUser
		}
	}
	return nil
}

func (s *Store) RevokeBadge(ctx context.Context, badgeID int64, username string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM user_badges WHERE badge_id = $1 AND user_id = (SELECT id FROM users WHERE lower(username) = lower($2))`,
		badgeID, username)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UserBadges returns the badges the user has, best tier first.
func (s *Store) UserBadges(ctx context.Context, username string) ([]UserBadge, error) {
	rows, err := s.pool.Query(ctx, `SELECT b.id, b.name, b.description, b.tier, b.rule, b.threshold, b.enabled,
		(SELECT count(*) FROM user_badges g WHERE g.badge_id = b.id), b.created_at, ub.granted_at, ub.reason
		FROM user_badges ub JOIN badges b ON b.id = ub.badge_id JOIN users u ON u.id = ub.user_id
		WHERE lower(u.username) = lower($1)
		ORDER BY `+tierOrder+`, ub.granted_at`, username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserBadge{}
	for rows.Next() {
		var ub UserBadge
		b, err := scanBadge(rows, &ub.GrantedAt, &ub.Reason)
		if err != nil {
			return nil, err
		}
		ub.Badge = *b
		out = append(out, ub)
	}
	return out, rows.Err()
}

// badgeLock keeps instances from giving badges by rule at the same time.
const badgeLock = 7265002

// GrantBadgesByRule gives every enabled badge with a rule to everyone who
// has reached its threshold and lacks it, and returns how many were given.
// Only public content counts. It does nothing while another instance is at
// it.
func (s *Store) GrantBadgesByRule(ctx context.Context) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, badgeLock).Scan(&locked); err != nil || !locked {
		return 0, err
	}
	tag, err := tx.Exec(ctx,
		`WITH public AS (SELECT p.id, p.author_id FROM posts p WHERE `+Listed+` AND `+readable("0")+`),
		 counts AS (
			SELECT author_id AS id, count(*) AS posts, 0 AS replies, 0 AS likes FROM public GROUP BY author_id
			UNION ALL
			SELECT c.author_id, 0, count(*), 0 FROM comments c JOIN public p ON p.id = c.post_id WHERE c.deleted_at IS NULL GROUP BY c.author_id
			UNION ALL
			SELECT p.author_id, 0, 0, count(*) FROM post_likes l JOIN public p ON p.id = l.post_id GROUP BY p.author_id
			UNION ALL
			SELECT c.author_id, 0, 0, count(*) FROM comment_likes l JOIN comments c ON c.id = l.comment_id
			JOIN public p ON p.id = c.post_id WHERE c.deleted_at IS NULL GROUP BY c.author_id),
		 stats AS (
			SELECT u.id, COALESCE(sum(c.posts), 0) AS posts, COALESCE(sum(c.replies), 0) AS replies,
			       COALESCE(sum(c.likes), 0) AS likes, extract(day FROM now() - u.created_at) AS days
			FROM users u LEFT JOIN counts c ON c.id = u.id WHERE u.anonymized_at IS NULL GROUP BY u.id)
		 INSERT INTO user_badges (badge_id, user_id)
		 SELECT b.id, st.id FROM badges b JOIN stats st ON
			CASE b.rule WHEN 'posts' THEN st.posts WHEN 'replies' THEN st.replies
			            WHEN 'likes_received' THEN st.likes WHEN 'days' THEN st.days END >= b.threshold
		 WHERE b.enabled AND b.rule <> ''
		 ON CONFLICT DO NOTHING`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}
