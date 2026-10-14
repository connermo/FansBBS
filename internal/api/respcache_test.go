package api_test

import (
	"fmt"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

// Answers to visitors who are not signed in are kept until content changes;
// signed-in callers are always answered afresh.
func TestResponseCache(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{ResponseCacheTTL: time.Minute, RankingTTL: time.Minute})
	s.post(t, s.user, s.kernel, "第一篇")

	list := func(c client) response {
		return c.do("GET", "/api/v1/posts", nil).want(t, 200, "")
	}
	if r := list(s.anon); r.header.Get("X-Cache") != "miss" || len(r.items()) != 1 {
		t.Fatalf("first anonymous read: %q, %d posts", r.header.Get("X-Cache"), len(r.items()))
	}
	if r := list(s.anon); r.header.Get("X-Cache") != "hit" || len(r.items()) != 1 {
		t.Fatalf("second anonymous read: %q, %d posts", r.header.Get("X-Cache"), len(r.items()))
	}
	// Another query is another answer.
	if r := s.anon.do("GET", "/api/v1/posts?sort=hot", nil).want(t, 200, ""); r.header.Get("X-Cache") != "miss" {
		t.Fatalf("another query: %q", r.header.Get("X-Cache"))
	}
	if r := list(s.user); r.header.Get("X-Cache") != "" {
		t.Fatalf("a signed-in read went through the cache: %q", r.header.Get("X-Cache"))
	}

	// A write anywhere means a fresh answer, right away.
	s.post(t, s.user, s.desktop, "第二篇")
	if r := list(s.anon); r.header.Get("X-Cache") != "miss" || len(r.items()) != 2 {
		t.Fatalf("after a post: %q, %d posts", r.header.Get("X-Cache"), len(r.items()))
	}
	post := int64(list(s.anon).items()[0].(map[string]any)["id"].(float64))
	s.user.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", post), nil).want(t, 200, "")
	if r := list(s.anon); r.items()[0].(map[string]any)["like_count"] != float64(1) {
		t.Fatalf("after a like: %v", r.items()[0])
	}
	// Errors are not kept.
	s.anon.do("GET", "/api/v1/posts/99999", nil).want(t, 404, "")
	if r := s.anon.do("GET", "/api/v1/posts/99999", nil).want(t, 404, ""); r.header.Get("X-Cache") != "miss" {
		t.Fatalf("a 404 was kept: %q", r.header.Get("X-Cache"))
	}

	// Rankings are kept for their own time, whatever is written meanwhile.
	before := s.anon.do("GET", "/api/v1/directory?order=posts", nil).want(t, 200, "").items()
	s.post(t, s.user, s.kernel, "第三篇")
	after := s.anon.do("GET", "/api/v1/directory?order=posts", nil).want(t, 200, "").items()
	if fmt.Sprint(before[0]) != fmt.Sprint(after[0]) {
		t.Fatalf("rankings were counted again: %v then %v", before[0], after[0])
	}
}
