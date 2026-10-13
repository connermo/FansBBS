package api_test

import (
	"fmt"
	"testing"
)

func TestSortingAndModeration(t *testing.T) {
	s, _ := newSite(t)
	var p [6]int64
	for i := 1; i <= 5; i++ {
		p[i] = s.post(t, s.user, s.kernel, fmt.Sprintf("帖子 %d", i))
	}
	other := s.post(t, s.mod, s.desktop, "桌面帖")

	forum := fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)
	if got, want := pages(t, s.anon, forum), []int64{p[5], p[4], p[3], p[2], p[1]}; !sameIDs(got, want) {
		t.Errorf("newest = %v, want %v", got, want)
	}

	// A reply moves a post to the front of "active"; likes and replies make it hot.
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", p[2]), map[string]any{"body": "回复"}).want(t, 201, "")
	s.user.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", p[1]), nil).want(t, 200, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", p[1]), nil).want(t, 200, "")
	if got, want := pages(t, s.anon, forum+"?sort=active"), []int64{p[2], p[5], p[4], p[3], p[1]}; !sameIDs(got, want) {
		t.Errorf("active = %v, want %v", got, want)
	}
	if got, want := pages(t, s.anon, forum+"?sort=hot"), []int64{p[1], p[2], p[5], p[4], p[3]}; !sameIDs(got, want) {
		t.Errorf("hot = %v, want %v", got, want)
	}
	if got, want := pages(t, s.anon, "/api/v1/posts?author=mod"), []int64{other}; !sameIDs(got, want) {
		t.Errorf("by author = %v, want %v", got, want)
	}
	// A cursor does not carry over to a differently sorted list.
	first := s.anon.do("GET", forum+"?limit=2", nil).want(t, 200, "")
	s.anon.do("GET", forum+"?sort=active&cursor="+first.body["next_cursor"].(string), nil).want(t, 400, "invalid_cursor")

	// Only moderators pin, feature and move; doing so is not an edit.
	path := fmt.Sprintf("/api/v1/posts/%d", p[3])
	s.user.do("PATCH", path, map[string]any{"pinned": true}).want(t, 403, "forbidden")
	pinned := s.mod.do("PATCH", path, map[string]any{"pinned": true, "featured": true}).want(t, 200, "")
	if pinned.body["pinned"] != true || pinned.body["featured"] != true || pinned.body["updated_at"] != pinned.body["created_at"] {
		t.Errorf("after pinning: %v", pinned.body)
	}
	if got, want := pages(t, s.anon, forum), []int64{p[3], p[5], p[4], p[2], p[1]}; !sameIDs(got, want) {
		t.Errorf("newest with a pinned post = %v, want %v", got, want)
	}
	if got, want := pages(t, s.anon, forum+"?sort=active"), []int64{p[3], p[2], p[5], p[4], p[1]}; !sameIDs(got, want) {
		t.Errorf("active with a pinned post = %v, want %v", got, want)
	}
	// Pinning matters inside the forum only.
	if got := pages(t, s.anon, "/api/v1/posts"); got[0] != other {
		t.Errorf("all forums = %v, want the newest post first", got)
	}

	s.mod.do("PATCH", path, map[string]any{"forum_id": 999}).want(t, 404, "not_found")
	moved := s.mod.do("PATCH", path, map[string]any{"forum_id": s.desktop}).want(t, 200, "")
	if moved.body["forum_id"] != float64(s.desktop) {
		t.Errorf("moved post is in forum %v", moved.body["forum_id"])
	}
	if got := pages(t, s.anon, forum); len(got) != 4 {
		t.Errorf("kernel forum has %d posts after a move, want 4", len(got))
	}

	// A forum with posts cannot be deleted; an empty one can, and its slug is free again.
	desktop := fmt.Sprintf("/api/v1/forums/%d", s.desktop)
	s.mod.do("DELETE", desktop, nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", desktop, nil).want(t, 409, "forum_not_empty")
	s.mod.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", other), nil).want(t, 204, "")
	s.mod.do("DELETE", path, nil).want(t, 204, "")
	s.admin.do("DELETE", desktop, nil).want(t, 204, "")
	s.anon.do("GET", desktop, nil).want(t, 404, "not_found")
	if n := len(s.anon.do("GET", "/api/v1/forums", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("%d forums after deleting one, want 1", n)
	}
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.desktop, "title": "t", "body": "b"}).want(t, 404, "not_found")
	s.admin.do("POST", "/api/v1/forums", map[string]any{"slug": "desktop", "name": "桌面"}).want(t, 201, "")
}
