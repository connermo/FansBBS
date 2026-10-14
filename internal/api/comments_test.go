package api_test

import (
	"fmt"
	"testing"
	"time"
)

func TestCommentEditing(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.admin, s.kernel, "帖子")
	comments := fmt.Sprintf("/api/v1/posts/%d/comments", post)
	id := s.user.do("POST", comments, map[string]any{"body": "初稿"}).want(t, 201, "").id()
	path := fmt.Sprintf("/api/v1/comments/%d", id)

	// The author edits; so may staff, but nobody else.
	s.anon.do("PATCH", path, map[string]any{"body": "x"}).want(t, 401, "unauthorized")
	other := s.anon.as(register(t, s.anon, "other"))
	other.do("PATCH", path, map[string]any{"body": "x"}).want(t, 403, "forbidden")
	other.do("DELETE", path, nil).want(t, 403, "forbidden")
	s.user.do("PATCH", path, map[string]any{"body": ""}).want(t, 422, "validation_failed")

	edited := s.user.do("PATCH", path, map[string]any{"body": "改过的"}).want(t, 200, "")
	if edited.body["body"] != "改过的" || edited.body["updated_at"] == edited.body["created_at"] {
		t.Fatalf("after edit: %v", edited.body)
	}
	listed := s.anon.do("GET", comments, nil).want(t, 200, "").items()
	if len(listed) != 1 || listed[0].(map[string]any)["body"] != "改过的" {
		t.Fatalf("list after edit: %v", listed)
	}
	s.mod.do("PATCH", path, map[string]any{"body": "版主改的"}).want(t, 200, "")

	// A deleted comment is gone for everyone and leaves the count right.
	s.user.do("DELETE", path, nil).want(t, 204, "")
	s.user.do("PATCH", path, map[string]any{"body": "x"}).want(t, 404, "not_found")
	s.user.do("DELETE", path, nil).want(t, 404, "not_found")
	got := s.anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", post), nil).want(t, 200, "")
	if got.body["comment_count"] != float64(0) {
		t.Fatalf("comment_count after delete = %v", got.body["comment_count"])
	}
	s.user.do("PATCH", "/api/v1/comments/999", map[string]any{"body": "x"}).want(t, 404, "not_found")
}

func TestLatestComments(t *testing.T) {
	s, _ := newSite(t)
	a := s.post(t, s.user, s.kernel, "a")
	b := s.post(t, s.user, s.desktop, "b")
	reply := func(post int64, body string, quote int64) int64 {
		in := map[string]any{"body": body}
		if quote != 0 {
			in["quote_id"] = quote
		}
		return s.mod.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), in).want(t, 201, "").id()
	}
	c1 := reply(a, "一", 0)
	c2 := reply(b, "二", 0)
	c3 := reply(a, "三", c1)
	c4 := reply(a, "四", c1)
	ids := func(r response) []int64 {
		var out []int64
		for _, item := range r.items() {
			out = append(out, int64(item.(map[string]any)["id"].(float64)))
		}
		return out
	}

	// Newest first, paged back, each with its post.
	if got := pages(t, s.anon, "/api/v1/comments"); !sameIDs(got, []int64{c4, c3, c2, c1}) {
		t.Fatalf("newest: %v", got)
	}
	r := s.anon.do("GET", fmt.Sprintf("/api/v1/comments?forum_id=%d", s.desktop), nil).want(t, 200, "")
	if got := ids(r); !sameIDs(got, []int64{c2}) {
		t.Fatalf("forum filter: %v", got)
	}
	if p := r.items()[0].(map[string]any)["post"].(map[string]any); p["title"] != "b" || p["forum_id"] != float64(s.desktop) {
		t.Fatalf("post: %v", p)
	}

	// Oldest first, followed by next_after: nothing missed, nothing twice.
	time.Sleep(600 * time.Millisecond)
	var seen []int64
	after := 0.0
	for i := 0; i < 5; i++ {
		r := s.anon.do("GET", fmt.Sprintf("/api/v1/comments?order=oldest&limit=3&after=%d", int64(after)), nil).want(t, 200, "")
		seen = append(seen, ids(r)...)
		after = r.body["next_after"].(float64)
	}
	if !sameIDs(seen, []int64{c1, c2, c3, c4}) || after != float64(c4) {
		t.Fatalf("followed: %v, after %v", seen, after)
	}
	// A reply arrives and is picked up once it has settled.
	c5 := reply(b, "五", 0)
	time.Sleep(600 * time.Millisecond)
	r = s.anon.do("GET", fmt.Sprintf("/api/v1/comments?order=oldest&after=%d", int64(after)), nil).want(t, 200, "")
	if got := ids(r); !sameIDs(got, []int64{c5}) {
		t.Fatalf("new reply: %v", got)
	}

	// Hidden posts' replies are left out.
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", b), map[string]any{"hidden": true}).want(t, 200, "")
	if got := pages(t, s.anon, "/api/v1/comments"); !sameIDs(got, []int64{c4, c3, c1}) {
		t.Fatalf("with a hidden post: %v", got)
	}

	// The replies quoting a comment.
	if got := pages(t, s.anon, fmt.Sprintf("/api/v1/comments/%d/replies", c1)); !sameIDs(got, []int64{c3, c4}) {
		t.Fatalf("replies: %v", got)
	}
	s.anon.do("GET", fmt.Sprintf("/api/v1/comments/%d/replies", c2), nil).want(t, 404, "")
	s.anon.do("GET", "/api/v1/comments/999/replies", nil).want(t, 404, "")
}
