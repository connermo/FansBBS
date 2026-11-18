package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
)

func TestAgentTaskGitHubCollection(t *testing.T) {
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if strings.HasSuffix(r.URL.Path, "/releases") {
			json.NewEncoder(w).Encode([]map[string]any{{"tag_name": "v2.0.0", "published_at": time.Now().Add(-time.Hour), "body": "Important security fix", "html_url": "https://github.com/a/b/releases/v2.0.0"}})
		} else {
			w.Write([]byte(`{"private":false,"full_name":"a/b","stargazers_count":4000,"html_url":"https://github.com/a/b"}`))
		}
	}))
	defer upstream.Close()
	s := newAgentSiteWith(t, api.Config{GitHubAPIURL: upstream.URL, LinkPreviewAllowPrivate: true})
	agent := s.agent(t, s.user, map[string]any{"name": "更新助手", "tools": []string{"read", "web"}})
	// Web permission is global as well as per-agent.
	s.admin.do("PUT", "/api/v1/admin/settings/agent_web_enabled", map[string]any{"value": "true"}).want(t, 200, "")
	path := fmt.Sprintf("/api/v1/agents/%d/tasks", agent)
	body := map[string]any{"name": "更新", "prompt": "总结本次项目更新", "schedule": "daily", "hour": 10, "github_updates": map[string]any{"repositories": []string{"a/b"}, "days": 3}}
	made := s.user.do("POST", path, body).want(t, 201, "")
	id := made.id()
	taskPath := fmt.Sprintf("/api/v1/agent-tasks/%d", id)
	// A schedule-only edit must not silently remove the pre-collection plan.
	delete(body, "github_updates")
	updated := s.user.do("PUT", taskPath, body).want(t, 200, "")
	if updated.body["github_updates"] == nil {
		t.Fatal("collector lost on update")
	}
	baseline := githubupdates.Repository{FullName: "a/b", Stars: new(int)}
	*baseline.Stars = 1000
	if err := s.st.SaveAgentTaskGitHubSnapshot(context.Background(), id, "a/b", time.Now().Add(-7*24*time.Hour), baseline); err != nil {
		t.Fatal(err)
	}
	run := s.user.do("POST", taskPath+"/run", nil).want(t, 202, "")
	chat := int64(run.body["chat_id"].(float64))
	deadline := time.Now().Add(10 * time.Second)
	done := false
	for time.Now().Before(deadline) {
		task, err := s.st.AgentTask(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if task.LastStatus != "" && !task.Running {
			if task.LastStatus != "done" {
				t.Fatalf("task %+v", task)
			}
			done = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !done {
		t.Fatal("task did not finish")
	}
	if requests.Load() != 2 {
		t.Fatalf("want two program requests, got %d", requests.Load())
	}
	modelRequests := s.fake.Requests()
	if len(modelRequests) != 1 {
		t.Fatalf("collection incurred model calls: %d", len(modelRequests))
	}
	text := modelRequests[0].Messages[1].Content
	if !strings.Contains(text, "GitHub 批量采集结果.json") || !strings.Contains(text, "Important security fix") || !strings.Contains(text, `"weekly_star_growth":3000`) {
		t.Fatalf("report missing from prompt: %s", text)
	}
	messages := s.user.do("GET", fmt.Sprintf("/api/v1/agent-chats/%d/messages", chat), nil).want(t, 200, "").items()
	if !strings.Contains(fmt.Sprint(messages), "GitHub 批量采集结果.json") {
		t.Fatal("collection not saved with run")
	}
	snapshots, err := s.st.AgentTaskGitHubSnapshots(context.Background(), id, time.Now())
	if err != nil || snapshots["a/b"].Stars != 4000 {
		t.Fatalf("snapshots %+v, %v", snapshots, err)
	}
	// Explicit empty repositories disables the collector; invalid names are rejected.
	body["github_updates"] = map[string]any{"repositories": []string{"../secrets"}}
	s.user.do("PUT", taskPath, body).want(t, 422, "")
	body["github_updates"] = map[string]any{"repositories": []string{}}
	disabled := s.user.do("PUT", taskPath, body).want(t, 200, "")
	if disabled.body["github_updates"] != nil {
		t.Fatal("collector not disabled")
	}
}

func TestAgentTaskGitHubPreview(t *testing.T) {
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if strings.HasSuffix(r.URL.Path, "/releases") {
			w.Write([]byte(`[]`))
		} else {
			w.Write([]byte(`{"private":false,"full_name":"a/b","stargazers_count":10}`))
		}
	}))
	defer upstream.Close()
	s := newAgentSiteWith(t, api.Config{GitHubAPIURL: upstream.URL, LinkPreviewAllowPrivate: true})
	chat := s.chatWith(t, s.user, s.user, "read", "web")
	waiting, result := chat.call("preview_github_updates", map[string]any{"repositories": []string{"a/b"}, "days": 3})
	if waiting != nil || !strings.Contains(result, `"full_name":"a/b"`) || requests.Load() != 2 {
		t.Fatalf("preview waiting=%v result=%s requests=%d", waiting, result, requests.Load())
	}
	// A creator can author and save the same plan through the existing task tools.
	waiting, _ = chat.call("create_task", map[string]any{"name": "批量更新", "prompt": "总结项目更新", "schedule": "daily", "hour": 10, "github_updates": map[string]any{"repositories": []string{"a/b"}, "days": 3}})
	if waiting == nil {
		t.Fatal("saving a collection plan did not await confirmation")
	}
	result = chat.confirm(waiting)
	if !strings.Contains(result, `"github_updates"`) || !strings.Contains(result, `"a/b"`) {
		t.Fatalf("plan not saved: %s", result)
	}
	s.admin.do("PUT", "/api/v1/admin/settings/agent_web_enabled", map[string]any{"value": "false"}).want(t, 200, "")
	// Turning off web removes preview capability, not merely the UI control.
	_, _ = chat.call("preview_github_updates", map[string]any{"repositories": []string{"a/b"}})
	if chat.offered(s, "preview_github_updates") || requests.Load() != 2 {
		t.Fatal("preview bypassed web permission")
	}
}
