package store

import (
	"context"
	"encoding/json"
	"errors"
	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
	"time"

	"github.com/jackc/pgx/v5"
)

// AgentTask has an agent do something on a schedule, for its owner.
type AgentTask struct {
	ScriptID       *int64                `json:"script_id,omitempty"`
	ScriptName     string                `json:"script_name,omitempty"`
	ScriptState    json.RawMessage       `json:"-"`
	ScriptFailures int                   `json:"script_failures,omitempty"`
	ScriptError    string                `json:"script_error,omitempty"`
	ID             int64                 `json:"id"`
	AgentID        int64                 `json:"agent_id"`
	ChatID         *int64                `json:"chat_id,omitempty" doc:"The chat its runs are in; set once it has run."`
	Name           string                `json:"name"`
	GitHubUpdates  *githubupdates.Config `json:"github_updates,omitempty" doc:"Optional batch collection before the model runs."`
	Prompt         string                `json:"prompt" doc:"What the agent is told at each run."`
	Schedule       string                `json:"schedule" enum:"daily,weekly,interval" doc:"daily at hour:minute, weekly on the weekdays at hour:minute, or every interval_hours hours; times are China Standard Time."`
	Hour           int                   `json:"hour"`
	Minute         int                   `json:"minute"`
	Weekdays       []int                 `json:"weekdays" doc:"For weekly: the days, 0 for Sunday to 6 for Saturday."`
	IntervalHours  int                   `json:"interval_hours"`
	AutoApprove    bool                  `json:"auto_approve" doc:"Posting and replying go ahead without the owner confirming; other actions still wait for them."`
	Enabled        bool                  `json:"enabled"`
	NextRunAt      *time.Time            `json:"next_run_at,omitempty"`
	LastRunAt      *time.Time            `json:"last_run_at,omitempty"`
	LastStatus     string                `json:"last_status" doc:"How the last run ended: done, awaiting (an action waits for the owner), error, quota, busy, missed or skipped; empty before the first."`
	LastError      string                `json:"last_error,omitempty"`
	Failures       int                   `json:"failures" doc:"Runs in a row that failed; at five the task is turned off."`
	Running        bool                  `json:"running"`
	CreatedAt      time.Time             `json:"created_at"`
	UpdatedAt      time.Time             `json:"updated_at"`
}

const agentTaskColumns = `t.id, t.agent_id, t.chat_id, t.name, t.prompt, t.schedule, t.hour, t.minute, t.weekdays, t.interval_hours,
	t.auto_approve, t.enabled, t.next_run_at, t.last_run_at, t.last_status, t.last_error, t.failures,
	COALESCE(t.running_until > now(), false), t.created_at, t.updated_at, t.github_updates, t.script_id, COALESCE((SELECT name FROM agent_scripts WHERE id=t.script_id),''), t.script_state, t.script_failures, t.script_error`

func scanAgentTask(row pgx.Row) (*AgentTask, error) {
	var t AgentTask
	var github []byte
	err := row.Scan(&t.ID, &t.AgentID, &t.ChatID, &t.Name, &t.Prompt, &t.Schedule, &t.Hour, &t.Minute, &t.Weekdays, &t.IntervalHours,
		&t.AutoApprove, &t.Enabled, &t.NextRunAt, &t.LastRunAt, &t.LastStatus, &t.LastError, &t.Failures,
		&t.Running, &t.CreatedAt, &t.UpdatedAt, &github, &t.ScriptID, &t.ScriptName, &t.ScriptState, &t.ScriptFailures, &t.ScriptError)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err == nil && len(github) > 0 {
		if e := json.Unmarshal(github, &t.GitHubUpdates); e != nil {
			return nil, e
		}
	}
	if t.Weekdays == nil {
		t.Weekdays = []int{}
	}
	return &t, err
}

