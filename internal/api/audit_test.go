package api_test

import (
	"fmt"
	"testing"
	"time"
)

func TestAuditLog(t *testing.T) {
	s, _ := newSite(t)
	bot, botID := agentToken(t, s.user, "helper-bot", "read")
	agent := s.anon.as(bot)

	agent.do("GET", "/api/v1/forums", nil).want(t, 200, "")
	agent.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": "b"}).want(t, 403, "insufficient_scope")
	s.user.do("GET", "/api/v1/forums", nil).want(t, 200, "") // sessions of people are not logged

	calls := fmt.Sprintf("/api/v1/tokens/%d/calls", botID)
	var entries []any
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if entries = s.user.do("GET", calls, nil).want(t, 200, "").items(); len(entries) >= 2 {
			break
		}
	}
	if len(entries) != 2 {
		t.Fatalf("audit entries = %v, want 2", entries)
	}
	newest, oldest := entries[0].(map[string]any), entries[1].(map[string]any)
	if newest["action"] != "create-post" || newest["status"] != float64(403) || oldest["action"] != "list-forums" ||
		oldest["status"] != float64(200) || oldest["token_name"] != "helper-bot" || oldest["owner"] != "user" {
		t.Errorf("audit entries = %v", entries)
	}

	// Another user cannot see them; administrators see everything.
	if n := len(s.mod.do("GET", calls, nil).want(t, 200, "").items()); n != 0 {
		t.Errorf("another user sees %d calls of a token that is not theirs", n)
	}
	agent.do("GET", calls, nil).want(t, 403, "session_required")
	s.mod.do("GET", "/api/v1/admin/audit", nil).want(t, 403, "forbidden")
	if n := len(s.admin.do("GET", fmt.Sprintf("/api/v1/admin/audit?token_id=%d", botID), nil).want(t, 200, "").items()); n < 2 {
		t.Errorf("administrator sees %d audit entries, want at least 2", n)
	}

	// Administrators can revoke anyone's agent token.
	tokens := s.admin.do("GET", "/api/v1/admin/tokens", nil).want(t, 200, "").items()
	if len(tokens) != 1 || tokens[0].(map[string]any)["owner"].(map[string]any)["username"] != "user" {
		t.Fatalf("all agent tokens = %v", tokens)
	}
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/admin/tokens/%d", botID), nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/admin/tokens/%d", botID), nil).want(t, 204, "")
	agent.do("GET", "/api/v1/forums", nil).want(t, 401, "unauthorized")
}
