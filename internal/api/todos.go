package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"git.cocotask.com/connermo/fansbbs/internal/store"
	"github.com/danielgtaylor/huma/v2"
)

type TodoBody struct {
	Tags         []string   `json:"tags,omitempty" maxItems:"5"`
	Title        string     `json:"title" minLength:"1" maxLength:"200"`
	Body         string     `json:"body,omitempty" maxLength:"30000"`
	Requirements string     `json:"requirements,omitempty" maxLength:"4000"`
	Assignee     string     `json:"assignee,omitempty" maxLength:"32"`
	Assignees    []string   `json:"assignees,omitempty" maxItems:"20"`
	DueAt        *time.Time `json:"due_at,omitempty"`
	PostID       *int64     `json:"post_id,omitempty" minimum:"1"`
}
type todoOutput struct {
	Body struct {
		Todo        store.Todo           `json:"todo"`
		Activities  []store.TodoActivity `json:"activities"`
		CanModerate bool                 `json:"can_moderate"`
	}
}
type todoIDInput struct {
	ID int64 `path:"id" minimum:"1"`
}
type todoListInput struct {
	Query   string `query:"q" maxLength:"200"`
	ForumID int64  `query:"forum_id" minimum:"0"`
}
type todoListOutput struct {
	Body struct {
		Items []store.Todo `json:"items"`
	}
}
type todoCreateInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body TodoBody
}
type todoEditInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body struct {
		TodoBody
		Version int `json:"version" minimum:"1"`
	}
}
type todoActionInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body struct {
		Action  string `json:"action" enum:"accept,reject,submit,approve,return,cancel,comment"`
		Version int    `json:"version" minimum:"1"`
		Body    string `json:"body,omitempty" maxLength:"30000"`
	}
}
type todoSettingsOutput struct{ Body store.TodoSettings }
type todoNoticesOutput struct {
	Body struct {
		Items []store.TodoNotice `json:"items"`
	}
}

