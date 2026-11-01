package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const (
	// eventSettle is how long an event waits before it is delivered; see
	// Store.EventsAfter.
	eventSettle     = 400 * time.Millisecond
	eventHeartbeat  = 20 * time.Second
	eventBuffer     = 256
	maxSubscribers  = 2000
	eventRetention  = 7 * 24 * time.Hour
	auditRetention  = 90 * 24 * time.Hour
	pruneInterval   = time.Hour
	eventReplayPage = 500
	// eventAccessCheck is how often a stream looks again at which forums
	// its caller may read, so that a change of access takes effect.
	eventAccessCheck = 30 * time.Second
)

// eventHub fans the change stream out to connected clients. One loop reads
// new events from the database, whichever instance wrote them, so every
// instance serves the same stream.
type eventHub struct {
	store *store.Store
	wake  chan struct{}

	mu   sync.Mutex
	last int64 // every event up to this ID has been broadcast
	subs map[chan store.Event]struct{}
}

func newEventHub(ctx context.Context, st *store.Store) *eventHub {
	h := &eventHub{store: st, wake: make(chan struct{}, 1), subs: map[chan store.Event]struct{}{}}
	go h.run(ctx)
	return h
}

func (h *eventHub) notify() { signalChange(h.wake) }

func (h *eventHub) hasSubscribers() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs) > 0
}

func (h *eventHub) run(ctx context.Context) {
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		for ch := range h.subs {
			close(ch)
		}
		h.subs = nil
	}()
	fallback := time.NewTicker(changeFallback)
	defer fallback.Stop()
	prune := time.NewTicker(pruneInterval)
	defer prune.Stop()
	var timer *time.Timer
	var ready <-chan time.Time
	pendingWake := false
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	arm := func() {
		if ready != nil || !h.hasSubscribers() {
			return
		}
		timer = time.NewTimer(eventSettle + 10*time.Millisecond)
		ready = timer.C
	}
	drain := func() bool {
		worked := false
		for h.hasSubscribers() && ctx.Err() == nil {
			events, err := h.store.EventsAfter(ctx, h.position(), eventSettle, eventReplayPage)
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "event stream: read events", "err", err)
				}
				return worked
			}
			h.broadcast(events)
			worked = worked || len(events) > 0
			if len(events) < eventReplayPage {
				break
			}
		}
		return worked
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-prune.C:
			if err := h.store.Prune(ctx, eventRetention, auditRetention); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "prune events and audit log", "err", err)
			}
		case <-h.wake:
			pendingWake = true
			arm()
		case <-fallback.C:
			if drain() {
				arm()
			}
		case <-ready:
			ready = nil
			// A second pass catches events still inside the settle window when
			// notifications from several transactions were coalesced.
			notified := pendingWake
			pendingWake = false
			if worked := drain(); worked || notified {
				arm()
			}
		}
	}
}

func (h *eventHub) position() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last
}

func (h *eventHub) broadcast(events []store.Event) {
	if len(events) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range events {
		if e.ID <= h.last {
			continue
		}
		for ch := range h.subs {
			select {
			case ch <- e:
			default:
				// A client that cannot keep up is cut off; it reconnects
				// with Last-Event-ID and replays what it missed.
				delete(h.subs, ch)
				close(ch)
			}
		}
		h.last = e.ID
	}
}

// subscribe returns a channel of events after position. The channel is
// closed when the client falls too far behind or the server stops.
func (h *eventHub) subscribe(ctx context.Context) (ch chan store.Event, position int64, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil || len(h.subs) >= maxSubscribers {
		return nil, 0, false
	}
	// The first live subscriber starts at the current committed position.
	// While nobody is subscribed the hub does not read the events table.
	if len(h.subs) == 0 {
		queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		latest, err := h.store.LatestEventID(queryCtx)
		cancel()
		if err != nil {
			return nil, 0, false
		}
		h.last = latest
	}
	ch = make(chan store.Event, eventBuffer)
	h.subs[ch] = struct{}{}
	h.notify()
	return ch, h.last, true
}

func (h *eventHub) unsubscribe(ch chan store.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

// serveEvents is the Server-Sent Events endpoint. A client that reconnects
// with Last-Event-ID gets everything it missed, as far back as events are
// kept.
func (s *Server) serveEvents(w http.ResponseWriter, r *http.Request) {
	var forumID int64
	if v := r.URL.Query().Get("forum_id"); v != "" {
		var err error
		if forumID, err = strconv.ParseInt(v, 10, 64); err != nil || forumID < 1 {
			writeError(w, newError(http.StatusBadRequest, "", "forum_id must be a forum's ID"))
			return
		}
	}
	resume := r.Header.Get("Last-Event-ID")
	if resume == "" {
		resume = r.URL.Query().Get("last_event_id")
	}
	var cursor int64 = -1
	if resume != "" {
		var err error
		if cursor, err = strconv.ParseInt(resume, 10, 64); err != nil || cursor < 0 {
			writeError(w, newError(http.StatusBadRequest, "", "Last-Event-ID must be the id of an event received earlier"))
			return
		}
	}

	ch, position, ok := s.events.subscribe(r.Context())
	if !ok {
		w.Header().Set("Retry-After", "10")
		writeError(w, newError(http.StatusServiceUnavailable, "", "too many event stream connections; retry later"))
		return
	}
	defer s.events.unsubscribe(ch)

	// The stream outlives the server's write timeout for ordinary responses.
	// The same goes for the read timeout, which would otherwise end the
	// request while the server is still watching for the client to hang up.
	rc := http.NewResponseController(w)
	rc.SetWriteDeadline(time.Time{})
	rc.SetReadDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")

	// Only events in forums the caller may read go out.
	ctx := r.Context()
	viewer := viewerID(ctx)
	var readable map[int64]bool
	var checked time.Time
	send := func(e store.Event) error {
		if forumID != 0 && e.ForumID != forumID {
			return nil
		}
		if time.Since(checked) > eventAccessCheck {
			var err error
			if readable, err = s.store.ReadableForums(ctx, viewer); err != nil {
				return err
			}
			checked = time.Now()
		}
		if !readable[e.ForumID] {
			return nil
		}
		data, _ := json.Marshal(e)
		_, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.ID, e.Type, data)
		return err
	}

	// Catch up from the database to where the live feed takes over.
	for cursor >= 0 && cursor < position {
		events, err := s.store.EventsAfter(ctx, cursor, 0, eventReplayPage)
		if err != nil || len(events) == 0 {
			break
		}
		for _, e := range events {
			if e.ID > position {
				break
			}
			if send(e) != nil {
				return
			}
			cursor = e.ID
		}
		if events[len(events)-1].ID >= position {
			break
		}
	}
	if rc.Flush() != nil {
		return
	}

	heartbeat := time.NewTicker(eventHeartbeat)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e, open := <-ch:
			if !open {
				return
			}
			if send(e) != nil {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		}
		if rc.Flush() != nil {
			return
		}
	}
}
