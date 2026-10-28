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
	DailyTokens *int   `json:"daily_tokens" doc:"Tokens a day of the site's models; null follows the site's setting, -1 is no limit, 0 is none."`
	WebDaily    *int   `json:"web_daily" doc:"Uses of the web a day; null follows the site's setting, -1 is no limit, 0 is none."`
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

// QuotaRule is what those with a role, or at a trust level, may use a day.
type QuotaRule struct {
	Kind        string `json:"kind" enum:"role,trust"`
	Ref         string `json:"ref" doc:"moderator or admin; or a trust level, 0 to 4."`
	Members     int    `json:"members" doc:"How many people have it."`
	DailyTokens *int   `json:"daily_tokens" doc:"Tokens a day of the site's models; null follows the site's setting, -1 is no limit, 0 is none."`
	WebDaily    *int   `json:"web_daily" doc:"Uses of the web a day; null follows the site's setting, -1 is no limit, 0 is none."`
}

// QuotaRoles and QuotaTrust are what quotas may be given by.
var (
	QuotaRoles = []string{RoleModerator, RoleAdmin}
	QuotaTrust = []string{"0", "1", "2", "3", "4"}
)

// QuotaRules lists the roles and the trust levels, each with its quotas.
func (s *Store) QuotaRules(ctx context.Context) ([]QuotaRule, error) {
	rows, err := s.pool.Query(ctx, `
		WITH k (kind, ref, ord) AS (SELECT 'role', r, o FROM unnest($1::text[]) WITH ORDINALITY AS x (r, o)
		                            UNION ALL SELECT 'trust', r, 10 + o FROM unnest($2::text[]) WITH ORDINALITY AS x (r, o))
		SELECT k.kind, k.ref,
		       (SELECT count(*) FROM users u WHERE u.anonymized_at IS NULL AND NOT u.system
		          AND CASE k.kind WHEN 'role' THEN u.role = k.ref ELSE u.trust_level::text = k.ref END),
		       q.daily_tokens, q.web_daily
		FROM k LEFT JOIN agent_quotas q ON q.kind = k.kind AND q.ref = k.ref
		ORDER BY k.ord`, QuotaRoles, QuotaTrust)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuotaRule{}
	for rows.Next() {
		var q QuotaRule
		if err := rows.Scan(&q.Kind, &q.Ref, &q.Members, &q.DailyTokens, &q.WebDaily); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// SetQuotaRule gives a role or a trust level its own quotas, or with nil
// has it follow the site's.
func (s *Store) SetQuotaRule(ctx context.Context, kind, ref string, tokens, web *int) error {
	if tokens == nil && web == nil {
		_, err := s.pool.Exec(ctx, `DELETE FROM agent_quotas WHERE kind = $1 AND ref = $2`, kind, ref)
		return err
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO agent_quotas (kind, ref, daily_tokens, web_daily) VALUES ($1, $2, $3, $4)
		ON CONFLICT (kind, ref) DO UPDATE SET daily_tokens = EXCLUDED.daily_tokens, web_daily = EXCLUDED.web_daily`,
		kind, ref, tokens, web)
	return err
}

// AgentQuota is the most the user's groups, role and trust level give them
// a day of the site's models and of the web, -1 for no limit; nil where
// none of them sets one.
func (s *Store) AgentQuota(ctx context.Context, userID int64) (tokens, web *int, err error) {
	err = s.pool.QueryRow(ctx, `
		WITH r (t, w) AS (
			SELECT g.agent_daily_tokens, g.agent_web_daily FROM groups g JOIN group_members m ON m.group_id = g.id WHERE m.user_id = $1
			UNION ALL
			SELECT q.daily_tokens, q.web_daily FROM agent_quotas q JOIN users u ON u.id = $1
			WHERE (q.kind = 'role' AND q.ref = u.role) OR (q.kind = 'trust' AND q.ref = u.trust_level::text))
		SELECT CASE WHEN bool_or(t = -1) THEN -1 ELSE max(t) END,
		       CASE WHEN bool_or(w = -1) THEN -1 ELSE max(w) END
		FROM r`, userID).Scan(&tokens, &web)
	return tokens, web, err
}
