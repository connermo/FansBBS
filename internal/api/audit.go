package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
	"github.com/danielgtaylor/huma/v2"
)

// auditor records calls made with agent tokens. Entries are queued and
// written in batches so that logging costs a request nothing but a channel
// send; under a flood that outruns the database the newest are dropped
// rather than slowing the API down.
type auditor struct {
	store *store.Store
	queue chan store.NewAuditEntry
}

func newAuditor(ctx context.Context, st *store.Store) *auditor {
	a := &auditor{store: st, queue: make(chan store.NewAuditEntry, 4096)}
	go a.run(ctx)
	return a
}

// record notes one call. It does nothing for sessions of people.
func (a *auditor) record(p *principal, action string, status int) {
	if p == nil || !p.isAgent() {
		return
	}
	select {
	case a.queue <- store.NewAuditEntry{TokenID: p.TokenID, UserID: p.User.ID, Action: action, Status: status, At: time.Now()}:
	default:
		slog.Warn("audit log queue is full; dropping an entry", "token_id", p.TokenID, "action", action)
	}
}

func (a *auditor) run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var batch []store.NewAuditEntry
	flush := func() {
		if len(batch) == 0 {
			return
		}
		// The request context is gone by now, and on shutdown so is ctx. The
		// last batch then races the database pool being closed; losing it is
		// accepted, so that failure is not reported.
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := a.store.InsertAudit(writeCtx, batch); err != nil && ctx.Err() == nil {
			slog.Error("write audit log", "err", err, "entries", len(batch))
		}
		batch = batch[:0]
	}
	for {
		select {
		case e := <-a.queue:
			if batch = append(batch, e); len(batch) >= 500 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-ctx.Done():
			flush()
			return
		}
	}
}

type adminTokensOutput struct {
	Body struct {
		Items      []store.OwnedToken `json:"items"`
		NextCursor string             `json:"next_cursor,omitempty"`
	}
}

type auditInput struct {
	PageInput
	TokenID int64 `query:"token_id" minimum:"1" doc:"Only calls made with this token."`
}

type tokenCallsInput struct {
	PageInput
	ID int64 `path:"id"`
}

type auditOutput struct {
	Body struct {
		Items      []store.AuditEntry `json:"items"`
		NextCursor string             `json:"next_cursor,omitempty"`
	}
}

func (s *Server) listAudit(ctx context.Context, f store.AuditFilter, page PageInput) (*auditOutput, error) {
	before, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	entries, err := s.store.ListAudit(ctx, f, before, page.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "token")
	}
	out := &auditOutput{}
	if len(entries) > page.Limit {
		entries = entries[:page.Limit]
		out.Body.NextCursor = encodeCursor(entries[len(entries)-1].ID)
	}
	out.Body.Items = entries
	return out, nil
}

func (s *Server) registerAudit(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-token-calls",
		Method:      http.MethodGet,
		Path:        "/api/v1/tokens/{id}/calls",
		Summary:     "Calls made with one of your agent tokens, newest first",
		Tags:        []string{"tokens"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *tokenCallsInput) (*auditOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		// Filtering by owner as well keeps other users' tokens out of reach.
		return s.listAudit(ctx, store.AuditFilter{TokenID: in.ID, OwnerID: p.User.ID}, in.PageInput)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-all-agent-tokens",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/tokens",
		Summary:     "Every user's agent tokens (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *PageInput) (*adminTokensOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		tokens, err := s.store.ListAllAgentTokens(ctx, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "token")
		}
		out := &adminTokensOutput{}
		if len(tokens) > in.Limit {
			tokens = tokens[:in.Limit]
			out.Body.NextCursor = encodeCursor(tokens[len(tokens)-1].ID)
		}
		out.Body.Items = tokens
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "ban-agent-token",
		Method:        http.MethodDelete,
		Path:          "/api/v1/admin/tokens/{id}",
		Summary:       "Revoke any user's agent token (administrators)",
		Tags:          []string{"administration"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tokenIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.BanAgentToken(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "token")
		}
		s.logAction(ctx, "token.ban", target{"token", in.ID, ""}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-audit-log",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/audit",
		Summary:     "Calls made with agent tokens, newest first (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *auditInput) (*auditOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		return s.listAudit(ctx, store.AuditFilter{TokenID: in.TokenID}, in.PageInput)
	})
}
