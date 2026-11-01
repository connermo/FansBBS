package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ListenChanges holds a dedicated session, never a pooled query connection.
// An empty notification means LISTEN is ready: callers must catch up from
// durable state on initial connection and every reconnect. Payloads contain
// only a wake-up category, never post contents or user credentials.
func (s *Store) ListenChanges(ctx context.Context, notify func(string)) error {
	cfg := s.pool.Config().ConnConfig.Copy()
	cfg.RuntimeParams["application_name"] = "fansbbs-listener"
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, err := pgx.ConnectConfig(connectCtx, cfg)
	cancel()
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn.Close(closeCtx)
	}()
	if _, err = conn.Exec(ctx, "LISTEN fansbbs_changes"); err != nil {
		return err
	}
	notify("")
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		notify(n.Payload)
	}
}

// WebhookSchedule reports whether deliveries are enabled and the earliest
// lease/retry expiry among hooks with a backlog. NULL means no pending work.
func (s *Store) WebhookSchedule(ctx context.Context) (active bool, next *time.Time, err error) {
	err = s.pool.QueryRow(ctx, `SELECT COALESCE(bool_or(active), false),
  min(next_attempt_at) FILTER (WHERE active AND position < (SELECT COALESCE(max(id),0) FROM events))
  FROM webhooks`).Scan(&active, &next)
	return
}
