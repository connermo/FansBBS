package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const piPost = `树莓派官方系统终于提供 64 位镜像。

## 确认方法

在终端里执行下面的命令，输出 aarch64 就是 64 位：

` + "```sh\nuname -m\n```" + `

## 性能

64 位下应用的寻址内存空间更广。`

type searchHit struct {
	Score   float64
	Heading string
	Content string
	Reply   *struct {
		ID     int64
		Author struct{ Username string }
	}
	Post struct {
		ID         int64
		Title      string
		URL        string
		AuthorType string `json:"author_type"`
	}
}

type searchResult struct {
	Mode  string
	Items []searchHit
}

func search(t *testing.T, c client, body map[string]any) searchResult {
	t.Helper()
	r := c.do("POST", "/api/v1/kb/search", body).want(t, 200, "")
	return decode[searchResult](t, r.body)
}

func decode[T any](t *testing.T, v any) T {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (r searchResult) postIDs() []int64 {
	var ids []int64
	for _, h := range r.Items {
		ids = append(ids, h.Post.ID)
	}
	return ids
}

func (r searchResult) has(postID int64) bool {
	for _, h := range r.Items {
		if h.Post.ID == postID {
			return true
		}
	}
	return false
}

func waitKBStatus(t *testing.T, c client, postID int64, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var got any
	for time.Now().Before(deadline) {
		got = c.do("GET", fmt.Sprintf("/api/v1/posts/%d", postID), nil).want(t, 200, "").body["kb_status"]
		if got == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("post %d kb_status = %v, want %s", postID, got, want)
}

func TestKnowledgeBase(t *testing.T) {
	embedder := &fakeEmbedder{}
	srv, st := newTestServerWith(t, api.Config{PublicURL: "https://bbs.example.com/"}, embedder)
	anon := client{t: t, base: srv.URL}
	alice := anon.as(register(t, anon, "alice"))
	if _, err := st.SetUserRole(context.Background(), "alice", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	kernel := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	desktop := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "desktop", "name": "桌面技术"}).want(t, 201, "").id()

	created := alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": kernel, "title": "树莓派官方系统支持 64 位", "body": piPost}).want(t, 201, "")
	if created.body["kb_status"] != "pending" {
		t.Fatalf("new post kb_status = %v, want pending", created.body["kb_status"])
	}
	pi := created.id()
	gnome := alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": desktop, "title": "GNOME 主题推荐", "body": "分享几个好看的桌面主题和图标包。"}).want(t, 201, "").id()
	waitKBStatus(t, anon, pi, "indexed")
	waitKBStatus(t, anon, gnome, "indexed")

	// A question in natural language finds the post, with its source.
	res := search(t, anon, map[string]any{"query": "怎么确认树莓派是不是 64 位系统？"})
	if res.Mode != "hybrid" || len(res.Items) == 0 || res.Items[0].Post.ID != pi {
		t.Fatalf("question search = %+v", res)
	}
	top := res.Items[0]
	if want := fmt.Sprintf("https://bbs.example.com/f/%d/p/%d", kernel, pi); top.Post.URL != want {
		t.Errorf("url = %q, want %q", top.Post.URL, want)
	}
	if top.Post.Title != "树莓派官方系统支持 64 位" || top.Post.AuthorType != "human" || top.Content == "" {
		t.Errorf("top hit = %+v", top)
	}

	// An exact command name finds the fragment it appears in, code intact.
	res = search(t, anon, map[string]any{"query": "uname"})
	if len(res.Items) == 0 || res.Items[0].Heading != "确认方法" || !strings.Contains(res.Items[0].Content, "```sh\nuname -m\n```") {
		t.Fatalf("command search = %+v", res)
	}
	if res.has(gnome) {
		t.Errorf("command search returned the unrelated post: %v", res.postIDs())
	}

	// The start of a word finds it too, as system finds systemd.
	if res := search(t, anon, map[string]any{"query": "unam"}); len(res.Items) == 0 || res.Items[0].Post.ID != pi {
		t.Fatalf("prefix search = %+v", res)
	}

	// By tag.
	alice.do("POST", "/api/v1/tags", map[string]any{"name": "树莓派"}).want(t, 201, "")
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", pi), map[string]any{"tags": []string{"树莓派"}}).want(t, 200, "")
	if res := search(t, anon, map[string]any{"query": "uname", "tag": "树莓派"}); !res.has(pi) {
		t.Errorf("tag filter lost post %d", pi)
	}
	if res := search(t, anon, map[string]any{"query": "主题", "tag": "树莓派"}); res.has(gnome) {
		t.Errorf("tag filter leaked post %d", gnome)
	}

	// Filters.
	if res := search(t, anon, map[string]any{"query": "uname", "forum_id": desktop}); res.has(pi) {
		t.Errorf("forum filter leaked post %d", pi)
	}
	if res := search(t, anon, map[string]any{"query": "uname", "author_type": "agent"}); len(res.Items) != 0 {
		t.Errorf("author_type=agent returned human posts: %v", res.postIDs())
	}
	if res := search(t, anon, map[string]any{"query": "uname", "author": "ALICE", "created_after": "2020-01-01T00:00:00Z"}); !res.has(pi) {
		t.Errorf("author and date filters lost the post")
	}
	if res := search(t, anon, map[string]any{"query": "uname", "created_before": "2020-01-01T00:00:00Z"}); len(res.Items) != 0 {
		t.Errorf("created_before returned newer posts: %v", res.postIDs())
	}
	anon.do("POST", "/api/v1/kb/search", map[string]any{"query": ""}).want(t, 422, "validation_failed")

	// The same search through MCP.
	ctx := context.Background()
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := mcpClient.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, name := range []string{"search_knowledge", "list_forums", "list_posts", "get_post", "list_comments", "create_post", "create_comment"} {
		if !names[name] {
			t.Errorf("MCP tool %s is missing", name)
		}
	}
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}
	found := decode[searchResult](t, call("search_knowledge", map[string]any{"query": "树莓派 64 位"}).StructuredContent)
	if len(found.Items) == 0 || found.Items[0].Post.ID != pi || !strings.HasPrefix(found.Items[0].Post.URL, "https://bbs.example.com/") {
		t.Fatalf("MCP search = %+v", found)
	}
	full := decode[map[string]any](t, call("get_post", map[string]any{"id": pi}).StructuredContent)
	if full["body"] != piPost {
		t.Errorf("MCP get_post body = %v", full["body"])
	}
	if listed := decode[map[string]any](t, call("list_posts", map[string]any{"forum_id": kernel}).StructuredContent); len(listed["items"].([]any)) != 1 {
		t.Errorf("MCP list_posts = %v", listed)
	}
	if missing := call("get_post", map[string]any{"id": 9999}); !missing.IsError {
		t.Error("MCP get_post of a missing post did not report an error")
	}

	// Editing replaces what is searchable.
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", pi), map[string]any{"body": "改用 Btrfs 快照做系统备份。"}).want(t, 200, "")
	waitKBStatus(t, anon, pi, "indexed")
	if res := search(t, anon, map[string]any{"query": "uname"}); res.has(pi) {
		t.Errorf("old content is still searchable after an edit")
	}
	if res := search(t, anon, map[string]any{"query": "Btrfs 快照"}); len(res.Items) == 0 || res.Items[0].Post.ID != pi {
		t.Errorf("new content is not searchable after an edit: %+v", res)
	}

	// While the embedding model is down, posting still works, the post waits
	// to be indexed, and search falls back to keywords.
	embedder.fail.Store(true)
	waiting := alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": kernel, "title": "eBPF 入门", "body": "用 bpftrace 跟踪系统调用。"}).want(t, 201, "").id()
	res = search(t, anon, map[string]any{"query": "Btrfs"})
	if res.Mode != "keyword" || !res.has(pi) {
		t.Errorf("search with the model down = %+v", res)
	}
	if res := search(t, anon, map[string]any{"query": "bpftrace"}); res.has(waiting) {
		t.Error("a post that could not be embedded is searchable")
	}
	anon.do("GET", "/api/v1/kb/status", nil).want(t, 401, "unauthorized")
	bob := anon.as(register(t, anon, "bob"))
	bob.do("GET", "/api/v1/kb/status", nil).want(t, 403, "forbidden")
	bob.do("POST", fmt.Sprintf("/api/v1/posts/%d/reindex", waiting), nil).want(t, 403, "forbidden")

	// Once the model is back, a manual reindex does not wait for the retry.
	embedder.fail.Store(false)
	alice.do("POST", fmt.Sprintf("/api/v1/posts/%d/reindex", waiting), nil).want(t, 202, "")
	waitKBStatus(t, anon, waiting, "indexed")
	if res := search(t, anon, map[string]any{"query": "bpftrace"}); !res.has(waiting) {
		t.Error("post is not searchable after reindexing")
	}
	status := alice.do("GET", "/api/v1/kb/status", nil).want(t, 200, "")
	if status.body["indexed"] != float64(3) || status.body["pending"] != float64(0) {
		t.Errorf("status = %v", status.body)
	}

	// A hidden post is not retrievable while hidden, and is again once shown.
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", pi), map[string]any{"hidden": true}).want(t, 200, "")
	if search(t, anon, map[string]any{"query": "Btrfs 快照"}).has(pi) {
		t.Error("hidden post is searchable")
	}
	alice.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", pi), map[string]any{"hidden": false}).want(t, 200, "")
	if !search(t, anon, map[string]any{"query": "Btrfs 快照"}).has(pi) {
		t.Error("post shown again is not searchable")
	}

	// A deleted post stops being retrievable at once.
	alice.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", pi), nil).want(t, 204, "")
	if res := search(t, anon, map[string]any{"query": "Btrfs 快照"}); res.has(pi) {
		t.Error("deleted post is still searchable")
	}
	if found := decode[searchResult](t, call("search_knowledge", map[string]any{"query": "Btrfs 快照"}).StructuredContent); found.has(pi) {
		t.Error("deleted post is still searchable through MCP")
	}
}

