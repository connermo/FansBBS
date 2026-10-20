package api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Short posts, and those a moderator or their forum keeps out, are left out
// of the knowledge base but still found by the site's search.
func TestKnowledgeBaseLeavesOut(t *testing.T) {
	srv, st := newTestServerWith(t, api.Config{KBMinRunes: 40}, &fakeEmbedder{})
	anon := client{t: t, base: srv.URL}
	alice := anon.as(register(t, anon, "alice"))
	if _, err := st.SetUserRole(context.Background(), "alice", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	forum := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	chat := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "chat", "name": "闲聊"}).want(t, 201, "").id()
	long := "内核模块签名" + strings.Repeat("：加载未签名的内核模块会被拒绝，需要先用自己的密钥签名。", 2)
	post := func(forum int64, title, body string) int64 {
		return alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": body}).want(t, 201, "").id()
	}
	short := post(forum, "内核模块签名测试", "测试一下")
	full := post(forum, "内核模块签名指南", long)
	waitKBStatus(t, anon, short, "excluded")
	waitKBStatus(t, anon, full, "indexed")

	found := func(all bool, id int64) bool {
		return search(t, anon, map[string]any{"query": "内核模块签名", "all": all}).has(id)
	}
	if found(false, short) || !found(false, full) {
		t.Fatalf("knowledge base search: short %v, full %v", found(false, short), found(false, full))
	}
	if !found(true, short) {
		t.Fatal("the site's search does not find the short post")
	}

	// Featured lets a short post in; kb_excluded keeps a long one out, and a
	// featured one too.
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", short), map[string]any{"featured": true}).want(t, 200, "")
	waitKBStatus(t, anon, short, "indexed")
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", full), map[string]any{"kb_excluded": true}).want(t, 200, "")
	waitKBStatus(t, anon, full, "excluded")
	if found(false, full) || !found(true, full) {
		t.Fatal("a post taken out is still in the knowledge base, or no longer found by the site")
	}
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", short), map[string]any{"kb_excluded": true}).want(t, 200, "")
	waitKBStatus(t, anon, short, "excluded")
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", short), map[string]any{"kb_excluded": false}).want(t, 200, "")
	waitKBStatus(t, anon, short, "indexed")
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", full), map[string]any{"kb_excluded": false}).want(t, 200, "")
	waitKBStatus(t, anon, full, "indexed")

	// A forum kept out keeps out its posts, those already there too.
	gossip := post(chat, "闲聊内核模块签名", long)
	waitKBStatus(t, anon, gossip, "indexed")
	if r := alice.do("PATCH", fmt.Sprintf("/api/v1/forums/%d", chat), map[string]any{"kb_excluded": true}).want(t, 200, ""); r.body["kb_excluded"] != true {
		t.Fatalf("forum = %v", r.body)
	}
	waitKBStatus(t, anon, gossip, "excluded")

	// A lower bound lets the short post in on its own length.
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", short), map[string]any{"featured": false}).want(t, 200, "")
	waitKBStatus(t, anon, short, "excluded")
	alice.do("PUT", "/api/v1/admin/settings/kb_min_runes", map[string]any{"value": "2"}).want(t, 200, "")
	waitKBStatus(t, anon, short, "indexed")

	status := alice.do("GET", "/api/v1/kb/status", nil).want(t, 200, "")
	if status.body["indexed"] != float64(2) || status.body["excluded"] != float64(1) {
		t.Fatalf("status = %v", status.body)
	}
}
