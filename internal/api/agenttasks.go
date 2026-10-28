package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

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
	Name          string `json:"name" minLength:"1" maxLength:"200"`
	Prompt        string `json:"prompt" minLength:"1" maxLength:"20000" doc:"What the agent is told at each run."`
	Schedule      string `json:"schedule" enum:"daily,weekly,interval" doc:"daily at hour:minute, weekly on the weekdays at hour:minute, or every interval_hours hours; times are China Standard Time."`
	Hour          int    `json:"hour,omitempty" minimum:"0" maximum:"23"`
	Minute        int    `json:"minute,omitempty" minimum:"0" maximum:"59"`
	Weekdays      []int  `json:"weekdays,omitempty" maxItems:"7" doc:"For weekly: 0 for Sunday to 6 for Saturday."`
	IntervalHours int    `json:"interval_hours,omitempty" minimum:"0" maximum:"168" doc:"For interval: hours between runs, at least 1."`
	AutoApprove   bool   `json:"auto_approve,omitempty" doc:"Posting and replying go ahead without you confirming; other actions still wait for you."`
	Enabled       *bool  `json:"enabled,omitempty" doc:"On unless false."`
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
	if err != nil || a.Owner.ID != p.User.ID {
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
		p, a, err := s.ownTaskAgent(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		out := &agentTasksOutput{}
		if out.Body.Items, err = s.store.AgentTasks(ctx, a.ID); err != nil {
			return nil, storeError(ctx, err, "task")
		}
		if out.Body.Limits, err = s.taskLimits(ctx, p.User.ID, 0); err != nil {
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
		p, a, err := s.ownTaskAgent(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		t, err := in.Body.task()
		if err != nil {
			return nil, err
		}
		t.AgentID = a.ID
		if err := s.checkTaskLimits(ctx, p.User.ID, &t); err != nil {
			return nil, err
		}
		saved, err := s.store.SaveAgentTask(ctx, t)
		if err != nil {
			return nil, storeError(ctx, err, "task")
		}
		// The spread of its first run needs its id.
		next := nextTaskRun(saved, time.Now())
		if err := s.store.ScheduleAgentTask(ctx, saved.ID, next); err != nil {
			return nil, storeError(ctx, err, "task")
		}
		saved.NextRunAt = &next
		return &agentTaskOutput{Body: saved}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-agent-task", Method: http.MethodPut, Path: "/api/v1/agent-tasks/{id}",
		Summary: "Change a scheduled task", Description: "Everything is set as given. It runs next by its new schedule, and its failures are forgotten.",
		Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentTaskInput) (*agentTaskOutput, error) {
		p, _, old, err := s.ownTask(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		t, err := in.Body.task()
		if err != nil {
			return nil, err
		}
		t.ID, t.AgentID = old.ID, old.AgentID
		if err := s.checkTaskLimits(ctx, p.User.ID, &t); err != nil {
			return nil, err
		}
		next := nextTaskRun(&t, time.Now())
		t.NextRunAt = &next
		saved, err := s.store.SaveAgentTask(ctx, t)
		if err != nil {
			return nil, storeError(ctx, err, "task")
		}
		if saved.ChatID != nil && saved.Name != old.Name {
			s.store.TitleAgentChat(ctx, *saved.ChatID, taskChatTitle(saved), false)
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
		p, _, task, err := s.ownTask(ctx, in.ID)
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
		chatID, err := s.taskChat(ctx, task, p.User.ID)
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
	for {
		select {
		case <-ctx.Done():
			return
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
	claimed, err := s.store.ClaimAgentChat(ctx, chatID)
	if err != nil {
		return "error", "internal error", true, true
	}
	if !claimed {
		return "busy", "任务的对话正在回复，这次跳过", false, false
	}
	err = s.store.SettleAwaiting(ctx, chatID)
	if err == nil {
		_, err = s.store.AddAgentMessage(ctx, store.AgentMessage{ChatID: chatID, Role: "user", Body: task.Prompt})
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
