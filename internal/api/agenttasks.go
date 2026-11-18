package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/jsonschema-go/jsonschema"

	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// An agent's owner may have it do things on a schedule: each task says its
// prompt at its times, as the owner, in a chat of its own. Every instance
// takes tasks that are due, a few at a time and an owner's one at a time;
// a run waits, like any other, for the owner to confirm what it does,
// unless the task lets posting and replying go ahead, and what an agent
// writes is held to the rules in agentguard.go either way.

const (
	settingAgentTasksPerUser  = "agent_tasks_per_user"
	settingAgentTaskRunsDaily = "agent_task_runs_daily"

	agentTaskPoll  = 30 * time.Second
	agentTaskSlots = 2
	// agentTaskLease outlasts a run, which agentRunTimeout bounds.
	agentTaskLease    = agentRunTimeout + 2*time.Minute
	agentTaskOffAfter = 5
	agentTaskName     = 40
	agentTaskPrompt   = 4000
)

// agentTaskZone is the time the schedules are in.
var agentTaskZone = time.FixedZone("CST", 8*3600)

// nextTaskRun is when the task runs after then. Daily and weekly runs are
// spread over five minutes, so that tasks set for the same time do not all
// start at once.
func nextTaskRun(t *store.AgentTask, after time.Time) time.Time {
	if t.Schedule == "interval" {
		return after.Add(time.Duration(max(t.IntervalHours, 1)) * time.Hour)
	}
	jitter := time.Duration(t.ID*37%300) * time.Second
	a := after.In(agentTaskZone)
	for d := 0; d <= 8; d++ {
		day := time.Date(a.Year(), a.Month(), a.Day()+d, t.Hour, t.Minute, 0, 0, agentTaskZone)
		if t.Schedule == "weekly" && !slices.Contains(t.Weekdays, int(day.Weekday())) {
			continue
		}
		if at := day.Add(jitter); at.After(after) {
			return at
		}
	}
	return after.Add(24 * time.Hour)
}

// taskPeriod is how late a run may start before it is skipped.
func taskPeriod(t *store.AgentTask) time.Duration {
	if t.Schedule == "interval" {
		return time.Duration(max(t.IntervalHours, 1)) * time.Hour
	}
	return 24 * time.Hour
}

// taskRunsDaily is how many times a day the task runs at most.
func taskRunsDaily(t *store.AgentTask) int {
	if t.Schedule == "interval" {
		h := max(t.IntervalHours, 1)
		return (24 + h - 1) / h
	}
	return 1
}

type agentTaskBody struct {
	GitHubUpdates *githubupdates.Config `json:"github_updates,omitempty" doc:"Collect GitHub updates before the model runs; empty repositories disables it. Omission preserves the existing configuration on update."`
	Name          string                `json:"name" minLength:"1" maxLength:"200"`
	Prompt        string                `json:"prompt" minLength:"1" maxLength:"20000" doc:"What the agent is told at each run."`
	Schedule      string                `json:"schedule" enum:"daily,weekly,interval" doc:"daily at hour:minute, weekly on the weekdays at hour:minute, or every interval_hours hours; times are China Standard Time."`
	Hour          int                   `json:"hour,omitempty" minimum:"0" maximum:"23"`
	Minute        int                   `json:"minute,omitempty" minimum:"0" maximum:"59"`
	Weekdays      []int                 `json:"weekdays,omitempty" maxItems:"7" doc:"For weekly: 0 for Sunday to 6 for Saturday."`
	IntervalHours int                   `json:"interval_hours,omitempty" minimum:"0" maximum:"168" doc:"For interval: hours between runs, at least 1."`
	AutoApprove   bool                  `json:"auto_approve,omitempty" doc:"Posting and replying go ahead without you confirming; other actions still wait for you."`
	Enabled       *bool                 `json:"enabled,omitempty" doc:"On unless false."`
}

type agentTasksOutput struct {
	Body struct {
		Items  []store.AgentTask `json:"items"`
		Limits agentTaskLimits   `json:"limits"`
	}
}

type agentTaskLimits struct {
	Tasks     int `json:"tasks" doc:"How many tasks you may have, over all your agents."`
	RunsDaily int `json:"runs_daily" doc:"How many runs a day your tasks that are on may add up to."`
	UsedTasks int `json:"used_tasks"`
	UsedRuns  int `json:"used_runs"`
}