func (s *Server) todoResult(ctx context.Context, id int64) (*todoOutput, error) {
	p, err := requireScope(ctx, ScopeRead)
	if err != nil {
		return nil, err
	}
	var t *store.Todo
	if p.site {
		t, err = s.store.GetTodo(ctx, id, p.User.ID, p.siteForums)
	} else {
		t, err = s.store.GetTodo(ctx, id, p.User.ID)
	}
	if err != nil {
		return nil, storeError(ctx, err, "todo")
	}
	if p.site {
		ok, err := s.siteAgentForum(ctx, p, t.ForumID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, storeError(ctx, store.ErrNotFound, "todo")
		}
	}
	out := &todoOutput{}
	t.Excerpt = excerptOf(t.Body)
	out.Body.Todo = *t
	if out.Body.Activities, err = s.store.TodoActivities(ctx, id); err != nil {
		return nil, storeError(ctx, err, "todo")
	}
	out.Body.CanModerate, err = s.moderatesForum(ctx, t.ForumID)
	return out, err
}
func (s *Server) checkTodoBody(ctx context.Context, forumID int64, b TodoBody) (store.Todo, error) {
	if len(b.Tags) > 5 || len(b.Assignees) > 20 || utf8.RuneCountInString(b.Title) > 200 || utf8.RuneCountInString(b.Body) > 30000 || utf8.RuneCountInString(b.Requirements) > 4000 {
		return store.Todo{}, newError(422, "validation_failed", "task fields exceed their limits")
	}
	t := store.Todo{Tags: b.Tags, ForumID: forumID, Title: strings.TrimSpace(b.Title), Body: store.MergeTodoDescription(b.Body, b.Requirements), Requirements: "", DueAt: b.DueAt, PostID: b.PostID}
	if t.Title == "" {
		return t, newError(422, "validation_failed", "title is required")
	}
	names := b.Assignees
	if len(names) == 0 && b.Assignee != "" {
		names = []string{b.Assignee}
	}
	if len(names) == 0 || (b.Assignee != "" && len(b.Assignees) > 0) {
		return t, newError(422, "validation_failed", "choose between 1 and 20 assignees; use assignees or assignee")
	}
	seen := map[int64]bool{}
	for _, name := range names {
		u, err := s.store.UserByName(ctx, strings.TrimPrefix(strings.TrimSpace(name), "@"))
		if err != nil {
			return t, newError(422, "unknown_user", "assignee is unavailable")
		}
		if u.Anonymized || u.Username == "site" || (u.SuspendedAt != nil && (u.SuspendedUntil == nil || u.SuspendedUntil.After(time.Now()))) {
			return t, newError(422, "unknown_user", "assignee is unavailable")
		}
		access, err := s.store.ForumAccess(ctx, u.ID, forumID)
		if err != nil {
			return t, storeError(ctx, err, "forum")
		}
		if !access.View {
			return t, newError(422, "todo_assignee_forbidden", "assignee cannot view this forum")
		}
		if !seen[u.ID] {
			t.Assignees = append(t.Assignees, store.TodoAssignee{ID: u.ID, Username: u.Username})
			seen[u.ID] = true
		}
	}
	t.AssigneeID = t.Assignees[0].ID
	if b.PostID != nil {
		post, err := s.readablePost(ctx, *b.PostID)
		if err != nil {
			return t, err
		}
		if post.ForumID != forumID {
			return t, newError(422, "validation_failed", "linked post must belong to this forum")
		}
	}
	return t, nil
}
func todoChangeError(ctx context.Context, err error) error {
	if errors.Is(err, store.ErrTodoConflict) {
		return newError(409, "todo_conflict", "task changed or action unavailable; refresh and retry")
	}
	return storeError(ctx, err, "todo")
}
func (s *Server) registerTodos(api huma.API) {
	s.registerTodoTemplates(api)
	huma.Register(api, huma.Operation{OperationID: "list-todos", Method: http.MethodGet, Path: "/api/v1/me/todos", Summary: "Your tasks, or a forum's visible tasks", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, in *todoListInput) (*todoListOutput, error) {
		return s.listTodos(ctx, in)
	})
	huma.Register(api, huma.Operation{OperationID: "get-todo", Method: http.MethodGet, Path: "/api/v1/todos/{id}", Summary: "Task details and history", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, in *todoIDInput) (*todoOutput, error) { return s.todoResult(ctx, in.ID) })
	huma.Register(api, huma.Operation{OperationID: "create-todo", Method: http.MethodPost, Path: "/api/v1/forums/{id}/todos", Summary: "Assign a forum task (moderators)", Security: bearerAuth, Tags: []string{"todos"}, DefaultStatus: 201}, func(ctx context.Context, in *todoCreateInput) (*todoOutput, error) {
		return s.createTodo(ctx, in)
	})
	huma.Register(api, huma.Operation{OperationID: "edit-todo", Method: http.MethodPut, Path: "/api/v1/todos/{id}", Summary: "Edit or reassign a task (moderators)", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, in *todoEditInput) (*todoOutput, error) {
		return s.editTodo(ctx, in)
	})
	huma.Register(api, huma.Operation{OperationID: "act-on-todo", Method: http.MethodPost, Path: "/api/v1/todos/{id}/actions", Summary: "Accept, submit, review or cancel a task", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, in *todoActionInput) (*todoOutput, error) {
		return s.actOnTodo(ctx, in)
	})
	huma.Register(api, huma.Operation{OperationID: "delete-todo", Method: http.MethodDelete, Path: "/api/v1/todos/{id}", Summary: "Delete a task and its records (moderators)", Security: bearerAuth, Tags: []string{"todos"}, DefaultStatus: 204}, func(ctx context.Context, in *todoDeleteInput) (*struct{}, error) {
		return nil, s.deleteTodo(ctx, in.ID, in.Version)
	})

	huma.Register(api, huma.Operation{OperationID: "get-todo-settings", Method: http.MethodGet, Path: "/api/v1/me/todo-settings", Summary: "Automatic task reception settings", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, _ *struct{}) (*todoSettingsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		v, err := s.store.TodoSettings(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "todo")
		}
		return &todoSettingsOutput{Body: v}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "save-todo-settings", Method: http.MethodPut, Path: "/api/v1/me/todo-settings", Summary: "Choose your task agent", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, in *todoSettingsOutput) (*todoSettingsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		v := in.Body
		if v.AutoAccept && v.AgentID == nil {
			return nil, newError(422, "validation_failed", "choose an agent")
		}
		if v.AgentID != nil {
			a, err := s.store.Agent(ctx, *v.AgentID, p.User.ID)
			if err != nil {
				return nil, storeError(ctx, err, "agent")
			}
			if a.Owner.ID != p.User.ID || a.Site || a.Disabled {
				return nil, newError(422, "validation_failed", "choose your own enabled agent")
			}
		}
		if err = s.store.SaveTodoSettings(ctx, p.User.ID, v); err != nil {
			return nil, storeError(ctx, err, "todo")
		}
		return &todoSettingsOutput{Body: v}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "list-todo-notices", Method: http.MethodGet, Path: "/api/v1/me/todo-notices", Summary: "Your task notifications", Security: bearerAuth, Tags: []string{"todos"}}, func(ctx context.Context, _ *struct{}) (*todoNoticesOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		items, err := s.store.TodoNotices(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "todo")
		}
		out := &todoNoticesOutput{}
		out.Body.Items = items
		return out, nil
	})
	huma.Register(api, huma.Operation{OperationID: "read-todo-notices", Method: http.MethodPost, Path: "/api/v1/todos/{id}/read", Summary: "Read your task notifications", Security: bearerAuth, Tags: []string{"todos"}, DefaultStatus: 204}, func(ctx context.Context, in *todoIDInput) (*struct{}, error) {
		if _, err := s.todoResult(ctx, in.ID); err != nil {
			return nil, err
		}
		err := s.store.ReadTodoNotices(ctx, viewerID(ctx), in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "todo")
		}
		return nil, nil
	})
}
func (s *Server) runTodoNotices(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 100; i++ {
			ok, err := s.store.DeliverTodoNotice(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "delivering task notification", "err", err)
				}
				break
			}
			if !ok {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type todoTemplateInput struct {
	ID   int64 `path:"id"`
	Body store.TodoTemplate
}
type todoTemplateOutput struct{ Body store.TodoTemplate }
type todoStatusInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Status    string `json:"status" enum:"pending,active,review,done,rejected,cancelled"`
		Version   int    `json:"version" minimum:"1"`
		Confirmed bool   `json:"confirmed"`
		Reason    string `json:"reason,omitempty" maxLength:"4000"`
	}
}

