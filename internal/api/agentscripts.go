package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/jsonschema-go/jsonschema"

	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
	"git.cocotask.com/connermo/fansbbs/internal/scriptrunner"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const settingAgentScripts = "agent_scripts_enabled"

type executeJavaScriptIn struct {
	TaskID       int64           `json:"task_id,omitempty" jsonschema:"The task to optimize; omit during its scheduled run. Omit in ordinary chat for a one-off program (cannot then attach it to a task)."`
	Name         string          `json:"name" jsonschema:"Short reusable program name."`
	Description  string          `json:"description,omitempty" jsonschema:"When to reuse this program and what it returns."`
	Code         string          `json:"code" jsonschema:"JavaScript defining function run(data), optionally async. Return {data: ..., errors: [strings], state: optional JSON}. data has config, now (RFC3339 +08:00), timezone, state, task. The global tools object provides fetch_json(url), fetch_text(url), fetch_many(urls, format='json' or 'text'), github_updates(repositories, days=3), web_search(query, topic='general', time_range=''). These are synchronous read-only host helpers; fetch_many batches up to 20 URLs. No Node.js, require, imports, filesystem, process, direct fetch or sockets. JSON, Date, arrays and standard JavaScript are available. Guest memory max 32MiB, tool calls max 40, individual raw HTTP responses max 128KB, output max 128 KiB, state max 32 KiB. Report missing coverage and real errors instead of inferring facts."`
	Input        json.RawMessage `json:"input,omitempty" jsonschema:"Reusable JSON config (max 16KB); passed as data.config. Current task/state/time are supplied by the server."`
	AllowedHosts []string        `json:"allowed_hosts,omitempty" jsonschema:"At most 10 exact public hostnames the program needs. No schemes, paths or wildcards. Network helpers still require the task's original web permission and quota. github_updates requires api.github.com."`
}
type scriptIDIn struct {
	ID int64 `json:"id"`
}
type attachScriptIn struct {
	TaskID int64 `json:"task_id,omitempty"`
	ID     int64 `json:"id" jsonschema:"The eligible candidate id returned by execute_javascript for this exact task."`
}

func scriptDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
func taskScriptHash(t *store.AgentTask) string {
	raw, _ := json.Marshal(t.GitHubUpdates)
	return scriptDigest(t.Prompt + "\n" + string(raw))
}

