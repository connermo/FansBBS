package api_test

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestTodoRepliesPreserveWorkflowAndReminders(t *testing.T) {
	s, _ := newSite(t)
	other := s.anon.as(register(t, s.anon, "reply_outsider"))
	task := s.admin.do("POST", fmt.Sprintf("/api/v1/forums/%d/todos", s.kernel), map[string]any{"title": "跟踪社区建设", "assignee": "user", "due_at": time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339)}).want(t, 201, "").body["todo"].(map[string]any)
	id := int64(task["id"].(float64))
	path := fmt.Sprintf("/api/v1/todos/%d", id)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	reminders := func() []int64 {
		t.Helper()
		var ids []int64
		if err := conn.QueryRow(ctx, `SELECT COALESCE(array_agg(id ORDER BY id),'{}') FROM todo_notices WHERE todo_id=$1 AND reminder AND NOT cancelled`, id).Scan(&ids); err != nil {
			t.Fatal(err)
		}
		return ids
	}
	before := reminders()
	if len(before) == 0 {
		t.Fatal("missing initial reminders")
	}
	other.do("POST", path+"/actions", map[string]any{"action": "comment", "version": 1, "body": "越权回复"}).want(t, 404, "")
	s.user.do("POST", path+"/actions", map[string]any{"action": "comment", "version": 1, "body": "  "}).want(t, 422, "validation_failed")
	result := s.user.do("POST", path+"/actions", map[string]any{"action": "comment", "version": 1, "body": "已整理 **计划**，请补充意见。"}).want(t, 200, "").body
	updated := result["todo"].(map[string]any)
	if updated["status"] != "pending" || updated["accepted"] != false || updated["version"] != float64(2) {
		t.Fatal("reply changed workflow", updated)
	}
	if !reflect.DeepEqual(before, reminders()) {
		t.Fatal("reply rescheduled deadline reminders")
	}
	records := result["activities"].([]any)
	reply := records[len(records)-1].(map[string]any)
	if reply["action"] != "comment" || reply["body"] != "已整理 **计划**，请补充意见。" || reply["actor_username"] != "user" {
		t.Fatal(reply)
	}
	var notices int
	if err = conn.QueryRow(ctx, `SELECT count(*) FROM todo_notices WHERE todo_id=$1 AND NOT reminder AND body LIKE '%任务有新回复%'`, id).Scan(&notices); err != nil || notices != 1 {
		t.Fatal("missing creator notification", notices, err)
	}
	s.admin.do("POST", path+"/actions", map[string]any{"action": "comment", "version": 1, "body": "过期回复"}).want(t, 409, "todo_conflict")
	s.admin.do("POST", path+"/actions", map[string]any{"action": "comment", "version": 2, "body": "待补充参考资料"}).want(t, 200, "")
	s.admin.do("POST", path+"/actions", map[string]any{"action": "cancel", "version": 3, "body": "暂不处理"}).want(t, 200, "")
	result = s.user.do("POST", path+"/actions", map[string]any{"action": "comment", "version": 4, "body": "补充后续记录"}).want(t, 200, "").body
	if got := result["todo"].(map[string]any)["status"]; got != "cancelled" {
		t.Fatal("reply reopened cancelled task", got)
	}
	if len(reminders()) != 0 {
		t.Fatal("reply restarted stopped reminders")
	}
}