type agentTaskOutput struct {
	Body *store.AgentTask
}

type agentTaskInput struct {
	ID   int64 `path:"id"`
	Body agentTaskBody
}

type agentTaskRunOutput struct {
	Body struct {
		ChatID int64 `json:"chat_id" doc:"The chat the run is in; read its messages to follow it."`
	}
}

// task checks a task as given and makes it one, with its next run.
func (b agentTaskBody) task() (store.AgentTask, error) {
	t := store.AgentTask{
		Name: strings.TrimSpace(b.Name), Prompt: strings.TrimSpace(b.Prompt), Schedule: b.Schedule,
		Hour: b.Hour, Minute: b.Minute, IntervalHours: b.IntervalHours, AutoApprove: b.AutoApprove, Enabled: b.Enabled == nil || *b.Enabled,
		Weekdays: []int{},
	}
	if b.GitHubUpdates != nil {
		cfg, err := b.GitHubUpdates.Normalize()
		if err != nil {
			return t, newError(http.StatusUnprocessableEntity, "", err.Error())
		}
		if len(cfg.Repositories) > 0 {
			t.GitHubUpdates = &cfg
		}
	}
	invalid := func(msg string) error { return newError(http.StatusUnprocessableEntity, "", msg) }
	switch {
	case t.Name == "" || len([]rune(t.Name)) > agentTaskName:
		return t, invalid(fmt.Sprintf("任务名要有，最多 %d 个字", agentTaskName))
	case t.Prompt == "" || len([]rune(t.Prompt)) > agentTaskPrompt:
		return t, invalid(fmt.Sprintf("任务指令要有，最多 %d 个字", agentTaskPrompt))
	}
	switch t.Schedule {
	case "weekly":
		for _, d := range b.Weekdays {
			if d < 0 || d > 6 {
				return t, invalid("weekdays are 0 (Sunday) to 6 (Saturday)")
			}
			if !slices.Contains(t.Weekdays, d) {
				t.Weekdays = append(t.Weekdays, d)
			}
		}
		slices.Sort(t.Weekdays)
		if len(t.Weekdays) == 0 {
			return t, invalid("每周运行的任务至少要选一天")
		}
	case "interval":
		if t.IntervalHours < 1 {
			return t, invalid("间隔至少 1 小时")
		}
	}
	if t.Schedule != "interval" {
		t.IntervalHours = 24
	}
	return t, nil
}

// ownTaskAgent is the caller's agent, for its tasks.
func (s *Server) ownTaskAgent(ctx context.Context, id int64) (*principal, *store.Agent, error) {
	p, err := s.requireAgentMaker(ctx)
	if err != nil {
		return nil, nil, err
	}
	a, err := s.store.Agent(ctx, id, p.User.ID)
	if err != nil || !manages(p, a) {
		return nil, nil, newError(http.StatusNotFound, "", "agent not found")
	}
	return p, a, nil
}

// ownTask is a task of one of the caller's agents.
func (s *Server) ownTask(ctx context.Context, id int64) (*principal, *store.Agent, *store.AgentTask, error) {
	task, err := s.store.AgentTask(ctx, id)
	if err != nil {
		return nil, nil, nil, storeError(ctx, err, "task")
	}
	p, a, err := s.ownTaskAgent(ctx, task.AgentID)
	if err != nil {
		return nil, nil, nil, newError(http.StatusNotFound, "", "task not found")
	}
	return p, a, task, nil
}

// taskLimits is what the user may have, and has, leaving out the task
// being changed.
func (s *Server) taskLimits(ctx context.Context, userID, except int64) (agentTaskLimits, error) {
	l := agentTaskLimits{Tasks: s.settingInt(ctx, settingAgentTasksPerUser), RunsDaily: s.settingInt(ctx, settingAgentTaskRunsDaily)}
	tasks, err := s.store.OwnerAgentTasks(ctx, userID)
	if err != nil {
		return l, storeError(ctx, err, "task")
	}
	for i := range tasks {
		if tasks[i].ID == except {
			continue
		}
		l.UsedTasks++
		if tasks[i].Enabled {
			l.UsedRuns += taskRunsDaily(&tasks[i])
		}
	}
	return l, nil
}

