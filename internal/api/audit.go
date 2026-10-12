package api

import (
	"context"
	"log/slog"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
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
