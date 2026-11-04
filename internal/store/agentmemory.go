package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"sort"
	"time"
)

// Agent memories belong to the person talking to this agent, not its owner.
type AgentMemoryItem struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Text      string     `json:"text"`
	ChatID    int64      `json:"chat_id,omitempty"`
	UpdatedAt time.Time  `json:"updated_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Manual    bool       `json:"manual"`
}
type AgentMemory struct {
	Enabled  bool              `json:"enabled"`
	Revision int64             `json:"revision"`
	Items    []AgentMemoryItem `json:"items"`
}

func (s *Store) AgentMemory(ctx context.Context, agent, user int64) (*AgentMemory, error) {
	m := &AgentMemory{Enabled: true, Items: []AgentMemoryItem{}}
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT enabled, revision, items FROM agent_memories WHERE agent_id=$1 AND user_id=$2`, agent, user).Scan(&m.Enabled, &m.Revision, &raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return m, nil
		}
		return nil, err
	}
	if err = json.Unmarshal(raw, &m.Items); err != nil {
		return nil, err
	}
	items := m.Items[:0]
	for _, item := range m.Items {
		if item.ExpiresAt == nil || item.ExpiresAt.After(time.Now()) {
			items = append(items, item)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].UpdatedAt.Before(items[j].UpdatedAt) })
	m.Items = items
	return m, nil
}

// Manual edits invalidate any extraction already in flight. Automatic writes
// compare the revision and source message so deleted or rewritten turns cannot
// restore forgotten information.
func (s *Store) SaveAgentMemory(ctx context.Context, agent, user int64, m *AgentMemory, chat, message int64) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO agent_memories(agent_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, agent, user)
	if err != nil {
		return false, err
	}
	var rev int64
	if err = tx.QueryRow(ctx, `SELECT revision FROM agent_memories WHERE agent_id=$1 AND user_id=$2 FOR UPDATE`, agent, user).Scan(&rev); err != nil {
		return false, err
	}
	if rev != m.Revision {
		return false, nil
	}
	if chat != 0 {
		var valid bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_chats c JOIN agents a ON a.id=c.agent_id WHERE c.id=$1 AND c.agent_id=$2 AND c.user_id=$3 AND c.deleted_at IS NULL AND a.deleted_at IS NULL AND (SELECT max(id) FROM agent_messages WHERE chat_id=c.id)=$4)`, chat, agent, user, message).Scan(&valid)
		if err != nil {
			return false, err
		}
		if !valid {
			return false, nil
		}
	}
	raw, err := json.Marshal(m.Items)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE agent_memories SET enabled=$3,items=$4,revision=revision+1 WHERE agent_id=$1 AND user_id=$2`, agent, user, m.Enabled, raw)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
