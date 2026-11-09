package api_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestTodoMultipleAssigneesLifecycle(t *testing.T) {
	s, _ := newSite(t)
	other := s.anon.as(register(t, s.anon, "other"))
	outsider := s.anon.as(register(t, s.anon, "outsider"))
	create := fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel)
	s.admin.do("POST", create, map[string]any{"title": "无负责人", "assignees": []string{}}).want(t, 422, "validation_failed")
	s.admin.do("POST", create, map[string]any{"title": "未知成员", "assignees": []string{"user", "nobody"}}).want(t, 422, "unknown_user")
	s.admin.do("POST", create, map[string]any{"title": "超出上限", "assignees": strings.Fields(strings.Repeat("user ", 21))}).want(t, 422, "validation_failed")
	s.admin.do("POST", create, map[string]any{"title": "歧义", "assignee": "user", "assignees": []string{"other"}}).want(t, 422, "validation_failed")
	task := s.admin.do("POST", create, map[string]any{"title": "共同负责", "assignees": []string{"user", "other", "@user"}}).want(t, 201, "").body["todo"].(map[string]any)
	if len(task["assignees"].([]any)) != 2 {
		t.Fatal("duplicate assignees", task)
	}
	path := fmt.Sprintf("/api/v1/todos/%.0f", task["id"])
	outsider.do("GET", path, nil).want(t, 404, "not_found")
	other.do("GET", path, nil).want(t, 200, "")
	if len(other.do("GET", "/api/v1/me/todos", nil).want(t, 200, "").items()) != 1 {
		t.Fatal("second assignee's inbox is empty")
	}
	if len(s.admin.do("GET", "/api/v1/me/todos", nil).want(t, 200, "").items()) != 0 {
		t.Fatal("moderator's personal list includes others' assignments")
	}
	if len(s.user.do("GET", fmt.Sprintf("/api/v1/me/todos?forum_id=%d&q=@other", s.kernel), nil).want(t, 200, "").items()) != 1 {
		t.Fatal("cannot search second assignee")
	}
	first := s.user.do("POST", path+"/actions", map[string]any{"action": "accept", "version": 1}).want(t, 200, "").body["todo"].(map[string]any)
	members := first["assignees"].([]any)
	if members[0].(map[string]any)["accepted"] != true || members[1].(map[string]any)["accepted"] != false {
		t.Fatal("acceptance was shared across members", members)
	}
	other.do("POST", path+"/actions", map[string]any{"action": "accept", "version": 1}).want(t, 409, "todo_conflict")
	other.do("POST", path+"/actions", map[string]any{"action": "accept", "version": 2}).want(t, 200, "")
	other.do("POST", path+"/actions", map[string]any{"action": "accept", "version": 3}).want(t, 409, "todo_conflict")
	other.do("POST", path+"/actions", map[string]any{"action": "submit", "version": 3, "body": "共同完成的成果"}).want(t, 200, "")
	s.admin.do("POST", path+"/actions", map[string]any{"action": "approve", "version": 4}).want(t, 200, "")
	for _, c := range []client{s.user, other} {
		if c.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)["status"] != "done" {
			t.Fatal("completion is not shared")
		}
	}
}

