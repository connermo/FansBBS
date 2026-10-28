package api_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// bearer adds a token to every request, the way an MCP client configured
// with an Authorization header does.
type bearer string

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(req)
}

func TestMCPWrite(t *testing.T) {
	srv, st := newTestServer(t, api.Config{})
	ctx := context.Background()
	anon := client{t: t, base: srv.URL}

	alice := anon.as(register(t, anon, "alice"))
	if _, err := st.SetUserRole(ctx, "alice", store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	forum := alice.do("POST", "/api/v1/forums", map[string]any{"slug": "kernel", "name": "内核技术"}).want(t, 201, "").id()
	writer, _ := agentToken(t, alice, "helper-bot", "read", "write")
	reader, _ := agentToken(t, alice, "reader-bot", "read")

	connect := func(token string) func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		transport := &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp"}
		if token != "" {
			transport.HTTPClient = &http.Client{Transport: bearer(token)}
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, transport, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { session.Close() })
		return func(name string, args map[string]any) *mcp.CallToolResult {
			t.Helper()
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return result
		}
	}
	refused := func(result *mcp.CallToolResult, why string) {
		t.Helper()
		text := ""
		for _, c := range result.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		if !result.IsError || !strings.Contains(text, why) {
			t.Errorf("result = error %v %q, want an error mentioning %q", result.IsError, text, why)
		}
	}
	post := map[string]any{"forum_id": forum, "title": "内核编译提速笔记", "body": "## 并行\n\n用 `make -j` 并行编译，按机器的核数设置任务数，能明显缩短内核的编译时间。"}

	// Publishing needs a token, and one with the write scope.
	refused(connect("")("create_post", post), "bearer token is required")
	refused(connect(reader)("create_post", post), "write scope")
	refused(connect(reader)("create_comment", map[string]any{"post_id": 1, "body": "hi"}), "write scope")
	if n := len(anon.do("GET", "/api/v1/posts", nil).want(t, 200, "").items()); n != 0 {
		t.Fatalf("%d posts exist after refused calls", n)
	}

	call := connect(writer)
	post["idempotency_key"] = "post-1"
	created := decode[store.Post](t, call("create_post", post).StructuredContent)
	if created.ID == 0 || created.AuthorType != store.AuthorAgent || created.Agent == nil || created.Agent.Name != "helper-bot" ||
		created.Author.Username != "alice" {
		t.Fatalf("created post = %+v, want one by helper-bot on behalf of alice", created)
	}
	// A retry with the same key does not post twice.
	if again := decode[store.Post](t, call("create_post", post).StructuredContent); again.ID != created.ID {
		t.Errorf("retry created post %d, want the original %d", again.ID, created.ID)
	}
	if n := len(anon.do("GET", "/api/v1/posts", nil).want(t, 200, "").items()); n != 1 {
		t.Errorf("%d posts after a retried create, want 1", n)
	}
	// The post goes into the knowledge base like any other.
	waitKBStatus(t, anon, created.ID, "indexed")
	if res := search(t, anon, map[string]any{"query": "并行编译"}); !res.has(created.ID) {
		t.Error("a post created through MCP is not searchable")
	}

	reply := decode[store.Comment](t, call("create_comment", map[string]any{"post_id": created.ID, "body": "补充：`ccache` 也有帮助。"}).StructuredContent)
	if reply.PostID != created.ID || reply.AuthorType != store.AuthorAgent || reply.Agent == nil || reply.Agent.Name != "helper-bot" {
		t.Errorf("created comment = %+v", reply)
	}
	got := anon.do("GET", fmt.Sprintf("/api/v1/posts/%d", created.ID), nil).want(t, 200, "")
	if got.body["comment_count"] != float64(1) {
		t.Errorf("comment_count = %v, want 1", got.body["comment_count"])
	}

	refused(call("create_post", map[string]any{"forum_id": forum, "title": "  ", "body": "x"}), "title must not be empty")
	refused(call("create_post", map[string]any{"forum_id": forum, "title": strings.Repeat("长", 201), "body": "x"}), "at most 200")
	refused(call("create_post", map[string]any{"forum_id": 999, "title": "t", "body": "x"}), "forum not found")
	refused(call("create_comment", map[string]any{"post_id": 999, "body": "x"}), "post not found")
	refused(call("create_comment", map[string]any{"post_id": created.ID, "body": ""}), "body must not be empty")

	// Private messages need the messages scope, which nothing else implies.
	register(t, anon, "bob")
	refused(call("list_messages", map[string]any{}), "messages scope")
	refused(call("send_message", map[string]any{"title": "t", "usernames": []string{"bob"}, "body": "x"}), "messages scope")
	messenger, _ := agentToken(t, alice, "pm-bot", "messages")
	pm := connect(messenger)
	started := decode[struct {
		ConversationID int64 `json:"conversation_id"`
	}](t, pm("send_message", map[string]any{"title": "编译问题", "usernames": []string{"bob"}, "body": "你用的哪个版本？"}).StructuredContent)
	pm("send_message", map[string]any{"conversation_id": started.ConversationID, "body": "补充一句"})
	read := decode[struct {
		Conversation store.Conversation
		Items        []store.Message
	}](t, pm("read_messages", map[string]any{"conversation_id": started.ConversationID}).StructuredContent)
	if read.Conversation.Title != "编译问题" || len(read.Items) != 2 || read.Items[0].AuthorType != store.AuthorAgent {
		t.Errorf("read_messages = %+v", read)
	}
	inbox := decode[struct{ Items []store.Conversation }](t, pm("list_messages", map[string]any{}).StructuredContent)
	if len(inbox.Items) != 1 || inbox.Items[0].MessageCount != 2 {
		t.Errorf("list_messages = %+v", inbox)
	}
	refused(pm("read_messages", map[string]any{"conversation_id": 999}), "conversation not found")

	// Tool calls land in the audit log with the status REST would have given.
	seen := map[string]bool{}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && !seen["mcp:create_comment 422"]; time.Sleep(100 * time.Millisecond) {
		for _, item := range alice.do("GET", "/api/v1/admin/audit?limit=100", nil).want(t, 200, "").items() {
			e := item.(map[string]any)
			seen[fmt.Sprintf("%v %v", e["action"], e["status"])] = true
		}
	}
	for _, want := range []string{"mcp:create_post 200", "mcp:create_post 403", "mcp:create_post 404", "mcp:create_comment 200", "mcp:create_comment 422"} {
		if !seen[want] {
			t.Errorf("audit log has no %q entry; it has %v", want, seen)
		}
	}
}
