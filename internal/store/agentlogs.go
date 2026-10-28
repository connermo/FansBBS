package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// AgentLog is one thing an agent did: an answer, a tool it called, or a
// run of one of its tasks.
type AgentLog struct {
	ID      int64          `json:"id"`
	AgentID int64          `json:"agent_id"`
	TS      time.Time      `json:"ts"`
	Kind    string         `json:"kind" enum:"answer,tool,task"`
	Source  string         `json:"source" enum:"owner,public,task" doc:"Whose chat: the owner's, someone else's (kept without what was said), or a task's run."`
	ChatID  *int64         `json:"chat_id,omitempty" doc:"The chat, when it is the owner's."`
	TaskID  *int64         `json:"task_id,omitempty"`
	Tool    string         `json:"tool,omitempty"`
	Summary string         `json:"summary"`
	Status  string         `json:"status"`
	Error   string         `json:"error,omitempty"`
	URL     string         `json:"url,omitempty" doc:"What it made or changed on the site, as a path."`
	Attrs   map[string]any `json:"attrs"`
}

func (s *Store) AddAgentLog(ctx context.Context, l AgentLog) error {
	attrs, err := json.Marshal(l.Attrs)
	if err != nil || l.Attrs == nil {
		attrs = []byte("{}")
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO agent_logs (agent_id, kind, source, chat_id, task_id, tool, summary, status, error, url, attrs)
	 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		l.AgentID, l.Kind, l.Source, l.ChatID, l.TaskID, l.Tool, l.Summary, l.Status, l.Error, l.URL, attrs)
	return err
}

// AgentLogFilter picks from an agent's log.
type AgentLogFilter struct {
	Kind string // answer, tool or task; all when empty
	// Failed is only what went wrong.
	Failed bool
	// Text is looked for in the summary, the tool, the error and the link.
	Text   string
	Before int64 // continues a listing below this id
	Limit  int
}

// AgentLogs lists the agent's log, the latest first.
func (s *Store) AgentLogs(ctx context.Context, agentID int64, f AgentLogFilter) ([]AgentLog, error) {
	like := ""
	if t := strings.TrimSpace(f.Text); t != "" {
		like = "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(t) + "%"
	}
	rows, err := s.pool.Query(ctx, `SELECT id, agent_id, ts, kind, source, chat_id, task_id, tool, summary, status, error, url, attrs
	 FROM agent_logs WHERE agent_id = $1 AND ($2 = '' OR kind = $2) AND (NOT $3 OR status IN ('error', 'limit', 'quota', 'missed'))
	   AND ($4 = '' OR summary ILIKE $4 OR tool ILIKE $4 OR error ILIKE $4 OR url ILIKE $4)
	   AND ($5::bigint = 0 OR id < $5)
	 ORDER BY id DESC LIMIT $6`, agentID, f.Kind, f.Failed, like, f.Before, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentLog{}
	for rows.Next() {
		var l AgentLog
		var attrs []byte
		if err := rows.Scan(&l.ID, &l.AgentID, &l.TS, &l.Kind, &l.Source, &l.ChatID, &l.TaskID, &l.Tool, &l.Summary, &l.Status, &l.Error, &l.URL, &attrs); err != nil {
			return nil, err
		}
		json.Unmarshal(attrs, &l.Attrs)
		if l.Attrs == nil {
			l.Attrs = map[string]any{}
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// PruneAgentLogs forgets what agents did before then.
func (s *Store) PruneAgentLogs(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM agent_logs WHERE ts < $1`, before)
	return tag.RowsAffected(), err
}
