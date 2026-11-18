package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Each agent the site runs keeps a log of what it did, for its owner to
// search: its answers, every tool it called and its tasks' runs, with what
// went wrong. What it did in someone else's chat is kept without what they
// said or what it looked up for them, which are theirs.

const agentLogDays = 90

// toolNames are the tools in words, and the argument that says what for.
var toolNames = map[string][2]string{
	"search_knowledge":       {"搜索知识库", "query"},
	"get_site_info":          {"查看站点信息", ""},
	"list_forums":            {"查看版块列表", ""},
	"list_posts":             {"浏览帖子", "tag"},
	"get_post":               {"阅读帖子", "#id"},
	"list_comments":          {"阅读回复", "#post_id"},
	"follow_replies":         {"查看新回复", ""},
	"create_post":            {"发布帖子", "title"},
	"create_comment":         {"回复帖子", "#post_id"},
	"watch":                  {"关注", "#post_id"},
	"update_post":            {"修改帖子", "#id"},
	"delete_post":            {"删除帖子", "#id"},
	"update_comment":         {"修改回复", "#id"},
	"delete_comment":         {"删除回复", "#id"},
	"moderate_post":          {"处理帖子", "#id"},
	"list_messages":          {"查看私信", ""},
	"read_messages":          {"阅读私信", "#conversation_id"},
	"send_message":           {"发私信", "title"},
	"create_forum_group":     {"新建版块组", "name"},
	"create_forum":           {"新建版块", "name"},
	"update_forum":           {"修改版块", "#id"},
	"list_tasks":             {"查看定时任务", ""},
	"create_task":            {"新建定时任务", "name"},
	"update_task":            {"修改定时任务", "name"},
	"delete_task":            {"删除定时任务", "#id"},
	"web_search":             {"搜索网页", "query"},
	"fetch_url":              {"读取网页", "url"},
	"collect_github_updates": {"批量采集 GitHub 更新", ""},
	"preview_github_updates": {"试跑 GitHub 采集方案", ""},
	"execute_javascript":     {"编写并试跑准备程序", "name"},
	"attach_task_script":     {"复用准备程序", "#id"},
	"list_task_scripts":      {"查看准备程序目录", ""},
	"get_task_script":        {"读取准备程序", "#id"},
	"detach_task_script":     {"停用准备程序", ""},
	"delete_task_script":     {"删除未使用的准备程序", "#id"},
	"run_task_script":        {"执行准备程序", "#id"},
}

// toolSummary is a call in words: what the tool does, and what for unless
// that is someone else's.
func toolSummary(name, args string, private bool) string {
	words, ok := toolNames[name]
	if !ok {
		return "调用 " + name
	}
	if private || words[1] == "" {
		return words[0]
	}
	var a map[string]any
	json.Unmarshal([]byte(args), &a)
	key := strings.TrimPrefix(words[1], "#")
	v, ok := a[key]
	if !ok || v == nil || v == "" {
		return words[0]
	}
	detail := fmt.Sprint(v)
	if f, ok := v.(float64); ok {
		detail = fmt.Sprintf("%.0f", f)
	}
	if strings.HasPrefix(words[1], "#") {
		detail = "#" + detail
	}
	return words[0] + "「" + truncate(detail, 120) + "」"
}

// logSource is whose chat the turn is in.
func logSource(t *agentTurn) string {
	switch {
	case t.task != nil:
		return "task"
	case t.owner():
		return "owner"
	}
	return "public"
}

func (s *Server) addAgentLog(ctx context.Context, t *agentTurn, l store.AgentLog) {
	l.AgentID, l.Source = t.agent.ID, logSource(t)
	if l.Source != "public" {
		l.ChatID = &t.chat.ID
	}
	if t.task != nil {
		l.TaskID = &t.task.ID
	}
	if err := s.store.AddAgentLog(context.WithoutCancel(ctx), l); err != nil {
		slog.ErrorContext(ctx, "agent log", "err", err, "agent_id", t.agent.ID)
	}
}

// logAnswer records how an answer went.
func (s *Server) logAnswer(ctx context.Context, t *agentTurn, code string, attrs map[string]any) {
	l := store.AgentLog{Kind: "answer", Status: code, Attrs: attrs}
	switch logSource(t) {
	case "public":
		l.Summary = "回答了 @" + t.user.Username + " 的一条消息"
	case "task":
		l.Summary = "定时任务「" + t.task.Name + "」：按指令执行"
	default:
		l.Summary = "回答"
		if m, err := s.store.LastUserMessage(ctx, t.chat.ID); err == nil {
			l.Summary = "回答「" + truncate(strings.Join(strings.Fields(m.Body), " "), 80) + "」"
		}
	}
	if code != "done" && code != "awaiting" {
		if m, err := s.store.LatestAgentMessage(ctx, t.chat.ID); err == nil {
			l.Error = m.Error
		}
	}
	if logSource(t) == "public" && l.Error != "" {
		l.Error = "此用户的对话发生错误，详细信息仅对话本人可见"
	}
	s.addAgentLog(ctx, t, l)
}

