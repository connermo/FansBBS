package api_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

// An agent's scheduled task runs in a chat of its own, as its owner, and
// waits for them to confirm what it does unless it may post on its own.
func TestAgentTasks(t *testing.T) {
	s := newAgentSite(t)
	id := s.agent(t, s.user, map[string]any{"name": "写手", "tools": []string{"read", "write"}})
	tasks := fmt.Sprintf("/api/v1/agents/%d/tasks", id)
	task := func(body map[string]any) map[string]any {
		out := map[string]any{"name": "每日发帖", "prompt": "发帖 定时任务的帖子", "schedule": "daily", "hour": 8}
		for k, v := range body {
			out[k] = v
		}
		return out
	}

	// Checked as given, and only by the owner.
	s.user.do("POST", tasks, task(map[string]any{"schedule": "weekly"})).want(t, 422, "")
	s.user.do("POST", tasks, task(map[string]any{"schedule": "interval"})).want(t, 422, "")
	s.mod.do("POST", tasks, task(nil)).want(t, 404, "")
	made := s.user.do("POST", tasks, task(nil)).want(t, 201, "")
	next, err := time.Parse(time.RFC3339, made.body["next_run_at"].(string))
	if err != nil || !next.After(time.Now()) || next.After(time.Now().Add(25*time.Hour)) {
		t.Fatalf("next run %v", made.body["next_run_at"])
	}
	if next.In(time.FixedZone("CST", 8*3600)).Hour() != 8 {
		t.Fatalf("not at 8 in China: %v", next)
	}
	s.mod.do("GET", tasks, nil).want(t, 404, "")
	// Its runs a day add up to a limit: one every hour is too many with it.
	s.user.do("POST", tasks, task(map[string]any{"schedule": "interval", "interval_hours": 1})).want(t, 422, "task_runs_limit")
	list := s.user.do("GET", tasks, nil).want(t, 200, "")
	if limits := list.body["limits"].(map[string]any); limits["used_tasks"] != 1.0 || limits["used_runs"] != 1.0 {
		t.Fatalf("limits %v", limits)
	}

	taskPath := fmt.Sprintf("/api/v1/agent-tasks/%d", made.id())
	status := func() map[string]any {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			items := s.user.do("GET", tasks, nil).want(t, 200, "").items()
			if it := items[0].(map[string]any); it["last_status"] != "" && it["running"] == false {
				return it
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the run did not end")
		return nil
	}
	posts := func() int { return len(s.anon.do("GET", "/api/v1/posts", nil).want(t, 200, "").items()) }

	// Run by hand, it waits for the owner to confirm the post.
	run := s.user.do("POST", taskPath+"/run", nil).want(t, 202, "")
	chat := int64(run.body["chat_id"].(float64))
	if it := status(); it["last_status"] != "awaiting" || it["chat_id"] != float64(chat) {
		t.Fatalf("task %v", it)
	}
	if posts() != 0 {
		t.Fatal("posted without confirming")
	}
	if c := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d", chat), nil).want(t, 200, ""); c.body["title"] != "⏰ 每日发帖" {
		t.Fatalf("chat %v", c.body)
	}
	if n := s.user.do("GET", "/api/v1/me/unread", nil).want(t, 200, "").body["agents"]; n != 1.0 {
		t.Fatalf("awaiting chats = %v", n)
	}
	reqs := s.fake.Requests()
	if sys := reqs[len(reqs)-1].Messages[0].Content; !strings.Contains(sys, "定时任务「每日发帖」") || !strings.Contains(sys, "不在场") {
		t.Fatalf("not told it is a task: %q", sys)
	}
	msgs := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 200, "").items()
	var waiting map[string]any
	for _, m := range msgs {
		if m := m.(map[string]any); m["status"] == "awaiting" {
			waiting = m
		}
	}
	if waiting == nil {
		t.Fatalf("nothing waits: %v", msgs)
	}
	s.user.stream(fmt.Sprintf("/api/v1/agent-chats/%d/approve", chat), map[string]any{"message_id": waiting["id"]})
	if posts() != 1 {
		t.Fatal("not posted once confirmed")
	}
	// Confirmed, the run is done.
	if it := s.user.do("GET", tasks, nil).want(t, 200, "").items()[0].(map[string]any); it["last_status"] != "done" {
		t.Fatalf("after confirming: %v", it["last_status"])
	}

	// Let post on its own, it goes ahead, in the same chat.
	requestStart := len(s.fake.Requests())
	s.user.do("PUT", taskPath, task(map[string]any{"prompt": "发帖 自己发的帖子", "auto_approve": true})).want(t, 200, "")
	s.user.do("POST", taskPath+"/run", nil).want(t, 202, "")
	if it := status(); it["last_status"] != "done" || it["chat_id"] != float64(chat) || it["failures"] != 0.0 {
		t.Fatalf("task %v", it)
	}
	if posts() != 2 {
		t.Fatal("not posted on its own")
	}
	for _, state := range []map[string]any{
		s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d", id), nil).want(t, 200, "").body,
		listedAgentChat(t, s.user, id, chat),
	} {
		if state["unread"] != false {
			t.Fatal("task chat should not show an unread message")
		}
	}
	// Every model call in the new run sees only this run, including its tool loop.
	requests := s.fake.Requests()[requestStart:]
	if len(requests) < 2 {
		t.Fatalf("expected a tool loop, got %d requests", len(requests))
	}
	for _, req := range requests {
		found := false
		for _, message := range req.Messages {
			if strings.Contains(message.Content, "定时任务的帖子") {
				t.Fatalf("previous task run leaked into new context: %+v", req.Messages)
			}
			if message.Role == "user" && message.Content == "发帖 自己发的帖子" {
				found = true
			}
		}
		if !found {
			t.Fatalf("current task prompt missing: %+v", req.Messages)
		}
	}
	// Historical runs remain visible to the owner.
	transcript := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 200, "").items()
	if !strings.Contains(fmt.Sprint(transcript), "定时任务的帖子") {
		t.Fatal("previous run disappeared from transcript")
	}
	// Someone else's task is not theirs to run.
	s.mod.do("POST", taskPath+"/run", nil).want(t, 404, "")
	// Its runs are in the agent's log.
	logged := fmt.Sprint(s.user.do("GET", fmt.Sprintf("/api/v1/agents/%d/logs?kind=task", id), nil).want(t, 200, "").items())
	if !strings.Contains(logged, "定时任务「每日发帖」手动运行：等你确认") || !strings.Contains(logged, "手动运行：完成") {
		t.Fatalf("task log %v", logged)
	}

	s.user.do("DELETE", taskPath, nil).want(t, 204, "")
	if items := s.user.do("GET", tasks, nil).want(t, 200, "").items(); len(items) != 0 {
		t.Fatalf("still listed: %v", items)
	}
	// Its chat stays.
	s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d", chat), nil).want(t, 200, "")
}