func (s *Server) checkTaskLimits(ctx context.Context, userID int64, t *store.AgentTask) error {
	l, err := s.taskLimits(ctx, userID, t.ID)
	if err != nil {
		return err
	}
	if t.ID == 0 && l.UsedTasks >= l.Tasks {
		return newError(http.StatusUnprocessableEntity, "task_limit", fmt.Sprintf("每人最多 %d 个定时任务", l.Tasks))
	}
	if runs := taskRunsDaily(t); t.Enabled && l.UsedRuns+runs > l.RunsDaily {
		return newError(http.StatusUnprocessableEntity, "task_runs_limit",
			fmt.Sprintf("你的定时任务每天一共最多运行 %d 次，现在已经有 %d 次，这个任务每天 %d 次：把间隔调长，或者先关掉别的任务", l.RunsDaily, l.UsedRuns, runs))
	}
	return nil
}

func (s *Server) registerAgentTasks(api huma.API) {
	tags := []string{"agents"}

	huma.Register(api, huma.Operation{
		OperationID: "list-agent-tasks", Method: http.MethodGet, Path: "/api/v1/agents/{id}/tasks",
		Summary: "List your agent's scheduled tasks", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*agentTasksOutput, error) {
		_, a, err := s.ownTaskAgent(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		out := &agentTasksOutput{}
		if out.Body.Items, err = s.store.AgentTasks(ctx, a.ID); err != nil {
			return nil, storeError(ctx, err, "task")
		}
		if out.Body.Limits, err = s.taskLimits(ctx, a.Owner.ID, 0); err != nil {
			return nil, err
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "create-agent-task", Method: http.MethodPost, Path: "/api/v1/agents/{id}/tasks",
		Summary:     "Give your agent a scheduled task",
		Description: "At each of its times the agent is told the prompt in the task's own chat, as you, with what you let it do. What it does waits for you to confirm it, as when you talk to it, except posting and replying when auto_approve is set.",
		Tags:        tags, Security: bearerAuth, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *agentTaskInput) (*agentTaskOutput, error) {
		_, a, err := s.ownTaskAgent(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		saved, err := s.saveTask(ctx, a.Owner.ID, a.ID, nil, in.Body)
		if err != nil {
			return nil, err
		}
		return &agentTaskOutput{Body: saved}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-agent-task", Method: http.MethodPut, Path: "/api/v1/agent-tasks/{id}",
		Summary: "Change a scheduled task", Description: "Everything is set as given. It runs next by its new schedule, and its failures are forgotten.",
		Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentTaskInput) (*agentTaskOutput, error) {
		_, a, old, err := s.ownTask(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		saved, err := s.saveTask(ctx, a.Owner.ID, old.AgentID, old, in.Body)
		if err != nil {
			return nil, err
		}
		return &agentTaskOutput{Body: saved}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-agent-task", Method: http.MethodDelete, Path: "/api/v1/agent-tasks/{id}",
		Summary: "Remove a scheduled task", Description: "Its chat stays, with what its runs did.",
		Tags: tags, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *agentIDInput) (*struct{}, error) {
		_, _, task, err := s.ownTask(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if err := s.store.DeleteAgentTask(ctx, task.ID); err != nil {
			return nil, storeError(ctx, err, "task")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "run-agent-task", Method: http.MethodPost, Path: "/api/v1/agent-tasks/{id}/run",
		Summary:     "Run a scheduled task now",
		Description: "It runs in the background, as at its times, leaving when it runs next as it was; follow it in its chat.",
		Tags:        tags, Security: bearerAuth, DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *agentIDInput) (*agentTaskRunOutput, error) {
		p, a, task, err := s.ownTask(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if _, _, ok := s.allow(ctx, "agent-task-run:"+fmt.Sprint(p.User.ID), 5); !ok {
			return nil, newError(http.StatusTooManyRequests, "", "运行得太频繁了，请稍等一下")
		}
		claimed, err := s.store.ClaimAgentTask(ctx, task.ID, agentTaskLease)
		if err != nil {
			return nil, storeError(ctx, err, "task")
		}
		if !claimed {
			return nil, newError(http.StatusConflict, "task_running", "这个任务正在运行")
		}
		chatID, err := s.taskChat(ctx, task, a.Owner.ID)
		if err != nil {
			s.store.FinishAgentTask(ctx, task.ID, "error", "", false, false, agentTaskOffAfter)
			return nil, storeError(ctx, err, "chat")
		}
		go s.runAgentTask(logx.WithRecorder(context.WithoutCancel(ctx), s.logs), task, chatID, true)
		out := &agentTaskRunOutput{}
		out.Body.ChatID = chatID
		return out, nil
	})
}

// saveTask makes the agent a task as given, or with old changes that one,
// within what its owner may have, and sets when it runs next.
func (s *Server) saveTask(ctx context.Context, ownerID, agentID int64, old *store.AgentTask, b agentTaskBody) (*store.AgentTask, error) {
	t, err := b.task()
	if err != nil {
		return nil, err
	}
	t.AgentID = agentID
	if old != nil && b.GitHubUpdates == nil {
		t.GitHubUpdates = old.GitHubUpdates
	}
	if old != nil {
		t.ID = old.ID
	}
	if err := s.checkTaskLimits(ctx, ownerID, &t); err != nil {
		return nil, err
	}
	if old != nil {
		next := nextTaskRun(&t, time.Now())
		t.NextRunAt = &next
	}
	saved, err := s.store.SaveAgentTask(ctx, t)
	if err != nil {
		return nil, storeError(ctx, err, "task")
	}
	if old == nil {
		// The spread of its first run needs its id.
		next := nextTaskRun(saved, time.Now())
		if err := s.store.ScheduleAgentTask(ctx, saved.ID, next); err != nil {
			return nil, storeError(ctx, err, "task")
		}
		saved.NextRunAt = &next
	} else if saved.ChatID != nil && saved.Name != old.Name {
		s.store.TitleAgentChat(ctx, *saved.ChatID, taskChatTitle(saved), false)
	}
	return saved, nil
}

func taskChatTitle(t *store.AgentTask) string { return "⏰ " + t.Name }

// taskChat is the chat the task's runs are in, made when it has none, or
// when its owner deleted the one it had.
func (s *Server) taskChat(ctx context.Context, t *store.AgentTask, ownerID int64) (int64, error) {
	if t.ChatID != nil {
		if c, err := s.store.AgentChat(ctx, *t.ChatID); err == nil && c.UserID == ownerID {
			return c.ID, nil
		}
	}
	c, err := s.store.CreateAgentChat(ctx, t.AgentID, ownerID)
	if err != nil {
		return 0, err
	}
	if err := s.store.TitleAgentChat(ctx, c.ID, taskChatTitle(t), false); err != nil {
		return 0, err
	}
	if err := s.store.SetAgentTaskChat(ctx, t.ID, c.ID); err != nil {
		return 0, err
	}
	t.ChatID = &c.ID
	return c.ID, nil
}

// runAgentTasks takes the tasks that are due, until ctx ends.
func (s *Server) runAgentTasks(ctx context.Context) {
	slots := make(chan struct{}, agentTaskSlots)
	tick := time.NewTicker(s.cfg.AgentTaskEvery)
	defer tick.Stop()
	prune := time.NewTicker(time.Hour)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-prune.C:
			s.pruneAgentLogs(ctx)
			continue
		case <-tick.C:
		}
		if !s.settingBool(ctx, settingAgents) {
			continue
		}
		for len(slots) < cap(slots) {
			task, err := s.store.ClaimDueAgentTask(ctx, agentTaskLease)
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "agent tasks: claim", "err", err)
				}
				break
			}
			if task == nil {
				break
			}
			slots <- struct{}{}
			go func() {
				defer func() { <-slots }()
				s.dueAgentTask(ctx, task)
			}()
		}
	}
}

// dueAgentTask runs a task whose time has come, unless it came too long
// ago, and sets its next time.
func (s *Server) dueAgentTask(ctx context.Context, task *store.AgentTask) {
	now := time.Now()
	late := task.NextRunAt != nil && now.Sub(*task.NextRunAt) > taskPeriod(task)
	if err := s.store.ScheduleAgentTask(ctx, task.ID, nextTaskRun(task, now)); err != nil {
		slog.ErrorContext(ctx, "agent tasks: schedule", "err", err, "task_id", task.ID)
	}
	if late {
		s.finishTask(ctx, task, 0, false, "missed", "错过了运行时间，等下一次", false, false)
		return
	}
	a, err := s.store.Agent(ctx, task.AgentID, 0)
	if err != nil {
		s.finishTask(ctx, task, 0, false, "skipped", "找不到这个 Agent", false, false)
		return
	}
	chatID, err := s.taskChat(ctx, task, a.Owner.ID)
	if err != nil {
		s.finishTask(ctx, task, 0, false, "error", "建不了任务的对话", true, true)
		return
	}
	s.runAgentTask(ctx, task, chatID, false)
}

// runAgentTask has the agent answer the task's prompt in its chat, as its
// owner, and records how it went.
func (s *Server) runAgentTask(ctx context.Context, task *store.AgentTask, chatID int64, manual bool) {
	status, errText, failed, ran := s.agentTaskTurn(ctx, task, chatID)
	s.finishTask(ctx, task, chatID, manual, status, errText, failed, ran)
}

func (s *Server) finishTask(ctx context.Context, task *store.AgentTask, chatID int64, manual bool, status, errText string, failed, ran bool) {
	if err := s.store.FinishAgentTask(context.WithoutCancel(ctx), task.ID, status, errText, failed, ran, agentTaskOffAfter); err != nil {
		slog.ErrorContext(ctx, "agent tasks: finish", "err", err, "task_id", task.ID)
	}
	logx.Emit(ctx, logx.Event{Name: logx.AgentTask, Code: status, Message: errText,
		Attrs: logx.Attrs{"task_id": task.ID, "agent_id": task.AgentID, "chat_id": chatID, "manual": manual}})
	s.logTask(ctx, task, chatID, manual, status, errText)
}

// agentTaskTurn is one run: how it ended, what went wrong if anything,
// whether that counts as a failure, and whether it ran at all.
func (s *Server) agentTaskTurn(ctx context.Context, task *store.AgentTask, chatID int64) (status, errText string, failed, ran bool) {
	chat, err := s.store.AgentChat(ctx, chatID)
	if err != nil {
		return "error", "任务的对话不见了", true, true
	}
	owner, err := s.store.GetUser(ctx, chat.UserID)
	if err != nil {
		return "skipped", "找不到创建者", false, false
	}
	if owner.Suspended() {
		return "skipped", "创建者的账号被停用了", false, false
	}
	p := &principal{Session: store.Session{User: *owner}}
	t, apiErr := s.prepareTurn(ctx, p, chatID)
	if apiErr != nil {
		switch apiErr.Code {
		case "quota_exceeded":
			return "quota", apiErr.Message, false, false
		case "agents_off", "agent_disabled":
			return "skipped", apiErr.Message, false, false
		}
		return "error", apiErr.Message, true, true
	}
	if t.agent.ID != task.AgentID {
		return "error", "任务的对话不属于这个 Agent", true, true
	}
	t.task = task
	for _, name := range agentTaskTools {
		delete(t.tools, name)
	}
	claimed, err := s.store.ClaimAgentChat(ctx, chatID)
	if err != nil {
		return "error", "internal error", true, true
	}
	if !claimed {
		return "busy", "任务的对话正在回复，这次跳过", false, false
	}
	var attachments []store.AgentAttachment
	if task.ScriptID != nil {
		attachment, scriptErr := s.runPreparedScript(ctx, t)
		if scriptErr != nil {
			s.store.ReleaseAgentChat(ctx, chatID)
			return "error", scriptErr.Error(), true, true
		}
		attachments = []store.AgentAttachment{attachment}
	} else if task.GitHubUpdates != nil {
		report, collectErr := s.collectTaskGitHub(ctx, t, task.GitHubUpdates, true)
		if collectErr != nil {
			s.store.ReleaseAgentChat(ctx, chatID)
			return "error", collectErr.Error(), true, true
		}
		data, marshalErr := json.Marshal(report)
		if marshalErr != nil {
			s.store.ReleaseAgentChat(ctx, chatID)
			return "error", "无法整理 GitHub 采集结果", true, true
		}
		attachments = []store.AgentAttachment{{Name: "GitHub 批量采集结果.json", Text: string(data)}}
	}
	err = s.store.SettleAwaiting(ctx, chatID)
	if err == nil {
		var message *store.AgentMessage
		message, err = s.store.AddAgentMessage(ctx, store.AgentMessage{ChatID: chatID, Role: "user", Body: task.Prompt, Attachments: attachments})
		if err == nil {
			err = s.store.StartAgentTaskContext(ctx, chatID, message.ID)
			if err == nil {
				t.chat.TaskContextStartID = &message.ID
				t.chat.Summary, t.chat.SummaryUpto = "", nil
			}
		}
	}
	if err != nil {
		s.store.ReleaseAgentChat(ctx, chatID)
		return "error", "internal error", true, true
	}
	run := &agentRun{subs: map[chan agentEvent]bool{}}
	switch code := s.runTurn(ctx, t, run, nil); code {
	case "done":
		return "done", "", false, true
	case "awaiting":
		return "awaiting", "", false, true
	default:
		msg := "运行没有完成"
		if m, err := s.store.LatestAgentMessage(ctx, chatID); err == nil && m.Error != "" {
			msg = m.Error
		}
		return "error", msg, code != "stopped", true
	}
}

// The agent's own tasks are its tools too, in its owner's chats: it lists
// them, and makes, changes and removes them once the owner confirms. A run
// of a task has none of them, so that a task does not make others.

type taskToolArgs struct {
	GitHubUpdates *githubupdates.Config `json:"github_updates,omitempty" jsonschema:"Optional public GitHub batch collector. Repositories are owner/repo names (max 20), days defaults to 3. Runs before the model, no per-repository tool calls needed. Omit on update to preserve; send empty repositories to disable."`
	Name          string                `json:"name" jsonschema:"A short name for the task, at most 40 characters."`
	Prompt        string                `json:"prompt" jsonschema:"What you will be told at each run, as an instruction to yourself: what to do, where to post, what to leave out. You will have no one to ask then."`
	Schedule      string                `json:"schedule" jsonschema:"daily, weekly or interval."`
	Hour          int                   `json:"hour,omitempty" jsonschema:"For daily and weekly: the hour, 0 to 23, China Standard Time."`
	Minute        int                   `json:"minute,omitempty" jsonschema:"For daily and weekly: the minute, 0 to 59."`
	Weekdays      []int                 `json:"weekdays,omitempty" jsonschema:"For weekly: the days, 0 for Sunday, 1 for Monday, to 6 for Saturday."`
	IntervalHours int                   `json:"interval_hours,omitempty" jsonschema:"For interval: hours between runs, 1 to 168."`
	AutoApprove   bool                  `json:"auto_approve,omitempty" jsonschema:"Posting and replying at runs go ahead without the owner confirming them. Only when the owner asked for that."`
	Enabled       *bool                 `json:"enabled,omitempty" jsonschema:"False keeps the task without running it."`
}

func (a taskToolArgs) body() agentTaskBody {
	return agentTaskBody{Name: a.Name, Prompt: a.Prompt, Schedule: a.Schedule, Hour: a.Hour, Minute: a.Minute,
		Weekdays: a.Weekdays, IntervalHours: a.IntervalHours, AutoApprove: a.AutoApprove, Enabled: a.Enabled, GitHubUpdates: a.GitHubUpdates}
}

type taskToolUpdate struct {
	ID int64 `json:"id" jsonschema:"The task, as list_tasks gives it."`
	taskToolArgs
}

type taskToolID struct {
	ID int64 `json:"id" jsonschema:"The task, as list_tasks gives it."`
}

// agentTaskTools are the tools a task's run does without.
var agentTaskTools = []string{"list_tasks", "create_task", "update_task", "delete_task", "preview_github_updates"}

// turnKey carries the turn a tool is called in.
type turnKey struct{}

func addTurnTool[In any](s *Server, name, description string, confirm bool, fn func(ctx context.Context, t *agentTurn, in In) (any, error)) {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic("agent tool " + name + ": " + err.Error())
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	s.agentTools[name] = &agentTool{Name: name, Description: description, Schema: raw, Kinds: []string{"tasks"}, Write: confirm,
		call: func(ctx context.Context, args json.RawMessage) (any, error) {
			t, _ := ctx.Value(turnKey{}).(*agentTurn)
			if t == nil || !t.owner() || t.task != nil {
				return nil, newError(http.StatusForbidden, "", "only in the owner's own chats")
			}
			var in In
			if len(args) > 0 && string(args) != "null" {
				if err := json.Unmarshal(args, &in); err != nil {
					return nil, newError(http.StatusBadRequest, "", "the arguments do not fit the tool: "+err.Error())
				}
			}
			return fn(ctx, t, in)
		}}
}

// taskView is a task as the agent is told it.
type taskView struct {
	*store.AgentTask
	When string `json:"when"`
}

func (s *Server) registerTaskTools() {
	addTurnTool(s, "preview_github_updates", "Test a GitHub collection plan before attaching it to a scheduled task. Fetches public metadata and recent releases in a batch, with no model calls, posting, or saved snapshots. Uses web quota per HTTP request. Pass the same repositories and days to create_task/update_task.github_updates after checking the result.", false,
		func(ctx context.Context, t *agentTurn, cfg githubupdates.Config) (any, error) {
			return s.collectTaskGitHub(ctx, t, &cfg, false)
		})
	s.agentTools["preview_github_updates"].Limit = 128 << 10
	view := func(t *store.AgentTask) taskView { return taskView{t, taskWords(t)} }
	// The task, if it is one of this agent's.
	own := func(ctx context.Context, t *agentTurn, id int64) (*store.AgentTask, error) {
		task, err := s.store.AgentTask(ctx, id)
		if err != nil || task.AgentID != t.agent.ID {
			return nil, newError(http.StatusNotFound, "", "no such task of yours; list_tasks lists them")
		}
		return task, nil
	}
	addTurnTool(s, "list_tasks", "List your scheduled tasks: what each tells you, when it runs, and how its last run went; with how many your owner may have.", false,
		func(ctx context.Context, t *agentTurn, _ struct{}) (any, error) {
			tasks, err := s.store.AgentTasks(ctx, t.agent.ID)
			if err != nil {
				return nil, storeError(ctx, err, "task")
			}
			limits, err := s.taskLimits(ctx, t.agent.Owner.ID, 0)
			if err != nil {
				return nil, err
			}
			items := make([]taskView, len(tasks))
			for i := range tasks {
				items[i] = view(&tasks[i])
			}
			return map[string]any{"items": items, "limits": limits}, nil
		})
	addTurnTool(s, "create_task", "Give yourself a scheduled task, for your owner: at each of its times, China Standard Time, you are told its prompt in a chat of its own and do it as them, with what you may do now. Use it when they ask for something done regularly or at a set time. Your owner confirms it first.", true,
		func(ctx context.Context, t *agentTurn, in taskToolArgs) (any, error) {
			saved, err := s.saveTask(ctx, t.agent.Owner.ID, t.agent.ID, nil, in.body())
			if err != nil {
				return nil, err
			}
			return view(saved), nil
		})
	addTurnTool(s, "update_task", "Change one of your scheduled tasks; every field is set as given, so give them all. Your owner confirms it first.", true,
		func(ctx context.Context, t *agentTurn, in taskToolUpdate) (any, error) {
			old, err := own(ctx, t, in.ID)
			if err != nil {
				return nil, err
			}
			saved, err := s.saveTask(ctx, t.agent.Owner.ID, t.agent.ID, old, in.body())
			if err != nil {
				return nil, err
			}
			return view(saved), nil
		})
	addTurnTool(s, "delete_task", "Remove one of your scheduled tasks; its chat stays. Your owner confirms it first.", true,
		func(ctx context.Context, t *agentTurn, in taskToolID) (any, error) {
			task, err := own(ctx, t, in.ID)
			if err != nil {
				return nil, err
			}
			if err := s.store.DeleteAgentTask(ctx, task.ID); err != nil {
				return nil, storeError(ctx, err, "task")
			}
			return map[string]any{"deleted": task.ID, "name": task.Name}, nil
		})
}

// taskWords is when a task runs, in words.
func taskWords(t *store.AgentTask) string {
	at := fmt.Sprintf("%02d:%02d", t.Hour, t.Minute)
	switch t.Schedule {
	case "interval":
		return fmt.Sprintf("每 %d 小时", t.IntervalHours)
	case "weekly":
		names := []string{"日", "一", "二", "三", "四", "五", "六"}
		var days []string
		for _, d := range t.Weekdays {
			days = append(days, names[d])
		}
		return "每周" + strings.Join(days, "、") + " " + at
	}
	return "每天 " + at
}
