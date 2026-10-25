package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// GroupQuota is what a group's members may use of the site's models and
// of the web a day.
type GroupQuota struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"member_count"`
	DailyTokens *int   `json:"daily_tokens" doc:"Tokens a day of the site's models; null follows the site's setting, 0 is no limit."`
	WebDaily    *int   `json:"web_daily" doc:"Uses of the web a day; null follows the site's setting, 0 is no limit."`
}

// GroupQuotas lists every group with its own quotas, by name.
func (s *Store) GroupQuotas(ctx context.Context) ([]GroupQuota, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, (SELECT count(*) FROM group_members m WHERE m.group_id = g.id), g.agent_daily_tokens, g.agent_web_daily
		FROM groups g ORDER BY lower(g.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GroupQuota{}
	for rows.Next() {
		var q GroupQuota
		if err := rows.Scan(&q.ID, &q.Name, &q.MemberCount, &q.DailyTokens, &q.WebDaily); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// SetGroupQuota gives a group its own quotas, or with nil has it follow
// the site's.
func (s *Store) SetGroupQuota(ctx context.Context, id int64, tokens, web *int) (*GroupQuota, error) {
	var q GroupQuota
	err := s.pool.QueryRow(ctx, `
		UPDATE groups g SET agent_daily_tokens = $2, agent_web_daily = $3 WHERE g.id = $1
		RETURNING g.id, g.name, (SELECT count(*) FROM group_members m WHERE m.group_id = g.id), g.agent_daily_tokens, g.agent_web_daily`,
		id, tokens, web).Scan(&q.ID, &q.Name, &q.MemberCount, &q.DailyTokens, &q.WebDaily)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &q, err
}

// AgentQuota is the most the user's groups give them a day of the site's
// models and of the web, 0 for no limit; nil where no group of theirs sets
// one.
func (s *Store) AgentQuota(ctx context.Context, userID int64) (tokens, web *int, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT CASE WHEN bool_or(g.agent_daily_tokens = 0) THEN 0 ELSE max(g.agent_daily_tokens) END,
		       CASE WHEN bool_or(g.agent_web_daily = 0) THEN 0 ELSE max(g.agent_web_daily) END
		FROM groups g JOIN group_members m ON m.group_id = g.id WHERE m.user_id = $1`, userID).Scan(&tokens, &web)
	return tokens, web, err
}
