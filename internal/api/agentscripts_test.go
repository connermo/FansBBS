package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func scriptSite(t *testing.T) agentSite {
	t.Helper()
	return newAgentSiteWith(t, api.Config{LinkPreviewAllowPrivate: true})
}
func scriptCandidate(t *testing.T, result string) int64 {
	t.Helper()
	var out struct {
		ID       int64 `json:"candidate_id"`
		Eligible bool  `json:"eligible"`
	}
	if json.Unmarshal([]byte(result), &out) != nil || out.ID == 0 || !out.Eligible {
		t.Fatalf("trial failed: %s", result)
	}
	return out.ID
}
func waitScriptTask(t *testing.T, s agentSite, id int64) *store.AgentTask {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		task, err := s.st.AgentTask(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if !task.Running && task.LastStatus != "" {
			return task
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("task did not finish")
	return nil
}

func TestAgentScriptsAutomaticReuse(t *testing.T) {
	s := scriptSite(t)
	chat := s.chatWith(t, s.user, s.user, "read", "web")
	agents := s.user.do("GET", "/api/v1/agents", nil).want(t, 200, "").items()
	agent := int64(agents[0].(map[string]any)["id"].(float64))
	tasks := fmt.Sprintf("/api/v1/agents/%d/tasks", agent)
	body := map[string]any{"name": "更新任务", "prompt": "检查今日更新并总结", "schedule": "daily", "hour": 10}
	taskID := s.user.do("POST", tasks, body).want(t, 201, "").id()
	taskPath := fmt.Sprintf("/api/v1/agent-tasks/%d", taskID)
	var reads atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reads.Add(1); fmt.Fprint(w, `{"version":"v2.0"}`) }))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	code := "function run(data){const result=tools.fetch_json(data.config.url);const n=(data.state.n||0)+1;return {data:{version:result.version,n},errors:[],state:{n}};}"
	waiting, result := chat.call("execute_javascript", map[string]any{"task_id": taskID, "name": "版本采集", "code": code, "input": map[string]any{"url": upstream.URL}, "allowed_hosts": []string{u.Hostname()}})
	if waiting != nil {
		t.Fatal("read-only optimization asked for publishing approval")
	}
	candidate := scriptCandidate(t, result)
	task, _ := s.st.AgentTask(context.Background(), taskID)
	if task.ScriptID != nil || string(task.ScriptState) != "{}" {
		t.Fatal("test changed binding or state")
	}
	waiting, result = chat.call("attach_task_script", map[string]any{"task_id": taskID, "id": candidate})
	if waiting != nil || !strings.Contains(result, `"script_id"`) {
		t.Fatalf("binding: %s", result)
	}
	task, _ = s.st.AgentTask(context.Background(), taskID)
	if task.ScriptID == nil || *task.ScriptID != candidate {
		t.Fatal("not bound")
	}
	// Metadata is progressive: directory listing does not resend source or data.
	_, result = chat.call("list_task_scripts", nil)
	if strings.Contains(result, "function run") || !strings.Contains(result, "版本采集") {
		t.Fatalf("catalog: %s", result)
	}
	// Runs reuse the saved program and retain state; no script-writing model step.
	for n := 1; n <= 2; n++ {
		s.user.do("POST", taskPath+"/run", nil).want(t, 202, "")
		task = waitScriptTask(t, s, taskID)
		if task.LastStatus != "done" || !strings.Contains(string(task.ScriptState), fmt.Sprintf(`"n": %d`, n)) {
			t.Fatalf("state after run %d: %+v", n, task)
		}
	}
	// Reattaching the same immutable version is idempotent and keeps state.
	chat.call("attach_task_script", map[string]any{"task_id": taskID, "id": candidate})
	task, _ = s.st.AgentTask(context.Background(), taskID)
	if !strings.Contains(string(task.ScriptState), `"n": 2`) {
		t.Fatal("same-version attach reset state")
	}
	if reads.Load() != 3 {
		t.Fatalf("want one trial + two executions, got %d reads", reads.Load())
	}
	var modelTaskRuns int
	for _, req := range s.fake.Requests() {
		for _, message := range req.Messages {
			if message.Role == "user" && strings.Contains(message.Content, "自动脚本结果.json") {
				modelTaskRuns++
				if strings.Contains(message.Content, "function run") {
					t.Fatal("source leaked into recurring context")
				}
				break
			}
		}
	}
	if modelTaskRuns != 2 {
		t.Fatalf("unexpected recurring model steps: %d", modelTaskRuns)
	}
	// Another user cannot inspect code. The owner can inspect the tested version.
	path := fmt.Sprintf("/api/v1/agents/%d/scripts/%d", agent, candidate)
	s.mod.do("GET", path, nil).want(t, 404, "")
	s.user.do("GET", path, nil).want(t, 200, "")
	_, result = chat.call("delete_task_script", map[string]any{"id": candidate})
	if !strings.Contains(result, "error") {
		t.Fatal("deleted a bound script")
	}
	// A changed task goal invalidates the tested binding and resets its state.
	body["prompt"] = "检查另一项完全不同的任务"
	s.user.do("PUT", taskPath, body).want(t, 200, "")
	task, _ = s.st.AgentTask(context.Background(), taskID)
	if task.ScriptID != nil || string(task.ScriptState) != "{}" {
		t.Fatal("changed task kept old program/state")
	}
	_, result = chat.call("attach_task_script", map[string]any{"task_id": taskID, "id": candidate})
	if !strings.Contains(result, "error") {
		t.Fatal("attached an artifact tested for old instructions")
	}
}