// Tasks run when they come due, and one due long ago is skipped till its
// next time.
func TestAgentTaskSchedule(t *testing.T) {
	s := newAgentSiteWith(t, api.Config{AgentTaskEvery: 50 * time.Millisecond})
	id := s.agent(t, s.user, map[string]any{"name": "写手", "tools": []string{"read", "write"}})
	tasks := fmt.Sprintf("/api/v1/agents/%d/tasks", id)
	made := s.user.do("POST", tasks, map[string]any{"name": "汇总", "prompt": "你好", "schedule": "daily", "hour": 8}).want(t, 201, "")
	until := func(status string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			it := s.user.do("GET", tasks, nil).want(t, 200, "").items()[0].(map[string]any)
			if it["last_status"] == status && it["running"] == false {
				return it
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("never %s", status)
		return nil
	}
	ctx := context.Background()
	if err := s.st.ScheduleAgentTask(ctx, made.id(), time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	it := until("done")
	if next, _ := time.Parse(time.RFC3339, it["next_run_at"].(string)); !next.After(time.Now()) || it["last_run_at"] == nil {
		t.Fatalf("after a run: %v", it)
	}
	if err := s.st.ScheduleAgentTask(ctx, made.id(), time.Now().Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	until("missed")
}

// An agent manages its own tasks in its owner's chats, each change once
// they confirm it; others talking to it, and its tasks' runs, have none of
// it.
func TestAgentTaskTools(t *testing.T) {
	s := newAgentSite(t)
	chat := s.chatWith(t, s.user, s.user, "read", "write")
	waiting, _ := chat.call("create_task", map[string]any{"name": "周一新闻", "prompt": "发帖 本周新闻", "schedule": "weekly", "weekdays": []int{1}, "hour": 8})
	reqs := s.fake.Requests()
	if sys := reqs[len(reqs)-1].Messages[0].Content; !strings.Contains(sys, "create_task") {
		t.Fatalf("not told it may have tasks: %q", sys)
	}
	id := s.user.do("GET", "/api/v1/agents", nil).want(t, 200, "").items()[0].(map[string]any)["id"].(float64)
	tasks := fmt.Sprintf("/api/v1/agents/%d/tasks", int64(id))
	if n := len(s.user.do("GET", tasks, nil).want(t, 200, "").items()); n != 0 {
		t.Fatal("made before confirming")
	}
	if res := chat.confirm(waiting); !strings.Contains(res, "每周一 08:00") {
		t.Fatalf("create gave %s", res)
	}
	items := s.user.do("GET", tasks, nil).want(t, 200, "").items()
	if len(items) != 1 || items[0].(map[string]any)["name"] != "周一新闻" {
		t.Fatalf("tasks %v", items)
	}
	task := int64(items[0].(map[string]any)["id"].(float64))
	// Listing needs no confirming; a change takes every field.
	if _, res := chat.call("list_tasks", nil); !strings.Contains(res, "周一新闻") || !strings.Contains(res, "limits") {
		t.Fatalf("list gave %s", res)
	}
	waiting, _ = chat.call("update_task", map[string]any{"id": task, "name": "周五新闻", "prompt": "发帖 本周新闻", "schedule": "weekly", "weekdays": []int{5}, "hour": 18})
	if res := chat.confirm(waiting); !strings.Contains(res, "每周五 18:00") {
		t.Fatalf("update gave %s", res)
	}
	// Another agent's task is not its.
	other := s.chatWith(t, s.user, s.user, "read")
	waiting, _ = other.call("delete_task", map[string]any{"id": task})
	if res := other.confirm(waiting); !strings.Contains(res, "no such task") {
		t.Fatalf("deleted another's: %s", res)
	}

	// A run of the task cannot make more.
	s.user.do("POST", fmt.Sprintf("/api/v1/agent-tasks/%d/run", task), nil).want(t, 202, "")
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		it := s.user.do("GET", tasks, nil).want(t, 200, "").items()[0].(map[string]any)
		if it["last_status"] != "" && it["running"] == false {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if chat.offered(s, "create_task") {
		t.Fatal("a task's run may make tasks")
	}

	// Someone else talking to it has none of them.
	public := s.chatWith(t, s.mod, s.user, "read")
	public.call("list_tasks", nil)
	if public.offered(s, "list_tasks") {
		t.Fatal("offered to someone else")
	}

	waiting, _ = chat.call("delete_task", map[string]any{"id": task})
	chat.confirm(waiting)
	if n := len(s.user.do("GET", tasks, nil).want(t, 200, "").items()); n != 0 {
		t.Fatal("not deleted")
	}
}
