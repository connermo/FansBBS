package store

import (
	"context"
	"time"
)

// A StaffAction is one thing an administrator or moderator did, or the
// server did by a rule: changing a role, hiding a post, editing a setting.
type StaffAction struct {
	ID int64 `json:"id"`
	// Actor is nil for what the server did on its own.
	Actor      *Author `json:"actor,omitempty"`
	Action     string  `json:"action" doc:"What was done, as kind.verb: user.suspend, post.hide, setting.change."`
	TargetKind string  `json:"target_kind,omitempty" doc:"user, post, comment, forum, forum_group, group, badge, tag, tag_group, invite, token, report, setting, word."`
	TargetID   int64   `json:"target_id,omitempty"`
	// Target names the target as it was then: a username, a title, a key.
	Target    string         `json:"target,omitempty"`
	Details   map[string]any `json:"details,omitempty" doc:"What changed: usually the new value under each field, with the previous one under previous."`
	CreatedAt time.Time      `json:"created_at"`
}

type NewStaffAction struct {
	// ActorID 0 is the server itself.
	ActorID    int64
	Action     string
	TargetKind string
	TargetID   int64
	Target     string
	Details    map[string]any
}

func (s *Store) RecordStaffAction(ctx context.Context, n NewStaffAction) error {
	var actor, target *int64
	if n.ActorID != 0 {
		actor = &n.ActorID
	}
	if n.TargetID != 0 {
		target = &n.TargetID
	}
	var details any
	if len(n.Details) > 0 {
		details = n.Details
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO staff_actions (actor_id, action, target_kind, target_id, target, details) VALUES ($1, $2, $3, $4, $5, $6)`,
		actor, n.Action, n.TargetKind, target, n.Target, details)
	return err
}

// StaffActionFilter narrows a listing. Zero fields do not filter; Action
// matches whole, or everything of a kind when it ends in a dot.
type StaffActionFilter struct {
	ActorID    int64
	Action     string
	TargetKind string
	TargetID   int64
}

// ListStaffActions returns actions newest first, with IDs below before.
func (s *Store) ListStaffActions(ctx context.Context, f StaffActionFilter, before int64, limit int) ([]StaffAction, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, u.id, u.username, u.display_name, u.avatar_url, a.action, a.target_kind, a.target_id, a.target, a.details, a.created_at
		 FROM staff_actions a LEFT JOIN users u ON u.id = a.actor_id
		 WHERE ($1::bigint = 0 OR a.actor_id = $1)
		   AND ($2 = '' OR a.action = $2 OR (right($2, 1) = '.' AND left(a.action, length($2)) = $2))
		   AND ($3 = '' OR a.target_kind = $3) AND ($4::bigint = 0 OR a.target_id = $4)
		   AND ($5::bigint = 0 OR a.id < $5)
		 ORDER BY a.id DESC LIMIT $6`, f.ActorID, f.Action, f.TargetKind, f.TargetID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actions := []StaffAction{}
	for rows.Next() {
		var a StaffAction
		var actorID *int64
		var username, displayName, avatar *string
		var targetID *int64
		if err := rows.Scan(&a.ID, &actorID, &username, &displayName, &avatar, &a.Action, &a.TargetKind, &targetID, &a.Target, &a.Details, &a.CreatedAt); err != nil {
			return nil, err
		}
		if actorID != nil {
			a.Actor = &Author{ID: *actorID, Username: *username, DisplayName: *displayName, AvatarURL: *avatar}
		}
		if targetID != nil {
			a.TargetID = *targetID
		}
		actions = append(actions, a)
	}
	return actions, rows.Err()
}