func (s *Store) queryAgentTasks(ctx context.Context, sql string, args ...any) ([]AgentTask, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentTask{}
	for rows.Next() {
		t, err := scanAgentTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// AgentTasks are the agent's tasks, in the order they were made.
func (s *Store) AgentTasks(ctx context.Context, agentID int64) ([]AgentTask, error) {
	return s.queryAgentTasks(ctx, `SELECT `+agentTaskColumns+` FROM agent_tasks t WHERE t.agent_id = $1 AND t.deleted_at IS NULL ORDER BY t.id`, agentID)
}

// OwnerAgentTasks are the tasks of all the user's agents.
func (s *Store) OwnerAgentTasks(ctx context.Context, ownerID int64) ([]AgentTask, error) {
	return s.queryAgentTasks(ctx, `SELECT `+agentTaskColumns+` FROM agent_tasks t JOIN agents a ON a.id = t.agent_id
	 WHERE a.owner_id = $1 AND a.deleted_at IS NULL AND t.deleted_at IS NULL ORDER BY t.id`, ownerID)
}

func (s *Store) AgentTask(ctx context.Context, id int64) (*AgentTask, error) {
	return scanAgentTask(s.pool.QueryRow(ctx, `SELECT `+agentTaskColumns+` FROM agent_tasks t WHERE t.id = $1 AND t.deleted_at IS NULL`, id))
}

// SaveAgentTask makes a task, or with an id changes it. A change clears
// its failures.
func (s *Store) SaveAgentTask(ctx context.Context, t AgentTask) (*AgentTask, error) {
	var github any
	if t.GitHubUpdates != nil {
		raw, err := json.Marshal(t.GitHubUpdates)
		if err != nil {
			return nil, err
		}
		github = raw
	}
	if t.Weekdays == nil {
		t.Weekdays = []int{}
	}
	if t.ID == 0 {
		return scanAgentTask(s.pool.QueryRow(ctx, `WITH t AS (
		 INSERT INTO agent_tasks (agent_id, name, prompt, schedule, hour, minute, weekdays, interval_hours, auto_approve, enabled, next_run_at, github_updates)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING *) SELECT `+agentTaskColumns+` FROM t`,
			t.AgentID, t.Name, t.Prompt, t.Schedule, t.Hour, t.Minute, t.Weekdays, t.IntervalHours, t.AutoApprove, t.Enabled, t.NextRunAt, github))
	}
	return scanAgentTask(s.pool.QueryRow(ctx, `WITH t AS (
	 UPDATE agent_tasks SET name = $2, prompt = $3, schedule = $4, hour = $5, minute = $6, weekdays = $7, interval_hours = $8,
	        auto_approve = $9, enabled = $10, next_run_at = $11, github_updates = $12, failures = 0, updated_at = now(),
 script_id=CASE WHEN prompt=$3 AND github_updates IS NOT DISTINCT FROM $12::jsonb THEN script_id END,
 script_state=CASE WHEN prompt=$3 AND github_updates IS NOT DISTINCT FROM $12::jsonb THEN script_state ELSE '{}'::jsonb END,
 script_failures=CASE WHEN prompt=$3 AND github_updates IS NOT DISTINCT FROM $12::jsonb THEN script_failures ELSE 0 END,
 script_error=CASE WHEN prompt=$3 AND github_updates IS NOT DISTINCT FROM $12::jsonb THEN script_error ELSE '' END,
 script_last_failed_id=CASE WHEN prompt=$3 AND github_updates IS NOT DISTINCT FROM $12::jsonb THEN script_last_failed_id END
	 WHERE id = $1 AND deleted_at IS NULL RETURNING *) SELECT `+agentTaskColumns+` FROM t`,
		t.ID, t.Name, t.Prompt, t.Schedule, t.Hour, t.Minute, t.Weekdays, t.IntervalHours, t.AutoApprove, t.Enabled, t.NextRunAt, github))
}

func (s *Store) DeleteAgentTask(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET deleted_at = now(), enabled = false WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClaimDueAgentTask takes a task whose time has come for a run here, for
// lease, unless another of its owner's tasks is running: an owner's tasks
// run one at a time. It is nil when none is due.
func (s *Store) ClaimDueAgentTask(ctx context.Context, lease time.Duration) (*AgentTask, error) {
	t, err := scanAgentTask(s.pool.QueryRow(ctx, `WITH t AS (
	 UPDATE agent_tasks SET running_until = now() + make_interval(secs => $1)
	 WHERE id = (SELECT t.id FROM agent_tasks t JOIN agents a ON a.id = t.agent_id
	             WHERE t.deleted_at IS NULL AND t.enabled AND t.next_run_at <= now()
	               AND (t.running_until IS NULL OR t.running_until < now()) AND a.deleted_at IS NULL
	               AND NOT EXISTS (SELECT 1 FROM agent_tasks o JOIN agents oa ON oa.id = o.agent_id
	                               WHERE oa.owner_id = a.owner_id AND o.running_until > now())
	             ORDER BY t.next_run_at LIMIT 1 FOR UPDATE OF t SKIP LOCKED)
	 RETURNING *) SELECT `+agentTaskColumns+` FROM t`, lease.Seconds()))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return t, err
}

// ClaimAgentTask takes the task for a run now, for lease, unless it is
// running already.
func (s *Store) ClaimAgentTask(ctx context.Context, id int64, lease time.Duration) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET running_until = now() + make_interval(secs => $2)
	 WHERE id = $1 AND deleted_at IS NULL AND (running_until IS NULL OR running_until < now())`, id, lease.Seconds())
	return tag.RowsAffected() > 0, err
}

// ScheduleAgentTask sets when the task runs next.
func (s *Store) ScheduleAgentTask(ctx context.Context, id int64, next time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET next_run_at = $2 WHERE id = $1`, id, next)
	return err
}

func (s *Store) SetAgentTaskChat(ctx context.Context, id, chatID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET chat_id = $2 WHERE id = $1`, id, chatID)
	return err
}

// FinishAgentTask records how a run ended and lets go of the task. A
// failure counts towards turning it off at offAfter in a row; ran is false
// for a run that did not happen, which leaves its failures as they were.
func (s *Store) FinishAgentTask(ctx context.Context, id int64, status, errText string, failed, ran bool, offAfter int) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET running_until = NULL, last_status = $2, last_error = $3,
	        last_run_at = CASE WHEN $5 THEN now() ELSE last_run_at END,
	        failures = CASE WHEN $4 THEN failures + 1 WHEN $5 THEN 0 ELSE failures END,
	        enabled = enabled AND NOT ($4 AND failures + 1 >= $6)
	 WHERE id = $1`, id, status, errText, failed, ran, offAfter)
	return err
}

// AwaitingAgentChats counts the user's chats whose agent waits for them to
// confirm an action; more users' may be counted too, such as the site
// account's for an administrator.
func (s *Store) AwaitingAgentChats(ctx context.Context, userIDs ...int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM agent_chats c JOIN agents a ON a.id = c.agent_id
	 WHERE c.user_id = ANY($1) AND c.deleted_at IS NULL AND a.deleted_at IS NULL
	   AND (SELECT m.status FROM agent_messages m WHERE m.chat_id = c.id AND m.role = 'assistant' ORDER BY m.id DESC LIMIT 1) = 'awaiting'`,
		userIDs).Scan(&n)
	return n, err
}

// SettleAgentTask records how a run waiting on its owner ended once they
// answered it in the task's chat: the task whose chat it is, if it still
// waits, takes the status of what followed.
func (s *Store) SettleAgentTask(ctx context.Context, chatID int64, status, errText string) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET last_status = $2, last_error = $3
	 WHERE chat_id = $1 AND deleted_at IS NULL AND last_status = 'awaiting'`, chatID, status, errText)
	return err
}
