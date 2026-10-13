package api_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

// receiver is a webhook endpoint that records what it is sent.
type receiver struct {
	*httptest.Server
	status   atomic.Int32
	requests chan *http.Request
	bodies   chan []byte
}

func newReceiver(t *testing.T) *receiver {
	r := &receiver{requests: make(chan *http.Request, 50), bodies: make(chan []byte, 50)}
	r.status.Store(204)
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.requests <- req
		r.bodies <- body
		w.WriteHeader(int(r.status.Load()))
	}))
	t.Cleanup(r.Close)
	return r
}

// next waits for a delivery and returns its headers and decoded body.
func (r *receiver) next(t *testing.T) (http.Header, []byte, map[string]any) {
	t.Helper()
	select {
	case req := <-r.requests:
		raw := <-r.bodies
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("delivery body %q: %v", raw, err)
		}
		return req.Header, raw, body
	case <-time.After(8 * time.Second):
		t.Fatal("no webhook delivery arrived")
		return nil, nil, nil
	}
}

func (r *receiver) quiet(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case <-r.requests:
		t.Fatalf("unexpected webhook delivery: %s", <-r.bodies)
	case <-time.After(d):
	}
}

func TestWebhooks(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{WebhookAllowPrivate: true})
	hookServer := newReceiver(t)

	s.anon.do("POST", "/api/v1/webhooks", map[string]any{"url": hookServer.URL}).want(t, 401, "")
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": "ftp://example.com/x"}).want(t, 422, "")
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": hookServer.URL, "forum_id": 9999}).want(t, 404, "")
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": hookServer.URL, "events": []string{"post.exploded"}}).want(t, 422, "")

	// Events from before the webhook existed are not sent.
	s.post(t, s.mod, s.kernel, "注册之前的帖子")
	created := s.user.do("POST", "/api/v1/webhooks", map[string]any{
		"url": hookServer.URL + "/hook", "events": []string{"post.created"}, "forum_id": s.kernel,
	}).want(t, 201, "")
	hookID, secret := created.id(), created.body["secret"].(string)
	if !strings.HasPrefix(secret, "whsec_") || created.body["active"] != true {
		t.Fatalf("created webhook = %v", created.body)
	}
	listed := s.user.do("GET", "/api/v1/webhooks", nil).want(t, 200, "").items()
	if len(listed) != 1 || listed[0].(map[string]any)["secret"] != nil {
		t.Errorf("listed webhooks = %v", listed)
	}
	if items := s.mod.do("GET", "/api/v1/webhooks", nil).want(t, 200, "").items(); len(items) != 0 {
		t.Errorf("another user sees the webhook: %v", items)
	}
	hookPath := fmt.Sprintf("/api/v1/webhooks/%d", hookID)
	s.mod.do("DELETE", hookPath, nil).want(t, 404, "")
	s.mod.do("POST", hookPath+"/test", nil).want(t, 404, "")

	// Only what was asked for arrives: this forum, this event type.
	s.post(t, s.mod, s.desktop, "别的版块")
	wanted := s.post(t, s.mod, s.kernel, "内核版块的新帖")
	s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", wanted), map[string]any{"body": "回复不在订阅里"}).want(t, 201, "")
	header, raw, body := hookServer.next(t)
	if body["type"] != "post.created" || body["post_id"] != float64(wanted) || body["forum_id"] != float64(s.kernel) {
		t.Errorf("delivery = %v", body)
	}
	if header.Get("X-Fansbbs-Event") != "post.created" || header.Get("X-Fansbbs-Delivery") != fmt.Sprint(body["id"]) ||
		header.Get("Content-Type") != "application/json" {
		t.Errorf("delivery headers = %v", header)
	}
	var ts, sig string
	for _, part := range strings.Split(header.Get("X-Fansbbs-Signature"), ",") {
		if v, ok := strings.CutPrefix(part, "t="); ok {
			ts = v
		} else if v, ok := strings.CutPrefix(part, "v1="); ok {
			sig = v
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(raw)))
	if ts == "" || sig != hex.EncodeToString(mac.Sum(nil)) {
		t.Errorf("signature %q does not verify", header.Get("X-Fansbbs-Signature"))
	}
	hookServer.quiet(t, 1500*time.Millisecond)

	// A ping on request.
	ping := s.user.do("POST", hookPath+"/test", nil).want(t, 200, "")
	if _, _, body := hookServer.next(t); body["type"] != "ping" || ping.body["ok"] != true || ping.body["status"] != float64(204) {
		t.Errorf("ping: result %v, delivery %v", ping.body, body)
	}

	// A failed delivery is recorded and the same event is sent again.
	hookServer.status.Store(500)
	failing := s.post(t, s.mod, s.kernel, "对方出错时的帖子")
	header, _, body = hookServer.next(t)
	if body["post_id"] != float64(failing) {
		t.Fatalf("delivery = %v", body)
	}
	delivery := header.Get("X-Fansbbs-Delivery")
	var hook map[string]any
	for range 40 {
		hook = s.user.do("GET", "/api/v1/webhooks", nil).want(t, 200, "").items()[0].(map[string]any)
		if hook["failures"] == float64(1) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if hook["failures"] != float64(1) || hook["last_status"] != float64(500) || hook["active"] != true ||
		hook["last_error"] != "the endpoint answered 500" {
		t.Errorf("webhook after a failure = %v", hook)
	}
	if ping := s.user.do("POST", hookPath+"/test", nil).want(t, 200, ""); ping.body["ok"] != false || ping.body["status"] != float64(500) {
		t.Errorf("ping against a failing endpoint = %v", ping.body)
	}
	hookServer.next(t) // the ping
	hookServer.status.Store(200)
	// Resuming retries at once instead of waiting out the delay.
	resumed := s.user.do("PATCH", hookPath, map[string]any{"active": true}).want(t, 200, "")
	if resumed.body["failures"] != float64(0) {
		t.Errorf("failures after resuming = %v", resumed.body["failures"])
	}
	if header, _, body := hookServer.next(t); body["post_id"] != float64(failing) || header.Get("X-Fansbbs-Delivery") != delivery {
		t.Errorf("retry = %v (delivery %s, want %s)", body, header.Get("X-Fansbbs-Delivery"), delivery)
	}

	// Nothing is sent while paused, and what happened meanwhile is skipped.
	s.user.do("PATCH", hookPath, map[string]any{"active": false}).want(t, 200, "")
	s.post(t, s.mod, s.kernel, "暂停期间的帖子")
	hookServer.quiet(t, 1500*time.Millisecond)
	s.user.do("PATCH", hookPath, map[string]any{"active": true}).want(t, 200, "")
	after := s.post(t, s.mod, s.kernel, "恢复之后的帖子")
	if _, _, body := hookServer.next(t); body["post_id"] != float64(after) {
		t.Errorf("first delivery after resuming = %v", body)
	}

	s.user.do("DELETE", hookPath, nil).want(t, 204, "")
	s.post(t, s.mod, s.kernel, "删除之后的帖子")
	hookServer.quiet(t, 1500*time.Millisecond)

	// An agent token with the write scope can register one too; there is a cap.
	agent, _ := agentToken(t, s.user, "bot", "read", "write")
	for i := range 20 {
		s.anon.as(agent).do("POST", "/api/v1/webhooks", map[string]any{"url": fmt.Sprintf("%s/%d", hookServer.URL, i)}).want(t, 201, "")
	}
	s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": hookServer.URL}).want(t, 409, "webhook_limit")
	reader, _ := agentToken(t, s.user, "reader", "read")
	s.anon.as(reader).do("DELETE", fmt.Sprintf("/api/v1/webhooks/%d", hookID+1), nil).want(t, 403, "insufficient_scope")
}

func TestWebhookPrivateAddresses(t *testing.T) {
	s, _ := newSite(t)
	for _, url := range []string{"http://127.0.0.1:9/hook", "http://localhost/hook", "http://10.0.0.8/hook", "http://[::1]/hook", "http://169.254.169.254/latest"} {
		s.user.do("POST", "/api/v1/webhooks", map[string]any{"url": url}).want(t, 422, "invalid_webhook_url")
	}
}
