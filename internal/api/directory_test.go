package api_test

import (
	"fmt"
	"testing"
)

func TestDirectoryAndActivity(t *testing.T) {
	s, _ := newSite(t)
	a := s.post(t, s.user, s.kernel, "一")
	b := s.post(t, s.user, s.kernel, "二")
	s.post(t, s.mod, s.kernel, "三")
	c := s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", a), map[string]any{"body": "回复一"}).want(t, 201, "").id()
	mine := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", a), map[string]any{"body": "我自己回复"}).want(t, 201, "").id()
	s.admin.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", a), nil).want(t, 200, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", b), nil).want(t, 200, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/comments/%d/like", c), nil).want(t, 200, "")

	names := func(path string) []string {
		var out []string
		for _, item := range s.anon.do("GET", path, nil).want(t, 200, "").items() {
			out = append(out, item.(map[string]any)["username"].(string))
		}
		return out
	}
	if got := names("/api/v1/directory?order=posts&limit=2"); fmt.Sprint(got) != "[user mod]" {
		t.Fatalf("by posts: %v", got)
	}
	if got := names("/api/v1/directory?order=likes_given&period=week"); fmt.Sprint(got) != "[admin mod user]" {
		t.Fatalf("by likes given: %v", got)
	}
	r := s.anon.do("GET", "/api/v1/directory?q=use", nil).want(t, 200, "")
	e := r.items()[0].(map[string]any)
	if len(r.items()) != 1 || e["posts"] != float64(2) || e["replies"] != float64(1) || e["likes_received"] != float64(2) {
		t.Fatalf("user's entry: %v", e)
	}
	// Hidden posts do not count.
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", b), map[string]any{"hidden": true}).want(t, 200, "")
	e = s.anon.do("GET", "/api/v1/directory?q=use", nil).want(t, 200, "").items()[0].(map[string]any)
	if e["posts"] != float64(1) || e["likes_received"] != float64(1) {
		t.Fatalf("with a hidden post: %v", e)
	}

	// Activity: posts and replies, newest first, paged.
	var kinds []string
	cursor := ""
	for i := 0; i < 5; i++ {
		r := s.anon.do("GET", "/api/v1/users/user/activity?limit=1&cursor="+cursor, nil).want(t, 200, "")
		for _, item := range r.items() {
			m := item.(map[string]any)
			kinds = append(kinds, fmt.Sprintf("%s:%v", m["kind"], m["post"].(map[string]any)["title"]))
			if m["kind"] == "reply" && m["comment_id"] != float64(mine) {
				t.Fatalf("reply item: %v", m)
			}
		}
		cursor, _ = r.body["next_cursor"].(string)
		if cursor == "" {
			break
		}
	}
	if fmt.Sprint(kinds) != "[reply:一 post:一]" {
		t.Fatalf("activity: %v", kinds)
	}
	s.anon.do("GET", "/api/v1/users/nobody/activity", nil).want(t, 404, "")
}
