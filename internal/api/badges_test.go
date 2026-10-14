package api_test

import (
	"fmt"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func TestBadges(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{BadgeEvery: 50 * time.Millisecond})
	badges := func(user string) []string {
		var names []string
		for _, b := range s.anon.do("GET", "/api/v1/users/"+user+"/badges", nil).want(t, 200, "").items() {
			names = append(names, b.(map[string]any)["name"].(string))
		}
		return names
	}
	wait := func(user string, n int) []string {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			got := badges(user)
			if len(got) >= n || time.Now().After(deadline) {
				return got
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// The ready-made badges are there; the first post earns one by itself.
	if n := len(s.anon.do("GET", "/api/v1/badges", nil).want(t, 200, "").items()); n != 6 {
		t.Fatalf("%d badges to start with, want 6", n)
	}
	if got := badges("user"); len(got) != 0 {
		t.Fatalf("badges before posting: %v", got)
	}
	post := s.post(t, s.user, s.kernel, "第一篇")
	if got := wait("user", 1); fmt.Sprint(got) != "[初来乍到]" {
		t.Fatalf("badges after the first post: %v", got)
	}

	// A badge of one's own, by a rule with a low threshold.
	s.user.do("POST", "/api/v1/badges", map[string]any{"name": "x", "tier": "gold"}).want(t, 403, "")
	liked := s.admin.do("POST", "/api/v1/badges", map[string]any{"name": "第一个赞", "tier": "silver", "rule": "likes_received", "threshold": 1}).want(t, 201, "").id()
	s.admin.do("POST", "/api/v1/badges", map[string]any{"name": "第一个赞", "tier": "gold"}).want(t, 409, "name_taken")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", post), nil).want(t, 200, "")
	if got := wait("user", 2); fmt.Sprint(got) != "[第一个赞 初来乍到]" {
		t.Fatalf("badges after a like, best first: %v", got)
	}
	if b := s.anon.do("GET", fmt.Sprintf("/api/v1/badges"), nil).want(t, 200, "").items(); len(b) != 7 {
		t.Fatalf("badges listed: %v", b)
	}

	// By hand: given with a reason, taken back.
	thanks := s.admin.do("POST", "/api/v1/badges", map[string]any{"name": "特别感谢", "tier": "gold", "description": "为社区做出贡献"}).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/badges/%d/grants", thanks)
	s.admin.do("POST", path, map[string]any{"username": "nobody"}).want(t, 422, "unknown_user")
	s.admin.do("POST", path, map[string]any{"username": "mod", "reason": "整理了 FAQ"}).want(t, 204, "")
	s.admin.do("POST", path, map[string]any{"username": "mod"}).want(t, 204, "")
	mine := s.anon.do("GET", "/api/v1/users/mod/badges", nil).want(t, 200, "").items()
	if len(mine) != 1 || mine[0].(map[string]any)["reason"] != "整理了 FAQ" {
		t.Fatalf("mod's badges: %v", mine)
	}
	s.admin.do("DELETE", path+"/mod", nil).want(t, 204, "")
	s.admin.do("DELETE", path+"/mod", nil).want(t, 404, "")

	// Disabled, a rule gives no more; deleted, a badge is gone from everyone.
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/badges/%d", liked), map[string]any{"enabled": false}).want(t, 200, "")
	other := s.post(t, s.mod, s.kernel, "版主的帖子")
	s.user.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", other), nil).want(t, 200, "")
	time.Sleep(200 * time.Millisecond)
	for _, name := range badges("mod") {
		if name == "第一个赞" {
			t.Fatal("a disabled badge was given")
		}
	}
	s.admin.do("DELETE", fmt.Sprintf("/api/v1/badges/%d", liked), nil).want(t, 204, "")
	if got := badges("user"); fmt.Sprint(got) != "[初来乍到]" {
		t.Fatalf("badges after deleting one: %v", got)
	}
}
