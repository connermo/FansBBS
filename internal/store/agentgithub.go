package store

import (
	"context"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
)

// AgentTaskGitHubSnapshots finds one observation per repository around a UTC
// calendar day. A missing baseline stays missing instead of implying zero stars.
func (s *Store) AgentTaskGitHubSnapshots(ctx context.Context, taskID int64, at time.Time) (map[string]githubupdates.Snapshot, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (repository) repository, observed_at, full_name, stars, archived
 FROM agent_task_github_snapshots WHERE task_id=$1 AND day <= $2::date AND day >= $2::date - 1
 ORDER BY repository, day DESC`, taskID, at.UTC().Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]githubupdates.Snapshot{}
	for rows.Next() {
		var repo string
		var snapshot githubupdates.Snapshot
		if err := rows.Scan(&repo, &snapshot.At, &snapshot.FullName, &snapshot.Stars, &snapshot.Archived); err != nil {
			return nil, err
		}
		out[repo] = snapshot
	}
	return out, rows.Err()
}

func (s *Store) SaveAgentTaskGitHubSnapshot(ctx context.Context, taskID int64, repo string, at time.Time, item githubupdates.Repository) error {
	if item.Stars == nil || item.FullName == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO agent_task_github_snapshots(task_id,repository,day,observed_at,full_name,stars,archived)
 VALUES ($1,$2,$3::date,$4,$5,$6,$7) ON CONFLICT (task_id,repository,day) DO UPDATE SET
 observed_at=EXCLUDED.observed_at,full_name=EXCLUDED.full_name,stars=EXCLUDED.stars,archived=EXCLUDED.archived`,
		taskID, strings.ToLower(repo), at.UTC().Format("2006-01-02"), at, item.FullName, *item.Stars, item.Archived)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM agent_task_github_snapshots WHERE task_id=$1 AND day < $2::date - 35`, taskID, at.UTC().Format("2006-01-02"))
	return err
}
