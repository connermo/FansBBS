package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// stream reads Server-Sent Events off a connection.
type stream struct {
	events chan store.Event
	cancel context.CancelFunc
}

func openStream(t *testing.T, base, query, lastEventID string) *stream {
	t.Helper()
	return openStreamAs(t, client{t: t, base: base}, query, lastEventID)
}

// openStreamAs opens the stream with the client's token, if it has one.
func openStreamAs(t *testing.T, c client, query, lastEventID string) *stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/v1/events"+query, nil)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("event stream: status %d, type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	st := &stream{events: make(chan store.Event, 32), cancel: cancel}
	go func() {
		defer resp.Body.Close()
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			if data, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
				var e store.Event
				if json.Unmarshal([]byte(data), &e) == nil {
					st.events <- e
				}
			}
		}
	}()
	t.Cleanup(cancel)
	return st
}

func (st *stream) next(t *testing.T) store.Event {
	t.Helper()
	select {
	case e := <-st.events:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5s")
		return store.Event{}
	}
}

func (st *stream) quiet(t *testing.T) {
	t.Helper()
	select {
	case e := <-st.events:
		t.Fatalf("unexpected event %+v", e)
	case <-time.After(time.Second):
	}
}

func TestEventStream(t *testing.T) {
	s, _ := newSite(t)
	before := s.post(t, s.user, s.kernel, "连接之前的帖子")
	time.Sleep(time.Second) // let the hub pass it

	all := openStream(t, s.anon.base, "", "")
	desktopOnly := openStream(t, s.anon.base, fmt.Sprintf("?forum_id=%d", s.desktop), "")

	post := s.post(t, s.user, s.kernel, "新帖")
	e1 := all.next(t)
	if e1.Type != "post.created" || e1.PostID != post || e1.ForumID != s.kernel {
		t.Fatalf("first event = %+v", e1)
	}
	comment := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "回复"}).want(t, 201, "").id()
	if e := all.next(t); e.Type != "comment.created" || e.CommentID == nil || *e.CommentID != comment || e.ID <= e1.ID {
		t.Fatalf("second event = %+v", e)
	}
	s.user.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", post), map[string]any{"title": "新帖（改）"}).want(t, 200, "")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", comment), nil).want(t, 204, "")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 204, "")
	for _, want := range []string{"post.updated", "comment.deleted", "post.deleted"} {
		if e := all.next(t); e.Type != want {
			t.Fatalf("event = %+v, want %s", e, want)
		}
	}
	// The filtered stream saw none of that, and does see its own forum.
	desktopOnly.quiet(t)
	other := s.post(t, s.user, s.desktop, "桌面新帖")
	if e := desktopOnly.next(t); e.PostID != other {
		t.Fatalf("filtered stream event = %+v", e)
	}
	all.next(t)

	// Resuming replays everything after the given event, and nothing before.
	all.cancel()
	resumed := openStream(t, s.anon.base, "", fmt.Sprint(e1.ID))
	for _, want := range []string{"comment.created", "post.updated", "comment.deleted", "post.deleted", "post.created"} {
		if e := resumed.next(t); e.Type != want {
			t.Fatalf("replayed event = %+v, want %s", e, want)
		}
	}
	later := s.post(t, s.user, s.kernel, "续传之后的帖子")
	if e := resumed.next(t); e.PostID != later {
		t.Fatalf("live event after replay = %+v", e)
	}
	resumed.quiet(t)

	// From the beginning: the post made before anyone connected is there.
	fromStart := openStream(t, s.anon.base, "", "0")
	if e := fromStart.next(t); e.PostID != before || e.Type != "post.created" {
		t.Fatalf("first event ever = %+v", e)
	}

	resp, err := http.Get(s.anon.base + "/api/v1/events?forum_id=abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("bad forum_id = %d, want 400", resp.StatusCode)
	}
}

func TestPrune(t *testing.T) {
	s, st := newSite(t)
	ctx := context.Background()
	s.post(t, s.user, s.kernel, "留下一条事件")
	secret, _ := agentToken(t, s.user, "bot", "read")
	s.anon.as(secret).do("GET", "/api/v1/forums", nil).want(t, 200, "")

	count := func() (events, calls int) {
		t.Helper()
		list, err := st.EventsAfter(ctx, 0, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		// The audit log is written in batches, a moment after the call.
		var audit []store.AuditEntry
		for i := 0; i < 50; i++ {
			if audit, err = st.ListAudit(ctx, store.AuditFilter{}, 0, 100); err != nil {
				t.Fatal(err)
			}
			if len(audit) > 0 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		return len(list), len(audit)
	}

	if events, calls := count(); events == 0 || calls == 0 {
		t.Fatalf("before pruning: %d events, %d audited calls", events, calls)
	}
	// Recent rows stay.
	if err := st.Prune(ctx, time.Hour, time.Hour); err != nil {
		t.Fatal(err)
	}
	if events, calls := count(); events == 0 || calls == 0 {
		t.Fatalf("pruned too much: %d events, %d audited calls", events, calls)
	}
	// Each log has its own age limit.
	if err := st.Prune(ctx, 0, time.Hour); err != nil {
		t.Fatal(err)
	}
	if events, calls := count(); events != 0 || calls == 0 {
		t.Fatalf("after pruning events: %d events, %d audited calls", events, calls)
	}
}