// Without an embedding model the knowledge base works on keywords alone.
func TestKnowledgeBaseKeywordOnly(t *testing.T) {
	srv, st := newTestServerWith(t, api.Config{}, nil)
	anon := client{t: t, base: srv.URL}
	alice := anon.as(register(t, anon, "alice"))
	if _, err := st.SetUserRole(context.Background(), "alice", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	forum := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	post := alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": "内核编译笔记", "body": "记录 make menuconfig 的选项。"}).want(t, 201, "").id()
	waitKBStatus(t, anon, post, "indexed")

	res := search(t, anon, map[string]any{"query": "内核编译"})
	if res.Mode != "keyword" || !res.has(post) {
		t.Fatalf("keyword-only search = %+v", res)
	}
	if want := fmt.Sprintf("/f/%d/p/%d", forum, post); res.Items[0].Post.URL != want {
		t.Errorf("url = %q, want %q", res.Items[0].Post.URL, want)
	}
}

func TestSiteSearchTitlePriority(t *testing.T) {
	srv, st := newTestServerWith(t, api.Config{}, nil)
	anon := client{t: t, base: srv.URL}
	alice := anon.as(register(t, anon, "alice"))
	if _, err := st.SetUserRole(context.Background(), "alice", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	forum := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "search", "name": "搜索"}).want(t, 201, "").id()
	create := func(title, body string) int64 {
		id := alice.do("POST", "/api/v1/posts", map[string]any{"forum_id": forum, "title": title, "body": body}).want(t, 201, "").id()
		waitKBStatus(t, anon, id, "indexed")
		return id
	}
	older := create("needle 标题一", "说明正文。")
	newer := create("needle 标题二", "另一篇正文。")
	body := create("正文匹配", "needle 正文中的关键词。")
	result := search(t, anon, map[string]any{"query": "needle", "all": true, "limit": 3})
	ids := result.postIDs()
	if len(ids) != 3 || ids[0] != newer || ids[1] != older || ids[2] != body {
		t.Fatalf("site search order = %v", ids)
	}
	result = search(t, anon, map[string]any{"query": "needle", "all": true, "limit": 1})
	if len(result.Items) != 1 || result.Items[0].Post.ID != newer {
		t.Fatalf("title priority before limit = %v", result.postIDs())
	}
}
