package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type AgentScript struct {
	ID           int64           `json:"id"`
	AgentID      int64           `json:"agent_id"`
	CreatorID    int64           `json:"creator_id"`
	TaskID       int64           `json:"task_id"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Code         string          `json:"code,omitempty"`
	AllowedHosts []string        `json:"allowed_hosts"`
	Input        json.RawMessage `json:"input,omitempty"`
	PromptHash   string          `json:"-"`
	SourceHash   string          `json:"source_hash"`
	Eligible     bool            `json:"eligible"`
	Validation   json.RawMessage `json:"validation,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

const scriptColumns = `id,agent_id,creator_id,task_id,name,description,code,allowed_hosts,input,prompt_hash,source_hash,eligible,validation,created_at`

func scanAgentScript(row pgx.Row) (*AgentScript, error) {
	var s AgentScript
	err := row.Scan(&s.ID, &s.AgentID, &s.CreatorID, &s.TaskID, &s.Name, &s.Description, &s.Code, &s.AllowedHosts, &s.Input, &s.PromptHash, &s.SourceHash, &s.Eligible, &s.Validation, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &s, err
}
func (s *Store) AgentScript(ctx context.Context, agentID, id int64) (*AgentScript, error) {
	return scanAgentScript(s.pool.QueryRow(ctx, `SELECT `+scriptColumns+` FROM agent_scripts WHERE id=$1 AND agent_id=$2`, id, agentID))
}
func (s *Store) AgentScripts(ctx context.Context, agentID int64) ([]AgentScript, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+scriptColumns+` FROM agent_scripts WHERE agent_id=$1 ORDER BY id DESC LIMIT 30`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentScript{}
	for rows.Next() {
		v, err := scanAgentScript(rows)
		if err != nil {
			return nil, err
		}
		v.Code = ""
		v.Input = nil
		v.Validation = nil
		out = append(out, *v)
	}
	return out, rows.Err()
}
func (s *Store) AddAgentScript(ctx context.Context, a AgentScript) (*AgentScript, error) {
	if a.AllowedHosts == nil {
		a.AllowedHosts = []string{}
	}
	return scanAgentScript(s.pool.QueryRow(ctx, `INSERT INTO agent_scripts(agent_id,creator_id,task_id,name,description,code,allowed_hosts,input,prompt_hash,source_hash,eligible,validation)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12
 WHERE (SELECT count(*) FROM agent_scripts WHERE agent_id=$1)<200 RETURNING `+scriptColumns,
		a.AgentID, a.CreatorID, a.TaskID, a.Name, a.Description, a.Code, a.AllowedHosts, a.Input, a.PromptHash, a.SourceHash, a.Eligible, a.Validation))
}
func (s *Store) BindAgentTaskScript(ctx context.Context, agentID, taskID, scriptID int64, prompt string, github json.RawMessage) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_tasks t SET script_id=$3,script_state=CASE WHEN script_id IS DISTINCT FROM $3 THEN '{}'::jsonb ELSE script_state END,
 script_failures=CASE WHEN script_id IS DISTINCT FROM $3 THEN 0 ELSE script_failures END,
 script_error=CASE WHEN script_id IS DISTINCT FROM $3 THEN '' ELSE script_error END,
 script_last_failed_id=CASE WHEN script_id IS DISTINCT FROM $3 THEN NULL ELSE script_last_failed_id END,updated_at=now()
 WHERE t.id=$1 AND t.agent_id=$2 AND t.deleted_at IS NULL AND t.prompt=$4 AND t.github_updates IS NOT DISTINCT FROM $5::jsonb
 AND NOT (t.script_failures>=3 AND t.script_last_failed_id IS NOT DISTINCT FROM $3) AND EXISTS(
 SELECT 1 FROM agent_scripts a WHERE a.id=$3 AND a.agent_id=$2 AND a.task_id=t.id AND a.eligible)`, taskID, agentID, scriptID, prompt, github)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
func (s *Store) UnbindAgentTaskScript(ctx context.Context, agentID, taskID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET script_id=NULL,script_state='{}',script_failures=0,script_error='',script_last_failed_id=NULL,updated_at=now()
 WHERE id=$1 AND agent_id=$2 AND deleted_at IS NULL`, taskID, agentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CAS prevents an old execution from overwriting state after a task edit or
// script replacement. Failed preparations never advance the last good state.
func (s *Store) FinishAgentTaskScript(ctx context.Context, taskID, scriptID int64, prompt string, state json.RawMessage, problem string) error {
	if problem != "" {
		_, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET script_failures=script_failures+1,script_error=$4,script_last_failed_id=$2,
 script_id=CASE WHEN script_failures>=2 THEN NULL ELSE script_id END
 WHERE id=$1 AND script_id=$2 AND prompt=$3`, taskID, scriptID, prompt, problem)
		return err
	}
	if len(state) == 0 {
		state = json.RawMessage(`{}`)
	}
	_, err := s.pool.Exec(ctx, `UPDATE agent_tasks SET script_state=$4,script_failures=0,script_error='',script_last_failed_id=NULL
 WHERE id=$1 AND script_id=$2 AND prompt=$3`, taskID, scriptID, prompt, state)
	return err
}

func (s *Store) DeleteAgentScript(ctx context.Context, agentID, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM agent_scripts a WHERE a.agent_id=$1 AND a.id=$2 AND NOT EXISTS(SELECT 1 FROM agent_tasks t WHERE t.script_id=a.id)`, agentID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
