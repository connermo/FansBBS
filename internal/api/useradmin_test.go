package api_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestUserDetail(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.user, s.kernel, "mine")
	s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "reply"}).want(t, 201, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", post), nil).want(t, 200, "")
	s.user.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "my own, oddly"}).want(t, 201, "")
	s.admin.do("POST", "/api/v1/groups", map[string]any{"name": "testers"}).want(t, 201, "")
	s.admin.do("PUT", "/api/v1/groups/1/members/user", nil).want(t, 204, "")

	s.mod.do("GET", "/api/v1/admin/users/user", nil).want(t, 403, "")
	s.admin.do("GET", "/api/v1/admin/users/nobody", nil).want(t, 404, "")
	d := s.admin.do("GET", "/api/v1/admin/users/user", nil).want(t, 200, "").body
	stats := d["stats"].(map[string]any)
	if d["username"] != "user" || d["email"] != "user@example.com" || d["signup_ip"] == nil ||
		stats["posts"] != float64(1) || stats["comments"] != float64(0) || stats["likes_received"] != float64(1) ||
		stats["reports_made"] != float64(1) || stats["reports_received"] != float64(1) || stats["sessions"] != float64(1) ||
		stats["last_active_at"] == nil {
		t.Errorf("detail = %v", d)
	}
	if groups := d["groups"].([]any); len(groups) != 1 || groups[0].(map[string]any)["name"] != "testers" {
		t.Errorf("groups = %v", d["groups"])
	}

	// Filters on the list.
	count := func(filter string) int {
		return len(s.admin.do("GET", "/api/v1/users?filter="+filter, nil).want(t, 200, "").items())
	}
	if count("staff") != 2 || count("new") != 3 || count("muted") != 0 || count("suspended") != 0 || count("unverified") != 0 {
		t.Errorf("filters: staff=%d new=%d muted=%d", count("staff"), count("new"), count("muted"))
	}
	s.admin.do("PATCH", "/api/v1/users/"+fmt.Sprint(int64(d["id"].(float64))), map[string]any{"mute_days": 1}).want(t, 200, "")
	if count("muted") != 1 {
		t.Errorf("muted = %d, want 1", count("muted"))
	}
	s.admin.do("GET", "/api/v1/users?filter=odd", nil).want(t, 422, "")

	// The export: a header and every account.
	res, body := s.admin.send("GET", "/api/v1/admin/users/export", nil)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("export: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	if len(lines) != 4 || lines[0] != "id,username,display_name,email,email_verified,role,trust_level,state,created_at" ||
		!strings.Contains(lines[3], ",user,") || !strings.Contains(lines[3], ",muted,") {
		t.Errorf("export = %q", lines)
	}
	s.mod.send("GET", "/api/v1/admin/users/export", nil)
}
