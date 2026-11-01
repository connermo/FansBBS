package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrImageQuota = errors.New("image quota exceeded")
var ErrImageBusy = errors.New("chat is busy")

type AgentImageJob struct {
	ID                 int64     `json:"id"`
	ChatID             int64     `json:"chat_id"`
	UserID             int64     `json:"-"`
	ModelID            int64     `json:"model_id"`
	Model              string    `json:"model"`
	Prompt             string    `json:"prompt"`
	RequestKey         string    `json:"-"`
	UserMessageID      int64     `json:"user_message_id"`
	AssistantMessageID int64     `json:"assistant_message_id"`
	Status             string    `json:"status" enum:"pending,done,error,stopped"`
	ImagePath          string    `json:"image_path,omitempty"`
	Error              string    `json:"error,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

const imageJobColumns = `id,chat_id,user_id,model_id,model,prompt,request_key,COALESCE(user_message_id,0),COALESCE(assistant_message_id,0),status,image_path,error,created_at`

func scanImageJob(row pgx.Row) (*AgentImageJob, error) {
	var j AgentImageJob
	err := row.Scan(&j.ID, &j.ChatID, &j.UserID, &j.ModelID, &j.Model, &j.Prompt, &j.RequestKey, &j.UserMessageID, &j.AssistantMessageID, &j.Status, &j.ImagePath, &j.Error, &j.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &j, err
}

func (s *Store) CreateAgentImageJob(ctx context.Context, j AgentImageJob, limit int) (*AgentImageJob, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)
	// Serialize image requests for one user across app instances.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, -j.UserID); err != nil {
		return nil, false, err
	}
	old, err := scanImageJob(tx.QueryRow(ctx, `SELECT `+imageJobColumns+` FROM agent_image_jobs WHERE chat_id=$1 AND request_key=$2`, j.ChatID, j.RequestKey))
	if err == nil {
		if old.ModelID != j.ModelID || old.Prompt != j.Prompt {
			return nil, false, ErrIdempotencyMismatch
		}
		return old, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, false, err
	}
	if limit >= 0 {
		var count int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM agent_image_jobs WHERE user_id=$1 AND created_at>=current_date`, j.UserID).Scan(&count); err != nil {
			return nil, false, err
		}
		if count >= limit {
			return nil, false, ErrImageQuota
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE agent_chats SET running_since=now() WHERE id=$1 AND (running_since IS NULL OR running_since<now()-interval '`+agentRunLease+`')`, j.ChatID)
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() == 0 {
		return nil, false, ErrImageBusy
	}
	if err = tx.QueryRow(ctx, `INSERT INTO agent_messages(chat_id,role,body_md,status,image_generated) VALUES($1,'user',$2,'done',true) RETURNING id`, j.ChatID, "生成图片："+j.Prompt).Scan(&j.UserMessageID); err != nil {
		return nil, false, err
	}
	if err = tx.QueryRow(ctx, `INSERT INTO agent_messages(chat_id,role,status,model,image_generated) VALUES($1,'assistant','streaming',$2,true) RETURNING id`, j.ChatID, j.Model).Scan(&j.AssistantMessageID); err != nil {
		return nil, false, err
	}
	title := []rune(strings.Join(strings.Fields(j.Prompt), " "))
	if len(title) > 36 {
		title = title[:36]
	}
	if _, err = tx.Exec(ctx, `UPDATE agent_chats SET last_message_at=now(),title=CASE WHEN title='' THEN $2 ELSE title END WHERE id=$1`, j.ChatID, "生图 · "+string(title)); err != nil {
		return nil, false, err
	}
	out, err := scanImageJob(tx.QueryRow(ctx, `INSERT INTO agent_image_jobs(chat_id,user_id,model_id,model,prompt,request_key,user_message_id,assistant_message_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+imageJobColumns, j.ChatID, j.UserID, j.ModelID, j.Model, j.Prompt, j.RequestKey, j.UserMessageID, j.AssistantMessageID))
	if err != nil {
		return nil, false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return out, true, nil
}
func (s *Store) AgentImageJob(ctx context.Context, id, userID int64) (*AgentImageJob, error) {
	return scanImageJob(s.pool.QueryRow(ctx, `SELECT `+imageJobColumns+` FROM agent_image_jobs WHERE id=$1 AND user_id=$2 AND EXISTS(SELECT 1 FROM agent_chats WHERE id=chat_id AND deleted_at IS NULL)`, id, userID))
}
func (s *Store) FinishAgentImageJob(ctx context.Context, j *AgentImageJob, status, path, body, reason string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE agent_image_jobs SET status=$2,image_path=$3,error=$4 WHERE id=$1 AND status='pending'`, j.ID, status, path, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	messageError := reason
	if status == "stopped" {
		messageError = ""
	}
	if _, err = tx.Exec(ctx, `UPDATE agent_messages SET status=$2,body_md=$3,error=$4,updated_at=now() WHERE id=$1`, j.AssistantMessageID, status, body, messageError); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE agent_chats SET running_since=NULL,last_message_at=now() WHERE id=$1 AND running_since<=$2`, j.ChatID, j.CreatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Expired jobs were interrupted by a restart. Do not replay a paid request.
func (s *Store) ExpireAgentImageJobs(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `WITH expired AS (
 UPDATE agent_image_jobs SET status='error',error='图片生成中断，请重新发起生成' WHERE status='pending' AND created_at<now()-interval '4 minutes' RETURNING chat_id,assistant_message_id,created_at
 ), messages AS (
 UPDATE agent_messages m SET status='error',error='图片生成中断，请重新发起生成',updated_at=now() FROM expired e WHERE m.id=e.assistant_message_id
 ) UPDATE agent_chats c SET running_since=NULL FROM expired e WHERE c.id=e.chat_id AND c.running_since<=e.created_at`)
	return err
}
