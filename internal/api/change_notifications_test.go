package api_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"github.com/jackc/pgx/v5"
)

func notificationControl(t *testing.T) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

func TestChangeNotificationsCommitAndRollback(t *testing.T) {
	s, st := newSite(t)
	conn := notificationControl(t)
	ctx, cancel := context.WithCancel(context.Background())
	changes := make(chan string, 16)
	done := make(chan error, 1)
	go func() { done <- st.ListenChanges(ctx, func(kind string) { changes <- kind }) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("listener did not stop")
		}
	})
	next := func(want string) {
		t.Helper()
		select {
		case got := <-changes:
			if got != want {
				t.Fatalf("notification %q, want %q", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("missing notification %q", want)
		}
	}
	quiet := func() {
		t.Helper()
		select {
		case got := <-changes:
			t.Fatalf("unexpected notification %q", got)
		case <-time.After(150 * time.Millisecond):
		}
	}
	next("") // LISTEN committed before inspecting or changing durable state.
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO events(type,forum_id,post_id) VALUES('post.created',$1,900001)`, s.kernel); err != nil {
		t.Fatal(err)
	}
	quiet() // No notification before commit.
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	quiet() // Rollback never wakes consumers.
	tx, err = conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO events(type,forum_id,post_id) VALUES('post.created',$1,900002),('post.created',$1,900003)`, s.kernel); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	next("events")
	quiet() // A transaction's duplicate wake-ups coalesce, rows do not.
	events, err := st.EventsAfter(ctx, 0, 0, 100)
	if err != nil || len(events) != 2 {
		t.Fatalf("durable events: %v, %v", events, err)
	}
}

func TestEventNotificationReconnect(t *testing.T) {
	s, _ := newSite(t)
	conn := notificationControl(t)
	live := openStream(t, s.anon.base, "", "")
	ctx := context.Background()
	var pid int32
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		err := conn.QueryRow(ctx, `SELECT pid FROM pg_stat_activity WHERE datname=current_database() AND application_name='fansbbs-listener' ORDER BY backend_start DESC LIMIT 1`).Scan(&pid)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("notification listener did not connect")
	}
	var killed bool
	if err := conn.QueryRow(ctx, `SELECT pg_terminate_backend($1)`, pid).Scan(&killed); err != nil || !killed {
		t.Fatalf("terminate listener: %v", err)
	}
	// This commit happens during the reconnect gap. NOTIFY alone cannot replay
	// it, so the new LISTEN session must wake a read from the saved event cursor.
	post := s.post(t, s.user, s.kernel, "监听断线期间发布的帖子")
	if e := live.next(t); e.PostID != post {
		t.Fatalf("reconnect lost event: %+v", e)
	}
	live.quiet(t)
}

func TestWebhookNotificationDrainsBatches(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{WebhookAllowPrivate: true})
	receiver := newReceiver(t)
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": receiver.URL}).want(t, 201, "")
	conn := notificationControl(t)
	// One notification must drain a backlog larger than webhookBatch, even
	// without subsequent forum writes to wake the next batch.
	if _, err := conn.Exec(context.Background(), `INSERT INTO events(type,forum_id,post_id) SELECT 'post.created',$1,900000+n FROM generate_series(1,65) n`, s.kernel); err != nil {
		t.Fatal(err)
	}
	seen := map[float64]bool{}
	for range 65 {
		_, _, body := receiver.next(t)
		id, ok := body["post_id"].(float64)
		if !ok || seen[id] {
			t.Fatalf("invalid/duplicate delivery: %v", body)
		}
		seen[id] = true
	}
	receiver.quiet(t, 500*time.Millisecond)
	if len(seen) != 65 {
		t.Fatal(fmt.Sprintf("got %d events", len(seen)))
	}
}

func TestWebhookNewEventPreemptsRetryTimer(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{WebhookAllowPrivate: true})
	failing := newReceiver(t)
	failing.status.Store(500)
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": failing.URL}).want(t, 201, "")
	s.post(t, s.mod, s.kernel, "触发一次投递失败")
	failing.next(t)
	recorded := false
	for range 60 {
		hooks := s.user.do("GET", "/api/v1/webhooks", nil).want(t, 200, "").items()
		if hooks[0].(map[string]any)["failures"] == float64(1) {
			recorded = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !recorded {
		t.Fatal("failure was not recorded")
	}
	healthy := newReceiver(t)
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": healthy.URL}).want(t, 201, "")
	wanted := s.post(t, s.mod, s.kernel, "新事件不能等另一个订阅的重试")
	_, _, body := healthy.next(t)
	if body["post_id"] != float64(wanted) {
		t.Fatalf("wrong event: %v", body)
	}
}

func TestWebhookScheduledRetryWake(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{WebhookAllowPrivate: true})
	receiver := newReceiver(t)
	receiver.status.Store(500)
	made := s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": receiver.URL}).want(t, 201, "")
	wanted := s.post(t, s.mod, s.kernel, "到期自动重试")
	receiver.next(t)
	for range 60 {
		hooks := s.user.do("GET", "/api/v1/webhooks", nil).want(t, 200, "").items()
		if hooks[0].(map[string]any)["failures"] == float64(1) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	conn := notificationControl(t)
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(context.Background(), `UPDATE webhooks SET next_attempt_at=clock_timestamp()+interval '1 second' WHERE id=$1`, made.id()); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(context.Background(), `SELECT pg_notify('fansbbs_changes','webhooks')`); err != nil {
		t.Fatal(err)
	}
	receiver.status.Store(204)
	start := time.Now()
	if err = tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, _, body := receiver.next(t)
	if body["post_id"] != float64(wanted) {
		t.Fatalf("wrong retry: %v", body)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Fatal("retry ran before it was due")
	}
}