func TestTodoMultipleAgentsAndReassignment(t *testing.T) {
	s := newAgentSite(t)
	other := s.anon.as(register(t, s.anon, "other"))
	third := s.anon.as(register(t, s.anon, "third"))
	for _, c := range []client{s.user, other} {
		aid := s.agent(t, c, map[string]any{"name": "接单助手"})
		c.do("PUT", "/api/v1/me/todo-settings", map[string]any{"auto_accept": true, "agent_id": aid}).want(t, 200, "")
	}
	task := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "各自接管", "assignees": []string{"user", "other"}, "due_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}).want(t, 201, "").body["todo"].(map[string]any)
	id := int64(task["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	drain := func() {
		t.Helper()
		for i := 0; i < 60; i++ {
			ok, err := s.st.DeliverTodoNotice(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				return
			}
		}
		t.Fatal("delivery did not drain")
	}
	drain()
	a := s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	b := other.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	if a["chat_id"] == nil || b["chat_id"] == nil || a["chat_id"] == b["chat_id"] {
		t.Fatal("agents share a private task conversation", a, b)
	}
	if a["version"] != float64(3) {
		t.Fatal("both agents should accept independently", a)
	}
	admin := s.admin.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	if admin["chat_id"] != nil || admin["agent_id"] != nil {
		t.Fatal("private agent binding exposed to moderator")
	}
	for _, member := range a["assignees"].([]any) {
		if member.(map[string]any)["chat_id"] != nil {
			t.Fatal("member's private chat exposed")
		}
		if member.(map[string]any)["accepted"] != true {
			t.Fatal("agent did not accept")
		}
	}
	other.do("GET", fmt.Sprintf("/api/v1/agent-chats/%.0f/messages", a["chat_id"]), nil).want(t, 404, "not_found")
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(context.Background(), `UPDATE todo_notices SET deliver_at=now() WHERE id IN(SELECT min(id) FROM todo_notices WHERE todo_id=$1 AND reminder AND NOT cancelled GROUP BY user_id)`, id); err != nil {
		t.Fatal(err)
	}
	drain()
	for _, c := range []client{s.user, other} {
		got := c.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
		if got["version"] != a["version"] {
			t.Fatal("reminder invalidated an editor")
		}
		if n := len(c.do("GET", fmt.Sprintf("/api/v1/agent-chats/%.0f/messages", got["chat_id"]), nil).want(t, 200, "").items()); n != 2 {
			t.Fatalf("expected own receipt and reminder, got %d", n)
		}
	}
	changed := s.admin.do("PUT", path, map[string]any{"title": "保留接单进度", "assignees": []string{"third", "user"}, "version": a["version"], "due_at": time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)}).want(t, 200, "").body["todo"].(map[string]any)
	if changed["status"] != "active" {
		t.Fatal("adding a member reset existing progress")
	}
	retained := s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	if retained["chat_id"] != a["chat_id"] || retained["assignees"].([]any)[1].(map[string]any)["accepted"] != true {
		t.Fatal("retained member lost agent or acceptance")
	}
	other.do("GET", path, nil).want(t, 404, "not_found")
	other.do("POST", path+"/actions", map[string]any{"action": "submit", "version": changed["version"], "body": "已移除"}).want(t, 404, "not_found")
	var pending int
	if err = conn.QueryRow(context.Background(), `SELECT count(*) FROM todo_notices n JOIN users u ON u.id=n.user_id WHERE n.todo_id=$1 AND u.username='other' AND n.delivered_at IS NULL AND NOT n.cancelled`, id).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatal("removed member still receives reminders")
	}
	drain()
	if n := len(third.do("GET", "/api/v1/me/todo-notices", nil).want(t, 200, "").items()); n != 1 {
		t.Fatal("new member did not receive assignment")
	}
	// A newly added member can submit shared work even while another member's
	// agent has already accepted the task.
	version := third.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)["version"]
	third.do("POST", path+"/actions", map[string]any{"action": "submit", "version": version, "body": "共同成果"}).want(t, 200, "")
	if err = conn.QueryRow(context.Background(), `SELECT count(*) FROM todo_notices WHERE todo_id=$1 AND reminder AND delivered_at IS NULL AND NOT cancelled`, id).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatal("submission did not pause every member's reminders")
	}
}

func TestTodoAssigneesMigrationBackfillsLegacy(t *testing.T) {
	s, _ := newSite(t)
	task := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "旧待办", "assignee": "user"}).want(t, 201, "").body["todo"].(map[string]any)
	id := int64(task["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	s.user.do("POST", path+"/actions", map[string]any{"action": "accept", "version": 1}).want(t, 200, "")
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(context.Background(), `DELETE FROM forum_todo_assignees WHERE todo_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../store/migrations/0057_todo_assignees.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(context.Background(), "INSERT INTO"+strings.SplitN(string(raw), "INSERT INTO", 2)[1]); err != nil {
		t.Fatal(err)
	}
	restored := s.user.do("GET", path, nil).want(t, 200, "").body["todo"].(map[string]any)
	members := restored["assignees"].([]any)
	if len(members) != 1 || members[0].(map[string]any)["username"] != "user" || members[0].(map[string]any)["accepted"] != true {
		t.Fatal("legacy assignment lost", restored)
	}
}
