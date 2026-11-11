package api

import (
	"context"
	"errors"
	"strconv"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
	"git.cocotask.com/connermo/fansbbs/internal/store"
	"github.com/danielgtaylor/huma/v2"
)

type instructionInput struct {
	ID            int64 `path:"id"`
	InstructionID int64 `path:"instruction_id"`
}
type instructionOutput struct{ Body *store.AgentInstruction }
type instructionsOutput struct {
	Body struct {
		Items []store.AgentInstruction `json:"items"`
	}
}
type queueInstructionInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Body        string                  `json:"body"`
		Attachments []store.AgentAttachment `json:"attachments,omitempty"`
		Interrupt   bool                    `json:"interrupt,omitempty"`
	}
}
type editInstructionInput struct {
	ID            int64 `path:"id"`
	InstructionID int64 `path:"instruction_id"`
	Body          struct {
		Body string `json:"body" minLength:"1" maxLength:"8000"`
	}
}

func (s *Server) registerAgentInstructions(api huma.API) {
	auth := func(ctx context.Context, id int64) error {
		p, err := requireHuman(ctx)
		if err != nil {
			return err
		}
		_, err = s.ownChat(ctx, p, id)
		return err
	}
	huma.Register(api, huma.Operation{OperationID: "list-agent-instructions", Method: "GET", Path: "/api/v1/agent-chats/{id}/instructions", Tags: []string{"agents"}, Security: bearerAuth}, func(ctx context.Context, in *agentIDInput) (*instructionsOutput, error) {
		if err := auth(ctx, in.ID); err != nil {
			return nil, err
		}
		items, err := s.store.AgentInstructions(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "instruction")
		}
		out := &instructionsOutput{}
		out.Body.Items = items
		return out, nil
	})
	huma.Register(api, huma.Operation{OperationID: "queue-agent-instruction", Method: "POST", Path: "/api/v1/agent-chats/{id}/instructions", DefaultStatus: 201, Tags: []string{"agents"}, Security: bearerAuth}, func(ctx context.Context, in *queueInstructionInput) (*instructionOutput, error) {
		if err := auth(ctx, in.ID); err != nil {
			return nil, err
		}
		said := agentSaid{Body: in.Body.Body, Attachments: in.Body.Attachments}
		text, files, e := said.check()
		if e != nil {
			return nil, e
		}
		p, _ := requireHuman(ctx)
		if _, _, ok := s.allow(ctx, "agent-msg:"+strconv.FormatInt(p.User.ID, 10), agentPerMinute); !ok {
			return nil, newError(429, "", "消息发得太快了，请稍等一下")
		}
		q, err := s.store.QueueAgentInstruction(ctx, store.AgentInstruction{ChatID: in.ID, Body: text, Attachments: files, Interrupt: in.Body.Interrupt})
		if errors.Is(err, store.ErrInstructionUnavailable) {
			return nil, newError(409, "instruction_unavailable", "当前执行已结束、正在停止或生成图片，或已有 10 条待接收指令；请刷新后重试")
		}
		if err != nil {
			return nil, storeError(ctx, err, "instruction")
		}
		return &instructionOutput{Body: q}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "edit-agent-instruction", Method: "PUT", Path: "/api/v1/agent-chats/{id}/instructions/{instruction_id}", Tags: []string{"agents"}, Security: bearerAuth}, func(ctx context.Context, in *editInstructionInput) (*instructionOutput, error) {
		if err := auth(ctx, in.ID); err != nil {
			return nil, err
		}
		text, _, e := (agentSaid{Body: in.Body.Body}).check()
		if e != nil {
			return nil, e
		}
		q, err := s.store.EditAgentInstruction(ctx, in.ID, in.InstructionID, text, false)
		if errors.Is(err, store.ErrNotFound) {
			return nil, newError(409, "instruction_received", "指令已被接收或撤回，请刷新后查看")
		}
		if err != nil {
			return nil, storeError(ctx, err, "instruction")
		}
		return &instructionOutput{Body: q}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "withdraw-agent-instruction", Method: "DELETE", Path: "/api/v1/agent-chats/{id}/instructions/{instruction_id}", DefaultStatus: 204, Tags: []string{"agents"}, Security: bearerAuth}, func(ctx context.Context, in *instructionInput) (*struct{}, error) {
		if err := auth(ctx, in.ID); err != nil {
			return nil, err
		}
		_, err := s.store.EditAgentInstruction(ctx, in.ID, in.InstructionID, "", true)
		if errors.Is(err, store.ErrNotFound) {
			return nil, newError(409, "instruction_received", "指令已被接收或撤回，请刷新后查看")
		}
		if err != nil {
			return nil, storeError(ctx, err, "instruction")
		}
		return nil, nil
	})
}

// Poll the database, not an instance-local run, so a command sent through
// another replica can also interrupt a provider that has stopped emitting tokens.
func (s *Server) instructionStream(ctx context.Context, t *agentTurn, req llm.Request, onDelta func(llm.Delta) error) (*llm.Result, error) {
	streamCtx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(agentStopCheck)
		defer ticker.Stop()
		for {
			select {
			case <-streamCtx.Done():
				return
			case <-ticker.C:
				stop, interrupt, _, err := s.store.AgentRunSignals(streamCtx, t.chat.ID)
				if err != nil {
					continue
				}
				if stop {
					cancel(errAgentStopped)
					return
				}
				if interrupt {
					cancel(errAgentInterrupted)
					return
				}
			}
		}
	}()
	res, err := t.client.Stream(streamCtx, t.ep, req, onDelta)
	cause := context.Cause(streamCtx)
	cancel(nil)
	<-done
	if errors.Is(cause, errAgentStopped) || errors.Is(cause, errAgentInterrupted) {
		return res, cause
	}
	return res, err
}
