package api_test

import (
	"fmt"
	"testing"
)

func TestReportsUsersAndMute(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.user, s.kernel, "可疑的帖子")
	comment := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "可疑的回复"}).want(t, 201, "").id()

	// Reports.
	s.anon.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "广告"}).want(t, 401, "unauthorized")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"reason": "广告"}).want(t, 422, "validation_failed")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "comment_id": comment, "reason": "广告"}).want(t, 422, "validation_failed")
	s.mod.do("POST", "/api/v1/reports", map[string]any{"post_id": 999, "reason": "广告"}).want(t, 404, "not_found")
	r1 := s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "广告"}).want(t, 201, "")
	if again := s.admin.do("POST", "/api/v1/reports", map[string]any{"post_id": post, "reason": "还是广告"}).want(t, 201, ""); again.id() != r1.id() {
		t.Errorf("a repeated report got ID %d, want the open one %d", again.id(), r1.id())
	}
	r2 := s.admin.do("POST", "/api/v1/reports", map[string]any{"comment_id": comment, "reason": "人身攻击"}).want(t, 201, "")
	if r2.body["excerpt"] != "可疑的回复" || r2.body["post_id"] != float64(post) || r2.body["title"] != "可疑的帖子" {
		t.Errorf("comment report = %v", r2.body)
	}
	s.user.do("GET", "/api/v1/reports", nil).want(t, 403, "forbidden")
	if n := len(s.mod.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()); n != 2 {
		t.Errorf("%d open reports, want 2", n)
	}
	s.user.do("PATCH", fmt.Sprintf("/api/v1/reports/%d", r1.id()), map[string]any{"status": "dismissed"}).want(t, 403, "forbidden")
	closed := s.mod.do("PATCH", fmt.Sprintf("/api/v1/reports/%d", r1.id()), map[string]any{"status": "dismissed"}).want(t, 200, "")
	if closed.body["status"] != "dismissed" || closed.body["resolved_at"] == nil {
		t.Errorf("closed report = %v", closed.body)
	}
	if n := len(s.mod.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("%d open reports after closing one, want 1", n)
	}
	if n := len(s.mod.do("GET", "/api/v1/reports?status=all", nil).want(t, 200, "").items()); n != 2 {
		t.Errorf("%d reports in all, want 2", n)
	}
	// The moderator deletes the comment; the report shows that.
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", comment), nil).want(t, 204, "")
	open := s.mod.do("GET", "/api/v1/reports", nil).want(t, 200, "").items()[0].(map[string]any)
	if open["removed"] != true {
		t.Errorf("report on deleted content = %v", open)
	}

	// Profiles.
	me := s.user.do("PATCH", "/api/v1/me", map[string]any{"display_name": " 小明 ", "bio": "写内核的"}).want(t, 200, "")
	if me.body["display_name"] != "小明" || me.body["bio"] != "写内核的" {
		t.Errorf("updated profile = %v", me.body)
	}
	s.user.do("PATCH", "/api/v1/me", map[string]any{"display_name": "  "}).want(t, 422, "validation_failed")
	profile := s.anon.do("GET", "/api/v1/users/USER", nil).want(t, 200, "")
	if profile.body["display_name"] != "小明" || profile.body["bio"] != "写内核的" || profile.body["email"] != nil {
		t.Errorf("public profile = %v", profile.body)
	}
	s.anon.do("GET", "/api/v1/users/nobody", nil).want(t, 404, "not_found")

	// User administration.
	s.mod.do("GET", "/api/v1/users", nil).want(t, 403, "forbidden")
	if n := len(s.admin.do("GET", "/api/v1/users", nil).want(t, 200, "").items()); n != 3 {
		t.Errorf("%d users, want 3", n)
	}
	found := s.admin.do("GET", "/api/v1/users?q=小明", nil).want(t, 200, "").items()
	if len(found) != 1 || found[0].(map[string]any)["username"] != "user" {
		t.Fatalf("search by display name = %v", found)
	}
	userID := int64(found[0].(map[string]any)["id"].(float64))
	adminID := int64(s.admin.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	userPath := fmt.Sprintf("/api/v1/users/%d", userID)
	s.mod.do("PATCH", userPath, map[string]any{"role": "moderator"}).want(t, 403, "forbidden")
	s.admin.do("PATCH", fmt.Sprintf("/api/v1/users/%d", adminID), map[string]any{"role": "user"}).want(t, 422, "own_role")
	s.admin.do("PATCH", "/api/v1/users/999", map[string]any{"role": "user"}).want(t, 404, "not_found")
	if r := s.admin.do("PATCH", userPath, map[string]any{"role": "moderator"}).want(t, 200, ""); r.body["role"] != "moderator" {
		t.Errorf("promoted user = %v", r.body)
	}
	s.user.do("GET", "/api/v1/reports", nil).want(t, 200, "")
	s.admin.do("PATCH", userPath, map[string]any{"role": "user"}).want(t, 200, "")

	// A muted user can read but not write, and neither can their agent.
	bot, _ := agentToken(t, s.user, "bot", "read", "write")
	muted := s.admin.do("PATCH", userPath, map[string]any{"mute_days": 3}).want(t, 200, "")
	if muted.body["muted_until"] == nil {
		t.Fatalf("muted user = %v", muted.body)
	}
	newPost := map[string]any{"forum_id": s.kernel, "title": "t", "body": "b"}
	s.user.do("POST", "/api/v1/posts", newPost).want(t, 403, "muted")
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "b"}).want(t, 403, "muted")
	s.anon.as(bot).do("POST", "/api/v1/posts", newPost).want(t, 403, "muted")
	s.user.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "")
	if r := s.admin.do("PATCH", userPath, map[string]any{"mute_days": 0}).want(t, 200, ""); r.body["muted_until"] != nil {
		t.Errorf("unmuted user = %v", r.body)
	}
	s.user.do("POST", "/api/v1/posts", newPost).want(t, 201, "")
}
