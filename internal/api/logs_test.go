package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestLogs(t *testing.T) {
	s, st := newSiteWith(t, api.Config{TrustProxy: true})

	// Each request has an ID and is kept, with the route it matched and the
	// address behind the proxies, not the one the caller wrote itself.
	post := s.post(t, s.user, s.kernel, "日志测试")
	r := s.anon.do("GET", "/api/v1/posts/"+itoa(post)+"?token=secret", nil, "X-Forwarded-For", "6.6.6.6, 198.51.100.9")
	id := r.header.Get("X-Request-Id")
	if id == "" {
		t.Fatal("no X-Request-Id")
	}
	got := s.admin.do("GET", "/api/v1/admin/logs/requests/"+id, nil).want(t, 200, "")
	req := got.body["request"].(map[string]any)
	if req["route"] != "/api/v1/posts/{id}" || req["operation"] != "get-post" || req["status"] != float64(200) ||
		req["ip"] != "198.51.100.9" || strings.Contains(req["path"].(string), "secret") {
		t.Fatalf("request = %v", req)
	}

	// Sign-ins, refused and not, are events; the failed one names the
	// account tried and masks an email address typed as the login.
	s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "user", "password": "wrong"}, "X-Forwarded-For", "203.0.113.5").want(t, 401, "invalid_credentials")
	s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "nobody@example.com", "password": "wrong"}, "X-Forwarded-For", "203.0.113.5").want(t, 401, "")
	ok := s.anon.do("POST", "/api/v1/auth/login", map[string]any{"login": "user", "password": "correct horse"}, "X-Forwarded-For", "203.0.113.5").want(t, 200, "")
	failed := s.admin.do("GET", "/api/v1/admin/logs/events?event=auth.login_failed", nil).want(t, 200, "").items()
	if len(failed) != 2 {
		t.Fatalf("failed logins = %v", failed)
	}
	first, second := failed[1].(map[string]any), failed[0].(map[string]any)
	if first["target_label"] != "user" || first["ip"] != "203.0.113.5" || first["code"] != "invalid_credentials" ||
		second["attrs"].(map[string]any)["login"] != "n…y@example.com" {
		t.Fatalf("failed logins = %v", failed)
	}
	// The successful one is in its request, with who signed in.
	login := s.admin.do("GET", "/api/v1/admin/logs/requests/"+ok.header.Get("X-Request-Id"), nil).want(t, 200, "")
	events := login.body["events"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["event"] != "auth.login_succeeded" ||
		events[0].(map[string]any)["attrs"].(map[string]any)["known_ip"] != false ||
		login.body["request"].(map[string]any)["username"] != "user" {
		t.Fatalf("login = %v", login.body)
	}

	// A scanner's path is noted; filters by network and level work.
	s.anon.send("GET", "/.env", nil, "X-Forwarded-For", "203.0.113.77")
	probes := s.admin.do("GET", "/api/v1/admin/logs/events?event=security.&ip=203.0.113.0/24&level=warn", nil).want(t, 200, "").items()
	names := map[string]int{}
	for _, e := range probes {
		names[e.(map[string]any)["event"].(string)]++
	}
	if names["security.probe"] != 1 {
		t.Fatalf("security events = %v", probes)
	}

	// Counts, grouped.
	stats := s.admin.do("GET", "/api/v1/admin/logs/stats?source=events&by=ip&event=auth.login_failed", nil).want(t, 200, "").items()
	if len(stats) != 1 || stats[0].(map[string]any)["count"] != float64(2) || stats[0].(map[string]any)["keys"].(map[string]any)["ip"] != "203.0.113.5" {
		t.Fatalf("stats = %v", stats)
	}
	routes := s.admin.do("GET", "/api/v1/admin/logs/stats?source=minutes&by=route,status_class", nil).want(t, 200, "").items()
	if len(routes) == 0 {
		t.Fatal("no counts by minute")
	}
	s.admin.do("GET", "/api/v1/admin/logs/stats?source=minutes&by=ip", nil).want(t, 422, "invalid_stats")
	s.admin.do("GET", "/api/v1/admin/logs/events?ip=nonsense", nil).want(t, 422, "invalid_ip")

	overview := s.admin.do("GET", "/api/v1/admin/logs/overview?since=1h", nil).want(t, 200, "")
	byIP := overview.body["failed_logins_by_ip"].([]any)
	if len(byIP) != 1 || overview.body["requests"].(map[string]any)["now"].(map[string]any)["count"].(float64) < 5 {
		t.Fatalf("overview = %v", overview.body)
	}
	catalog := s.admin.do("GET", "/api/v1/admin/logs/catalog", nil).want(t, 200, "")
	if len(catalog.body["events"].([]any)) < 20 {
		t.Fatalf("catalog = %v", catalog.body)
	}

	// Paging.
	page := s.admin.do("GET", "/api/v1/admin/logs/requests?limit=2", nil).want(t, 200, "")
	cursor, _ := page.body["next_cursor"].(string)
	more := s.admin.do("GET", "/api/v1/admin/logs/requests?limit=2&cursor="+url.QueryEscape(cursor), nil).want(t, 200, "").items()
	if cursor == "" || len(more) != 2 || more[0].(map[string]any)["request_id"] == page.items()[1].(map[string]any)["request_id"] {
		t.Fatalf("pages: %v then %v", page.body, more)
	}

	// Administrators only, and their agents with the logs scope.
	s.mod.do("GET", "/api/v1/admin/logs/events", nil).want(t, 403, "")
	s.anon.do("GET", "/api/v1/admin/logs/events", nil).want(t, 401, "")
	reader, _ := agentToken(t, s.admin, "reader", "read")
	s.anon.as(reader).do("GET", "/api/v1/admin/logs/events", nil).want(t, 403, "insufficient_scope")
	watcher, _ := agentToken(t, s.admin, "watcher", "logs")
	s.anon.as(watcher).do("GET", "/api/v1/admin/logs/overview", nil).want(t, 200, "")
	modAgent, _ := agentToken(t, s.mod, "mod-watcher", "logs")
	s.anon.as(modAgent).do("GET", "/api/v1/admin/logs/overview", nil).want(t, 403, "")

	// The same through MCP.
	ctx := context.Background()
	transport := &mcp.StreamableClientTransport{Endpoint: strings.TrimSuffix(s.anon.base, "/") + "/mcp", HTTPClient: &http.Client{Transport: bearer(watcher)}}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "logs_search_events", Arguments: map[string]any{"event": "auth.login_failed"}})
	if err != nil || result.IsError {
		t.Fatalf("logs_search_events: %v %+v", err, result)
	}
	raw, _ := json.Marshal(result.StructuredContent)
	if !strings.Contains(string(raw), "invalid_credentials") {
		t.Fatalf("logs_search_events = %s", raw)
	}

	// A month on, requests are let go of, a day's partition at a time;
	// events are kept.
	before := url.QueryEscape(time.Now().UTC().Format(time.RFC3339Nano))
	if n := len(s.admin.do("GET", "/api/v1/admin/logs/requests?since=1h&until="+before, nil).want(t, 200, "").items()); n < 10 {
		t.Fatalf("only %d requests kept", n)
	}
	if err := st.PrepareLogs(ctx, time.Now().AddDate(0, 0, 30), store.LogRetention{EventDays: 180, RequestDays: 14, MinuteDays: 400}); err != nil {
		t.Fatal(err)
	}
	if n := len(s.admin.do("GET", "/api/v1/admin/logs/requests?since=1h&until="+before, nil).want(t, 200, "").items()); n != 0 {
		t.Fatalf("%d requests kept past their time", n)
	}
	if n := len(s.admin.do("GET", "/api/v1/admin/logs/events?event=auth.login_failed", nil).want(t, 200, "").items()); n != 2 {
		t.Fatalf("%d failed logins kept, want 2", n)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
