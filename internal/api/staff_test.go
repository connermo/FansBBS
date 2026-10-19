package api_test

import (
	"fmt"
	"testing"
)

func TestStaffActions(t *testing.T) {
	s, _ := newSite(t)
	userID := int64(s.user.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["id"].(float64))
	users := fmt.Sprintf("/api/v1/users/%d", userID)
	post := s.post(t, s.user, s.kernel, "something")
	s.user.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", post), map[string]any{"title": "something"}).want(t, 200, "") // one's own edit is not moderation
	s.admin.do("PATCH", users, map[string]any{"role": "moderator"}).want(t, 200, "")
	s.admin.do("PATCH", users, map[string]any{"mute_days": 1, "mute_reason": "spam"}).want(t, 200, "")
	s.admin.do("PATCH", users, map[string]any{"mute_days": 1, "mute_reason": "spam"}).want(t, 200, "") // the same again is still an action
	s.admin.do("PATCH", users, map[string]any{"role": "moderator"}).want(t, 200, "")                   // no change, nothing to note
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", post), map[string]any{"hidden": true}).want(t, 200, "")

	// Only administrators read the record.
	s.mod.do("GET", "/api/v1/admin/actions", nil).want(t, 403, "forbidden")
	s.user.do("GET", "/api/v1/admin/actions", nil).want(t, 403, "forbidden")

	items := s.admin.do("GET", "/api/v1/admin/actions", nil).want(t, 200, "").items()
	var actions []string
	for _, it := range items {
		actions = append(actions, it.(map[string]any)["action"].(string))
	}
	want := []string{"post.moderate", "user.mute", "user.mute", "user.role", "forum.create", "forum.create"}
	if fmt.Sprint(actions) != fmt.Sprint(want) {
		t.Fatalf("actions = %v, want %v", actions, want)
	}
	hide := items[0].(map[string]any)
	if hide["actor"].(map[string]any)["username"] != "mod" || hide["target_kind"] != "post" || hide["target"] != "something" ||
		hide["details"].(map[string]any)["hidden"] != true {
		t.Errorf("post.moderate = %v", hide)
	}
	mute := items[1].(map[string]any)
	if mute["target"] != "user" || mute["details"].(map[string]any)["reason"] != "spam" {
		t.Errorf("user.mute = %v", mute)
	}
	role := items[3].(map[string]any)
	if d := role["details"].(map[string]any); d["role"] != "moderator" || d["previous"] != "user" {
		t.Errorf("user.role = %v", role)
	}

	// Filters: by kind, by one action, by actor, by target.
	if n := len(s.admin.do("GET", "/api/v1/admin/actions?action=user.", nil).want(t, 200, "").items()); n != 3 {
		t.Errorf("user. actions = %d, want 3", n)
	}
	if n := len(s.admin.do("GET", "/api/v1/admin/actions?action=user.role", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("user.role actions = %d, want 1", n)
	}
	if n := len(s.admin.do("GET", "/api/v1/admin/actions?actor=mod", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("mod's actions = %d, want 1", n)
	}
	if n := len(s.admin.do("GET", fmt.Sprintf("/api/v1/admin/actions?target_kind=user&target_id=%d", userID), nil).want(t, 200, "").items()); n != 3 {
		t.Errorf("actions on the user = %d, want 3", n)
	}
	s.admin.do("GET", "/api/v1/admin/actions?actor=nobody", nil).want(t, 404, "not_found")

	// Pages, oldest reached by cursor.
	first := s.admin.do("GET", "/api/v1/admin/actions?limit=2", nil).want(t, 200, "")
	if len(first.items()) != 2 || first.body["next_cursor"] == nil {
		t.Fatalf("first page = %v", first.body)
	}
	rest := s.admin.do("GET", "/api/v1/admin/actions?limit=10&cursor="+first.body["next_cursor"].(string), nil).want(t, 200, "")
	if len(rest.items()) != 4 {
		t.Errorf("second page has %d items, want 4", len(rest.items()))
	}
}
