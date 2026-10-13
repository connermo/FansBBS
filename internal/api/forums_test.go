package api_test

import (
	"fmt"
	"testing"
)

func TestForumManagement(t *testing.T) {
	s, _ := newSite(t)
	path := fmt.Sprintf("/api/v1/forums/%d", s.kernel)

	// Only an administrator's own session manages forums.
	edit := map[string]any{"name": "内核与驱动"}
	s.anon.do("PATCH", path, edit).want(t, 401, "unauthorized")
	s.user.do("PATCH", path, edit).want(t, 403, "forbidden")
	s.mod.do("PATCH", path, edit).want(t, 403, "forbidden")
	secret, _ := agentToken(t, s.admin, "bot", "read", "write", "moderate")
	s.anon.as(secret).do("PATCH", path, edit).want(t, 403, "session_required")

	// A patch changes what it names and leaves the rest.
	renamed := s.admin.do("PATCH", path, edit).want(t, 200, "")
	if renamed.body["name"] != "内核与驱动" || renamed.body["slug"] != "kernel" {
		t.Fatalf("after rename: %v", renamed.body)
	}
	described := s.admin.do("PATCH", path, map[string]any{"description": "调度、内存、驱动", "position": 5}).want(t, 200, "")
	if described.body["name"] != "内核与驱动" || described.body["description"] != "调度、内存、驱动" || described.body["position"] != float64(5) {
		t.Fatalf("after second patch: %v", described.body)
	}
	s.admin.do("PATCH", path, map[string]any{"name": ""}).want(t, 422, "validation_failed")
	s.admin.do("PATCH", "/api/v1/forums/999", edit).want(t, 404, "not_found")

	// The position decides the order of the list.
	forums := s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items()
	if len(forums) != 2 || forums[0].(map[string]any)["slug"] != "desktop" {
		t.Fatalf("forum order: %v", forums)
	}

	s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "重复"}).want(t, 409, "slug_taken")

	// A forum goes only once it is empty.
	post := s.post(t, s.user, s.kernel, "还在这里")
	s.admin.do("DELETE", path, nil).want(t, 409, "forum_not_empty")
	s.user.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 204, "")
	s.user.do("DELETE", path, nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", path, nil).want(t, 204, "")
	s.anon.do("GET", path, nil).want(t, 404, "not_found")
	s.admin.do("DELETE", path, nil).want(t, 404, "not_found")
}
