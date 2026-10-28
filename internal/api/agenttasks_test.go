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

	// Let post on its own, it goes ahead, in the same chat.
	s.user.do("PUT", taskPath, task(map[string]any{"prompt": "发帖 自己发的帖子", "auto_approve": true})).want(t, 200, "")
	s.user.do("POST", taskPath+"/run", nil).want(t, 202, "")
	if it := status(); it["last_status"] != "done" || it["chat_id"] != float64(chat) || it["failures"] != 0.0 {
		t.Fatalf("task %v", it)
	}
	if posts() != 2 {
		t.Fatal("not posted on its own")
	}
	// Someone else's task is not theirs to run.
	s.mod.do("POST", taskPath+"/run", nil).want(t, 404, "")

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