// logTool records a call and what came of it.
func (s *Server) logTool(ctx context.Context, t *agentTurn, name, args, result string, ms int64) {
	l := store.AgentLog{Kind: "tool", Tool: name, Summary: toolSummary(name, args, logSource(t) == "public"), Status: "ok",
		Attrs: map[string]any{"ms": ms}}
	var out map[string]any
	json.Unmarshal([]byte(result), &out)
	switch {
	case out["declined"] != nil:
		l.Status = "declined"
	case out["error"] != nil:
		l.Status, l.Error = "error", truncate(fmt.Sprint(out["error"]), 300)
	}
	if u, ok := out["url"].(string); ok && strings.HasPrefix(u, "/") && agentToolKinds[name].confirm {
		l.URL = u
	}
	if logSource(t) == "public" && l.Error != "" {
		l.Error = "此用户的对话发生错误，详细信息仅对话本人可见"
	}
	s.addAgentLog(ctx, t, l)
}

// logTask records how a run of a task ended, when it did not get as far
// as an answer, or how the answer went.
func (s *Server) logTask(ctx context.Context, task *store.AgentTask, chatID int64, manual bool, status, errText string) {
	l := store.AgentLog{AgentID: task.AgentID, Kind: "task", Source: "task", TaskID: &task.ID, Status: status, Error: errText,
		Summary: "定时任务「" + task.Name + "」" + map[bool]string{true: "手动运行", false: "到点运行"}[manual] + "：" + taskStatusWords[status],
		Attrs:   map[string]any{"manual": manual}}
	if chatID != 0 {
		l.ChatID = &chatID
	}
	if err := s.store.AddAgentLog(context.WithoutCancel(ctx), l); err != nil {
		slog.ErrorContext(ctx, "agent log", "err", err, "task_id", task.ID)
	}
}

var taskStatusWords = map[string]string{
	"done": "完成", "awaiting": "等你确认", "error": "出错", "quota": "额度不足，跳过",
	"busy": "对话正忙，跳过", "missed": "错过时间，跳过", "skipped": "跳过",
}

type agentLogsInput struct {
	ID     int64  `path:"id"`
	Q      string `query:"q" maxLength:"200" doc:"Words looked for in what it did, the tool, the error and the link."`
	Kind   string `query:"kind" enum:"answer,tool,task," doc:"Only answers, tool calls or task runs."`
	Failed bool   `query:"failed" doc:"Only what went wrong."`
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

type agentLogsOutput struct {
	Body struct {
		Items      []store.AgentLog `json:"items"`
		NextCursor string           `json:"next_cursor,omitempty"`
	}
}

func (s *Server) registerAgentLogs(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-agent-logs", Method: http.MethodGet, Path: "/api/v1/agents/{id}/logs",
		Summary:     "Search what your agent did",
		Description: fmt.Sprintf("Its answers, the tools it called and its tasks' runs, the latest first, kept %d days. What it did in other people's chats is listed without what they said or asked for.", agentLogDays),
		Tags:        []string{"agents"}, Security: bearerAuth,
	}, func(ctx context.Context, in *agentLogsInput) (*agentLogsOutput, error) {
		_, a, err := s.ownTaskAgent(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		var before int64
		fmt.Sscan(in.Cursor, &before)
		items, err := s.store.AgentLogs(ctx, a.ID, store.AgentLogFilter{Kind: in.Kind, Failed: in.Failed, Text: in.Q, Before: before, Limit: in.Limit})
		if err != nil {
			return nil, storeError(ctx, err, "log")
		}
		out := &agentLogsOutput{}
		out.Body.Items = items
		if len(items) == in.Limit {
			out.Body.NextCursor = fmt.Sprint(items[len(items)-1].ID)
		}
		return out, nil
	})
}

// pruneAgentLogs forgets what agents did long ago.
func (s *Server) pruneAgentLogs(ctx context.Context) {
	if n, err := s.store.PruneAgentLogs(ctx, time.Now().AddDate(0, 0, -agentLogDays)); err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "agent logs: prune", "err", err)
	} else if n > 0 {
		slog.InfoContext(ctx, "agent logs pruned", "count", n)
	}
}
