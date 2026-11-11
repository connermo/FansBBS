package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrInstructionUnavailable = errors.New("chat is not accepting instructions or queue is full")

type AgentInstruction struct {
	ID          int64             `json:"id"`
	ChatID      int64             `json:"chat_id"`
	Body        string            `json:"body"`
	Attachments []AgentAttachment `json:"attachments,omitempty"`
	Interrupt   bool              `json:"interrupt"`
	Status      string            `json:"status"`
	MessageID   *int64            `json:"message_id,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
}

const instructionColumns = `id,chat_id,body,attachments,interrupt,status,message_id,created_at`

func scanInstruction(row pgx.Row) (*AgentInstruction, error) {
	var q AgentInstruction
	var files []byte
	err := row.Scan(&q.ID, &q.ChatID, &q.Body, &files, &q.Interrupt, &q.Status, &q.MessageID, &q.CreatedAt)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if len(files) > 0 {
		json.Unmarshal(files, &q.Attachments)
	}
	return &q, err
}
func (s *Store) AgentInstructions(ctx context.Context, chatID int64) ([]AgentInstruction, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+instructionColumns+` FROM (SELECT * FROM agent_instructions WHERE chat_id=$1 ORDER BY id DESC LIMIT 50) q ORDER BY id`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentInstruction{}
	for rows.Next() {
		q, err := scanInstruction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *q)
	}
	return out, rows.Err()
}

// Queue and finishing share the chat row lock: an accepted instruction can never
// slip between the final drain and release, including across server instances.
func (s *Store) QueueAgentInstruction(ctx context.Context, q AgentInstruction) (*AgentInstruction, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var available bool
	err = tx.QueryRow(ctx, `SELECT running_since IS NOT NULL AND running_since > now()-interval '`+agentRunLease+`' AND NOT stop_requested
 AND NOT EXISTS (SELECT 1 FROM agent_image_jobs WHERE chat_id=$1 AND status='pending') FROM agent_chats WHERE id=$1 FOR UPDATE`, q.ChatID).Scan(&available)
	if err != nil {
		return nil, err
	}
	if !available {
		return nil, ErrInstructionUnavailable
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM agent_instructions WHERE chat_id=$1 AND status='pending'`, q.ChatID).Scan(&count); err != nil {
		return nil, err
	}
	if count >= 10 {
		return nil, ErrInstructionUnavailable
	}
	files, _ := json.Marshal(q.Attachments)
	out, err := scanInstruction(tx.QueryRow(ctx, `INSERT INTO agent_instructions(chat_id,body,attachments,interrupt) VALUES($1,$2,$3,$4) RETURNING `+instructionColumns, q.ChatID, q.Body, files, q.Interrupt))
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) EditAgentInstruction(ctx context.Context, chatID, id int64, body string, remove bool) (*AgentInstruction, error) {
	// Serializes with consumption so edits cannot overwrite an already received instruction.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var locked int64
	if err = tx.QueryRow(ctx, `SELECT id FROM agent_chats WHERE id=$1 FOR UPDATE`, chatID).Scan(&locked); err != nil {
		return nil, err
	}
	query := `UPDATE agent_instructions SET body=$3 WHERE chat_id=$1 AND id=$2 AND status='pending' RETURNING ` + instructionColumns
	args := []any{chatID, id, body}
	if remove {
		query = `DELETE FROM agent_instructions WHERE chat_id=$1 AND id=$2 AND status='pending' RETURNING ` + instructionColumns
		args = args[:2]
	}
	q, err := scanInstruction(tx.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, err
	}
	return q, tx.Commit(ctx)
}

// TakeAgentInstructions appends user messages only after the entire tool batch
// has results, preserving the model protocol's assistant/tool message ordering.
func (s *Store) TakeAgentInstructions(ctx context.Context, chatID int64) ([]AgentMessage, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var locked int64
	if err = tx.QueryRow(ctx, `SELECT id FROM agent_chats WHERE id=$1 FOR UPDATE`, chatID).Scan(&locked); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+instructionColumns+` FROM agent_instructions WHERE chat_id=$1 AND status='pending' ORDER BY id`, chatID)
	if err != nil {
		return nil, err
	}
	var pending []AgentInstruction
	for rows.Next() {
		q, e := scanInstruction(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		pending = append(pending, *q)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []AgentMessage{}
	for _, q := range pending {
		files, _ := json.Marshal(q.Attachments)
		m, e := scanAgentMessage(tx.QueryRow(ctx, `INSERT INTO agent_messages(chat_id,role,body_md,attachments) VALUES($1,'user',$2,$3) RETURNING `+agentMessageColumns, chatID, q.Body, files))
		if e != nil {
			return nil, e
		}
		if _, e = tx.Exec(ctx, `UPDATE agent_instructions SET status='received',message_id=$2 WHERE id=$1`, q.ID, m.ID); e != nil {
			return nil, e
		}
		out = append(out, *m)
	}
	if len(out) > 0 {
		_, err = tx.Exec(ctx, `UPDATE agent_chats SET last_message_at=now() WHERE id=$1`, chatID)
	}
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) AgentRunSignals(ctx context.Context, chatID int64) (stop, interrupt, pending bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT stop_requested,
 EXISTS(SELECT 1 FROM agent_instructions WHERE chat_id=$1 AND status='pending' AND interrupt),
 EXISTS(SELECT 1 FROM agent_instructions WHERE chat_id=$1 AND status='pending') FROM agent_chats WHERE id=$1`, chatID).Scan(&stop, &interrupt, &pending)
	return
}
func (s *Store) RequestAgentStop(ctx context.Context, chatID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_chats SET stop_requested=true WHERE id=$1 AND running_since IS NOT NULL`, chatID)
	return err
}

// ReleaseAgentChatIfNoInstructions leaves pending tool confirmations intact
// unless an instruction has actually arrived. It does not append user messages.
func (s *Store) ReleaseAgentChatIfNoInstructions(ctx context.Context, chatID int64) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, `SELECT id FROM agent_chats WHERE id=$1 FOR UPDATE`, chatID).Scan(&id); err != nil {
		return false, err
	}
	var pending bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_instructions WHERE chat_id=$1 AND status='pending')`, chatID).Scan(&pending); err != nil {
		return false, err
	}
	if !pending {
		if _, err = tx.Exec(ctx, `UPDATE agent_chats SET running_since=NULL WHERE id=$1`, chatID); err != nil {
			return false, err
		}
	}
	return !pending, tx.Commit(ctx)
}