var scriptHost = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]{0,251}[a-z0-9])?$`)

func normalizeScriptHosts(hosts []string) ([]string, error) {
	if len(hosts) > 10 {
		return nil, fmt.Errorf("脚本最多声明 10 个目标域名")
	}
	out := []string{}
	for _, host := range hosts {
		host = strings.ToLower(strings.TrimSpace(host))
		if !scriptHost.MatchString(host) || strings.Contains(host, "..") {
			return nil, fmt.Errorf("脚本网络目标须为精确域名，不含协议、路径或通配符")
		}
		if !slicesContains(out, host) {
			out = append(out, host)
		}
	}
	return out, nil
}

func addScriptTool[In any](s *Server, name, description string, fn func(context.Context, *agentTurn, In) (any, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	// Allow for JSON-escaped logs and result metadata outside the script output.
	s.agentTools[name] = &agentTool{Name: name, Description: description, Schema: raw, Kinds: []string{"tasks"}, Limit: scriptrunner.MaxOutput + (64 << 10),
		call: func(ctx context.Context, args json.RawMessage) (any, error) {
			t, _ := ctx.Value(turnKey{}).(*agentTurn)
			if t == nil || !t.owner() || t.editor {
				return nil, newError(403, "", "脚本工具仅供创建者或其定时任务使用")
			}
			if (name == "execute_javascript" || name == "attach_task_script") && !s.settingBool(ctx, settingAgentScripts) {
				return nil, newError(403, "", "站点已关闭 Agent 脚本执行")
			}
			var in In
			if json.Unmarshal(args, &in) != nil {
				return nil, newError(400, "", "脚本工具参数无效")
			}
			return fn(ctx, t, in)
		}}
}
func (s *Server) scriptTask(ctx context.Context, t *agentTurn, id int64) (*store.AgentTask, error) {
	if t.task != nil {
		if id != 0 && id != t.task.ID {
			return nil, fmt.Errorf("定时任务不能修改其他任务的脚本")
		}
		return s.store.AgentTask(ctx, t.task.ID)
	}
	if id == 0 {
		return nil, nil
	}
	task, err := s.store.AgentTask(ctx, id)
	if err != nil || task.AgentID != t.agent.ID {
		return nil, fmt.Errorf("找不到这个 Agent 的任务")
	}
	return task, nil
}

func (s *Server) runJavaScript(ctx context.Context, t *agentTurn, code string, config json.RawMessage, hosts []string, task *store.AgentTask) (*scriptrunner.Result, error) {
	if !s.settingBool(ctx, settingAgentScripts) {
		return nil, fmt.Errorf("站点已关闭 Agent 脚本执行")
	}

	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}
	if len(config) > 16<<10 || !json.Valid(config) {
		return nil, fmt.Errorf("脚本配置须为最多 16 KB 的 JSON")
	}
	var err error
	hosts, err = normalizeScriptHosts(hosts)
	if err != nil {
		return nil, err
	}
	if len(hosts) > 0 && (!slicesContains(t.agent.Settings.Tools, "web") || !s.settingBool(ctx, settingAgentWeb)) {
		return nil, fmt.Errorf("脚本联网需要原 Agent 和站点的联网权限")
	}
	input := map[string]any{"config": config, "state": json.RawMessage(`{}`), "now": time.Now().In(agentTaskZone).Format(time.RFC3339), "timezone": "Asia/Shanghai", "task": nil}
	if task != nil {
		input["state"] = task.ScriptState
		input["task"] = map[string]any{"id": task.ID, "name": task.Name, "prompt": task.Prompt, "github_updates": task.GitHubUpdates}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	// Stop/interrupt works during a long program, not only while tokens stream.
	scriptCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(agentStopCheck)
		defer ticker.Stop()
		for {
			select {
			case <-scriptCtx.Done():
				return
			case <-ticker.C:
				if !s.settingBool(scriptCtx, settingAgentScripts) {
					cancel()
					return
				}
				stop, interrupt, _, e := s.store.AgentRunSignals(scriptCtx, t.chat.ID)
				if e == nil && (stop || interrupt) {
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-done }()
	client := scriptrunner.Client{}
	var partial []string
	result, err := client.Run(scriptCtx, scriptrunner.Request{Code: code, Input: raw}, func(ctx context.Context, name string, args json.RawMessage) (any, error) {
		value, err := s.scriptTool(ctx, t, hosts, name, args)
		if items, ok := value.([]map[string]any); ok && name == "fetch_many" {
			for _, item := range items {
				if problem, ok := item["error"].(string); ok && problem != "" {
					partial = append(partial, truncate(fmt.Sprintf("%v：%s", item["url"], problem), 600))
				}
			}
		}
		if report, ok := value.(*githubupdates.Report); ok && name == "github_updates" {
			for _, item := range report.Items {
				for _, problem := range item.Errors {
					partial = append(partial, truncate(item.Requested+"："+problem, 600))
				}
			}
		}
		return value, err
	})
	if err != nil {
		return nil, err
	}
	result.Output.Errors = append(result.Output.Errors, partial...)
	encoded, _ := json.Marshal(result.Output)
	if len(encoded) > scriptrunner.MaxOutput {
		return nil, fmt.Errorf("包含真实采集错误后的结果超过 %d KiB，请缩小范围", scriptrunner.MaxOutput>>10)
	}
	return result, nil
}

func (s *Server) scriptFetch(ctx context.Context, t *agentTurn, hosts []string, link string, text bool) (any, error) {
	if !slicesContains(t.agent.Settings.Tools, "web") || !s.settingBool(ctx, settingAgentWeb) {
		return nil, fmt.Errorf("当前未授权联网")
	}
	allowed := func(raw string) error {
		if _, err := s.links.normalize(raw); err != nil {
			return fmt.Errorf("URL 必须指向允许访问的公网地址")
		}
		u, err := url.Parse(raw)
		if err != nil || !slicesContains(hosts, strings.ToLower(u.Hostname())) {
			return fmt.Errorf("URL 域名不在脚本声明的范围内")
		}
		return nil
	}
	if err := allowed(link); err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, principalKey{}, &principal{Session: store.Session{User: t.user}})
	if err := s.countWeb(ctx); err != nil {
		return nil, err
	}
	client := *s.links.client
	baseRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("重定向过多")
		}
		if err := allowed(req.URL.String()); err != nil {
			return err
		}
		if baseRedirect != nil {
			if err := baseRedirect(req, via); err != nil {
				return err
			}
		}
		return s.countWeb(ctx)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", linkUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("读取失败：超时、连接错误或 URL 不在允许范围")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (128<<10)+1))
	if err != nil || len(raw) > 128<<10 {
		return nil, fmt.Errorf("响应读取失败或超过 128 KB")
	}
	if text {
		if !utf8.Valid(raw) {
			return nil, fmt.Errorf("文本不是有效 UTF-8")
		}
		return string(raw), nil
	}
	var data any
	if json.Unmarshal(raw, &data) != nil {
		return nil, fmt.Errorf("响应不是有效 JSON")
	}
	return data, nil
}
func (s *Server) scriptTool(ctx context.Context, t *agentTurn, hosts []string, name string, args json.RawMessage) (any, error) {
	if !s.settingBool(ctx, settingAgentScripts) {
		return nil, fmt.Errorf("站点已关闭 Agent 脚本执行")
	}
	switch name {
	case "web_search":
		if !slicesContains(t.agent.Settings.Tools, "web") || !s.settingBool(ctx, settingAgentWeb) {
			return nil, fmt.Errorf("当前未授权联网")
		}
		tool := t.tools["web_search"]
		if tool == nil {
			return nil, fmt.Errorf("当前没有可用的搜索工具")
		}
		ctx = context.WithValue(ctx, principalKey{}, &principal{Session: store.Session{User: t.user}})
		return tool.call(ctx, args)
	case "fetch_json", "fetch_text":
		var in struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(args, &in) != nil {
			return nil, fmt.Errorf("无效 URL 参数")
		}
		return s.scriptFetch(ctx, t, hosts, in.URL, name == "fetch_text")
	case "fetch_many":
		var in struct {
			URLs   []string `json:"urls"`
			Format string   `json:"format"`
		}
		if json.Unmarshal(args, &in) != nil || len(in.URLs) < 1 || len(in.URLs) > 20 {
			return nil, fmt.Errorf("每批须有 1–20 个 URL")
		}
		if in.Format != "" && in.Format != "json" && in.Format != "text" {
			return nil, fmt.Errorf("format 只能是 json 或 text")
		}
		items := make([]map[string]any, len(in.URLs))
		var wg sync.WaitGroup
		slots := make(chan struct{}, 4)
		for i, link := range in.URLs {
			wg.Add(1)
			go func(i int, link string) {
				defer wg.Done()
				select {
				case slots <- struct{}{}:
					defer func() { <-slots }()
				case <-ctx.Done():
					items[i] = map[string]any{"url": link, "error": "已取消"}
					return
				}
				value, err := s.scriptFetch(ctx, t, hosts, link, in.Format == "text")
				item := map[string]any{"url": link, "data": value}
				if err != nil {
					item = map[string]any{"url": link, "error": err.Error()}
				}
				items[i] = item
			}(i, link)
		}
		wg.Wait()
		return items, nil
	case "github_updates":
		u, _ := url.Parse(s.links.githubAPI)
		if !slicesContains(hosts, strings.ToLower(u.Hostname())) {
			return nil, fmt.Errorf("github_updates 须声明 api.github.com 域名")
		}
		var cfg githubupdates.Config
		if json.Unmarshal(args, &cfg) != nil {
			return nil, fmt.Errorf("无效仓库参数")
		}
		return s.collectTaskGitHub(ctx, t, &cfg, false)
	default:
		return nil, fmt.Errorf("脚本不能调用此工具；只允许 fetch_json、fetch_text、fetch_many、github_updates、web_search")
	}
}

func (s *Server) registerScriptTools() {
	addScriptTool(s, "execute_javascript", "Write and test a JavaScript program in a lightweight in-process WebAssembly sandbox to batch read-only tools, parse, compare, filter and deduplicate data in ONE model turn. Tools use the caller's original web permission/quota. No files, sockets, subprocesses or credentials. Prefer this for repeated API reads. Returning errors means incomplete data, not success. A successful test returns a candidate id; it does not bind the program or advance task state. At most 3 tests per agent turn.",
		func(ctx context.Context, t *agentTurn, in executeJavaScriptIn) (any, error) {
			if t.scriptExecutions >= 3 {
				return nil, fmt.Errorf("本次最多试跑 3 次脚本，请基于错误修正后在后续运行继续")
			}
			t.scriptExecutions++
			if len(in.Name) == 0 || len([]rune(in.Name)) > 60 || len(in.Description) > 1500 {
				return nil, fmt.Errorf("脚本名称须为 1–60 字，描述最多 1500 字节")
			}
			task, err := s.scriptTask(ctx, t, in.TaskID)
			if err != nil {
				return nil, err
			}
			hosts, err := normalizeScriptHosts(in.AllowedHosts)
			if err != nil {
				return nil, err
			}
			if len(in.Input) == 0 {
				in.Input = json.RawMessage(`{}`)
			}
			result, err := s.runJavaScript(ctx, t, in.Code, in.Input, hosts, task)
			if err != nil {
				return nil, err
			}
			validation, _ := json.Marshal(result)
			candidate := store.AgentScript{AgentID: t.agent.ID, CreatorID: t.user.ID, Name: in.Name, Description: in.Description, Code: in.Code, AllowedHosts: hosts, Input: in.Input,
				SourceHash: scriptDigest(in.Code), Eligible: len(result.Output.Errors) == 0, Validation: validation}
			if task != nil {
				candidate.TaskID = task.ID
				candidate.PromptHash = taskScriptHash(task)
			}
			saved, err := s.store.AddAgentScript(ctx, candidate)
			if err != nil {
				return nil, fmt.Errorf("保存脚本试跑记录失败，或已有 200 个候选版本")
			}
			return map[string]any{"candidate_id": saved.ID, "eligible": saved.Eligible, "result": result, "hint": "检查覆盖率、来源和结果是否符合原任务；只有 errors 为空且结果可靠才 attach_task_script。试跑本身未更新任务或状态。"}, nil
		})
	addScriptTool(s, "attach_task_script", "Reuse a tested read-only preparation program for the SAME scheduled task. Does not change its prompt, schedule, publishing permissions or destinations. Candidate must have no errors and match the task's current instructions. Later runs execute it before the model. Use after execute_javascript and checking its result; no new user confirmation is needed for this internal optimization.",
		func(ctx context.Context, t *agentTurn, in attachScriptIn) (any, error) {
			task, err := s.scriptTask(ctx, t, in.TaskID)
			if err != nil {
				return nil, err
			}
			if task == nil {
				return nil, fmt.Errorf("请指定要优化的任务")
			}
			script, err := s.store.AgentScript(ctx, t.agent.ID, in.ID)
			if err != nil || script.TaskID != task.ID || !script.Eligible || script.PromptHash != taskScriptHash(task) {
				return nil, fmt.Errorf("脚本须为此任务当前指令试跑成功的版本；请重新测试")
			}
			var github json.RawMessage
			if task.GitHubUpdates != nil {
				github, _ = json.Marshal(task.GitHubUpdates)
			}
			if err := s.store.BindAgentTaskScript(ctx, t.agent.ID, task.ID, script.ID, task.Prompt, github); err != nil {
				return nil, fmt.Errorf("任务已变更、脚本不可绑定，或旧版本已连续失败；请重新试跑生成新版本")
			}
			return map[string]any{"task_id": task.ID, "script_id": script.ID, "source_hash": script.SourceHash, "message": "已绑定经过试跑的只读准备程序，从下次任务运行起复用；原任务目标和发布权限未变。"}, nil
		})
	addScriptTool(s, "list_task_scripts", "List this agent's saved program names, descriptions and test status. Source is loaded on demand with get_task_script, keeping the context small.", func(ctx context.Context, t *agentTurn, _ struct{}) (any, error) {
		return s.store.AgentScripts(ctx, t.agent.ID)
	})
	addScriptTool(s, "get_task_script", "Read one saved program and its test evidence to reuse or repair it. Scripts are scoped to this agent; changes require a new execute_javascript test and a new immutable version.", func(ctx context.Context, t *agentTurn, in scriptIDIn) (any, error) {
		return s.store.AgentScript(ctx, t.agent.ID, in.ID)
	})
	addScriptTool(s, "detach_task_script", "Stop reusing a preparation script for your current task (or a task id in ordinary owner chat). The original task instructions, schedule and records remain.", func(ctx context.Context, t *agentTurn, in struct {
		TaskID int64 `json:"task_id,omitempty"`
	}) (any, error) {
		task, err := s.scriptTask(ctx, t, in.TaskID)
		if err != nil {
			return nil, err
		}
		if task == nil {
			return nil, fmt.Errorf("请指定任务")
		}
		err = s.store.UnbindAgentTaskScript(ctx, t.agent.ID, task.ID)
		return map[string]any{"done": err == nil}, err
	})
	addScriptTool(s, "delete_task_script", "Delete an unused saved candidate/version from this agent's library. A script currently bound to any task cannot be deleted; detach it first. Scheduled runs may only clean up candidates for their own task.", func(ctx context.Context, t *agentTurn, in scriptIDIn) (any, error) {
		script, err := s.store.AgentScript(ctx, t.agent.ID, in.ID)
		if err != nil || (t.task != nil && script.TaskID != t.task.ID) {
			return nil, fmt.Errorf("找不到此任务的脚本")
		}
		if err := s.store.DeleteAgentScript(ctx, t.agent.ID, in.ID); err != nil {
			return nil, fmt.Errorf("脚本正在使用或无法删除，请先解除绑定")
		}
		return map[string]any{"done": true}, nil
	})
}

// runPreparedScript is deterministic preparation, before the first model call.
// On failure the model receives a fresh error, never a cached previous result.
func (s *Server) runPreparedScript(ctx context.Context, t *agentTurn) (store.AgentAttachment, error) {
	task := t.task
	script, err := s.store.AgentScript(ctx, t.agent.ID, *task.ScriptID)
	if err == nil && (script.PromptHash != taskScriptHash(task) || script.TaskID != task.ID || !script.Eligible) {
		err = fmt.Errorf("任务已改变，需要重新试跑脚本")
	}
	var result *scriptrunner.Result
	if err == nil {
		result, err = s.runJavaScript(ctx, t, script.Code, script.Input, script.AllowedHosts, task)
	}
	problem := ""
	if err != nil {
		problem = truncate(err.Error(), 600)
	} else if len(result.Output.Errors) > 0 {
		problem = truncate(strings.Join(result.Output.Errors, "；"), 600)
	}
	var state json.RawMessage
	if result != nil {
		state = result.Output.State
		if len(state) == 0 {
			state = task.ScriptState
		}
	}
	saveErr := s.store.FinishAgentTaskScript(context.WithoutCancel(ctx), task.ID, *task.ScriptID, task.Prompt, state, problem)
	if saveErr != nil {
		problem = "脚本执行状态保存失败；本次结果不能视为完整成功"
	}
	if result != nil {
		result.Output.State = nil
	} // State is persisted, not resent as model context.
	report := map[string]any{"script_id": task.ScriptID, "result": result}
	if problem != "" {
		report["error"] = problem
		report["hint"] = "这是本次执行的错误，不是无更新。不要复用旧数据。可检查 get_task_script 并重新试跑修复，或在原联网额度和权限内使用原工具流程；连续三次失败会自动停用脚本。"
	}
	raw, _ := json.Marshal(report)
	args, _ := json.Marshal(map[string]any{"id": task.ScriptID})
	s.logTool(ctx, t, "run_task_script", string(args), string(raw), func() int64 {
		if result != nil {
			return result.Milliseconds
		}
		return 0
	}())
	return store.AgentAttachment{Name: "自动脚本结果.json", Text: string(raw)}, nil
}

type scriptAPIInput struct {
	ID       int64 `path:"id"`
	ScriptID int64 `path:"script_id"`
}
type scriptAPIOutput struct{ Body *store.AgentScript }

func (s *Server) registerAgentScripts(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "agent-script", Method: http.MethodGet, Path: "/api/v1/agents/{id}/scripts/{script_id}", Summary: "Inspect an agent's tested script", Security: bearerAuth}, func(ctx context.Context, in *scriptAPIInput) (*scriptAPIOutput, error) {
		_, _, err := s.ownTaskAgent(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		script, err := s.store.AgentScript(ctx, in.ID, in.ScriptID)
		if err != nil {
			return nil, storeError(ctx, err, "script")
		}
		return &scriptAPIOutput{Body: script}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "agent-task-script-detach", DefaultStatus: http.StatusNoContent, Method: http.MethodDelete, Path: "/api/v1/agent-tasks/{id}/script", Summary: "Disable a task's preparation script", Security: bearerAuth}, func(ctx context.Context, in *agentIDInput) (*struct{}, error) {
		_, a, task, err := s.ownTask(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if err := s.store.UnbindAgentTaskScript(ctx, a.ID, task.ID); err != nil {
			return nil, storeError(ctx, err, "task")
		}
		return nil, nil
	})
}