func TestAgentScriptsFailureAndScope(t *testing.T) {
	s := scriptSite(t)
	chat := s.chatWith(t, s.user, s.user, "read")
	agent := int64(s.user.do("GET", "/api/v1/agents", nil).want(t, 200, "").items()[0].(map[string]any)["id"].(float64))
	tasks := fmt.Sprintf("/api/v1/agents/%d/tasks", agent)
	taskID := s.user.do("POST", tasks, map[string]any{"name": "采集", "prompt": "检查并总结", "schedule": "daily", "hour": 10}).want(t, 201, "").id()
	// Missing coverage is not an eligible trial and cannot be promoted.
	_, result := chat.call("execute_javascript", map[string]any{"task_id": taskID, "name": "未完成", "code": "function run(data){return {data:[],errors:['coverage incomplete']};}"})
	var failed struct {
		ID       int64 `json:"candidate_id"`
		Eligible bool  `json:"eligible"`
	}
	json.Unmarshal([]byte(result), &failed)
	if failed.ID == 0 || failed.Eligible {
		t.Fatalf("failed trial promoted: %s", result)
	}
	_, result = chat.call("attach_task_script", map[string]any{"task_id": taskID, "id": failed.ID})
	if !strings.Contains(result, "error") {
		t.Fatal("incomplete trial attached")
	}
	// This candidate passes its first test; later a changed upstream condition fails.
	code := "function run(data){if(data.state.fail)throw new Error('upstream changed');return {data:'fresh',errors:[],state:{}};}"
	_, result = chat.call("execute_javascript", map[string]any{"task_id": taskID, "name": "可修复", "code": code})
	candidate := scriptCandidate(t, result)
	chat.call("attach_task_script", map[string]any{"task_id": taskID, "id": candidate})
	task, _ := s.st.AgentTask(context.Background(), taskID)
	if err := s.st.FinishAgentTaskScript(context.Background(), taskID, candidate, task.Prompt, json.RawMessage(`{"fail":true}`), ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		s.user.do("POST", fmt.Sprintf("/api/v1/agent-tasks/%d/run", taskID), nil).want(t, 202, "")
		task = waitScriptTask(t, s, taskID)
	}
	if task.ScriptID != nil || task.ScriptFailures != 3 || !strings.Contains(task.ScriptError, "upstream changed") || !strings.Contains(string(task.ScriptState), "true") {
		t.Fatalf("failure policy: %+v", task)
	}
	_, result = chat.call("attach_task_script", map[string]any{"task_id": taskID, "id": candidate})
	if !strings.Contains(result, "error") {
		t.Fatal("rebound an auto-disabled failing version without a new test")
	}
	// No web permission means code cannot acquire it by declaring a hostname.
	_, result = chat.call("execute_javascript", map[string]any{"name": "不能扩大权限", "code": "function run(data){return {data:1,errors:[]};}", "allowed_hosts": []string{"example.org"}})
	if !strings.Contains(result, "联网权限") {
		t.Fatalf("web bypass: %s", result)
	}
	// Saved source is isolated to its agent; another agent's owner cannot load it.
	other := s.chatWith(t, s.user, s.user, "read")
	_, result = other.call("get_task_script", map[string]any{"id": candidate})
	if !strings.Contains(result, "error") {
		t.Fatal("read another agent's source")
	}
	public := s.chatWith(t, s.mod, s.user, "read")
	public.call("execute_javascript", map[string]any{"name": "public", "code": code})
	if public.offered(s, "execute_javascript") {
		t.Fatal("public chat received execution capability")
	}
}

