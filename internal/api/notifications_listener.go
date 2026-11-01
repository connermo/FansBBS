package api

import (
	"context"
	"log/slog"
	"time"
)

const changeFallback = 30 * time.Second

// One LISTEN session per instance fans wake-ups out to local workers.
// Startup/reconnect always rechecks durable state, even with no new NOTIFY.
func (s *Server) listenChanges(ctx context.Context) {
	delay := time.Second
	for ctx.Err() == nil {
		err := s.store.ListenChanges(ctx, func(kind string) {
			switch kind {
			case "":
				delay = time.Second
				s.events.notify()
				signalChange(s.webhooks.wake)
			case "events":
				s.events.notify()
				signalChange(s.webhooks.events)
			case "webhooks":
				signalChange(s.webhooks.wake)
			}
		})
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "database notifications disconnected; reconnecting", "err", err, "retry_in", delay)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func signalChange(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
