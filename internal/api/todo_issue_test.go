package api_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"testing"
)

func TestTodoIssueTemplateAndConfirmedStatus(t *testing.T) {
	s, _ := newSite(t)
	path := fmt.Sprintf("/api/v1/forums/%d/todo-template", s.kernel)
	def := s.user.do("GET", path, nil).want(t, 200, "")
	if def.body["template"] != "" || def.body["version"] != float64(0) {
		t.Fatal("unconfigured board should start empty")
	}
	custom := "## 自定义背景\n\n## 验收标准\n\n- [ ] 验证成果"
	s.user.do("PUT", path, map[string]any{"template": custom, "version": 0}).want(t, 403, "forbidden")
	s.admin.do("PUT", path, map[string]any{"template": custom, "version": 0}).want(t, 200, "")
	s.admin.do("PUT", path, map[string]any{"template": "过期覆盖", "version": 0}).want(t, 409, "todo_conflict")
	s.admin.do("PUT", path, map[string]any{"template": custom, "version": 1}).want(t, 200, "")
	if got := s.user.do("GET", fmt.Sprintf("/api/v1/forums/%d/todo-template", s.desktop), nil).want(t, 200, "").body["template"]; got == custom {
		t.Fatal("template leaked across forums")
	}
	todo := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "Issue 风格待办", "assignee": "user", "body": "需要完成任务", "requirements": "验收时提供链接"}).want(t, 201, "").body["todo"].(map[string]any)
	if todo["requirements"] != "" || !strings.Contains(todo["body"].(string), "验收时提供链接") {
		t.Fatal("legacy requirement not merged", todo)
	}
	id := int64(todo["id"].(float64))
	status := fmt.Sprintf("/api/v1/todos/%d/status", id)
	s.user.do("POST", status, map[string]any{"status": "active", "version": 1, "confirmed": true}).want(t, 403, "forbidden")
	s.admin.do("POST", status, map[string]any{"status": "active", "version": 1, "confirmed": false}).want(t, 422, "confirmation_required")
	r := s.admin.do("POST", status, map[string]any{"status": "active", "version": 1, "confirmed": true, "reason": "版主确认开始处理"}).want(t, 200, "")
	if r.body["todo"].(map[string]any)["status"] != "active" {
		t.Fatal(r.body)
	}
	s.admin.do("POST", status, map[string]any{"status": "done", "version": 1, "confirmed": true}).want(t, 409, "todo_conflict")
	s.admin.do("POST", status, map[string]any{"status": "done", "version": 2, "confirmed": true}).want(t, 200, "")
	s.admin.do("POST", status, map[string]any{"status": "active", "version": 3, "confirmed": true, "reason": "重新打开"}).want(t, 200, "")
	s.admin.do("POST", status, map[string]any{"status": "pending", "version": 4, "confirmed": true}).want(t, 200, "")
	history := s.admin.do("GET", fmt.Sprintf("/api/v1/todos/%d", id), nil).want(t, 200, "").body["activities"].([]any)
	if !strings.Contains(fmt.Sprint(history), "版主确认开始处理") {
		t.Fatal("missing state audit history")
	}
}
func TestTodoLegacyRequirementsMigrationPreservesContent(t *testing.T) {
	s, _ := newSite(t)
	r := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "迁移检查", "assignee": "user", "body": "原有描述"}).want(t, 201, "").body["todo"].(map[string]any)
	id := int64(r["id"].(float64))
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(context.Background(), `UPDATE forum_todos SET requirements='历史验收要求不可丢失' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../store/migrations/0056_todo_issue_templates.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(context.Background(), strings.Split(string(raw), "CREATE TABLE")[0]); err != nil {
		t.Fatal(err)
	}
	got := s.admin.do("GET", fmt.Sprintf("/api/v1/todos/%d", id), nil).want(t, 200, "").body["todo"].(map[string]any)
	if got["body"] != "原有描述\n\n## 验收要求\n\n历史验收要求不可丢失" || got["requirements"] != "" || got["version"] != float64(2) {
		t.Fatal(got)
	}
}
