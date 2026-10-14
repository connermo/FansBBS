package api_test

import (
	"fmt"
	"testing"
	"time"
)

func TestPostStates(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.user, s.kernel, "状态测试")
	path := fmt.Sprintf("/api/v1/posts/%d", post)
	reply := func(c client) response {
		return c.do("POST", path+"/comments", map[string]any{"body": "回复"})
	}
	comment := reply(s.user).want(t, 201, "").id()
	commentPath := fmt.Sprintf("/api/v1/comments/%d", comment)

	// Only moderators change states.
	s.user.do("PATCH", path, map[string]any{"closed": true}).want(t, 403, "")

	// Closed: no replies but from moderators; edits and likes go on.
	r := s.mod.do("PATCH", path, map[string]any{"closed": true}).want(t, 200, "")
	if r.body["closed"] != true {
		t.Fatalf("closed: %v", r.body)
	}
	reply(s.user).want(t, 403, "post_closed")
	reply(s.mod).want(t, 201, "")
	s.user.do("PATCH", path, map[string]any{"title": "改个标题"}).want(t, 200, "")
	s.admin.do("PUT", path+"/like", nil).want(t, 200, "")
	s.mod.do("PATCH", path, map[string]any{"closed": false}).want(t, 200, "")
	reply(s.user).want(t, 201, "")

	// A timed close takes effect by itself; reopening cancels it.
	r = s.mod.do("PATCH", path, map[string]any{"close_at": time.Now().Add(time.Hour).Format(time.RFC3339)}).want(t, 200, "")
	if r.body["closed"] != false || r.body["close_at"] == nil {
		t.Fatalf("close_at ahead: %v", r.body)
	}
	s.mod.do("PATCH", path, map[string]any{"close_at": time.Now().Add(-time.Second).Format(time.RFC3339)}).want(t, 200, "")
	reply(s.user).want(t, 403, "post_closed")
	r = s.mod.do("PATCH", path, map[string]any{"closed": false}).want(t, 200, "")
	if r.body["closed"] != false || r.body["close_at"] != nil {
		t.Fatalf("reopened: %v", r.body)
	}
	s.mod.do("PATCH", path, map[string]any{"close_at": "tomorrow"}).want(t, 422, "")

	// Locked: the author can neither edit nor delete; moderators can.
	s.mod.do("PATCH", path, map[string]any{"locked": true}).want(t, 200, "")
	s.user.do("PATCH", path, map[string]any{"title": "再改"}).want(t, 403, "post_locked")
	s.user.do("DELETE", path, nil).want(t, 403, "post_locked")
	reply(s.user).want(t, 201, "")
	s.mod.do("PATCH", path, map[string]any{"title": "版主改的"}).want(t, 200, "")
	s.mod.do("PATCH", path, map[string]any{"locked": false}).want(t, 200, "")

	// Archived: frozen for everyone but moderators.
	s.mod.do("PATCH", path, map[string]any{"archived": true}).want(t, 200, "")
	reply(s.user).want(t, 403, "post_archived")
	s.user.do("PATCH", path, map[string]any{"title": "x"}).want(t, 403, "post_archived")
	s.user.do("PATCH", commentPath, map[string]any{"body": "x"}).want(t, 403, "post_archived")
	s.user.do("DELETE", commentPath, nil).want(t, 403, "post_archived")
	s.user.do("PUT", path+"/like", nil).want(t, 403, "post_archived")
	s.user.do("PUT", commentPath+"/like", nil).want(t, 403, "post_archived")
	s.anon.do("GET", path, nil).want(t, 200, "")
	s.mod.do("PATCH", path, map[string]any{"archived": false}).want(t, 200, "")
	s.user.do("PUT", path+"/like", nil).want(t, 200, "")

	// Hidden: gone from lists for everyone but moderators; opened only by
	// its author and moderators.
	other := s.post(t, s.admin, s.kernel, "另一篇")
	s.mod.do("PATCH", path, map[string]any{"hidden": true}).want(t, 200, "")
	for _, c := range []client{s.anon, s.user} {
		if ids := pages(t, c, fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)); !sameIDs(ids, []int64{other}) {
			t.Fatalf("list with hidden post: %v", ids)
		}
	}
	if ids := pages(t, s.mod, fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)); !sameIDs(ids, []int64{other, post}) {
		t.Fatalf("moderator list: %v", ids)
	}
	s.anon.do("GET", path, nil).want(t, 404, "")
	s.anon.do("GET", path+"/comments", nil).want(t, 404, "")
	r = s.user.do("GET", path, nil).want(t, 200, "")
	if r.body["hidden"] != true {
		t.Fatalf("hidden: %v", r.body)
	}
	unread := s.admin.do("GET", "/api/v1/me/unread", nil).want(t, 200, "")
	for _, f := range unread.body["forums"].([]any) {
		if f := f.(map[string]any); int64(f["forum_id"].(float64)) == s.kernel && f["count"].(float64) != 0 {
			t.Fatalf("hidden post counted unread: %v", f)
		}
	}
	s.mod.do("PATCH", path, map[string]any{"hidden": false}).want(t, 200, "")
	s.anon.do("GET", path, nil).want(t, 200, "")
}

func TestPins(t *testing.T) {
	s, _ := newSite(t)
	a := s.post(t, s.user, s.kernel, "a")
	b := s.post(t, s.user, s.desktop, "b")
	c := s.post(t, s.user, s.kernel, "c")
	forum := fmt.Sprintf("/api/v1/forums/%d/posts", s.kernel)

	// A forum pin leaves the list of all forums alone.
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", a), map[string]any{"pinned": true}).want(t, 200, "")
	if ids := pages(t, s.anon, forum); !sameIDs(ids, []int64{a, c}) {
		t.Fatalf("forum list: %v", ids)
	}
	if ids := pages(t, s.anon, "/api/v1/posts"); !sameIDs(ids, []int64{c, b, a}) {
		t.Fatalf("all list: %v", ids)
	}

	// A global pin puts the post first everywhere it is listed.
	r := s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", b), map[string]any{"pinned_globally": true}).want(t, 200, "")
	if r.body["pinned"] != true || r.body["pinned_globally"] != true {
		t.Fatalf("global pin: %v", r.body)
	}
	if ids := pages(t, s.anon, "/api/v1/posts"); !sameIDs(ids, []int64{b, c, a}) {
		t.Fatalf("all list, paged: %v", ids)
	}
	if ids := pages(t, s.anon, "/api/v1/posts?sort=active"); !sameIDs(ids, []int64{b, c, a}) {
		t.Fatalf("all list by activity, paged: %v", ids)
	}

	// A pin that has run out no longer counts; unpinning ends a global pin.
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", a), map[string]any{"pinned_until": time.Now().Add(-time.Second).Format(time.RFC3339)}).want(t, 200, "")
	if ids := pages(t, s.anon, forum); !sameIDs(ids, []int64{c, a}) {
		t.Fatalf("expired pin: %v", ids)
	}
	r = s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", b), map[string]any{"pinned": false}).want(t, 200, "")
	if r.body["pinned"] != false || r.body["pinned_globally"] != false {
		t.Fatalf("unpinned: %v", r.body)
	}
}
