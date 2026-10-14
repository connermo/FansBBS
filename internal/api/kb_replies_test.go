package api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Replies of at least 200 characters are searchable with their post; shorter
// ones are not.
func TestKnowledgeBaseReplies(t *testing.T) {
	embedder := &fakeEmbedder{}
	srv, st := newTestServerWith(t, api.Config{}, embedder)
	anon := client{t: t, base: srv.URL}
	admin := anon.as(register(t, anon, "admin"))
	if _, err := st.SetUserRole(context.Background(), "admin", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	forum := admin.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核"}).want(t, 201, "").id()
	user := anon.as(register(t, anon, "user"))

	post := admin.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": "编译失败", "body": "make 报错，怎么办？"}).want(t, 201, "").id()
	waitKBStatus(t, anon, post, "indexed")
	embedded := embedder.texts.Load()

	path := fmt.Sprintf("/api/v1/posts/%d/comments", post)
	user.do("POST", path, map[string]any{"body": "同问，蓝牙固件也报错。"}).want(t, 201, "")
	long := "解决了：蓝牙固件缺失导致报错，" + strings.Repeat("安装 linux-firmware 包后重新生成 initramfs 即可。", 8)
	reply := user.do("POST", path, map[string]any{"body": long}).want(t, 201, "").id()

	// Indexed again: the post's own fragment and the long reply's. Only the
	// reply was embedded; the post's own fragment kept its vector.
	deadline := time.Now().Add(10 * time.Second)
	for admin.do("GET", "/api/v1/kb/status", nil).want(t, 200, "").body["chunks"] != float64(2) {
		if time.Now().After(deadline) {
			t.Fatal("the long reply was not indexed")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := embedder.texts.Load() - embedded; n != 1 {
		t.Errorf("reindexing embedded %d texts, want 1", n)
	}

	found := func() searchHit {
		t.Helper()
		var hit searchHit
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			for _, h := range search(t, anon, map[string]any{"query": "initramfs 蓝牙固件"}).Items {
				if h.Reply != nil && h.Reply.ID == reply {
					return h
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("the long reply is not searchable")
		return hit
	}
	h := found()
	if h.Post.ID != post || !strings.HasPrefix(h.Heading, "回复") || h.Reply.Author.Username != "user" {
		t.Errorf("hit = %+v", h)
	}
	// The short reply is not in the index at all.
	for _, h := range search(t, anon, map[string]any{"query": "同问"}).Items {
		if h.Reply != nil {
			t.Errorf("a short reply is searchable: %+v", h)
		}
	}
	// Filters apply to the reply's author.
	if hits := search(t, anon, map[string]any{"query": "initramfs", "author": "admin"}).Items; len(hits) != 0 {
		t.Errorf("filtered by the post's author, found %+v", hits)
	}

	// A deleted reply drops out at once.
	user.do("DELETE", fmt.Sprintf("/api/v1/comments/%d", reply), nil).want(t, 204, "")
	for _, h := range search(t, anon, map[string]any{"query": "initramfs 蓝牙固件"}).Items {
		if h.Reply != nil {
			t.Errorf("a deleted reply is still found: %+v", h)
		}
	}
}