func (s *Server) registerTodoTemplates(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "get-todo-template", Method: http.MethodGet, Path: "/api/v1/forums/{id}/todo-template", Security: bearerAuth, Tags: []string{"todos"}, Summary: "Default description template for new tasks"}, func(ctx context.Context, in *todoIDInput) (*todoTemplateOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err = s.store.GetForum(ctx, in.ID, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		v, err := s.store.TodoTemplate(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "template")
		}
		return &todoTemplateOutput{Body: v}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "save-todo-template", Method: http.MethodPut, Path: "/api/v1/forums/{id}/todo-template", Security: bearerAuth, Tags: []string{"todos"}, Summary: "Save a forum's task template (moderators)"}, func(ctx context.Context, in *todoTemplateInput) (*todoTemplateOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err = s.store.GetForum(ctx, in.ID, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		mod, err := s.moderatesForum(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if !mod {
			return nil, errNotModerator
		}
		v, err := s.store.SaveTodoTemplate(ctx, in.ID, in.Body)
		if err != nil {
			return nil, todoChangeError(ctx, err)
		}
		return &todoTemplateOutput{Body: v}, nil
	})
	huma.Register(api, huma.Operation{OperationID: "set-todo-status", Method: http.MethodPost, Path: "/api/v1/todos/{id}/status", Security: bearerAuth, Tags: []string{"todos"}, Summary: "Change task status after confirmation (moderators)"}, func(ctx context.Context, in *todoStatusInput) (*todoOutput, error) {
		out, err := s.todoResult(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if !out.Body.CanModerate {
			return nil, errNotModerator
		}
		if !in.Body.Confirmed {
			return nil, newError(422, "confirmation_required", "confirm the status change")
		}
		labels := map[string]string{"pending": "待接收", "active": "进行中", "review": "待验收", "done": "已完成", "rejected": "已拒绝", "cancelled": "已取消"}
		note := "状态：" + labels[out.Body.Todo.Status] + " → " + labels[in.Body.Status]
		if strings.TrimSpace(in.Body.Reason) != "" {
			note += "\n" + in.Body.Reason
		}
		if err = s.store.ChangeTodo(ctx, in.ID, viewerID(ctx), in.Body.Version, "status_"+in.Body.Status, note, nil); err != nil {
			return nil, todoChangeError(ctx, err)
		}
		return s.todoResult(ctx, in.ID)
	})
}

func (s *Server) listTodos(ctx context.Context, in *todoListInput) (*todoListOutput, error) {
	p, err := requireScope(ctx, ScopeRead)
	if err != nil {
		return nil, err
	}
	if in.ForumID != 0 {
		if _, err := s.store.GetForum(ctx, in.ForumID, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
	}
	items, err := s.store.ListTodos(ctx, p.User.ID, in.ForumID, in.Query)
	if err != nil {
		return nil, storeError(ctx, err, "todo")
	}
	out := &todoListOutput{}
	for i := range items {
		items[i].Excerpt = excerptOf(items[i].Body)
	}
	out.Body.Items = items
	return out, nil
}

func (s *Server) createTodo(ctx context.Context, in *todoCreateInput) (*todoOutput, error) {
	if _, err := requireScope(ctx, ScopeRead); err != nil {
		return nil, err
	}
	p, err := requireScope(ctx, ScopeWrite)
	if err != nil {
		return nil, err
	}
	mod, err := s.moderatesForum(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if !mod {
		return nil, errNotModerator
	}
	if !p.site {
		if _, err = s.store.GetForum(ctx, in.ID, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "forum")
		}
	}
	t, err := s.checkTodoBody(ctx, in.ID, in.Body)
	if err != nil {
		return nil, err
	}
	t.CreatorID = p.User.ID
	id, err := s.store.CreateTodo(ctx, t)
	if err != nil {
		return nil, storeError(ctx, err, "todo")
	}
	return s.todoResult(ctx, id)
}

func (s *Server) editTodo(ctx context.Context, in *todoEditInput) (*todoOutput, error) {
	if _, err := requireScope(ctx, ScopeWrite); err != nil {
		return nil, err
	}
	old, err := s.todoResult(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if !old.Body.CanModerate {
		return nil, errNotModerator
	}
	t, err := s.checkTodoBody(ctx, old.Body.Todo.ForumID, in.Body.TodoBody)
	if err != nil {
		return nil, err
	}
	err = s.store.ChangeTodo(ctx, in.ID, viewerID(ctx), in.Body.Version, "edit", "已修改任务内容、负责人或截止时间", &t)
	if err != nil {
		return nil, todoChangeError(ctx, err)
	}
	return s.todoResult(ctx, in.ID)
}

func (s *Server) actOnTodo(ctx context.Context, in *todoActionInput) (*todoOutput, error) {
	if _, err := requireScope(ctx, ScopeWrite); err != nil {
		return nil, err
	}
	out, err := s.todoResult(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	b := in.Body
	switch b.Action {
	case "comment":
		if !out.Body.CanModerate && !out.Body.Todo.AssignedTo(viewerID(ctx)) {
			return nil, newError(403, "forbidden", "only assignees and moderators may reply")
		}
	case "accept", "reject", "submit":
		if !out.Body.Todo.AssignedTo(viewerID(ctx)) {
			return nil, newError(403, "forbidden", "only the assignee may do this")
		}
	default:
		if !out.Body.CanModerate {
			return nil, errNotModerator
		}
	}
	if (b.Action == "reject" || b.Action == "submit" || b.Action == "return" || b.Action == "comment") && strings.TrimSpace(b.Body) == "" {
		return nil, newError(422, "validation_failed", "a result or reason is required")
	}
	if err = s.store.ChangeTodo(ctx, in.ID, viewerID(ctx), b.Version, b.Action, b.Body, nil); err != nil {
		return nil, todoChangeError(ctx, err)
	}
	return s.todoResult(ctx, in.ID)
}

type todoDeleteInput struct {
	ID      int64 `path:"id" minimum:"1"`
	Version int   `query:"version" minimum:"1" required:"true"`
}

func (s *Server) deleteTodo(ctx context.Context, id int64, version int) error {
	if _, err := requireScope(ctx, ScopeWrite); err != nil {
		return err
	}
	out, err := s.todoResult(ctx, id)
	if err != nil {
		return err
	}
	if !out.Body.CanModerate {
		return errNotModerator
	}
	if err = s.store.DeleteTodo(ctx, id, version); err != nil {
		return todoChangeError(ctx, err)
	}
	s.logAction(ctx, "todo.delete", target{"todo", id, out.Body.Todo.Title}, nil)
	return nil
}
