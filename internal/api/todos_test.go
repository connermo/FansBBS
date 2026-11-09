package api_test

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"os"
	"testing"
	"time"
)

func TestTodoLifecycleAndVisibility(t *testing.T) {
	s, st := newSite(t)
	other := s.anon.as(register(t, s.anon, "other"))
	path := fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel)
	body := map[string]any{"title": "整理资料", "body": "# 阅读 **整理** [资料](https://example.com) io_uring", "assignee": "user", "due_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}
	s.user.do("POST", path, body).want(t, 403, "forbidden")
	s.anon.do("GET", "/api/v1/me/todos", nil).want(t, 401, "unauthorized")
	r := s.admin.do("POST", path, body).want(t, 201, "")
	task := r.body["todo"].(map[string]any)
	id := int64(task["id"].(float64))
	detail := fmt.Sprintf("/api/v1/todos/%d", id)
	if task["excerpt"] != "阅读 整理 资料 io_uring" {
		t.Fatalf("bad plain-text excerpt: %v", task["excerpt"])
	}
	if task["accepted"] != false {
		t.Fatal("new task already accepted")
	}
	if task["status"] != "pending" {
		t.Fatalf("task %v", task)
	}
	other.do("GET", detail, nil).want(t, 404, "not_found")
	if n := len(other.do("GET", fmt.Sprintf("/api/v1/me/todos?forum_id=%d", s.kernel), nil).want(t, 200, "").items()); n != 0 {
		t.Fatalf("leaked %d tasks", n)
	}
	if n := len(s.user.do("GET", "/api/v1/me/todos", nil).want(t, 200, "").items()); n != 1 {
		t.Fatalf("tasks %d", n)
	}
	s.user.do("POST", detail+"/actions", map[string]any{"action": "approve", "version": 1}).want(t, 403, "forbidden")
	s.admin.do("POST", detail+"/actions", map[string]any{"action": "accept", "version": 1}).want(t, 403, "forbidden")
	s.user.do("POST", detail+"/actions", map[string]any{"action": "submit", "version": 1, "body": "成果"}).want(t, 409, "todo_conflict")
	accepted := s.user.do("POST", detail+"/actions", map[string]any{"action": "accept", "version": 1}).want(t, 200, "")
	if accepted.body["todo"].(map[string]any)["accepted"] != true {
		t.Fatal("acceptance was not reflected in avatar data")
	}
	s.user.do("POST", detail+"/actions", map[string]any{"action": "accept", "version": 1}).want(t, 409, "todo_conflict")
	s.user.do("POST", detail+"/actions", map[string]any{"action": "submit", "version": 2, "body": " "}).want(t, 422, "validation_failed")
	s.user.do("POST", detail+"/actions", map[string]any{"action": "submit", "version": 2, "body": "第一版成果"}).want(t, 200, "")
	s.admin.do("POST", detail+"/actions", map[string]any{"action": "return", "version": 3, "body": "补充参考链接"}).want(t, 200, "")
	s.user.do("POST", detail+"/actions", map[string]any{"action": "submit", "version": 4, "body": "补充后的成果"}).want(t, 200, "")
	done := s.admin.do("POST", detail+"/actions", map[string]any{"action": "approve", "version": 5}).want(t, 200, "")
	if done.body["todo"].(map[string]any)["status"] != "done" {
		t.Fatal(done.body)
	}
	s.admin.do("POST", detail+"/actions", map[string]any{"action": "cancel", "version": 6}).want(t, 409, "todo_conflict")
	for i := 0; i < 20; i++ {
		ok, err := st.DeliverTodoNotice(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
	}
	notices := s.user.do("GET", "/api/v1/me/todo-notices", nil).want(t, 200, "").items()
	if len(notices) == 0 {
		t.Fatal("no task notifications")
	}
	s.user.do("POST", detail+"/read", nil).want(t, 204, "")
	for _, n := range s.user.do("GET", "/api/v1/me/todo-notices", nil).want(t, 200, "").items() {
		if !n.(map[string]any)["read"].(bool) {
			t.Fatal("unread after read")
		}
	}
}

func TestTodoEditReassignAndAccess(t *testing.T) {
	s, _ := newSite(t)
	other := s.anon.as(register(t, s.anon, "other"))
	body := map[string]any{"title": "原任务", "assignee": "user"}
	r := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), body).want(t, 201, "")
	id := int64(r.body["todo"].(map[string]any)["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	body["version"] = 1
	body["title"] = "更新任务"
	body["assignee"] = "other"
	s.user.do("PUT", path, body).want(t, 403, "forbidden")
	s.admin.do("PUT", path, body).want(t, 200, "")
	s.user.do("GET", path, nil).want(t, 404, "not_found")
	other.do("GET", path, nil).want(t, 200, "")
	// The receiver loses access when the forum becomes private.
	s.admin.do("PUT", fmt.Sprintf("/api/v1/forums/%d/access", s.kernel), map[string]any{"permissions": map[string]any{"view": []string{}, "post": []string{}, "reply": []string{}, "upload": []string{}}}).want(t, 200, "")
	other.do("GET", path, nil).want(t, 404, "not_found")
	if len(other.do("GET", "/api/v1/me/todos", nil).want(t, 200, "").items()) != 0 {
		t.Fatal("task visible without forum access")
	}
}

func TestTodoAgentReceptionAndDedup(t *testing.T) {
	s := newAgentSite(t)
	aid := s.agent(t, s.user, map[string]any{"name": "接单助手"})
	s.user.do("PUT", "/api/v1/me/todo-settings", map[string]any{"auto_accept": true, "agent_id": aid}).want(t, 200, "")
	s.admin.do("PUT", "/api/v1/me/todo-settings", map[string]any{"auto_accept": true, "agent_id": aid}).want(t, 422, "validation_failed")
	r := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "自动接单", "assignee": "user", "due_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}).want(t, 201, "")
	id := int64(r.body["todo"].(map[string]any)["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	for i := 0; i < 10; i++ {
		ok, err := s.st.DeliverTodoNotice(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
	}
	task := s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	if task["status"] != "active" || task["chat_id"] == nil {
		t.Fatalf("not accepted: %v", task)
	}
	cid := int64(task["chat_id"].(float64))
	messages := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", cid), nil).want(t, 200, "").items()
	if len(messages) != 1 {
		t.Fatalf("messages %v", messages)
	}
	if _, err := s.st.DeliverTodoNotice(context.Background()); err != nil {
		t.Fatal(err)
	}
	again := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", cid), nil).want(t, 200, "").items()
	if len(again) != 1 {
		t.Fatal("duplicate reminder")
	}
}

// Bring future reminder rows due without waiting for wall-clock time. A
// disabled agent still gets reliable in-site reminders; review cancels them.
func TestTodoRemindersAndDisabledAgent(t *testing.T) {
	s := newAgentSite(t)
	aid := s.agent(t, s.user, map[string]any{"name": "提醒助手"})
	s.user.do("PUT", "/api/v1/me/todo-settings", map[string]any{"auto_accept": true, "agent_id": aid}).want(t, 200, "")
	r := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "定期提醒", "assignee": "user", "due_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}).want(t, 201, "")
	id := int64(r.body["todo"].(map[string]any)["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	drain := func() {
		t.Helper()
		for i := 0; i < 30; i++ {
			ok, err := s.st.DeliverTodoNotice(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				return
			}
		}
	}
	drain()
	task := s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	version := task["version"]
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(context.Background(), `UPDATE todo_notices SET deliver_at=now() WHERE id=(SELECT min(id) FROM todo_notices WHERE todo_id=$1 AND reminder AND NOT cancelled)`, id); err != nil {
		t.Fatal(err)
	}
	drain()
	task = s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	if task["version"] != version {
		t.Fatal("a reminder invalidated an open task form")
	}
	if err = s.st.DisableAgent(context.Background(), aid, true); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(context.Background(), `UPDATE todo_notices SET deliver_at=now() WHERE todo_id=$1 AND reminder AND delivered_at IS NULL`, id); err != nil {
		t.Fatal(err)
	}
	drain()
	if len(s.user.do("GET", "/api/v1/me/todo-notices", nil).want(t, 200, "").items()) != 6 {
		t.Fatal("disabled agent lost in-site reminders")
	}
	// Keep a pending future delivery to verify that submission actually cancels it.
	if _, err = conn.Exec(context.Background(), `INSERT INTO todo_notices(todo_id,user_id,body,deliver_at,reminder) SELECT id,assignee_id,'稍后提醒',now()+interval '1 day',true FROM forum_todos WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	s.user.do("POST", path+"/actions", map[string]any{"action": "submit", "version": version, "body": "提交成果"}).want(t, 200, "")
	var n int
	if err = conn.QueryRow(context.Background(), `SELECT count(*) FROM todo_notices WHERE todo_id=$1 AND reminder AND delivered_at IS NULL AND NOT cancelled`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("review did not stop reminders")
	}
}