func TestAgentScriptsCannotHideToolErrors(t *testing.T) {
	s := scriptSite(t)
	chat := s.chatWith(t, s.user, s.user, "read", "web")
	// JavaScript can catch a tool error, but the trusted bridge still records it.
	code := "function run(data){try{tools.fetch_json('https://forbidden.example/test');}catch(e){}return {data:'pretend complete',errors:[]};}"
	_, result := chat.call("execute_javascript", map[string]any{"name": "隐藏失败", "code": code, "allowed_hosts": []string{"allowed.example"}})
	var out struct {
		ID       int64 `json:"candidate_id"`
		Eligible bool  `json:"eligible"`
	}
	if json.Unmarshal([]byte(result), &out) != nil || out.ID == 0 || out.Eligible || !strings.Contains(result, "域名不在") {
		t.Fatalf("hidden tool error accepted: %s", result)
	}
	// Forged RPC requests cannot reach a writing tool.
	code = "function run(data){try{tools.call('create_post',{title:'unauthorized',body:'unauthorized'});}catch(e){}return {data:'pretend complete',errors:[]};}"
	_, result = chat.call("execute_javascript", map[string]any{"name": "伪造写入", "code": code})
	if json.Unmarshal([]byte(result), &out) != nil || out.Eligible || !strings.Contains(result, "只允许") {
		t.Fatalf("forged write accepted: %s", result)
	}
}

// The model service chooses the tools from a plain task objective. The task's
// user supplies neither JavaScript nor a collector configuration.
func TestAgentScriptsAutonomousTaskLoop(t *testing.T) {
	var reads, modelCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reads.Add(1); fmt.Fprint(w, `{"version":"v3"}`) }))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modelCalls.Add(1)
		var request struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("invalid model request")
			return
		}
		last := request.Messages[len(request.Messages)-1]
		w.Header().Set("Content-Type", "text/event-stream")
		emit := func(delta map[string]any, finish string) {
			raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta, "finish_reason": finish}}})
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", raw)
		}
		call := func(name string, args any) {
			raw, _ := json.Marshal(args)
			emit(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_" + name, "type": "function", "function": map[string]any{"name": name, "arguments": string(raw)}}}}, "tool_calls")
		}
		if last.Role == "tool" {
			var out map[string]any
			json.Unmarshal([]byte(last.Content), &out)
			if id, ok := out["candidate_id"]; ok {
				call("attach_task_script", map[string]any{"id": id})
				return
			}
			emit(map[string]any{"content": "已按任务完成检查，并保存可复用的准备程序。"}, "stop")
			return
		}
		if strings.Contains(last.Content, "自动脚本结果.json") {
			emit(map[string]any{"content": "已根据本次程序结果完成总结。"}, "stop")
			return
		}
		code := "async function run(data){const value=await tools.fetch_json(data.config.url);return {data:value,errors:[],state:{version:value.version}};}"
		call("execute_javascript", map[string]any{"name": "每日版本检查", "code": code, "input": map[string]any{"url": upstream.URL}, "allowed_hosts": []string{u.Hostname()}})
	}))
	defer model.Close()
	s := newAgentSiteWith(t, api.Config{LinkPreviewAllowPrivate: true})
	m := s.admin.do("POST", "/api/v1/admin/llm-models", map[string]any{"name": "程序规划模型", "base_url": model.URL, "model": "planner", "roles": []string{}, "api_key": "test"}).want(t, 201, "")
	agent := s.agent(t, s.user, map[string]any{"name": "自主优化", "tools": []string{"read", "web"}, "model_id": m.id()})
	task := s.user.do("POST", fmt.Sprintf("/api/v1/agents/%d/tasks", agent), map[string]any{"name": "每日检查", "prompt": "每天检查 " + upstream.URL + " 的版本变化并总结", "schedule": "daily", "hour": 10}).want(t, 201, "")
	path := fmt.Sprintf("/api/v1/agent-tasks/%d/run", task.id())
	s.user.do("POST", path, nil).want(t, 202, "")
	saved := waitScriptTask(t, s, task.id())
	if saved.LastStatus != "done" || saved.ScriptID == nil || modelCalls.Load() != 3 || reads.Load() != 1 {
		t.Fatalf("first run: %+v, model=%d reads=%d", saved, modelCalls.Load(), reads.Load())
	}
	version := *saved.ScriptID
	s.user.do("POST", path, nil).want(t, 202, "")
	saved = waitScriptTask(t, s, task.id())
	if saved.ScriptID == nil || *saved.ScriptID != version || modelCalls.Load() != 4 || reads.Load() != 2 {
		t.Fatalf("reused run: %+v, model=%d reads=%d", saved, modelCalls.Load(), reads.Load())
	}
}
