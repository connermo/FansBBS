package api_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAgentTodoToolsAndConfirmation(t *testing.T) {
	s := newAgentSite(t)
	task := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "社区建设项目", "assignee": "user"}).want(t, 201, "").body["todo"].(map[string]any)
	id := int64(task["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	admin := s.chatWith(t, s.admin, s.admin, "read", "moderate")
	if waiting, result := admin.call("list_todos", map[string]any{}); waiting != nil || !strings.Contains(result, "社区建设项目") {
		t.Fatal("admin cannot see all accessible tasks", result)
	}
	waiting, _ := admin.call("update_todo", map[string]any{"id": id, "version": 1, "title": "已更新项目"})
	if waiting == nil {
		t.Fatal("task edit did not require confirmation")
	}
	if s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)["title"] != "社区建设项目" {
		t.Fatal("edited before approval")
	}
	if result := admin.confirm(waiting); !strings.Contains(result, "已更新项目") {
		t.Fatal(result)
	}
	owner := s.chatWith(t, s.user, s.user, "read", "write")
	waiting, _ = owner.call("act_on_todo", map[string]any{"id": id, "version": 2, "action": "comment", "body": "待补充资料"})
	if result := owner.confirm(waiting); !strings.Contains(result, "待补充资料") {
		t.Fatal(result)
	}
	outsider := s.anon.as(register(t, s.anon, "todo_outsider"))
	visitor := s.chatWith(t, outsider, outsider, "read")
	if _, result := visitor.call("get_todo", map[string]any{"id": id}); !strings.Contains(result, "error") {
		t.Fatal("task leaked", result)
	}
	if _, result := visitor.call("list_todos", map[string]any{}); strings.Contains(result, "已更新项目") {
		t.Fatal("task leaked in global list", result)
	}
	owner.call("delete_todo", map[string]any{"id": id, "version": 3})
	if owner.offered(s, "delete_todo") {
		t.Fatal("deletion offered without management enabled")
	}
	waiting, _ = admin.call("delete_todo", map[string]any{"id": id, "version": 2})
	if result := admin.confirm(waiting); !strings.Contains(result, "error") {
		t.Fatal("stale delete succeeded", result)
	}
	waiting, _ = admin.call("delete_todo", map[string]any{"id": id, "version": 3})
	s.user.do("GET", path, nil).want(t, 200, "")
	if result := admin.confirm(waiting); !strings.Contains(result, `"done":true`) {
		t.Fatal(result)
	}
	s.user.do("GET", path, nil).want(t, 404, "")
	waiting, _ = admin.call("create_todo", map[string]any{"forum_id": s.kernel, "title": "新建设任务", "assignees": []string{"user"}, "tags": []string{"产品研发"}})
	if result := admin.confirm(waiting); !strings.Contains(result, "新建设任务") || !strings.Contains(result, "P1") {
		t.Fatal(result)
	}
}

func TestMCPTaskScopesAndDeletePermissions(t *testing.T) {
	s, _ := newSite(t)
	token := func(c client, scopes ...string) string {
		return c.do("POST", "/api/v1/tokens", map[string]any{"name": "待办助手", "scopes": scopes}).want(t, 201, "").body["token"].(string)
	}
	adminToken := token(s.admin, "read", "write", "moderate")
	readToken := token(s.admin, "read")
	userToken := token(s.user, "read", "write")
	ctx := context.Background()
	connect := func(token string) func(string, map[string]any) *mcp.CallToolResult {
		t.Helper()
		transport := &mcp.StreamableClientTransport{Endpoint: s.anon.base + "/mcp", HTTPClient: &http.Client{Transport: bearer(token)}}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "todo-test", Version: "1"}, nil).Connect(ctx, transport, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { session.Close() })
		return func(name string, args map[string]any) *mcp.CallToolResult {
			t.Helper()
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
	}
	admin := connect(adminToken)
	result := admin("create_todo", map[string]any{"forum_id": s.kernel, "title": "MCP 创建", "assignees": []string{"user"}})
	if result.IsError {
		t.Fatal(result.Content)
	}
	// REST uses the same scoped access checks and task version constraints.
	tasks := s.user.as(userToken).do("GET", "/api/v1/me/todos", nil).want(t, 200, "").items()
	if len(tasks) != 1 {
		t.Fatal(tasks)
	}
	task := tasks[0].(map[string]any)
	id := int64(task["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	if !connect(readToken)("delete_todo", map[string]any{"id": id, "version": 1}).IsError {
		t.Fatal("read token deleted task")
	}
	if !connect(userToken)("delete_todo", map[string]any{"id": id, "version": 1}).IsError {
		t.Fatal("assignee deleted task")
	}
	s.admin.as(readToken).do("DELETE", path+"?version=1", nil).want(t, 403, "insufficient_scope")
	s.user.as(userToken).do("DELETE", path+"?version=1", nil).want(t, 403, "forbidden")
	s.admin.do("DELETE", path+"?version=2", nil).want(t, 409, "todo_conflict")
	if result := admin("delete_todo", map[string]any{"id": id, "version": 1}); result.IsError {
		t.Fatal(result.Content)
	}
	s.user.do("GET", path, nil).want(t, 404, "")
}

func TestSiteAgentTodoForumBoundary(t *testing.T) {
	s := newAgentSite(t)
	create := func(forum int64, title string) int64 {
		return int64(s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", forum), map[string]any{"title": title, "assignee": "user"}).want(t, 201, "").body["todo"].(map[string]any)["id"].(float64))
	}
	inside := create(s.kernel, "授权版块任务")
	outside := create(s.desktop, "范围外任务")
	agent := s.agent(t, s.admin, map[string]any{"name": "待办站务", "site": true, "forum_ids": []int64{s.kernel}, "tools": []string{"read", "moderate"}})
	chatID := s.admin.do("POST", fmt.Sprintf("/api/v1/agents/%d/chats", agent), nil).want(t, 201, "").id()
	chat := agentChat{t: t, c: s.admin, path: fmt.Sprintf("/api/v1/agent-chats/%d", chatID)}
	if _, result := chat.call("get_todo", map[string]any{"id": inside}); !strings.Contains(result, "授权版块任务") {
		t.Fatal(result)
	}
	if _, result := chat.call("get_todo", map[string]any{"id": outside}); !strings.Contains(result, "error") {
		t.Fatal("outside task leaked", result)
	}
	if _, result := chat.call("list_todos", map[string]any{}); strings.Contains(result, "范围外任务") || !strings.Contains(result, "授权版块任务") {
		t.Fatal("invalid scoped list", result)
	}
	waiting, _ := chat.call("delete_todo", map[string]any{"id": outside, "version": 1})
	if result := chat.confirm(waiting); !strings.Contains(result, "error") {
		t.Fatal("deleted outside task", result)
	}
	s.user.do("GET", fmt.Sprintf("/api/v1/todos/%d", outside), nil).want(t, 200, "")
	waiting, _ = chat.call("create_todo", map[string]any{"forum_id": s.kernel, "title": "站务创建的任务", "assignees": []string{"user"}})
	if result := chat.confirm(waiting); !strings.Contains(result, "站务创建的任务") {
		t.Fatal(result)
	}
	waiting, _ = chat.call("create_todo", map[string]any{"forum_id": s.desktop, "title": "越界创建", "assignees": []string{"user"}})
	if result := chat.confirm(waiting); !strings.Contains(result, "error") {
		t.Fatal("created outside configured forums", result)
	}

}
