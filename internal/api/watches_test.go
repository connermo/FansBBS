package api_test

import (
	"fmt"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func TestMentions(t *testing.T) {
	got := store.Mentions("@Alice 你看 @bob，还有 @alice。邮件 a@carol.com 不算，`@dave` 和\n```\n@erin\n```\n也不算；@frank-1 算。@x 太短。")
	want := []string{"alice", "bob", "frank-1"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Mentions = %v, want %v", got, want)
	}
}

func TestWatchesAndNotifications(t *testing.T) {
	s, _ := newSite(t)
	kinds := func(c client) []string {
		t.Helper()
		var out []string
		for _, item := range c.do("GET", "/api/v1/me/notifications", nil).want(t, 200, "").items() {
			out = append(out, item.(map[string]any)["kind"].(string))
		}
		return out
	}
	readAll := func(c client) {
		c.do("POST", "/api/v1/me/notifications/read", map[string]any{}).want(t, 204, "")
	}
	post := s.post(t, s.user, s.kernel, "关注测试")
	path := fmt.Sprintf("/api/v1/posts/%d", post)
	reply := func(c client, body string) int64 {
		t.Helper()
		return c.do("POST", path+"/comments", map[string]any{"body": body}).want(t, 201, "").id()
	}

	// A mention notifies the mentioned, once, and before any other reason.
	c := reply(s.mod, "@user @admin 来看看")
	if k := kinds(s.admin); fmt.Sprint(k) != "[mention]" {
		t.Fatalf("admin: %v", k)
	}
	if k := kinds(s.user); fmt.Sprint(k) != "[mention]" {
		t.Fatalf("post author mentioned in a reply: %v", k)
	}
	s.mod.do("PATCH", fmt.Sprintf("/api/v1/comments/%d", c), map[string]any{"body": "@user @admin 再看看 @mod"}).want(t, 200, "")
	if k := kinds(s.admin); len(k) != 1 {
		t.Fatalf("edit mentioned again: %v", k)
	}
	readAll(s.admin)
	readAll(s.user)

	// Likes notify the author once per liker.
	s.admin.do("PUT", path+"/like", nil).want(t, 200, "")
	s.admin.do("DELETE", path+"/like", nil).want(t, 200, "")
	s.admin.do("PUT", path+"/like", nil).want(t, 200, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/comments/%d/like", c), nil).want(t, 200, "")
	if k := kinds(s.user); fmt.Sprint(k) != "[like mention]" {
		t.Fatalf("user after likes: %v", k)
	}
	r := s.mod.do("GET", "/api/v1/me/notifications?unread=true", nil).want(t, 200, "")
	n := r.items()[0].(map[string]any)
	if n["kind"] != "like" || n["comment_id"] != float64(c) || n["author"].(map[string]any)["username"] != "admin" {
		t.Fatalf("comment like: %v", n)
	}
	readAll(s.user)
	readAll(s.mod)

	// Watching a post hears of every reply.
	r = s.admin.do("GET", path, nil).want(t, 200, "")
	if v := r.body["viewer"].(map[string]any); v["watch_level"] != "normal" || v["watch_set"] != false {
		t.Fatalf("viewer: %v", v)
	}
	s.admin.do("PUT", path+"/watch", map[string]any{"level": "watching"}).want(t, 204, "")
	reply(s.mod, "普通回复")
	if k := kinds(s.admin); k[0] != "watching" {
		t.Fatalf("watcher: %v", k)
	}
	readAll(s.admin)

	// Muting a post silences it and takes it out of unread, even for its
	// author.
	s.user.do("PUT", path+"/watch", map[string]any{"level": "muted"}).want(t, 204, "")
	before := len(kinds(s.user))
	reply(s.mod, "@user 还在吗")
	if k := kinds(s.user); len(k) != before {
		t.Fatalf("muted post notified: %v", k)
	}
	r = s.user.do("GET", path, nil).want(t, 200, "")
	if v := r.body["viewer"].(map[string]any); v["watch_level"] != "muted" || v["unread"] != false {
		t.Fatalf("muted viewer: %v", v)
	}
	if ids := pages(t, s.user, fmt.Sprintf("/api/v1/forums/%d/posts?unread=true", s.kernel)); len(ids) != 0 {
		t.Fatalf("muted post listed unread: %v", ids)
	}
	s.user.do("PUT", path+"/watch", map[string]any{"level": "default"}).want(t, 204, "")
	reply(s.mod, "恢复了吗")
	if k := kinds(s.user); len(k) != before+1 || k[0] != "reply" {
		t.Fatalf("after unmuting: %v", k)
	}

	// Watching a forum hears of new posts and their replies; muting one
	// silences it unless a post says otherwise.
	s.mod.do("PUT", fmt.Sprintf("/api/v1/forums/%d/watch", s.desktop), map[string]any{"level": "watching"}).want(t, 204, "")
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/watch", s.kernel), map[string]any{"level": "muted"}).want(t, 204, "")
	w := s.mod.do("GET", "/api/v1/me/watches", nil).want(t, 200, "")
	if f := w.body["forums"].([]any); len(f) != 1 || f[0].(map[string]any)["level"] != "watching" {
		t.Fatalf("watches: %v", w.body)
	}
	readAll(s.mod)
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.desktop, "title": "桌面新帖", "body": "@mod 看这里"}).want(t, 201, "")
	if k := kinds(s.mod); k[0] != "mention" {
		t.Fatalf("watched forum post mentioning: %v", k)
	}
	quiet := s.post(t, s.user, s.desktop, "桌面另一帖")
	if k := kinds(s.mod); k[0] != "new_post" {
		t.Fatalf("watched forum new post: %v", k)
	}
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", quiet), map[string]any{"body": "顶"}).want(t, 201, "")
	if k := kinds(s.mod); k[0] != "watching" {
		t.Fatalf("watched forum reply: %v", k)
	}
	before = len(kinds(s.admin))
	reply(s.mod, "@admin 静音版块")
	if k := kinds(s.admin); len(k) != before+1 {
		t.Fatalf("post watched in a muted forum lost its watch: %v", k)
	}
	s.admin.do("PUT", path+"/watch", map[string]any{"level": "default"}).want(t, 204, "")
	reply(s.mod, "@admin 又来")
	if k := kinds(s.admin); len(k) != before+1 {
		t.Fatalf("muted forum notified: %v", k)
	}
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/watch", s.kernel), map[string]any{"level": "normal"}).want(t, 204, "")
	s.anon.do("PUT", path+"/watch", map[string]any{"level": "watching"}).want(t, 401, "")
	s.admin.do("PUT", "/api/v1/forums/999/watch", map[string]any{"level": "watching"}).want(t, 404, "")
}
