package api

import (
	"context"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// The record of what administrators and moderators do. Each handler that
// changes something on someone else's behalf notes it here once it has
// succeeded; the note is kept for administrators to read.

// A target is what an action was done to.
type target struct {
	kind  string
	id    int64
	label string
}

func userTarget(u *store.User) target   { return target{"user", u.ID, u.Username} }
func postTarget(p *store.Post) target   { return target{"post", p.ID, p.Title} }
func forumTarget(f *store.Forum) target { return target{"forum", f.ID, f.Name} }

// logAction records what the caller just did. The action itself has
// succeeded by now, so failing to record it is reported in the log, not to
// the caller.
func (s *Server) logAction(ctx context.Context, action string, t target, details map[string]any) {
	var actor int64
	if p := currentPrincipal(ctx); p != nil {
		actor = p.User.ID
	}
	s.logActionBy(ctx, actor, action, t, details)
}

// logActionBy is logAction for an actor named outright: 0 for the server
// acting by a rule.
func (s *Server) logActionBy(ctx context.Context, actor int64, action string, t target, details map[string]any) {
	err := s.store.RecordStaffAction(context.WithoutCancel(ctx), store.NewStaffAction{
		ActorID: actor, Action: action, TargetKind: t.kind, TargetID: t.id, Target: t.label, Details: details,
	})
	if err != nil {
		slog.Error("record staff action", "err", err, "action", action, "target", t.label)
	}
	name := logx.StaffAction
	switch action {
	case "auto.mute":
		name = logx.AccountAutoMuted
	case "auto.hide", "auto.review":
		name = logx.ContentAutoHidden
	}
	e := logx.Event{Name: name, Code: action, System: actor == 0, Attrs: logx.Attrs{"details": details}}.Target(t.kind, t.id, t.label)
	if name == logx.StaffAction && actor != 0 {
		e.Attrs["actor_id"] = actor
	}
	if r, ok := details["reporters"]; ok {
		e.Attrs["reporters"] = r
	}
	logx.Emit(ctx, e)
}

// changes lists the fields of details that are set, for noting what a
// patch changed without the fields it left alone.
func changes(fields map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range fields {
		switch v := v.(type) {
		case nil:
		case *string:
			if v != nil {
				out[k] = *v
			}
		case *int:
			if v != nil {
				out[k] = *v
			}
		case *int64:
			if v != nil {
				out[k] = *v
			}
		case *bool:
			if v != nil {
				out[k] = *v
			}
		default:
			out[k] = v
		}
	}
	return out
}

type staffActionsInput struct {
	PageInput
	Actor      string `query:"actor" maxLength:"32" doc:"Only what this user did."`
	Action     string `query:"action" maxLength:"40" doc:"One action, or a kind with a trailing dot: user. for everything done to users."`
	TargetKind string `query:"target_kind" maxLength:"20"`
	TargetID   int64  `query:"target_id" minimum:"1"`
}

type staffActionsOutput struct {
	Body struct {
		Items      []store.StaffAction `json:"items"`
		NextCursor string              `json:"next_cursor,omitempty"`
	}
}

func (s *Server) registerStaff(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-staff-actions",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/actions",
		Summary:     "What administrators and moderators did, newest first (administrators)",
		Description: "Every change made to users, content, forums, groups, badges, tags, invites, tokens and settings, with who made it and what changed. " +
			"Actions without an actor were taken by the server by a rule.",
		Tags:     []string{"administration"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *staffActionsInput) (*staffActionsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		f := store.StaffActionFilter{Action: in.Action, TargetKind: in.TargetKind, TargetID: in.TargetID}
		if in.Actor != "" {
			actor, err := s.store.UserByName(ctx, in.Actor)
			if err != nil {
				return nil, storeError(ctx, err, "user")
			}
			f.ActorID = actor.ID
		}
		actions, err := s.store.ListStaffActions(ctx, f, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "action")
		}
		out := &staffActionsOutput{}
		if len(actions) > in.Limit {
			actions = actions[:in.Limit]
			out.Body.NextCursor = encodeCursor(actions[len(actions)-1].ID)
		}
		out.Body.Items = actions
		return out, nil
	})
}
