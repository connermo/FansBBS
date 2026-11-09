package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type TodoAssignee struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
	Accepted    bool   `json:"accepted"`
}

type Todo struct {
	Tags              []string       `json:"tags"`
	Assignees         []TodoAssignee `json:"assignees"`
	CreatorAvatarURL  string         `json:"creator_avatar_url"`
	CreatorName       string         `json:"creator_name"`
	CreatorUsername   string         `json:"creator_username"`
	RelatedTitle      string         `json:"related_title"`
	RelatedTags       []string       `json:"related_tags"`
	Accepted          bool           `json:"accepted"`
	AssigneeAvatarURL string         `json:"assignee_avatar_url"`
	Excerpt           string         `json:"excerpt"`
	ID                int64          `json:"id"`
	ForumID           int64          `json:"forum_id"`
	CreatorID         int64          `json:"creator_id"`
	AssigneeID        int64          `json:"assignee_id"`
	Title             string         `json:"title"`
	Body              string         `json:"body"`
	Requirements      string         `json:"requirements"`
	PostID            *int64         `json:"post_id"`
	DueAt             *time.Time     `json:"due_at"`
	Status            string         `json:"status"`
	Version           int            `json:"version"`
	AgentID           *int64         `json:"agent_id"`
	ChatID            *int64         `json:"chat_id"`
	AgentAvailable    bool           `json:"agent_available"`
	ForumName         string         `json:"forum_name"`
	Assignee          string         `json:"assignee"`
	AssigneeName      string         `json:"assignee_name"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}
type TodoActivity struct {
	ActorID        int64     `json:"actor_id"`
	ActorUsername  string    `json:"actor_username"`
	ActorAvatarURL string    `json:"actor_avatar_url"`
	ID             int64     `json:"id"`
	Actor          string    `json:"actor"`
	Action         string    `json:"action"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"created_at"`
}
type TodoSettings struct {
	AutoAccept bool   `json:"auto_accept"`
	AgentID    *int64 `json:"agent_id"`
}
type TodoNotice struct {
	ID        int64     `json:"id"`
	TodoID    int64     `json:"todo_id"`
	ForumID   int64     `json:"forum_id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}

var ErrTodoConflict = errors.New("todo changed or action unavailable")

func (t *Todo) AssignedTo(id int64) bool {
	for _, a := range t.Assignees {
		if a.ID == id {
			return true
		}
	}
	return false
}

var todoSelect = `SELECT row_to_json(x) FROM (SELECT t.*, ARRAY(SELECT tg.name FROM todo_tags tt JOIN todo_labels tg ON tg.id=tt.tag_id WHERE tt.todo_id=t.id ORDER BY lower(tg.name)) AS tags, COALESCE(members.accepted,false) AS accepted, members.assignees,
 mine.agent_id AS agent_id,mine.chat_id AS chat_id,
 EXISTS(SELECT 1 FROM agents a JOIN todo_settings s ON s.agent_id=a.id WHERE a.id=mine.agent_id AND a.owner_id=$1 AND a.deleted_at IS NULL AND a.disabled_at IS NULL AND s.user_id=$1 AND s.auto_accept) AS agent_available,
 f.name AS forum_name,u.username AS assignee,u.display_name AS assignee_name,u.avatar_url AS assignee_avatar_url,cu.display_name AS creator_name,cu.username AS creator_username,cu.avatar_url AS creator_avatar_url,COALESCE(linked.title,'') AS related_title,COALESCE(linked.tags,'{}'::text[]) AS related_tags FROM forum_todos t JOIN forums f ON f.id=t.forum_id JOIN users u ON u.id=t.assignee_id JOIN users cu ON cu.id=t.creator_id
 LEFT JOIN forum_todo_assignees mine ON mine.todo_id=t.id AND mine.user_id=$1
 LEFT JOIN LATERAL (SELECT jsonb_agg(jsonb_build_object('id',au.id,'username',au.username,'display_name',au.display_name,'avatar_url',au.avatar_url,'accepted',ta.accepted) ORDER BY ta.position,ta.user_id) AS assignees,bool_or(ta.accepted) AS accepted FROM forum_todo_assignees ta JOIN users au ON au.id=ta.user_id WHERE ta.todo_id=t.id) members ON true
 LEFT JOIN LATERAL (SELECT p.title,` + postTags + ` AS tags FROM posts p WHERE p.id=t.post_id AND ` + Listed + ` AND ` + readable("$1") + `) linked ON true WHERE `

const todoMember = `EXISTS(SELECT 1 FROM forum_todo_assignees ta WHERE ta.todo_id=t.id AND ta.user_id=$1)`
const todoVisible = `t.forum_id IN (SELECT forum_id FROM forum_permits($1) WHERE view AND (moderate OR ` + todoMember + `))`

func scanTodo(row pgx.Row) (*Todo, error) {
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var t Todo
	return &t, json.Unmarshal(raw, &t)
}
func (s *Store) ListTodos(ctx context.Context, userID, forumID int64, query ...string) ([]Todo, error) {
	return s.listTodos(ctx, userID, forumID, true, nil, query...)
}
func (s *Store) ListAccessibleTodos(ctx context.Context, userID, forumID int64, query string) ([]Todo, error) {
	return s.listTodos(ctx, userID, forumID, false, nil, query)
}
func (s *Store) ListSiteTodos(ctx context.Context, userID, forumID int64, query string, forums []int64) ([]Todo, error) {
	if forums == nil {
		forums = []int64{}
	}
	return s.listTodos(ctx, userID, forumID, false, forums, query)
}
func (s *Store) listTodos(ctx context.Context, userID, forumID int64, mineOnly bool, siteForums []int64, query ...string) ([]Todo, error) {
	rows, err := s.pool.Query(ctx, todoSelect+todoToolVisibility("$5")+` AND ($2::bigint=0 OR t.forum_id=$2) AND (NOT $4::boolean OR $2::bigint<>0 OR `+todoMember+`) ORDER BY t.id DESC) x WHERE NOT EXISTS (SELECT 1 FROM regexp_split_to_table(lower(trim($3)), '\s+') term WHERE strpos(lower(concat_ws(' ',x.title,x.body,x.requirements,array_to_string(x.tags,' '),x.assignee,x.assignee_name,(SELECT string_agg(concat_ws(' ',a->>'username',a->>'display_name'),' ') FROM jsonb_array_elements(x.assignees) a),x.creator_name,x.creator_username,x.forum_name,x.related_title,array_to_string(x.related_tags,' '))),ltrim(term,'@#'))=0)`, userID, forumID, strings.Join(query, " "), mineOnly, siteForums)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Todo{}
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// A nil scope uses the user's ordinary task permissions. A non-nil scope is
// reserved for a site agent's explicitly configured forum boundaries.
func todoToolVisibility(arg string) string {
	return `((` + arg + `::bigint[] IS NULL AND ` + todoVisible + `) OR (` + arg + `::bigint[] IS NOT NULL AND EXISTS(SELECT 1 FROM forums sf WHERE sf.id=t.forum_id AND (sf.id=ANY(` + arg + `::bigint[]) OR sf.parent_id=ANY(` + arg + `::bigint[])))))`
}
func (s *Store) GetTodo(ctx context.Context, id, userID int64, scope ...[]int64) (*Todo, error) {
	var forums []int64
	if len(scope) > 0 {
		forums = scope[0]
		if forums == nil {
			forums = []int64{}
		}
	}
	return scanTodo(s.pool.QueryRow(ctx, todoSelect+todoToolVisibility("$3")+` AND t.id=$2) x`, userID, id, forums))
}
func (s *Store) TodoActivities(ctx context.Context, id int64) ([]TodoActivity, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id,u.display_name,a.action,a.body,a.created_at,u.id,u.username,u.avatar_url FROM todo_activities a JOIN users u ON u.id=a.actor_id WHERE todo_id=$1 ORDER BY a.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TodoActivity{}
	for rows.Next() {
		var a TodoActivity
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.Body, &a.CreatedAt, &a.ActorID, &a.ActorUsername, &a.ActorAvatarURL); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Store) TodoSettings(ctx context.Context, userID int64) (TodoSettings, error) {
	var v TodoSettings
	err := s.pool.QueryRow(ctx, `SELECT auto_accept,agent_id FROM todo_settings WHERE user_id=$1`, userID).Scan(&v.AutoAccept, &v.AgentID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return v, err
}
func (s *Store) SaveTodoSettings(ctx context.Context, userID int64, v TodoSettings) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO todo_settings(user_id,auto_accept,agent_id) VALUES($1,$2,$3) ON CONFLICT(user_id) DO UPDATE SET auto_accept=excluded.auto_accept,agent_id=excluded.agent_id`, userID, v.AutoAccept, v.AgentID)
	return err
}
func todoNotice(ctx context.Context, tx pgx.Tx, t *Todo, userID int64, body string) error {
	_, err := tx.Exec(ctx, `INSERT INTO todo_notices(todo_id,user_id,body) VALUES($1,$2,$3)`, t.ID, userID, body)
	return err
}
func scheduleTodo(ctx context.Context, tx pgx.Tx, t *Todo) error {
	if _, err := tx.Exec(ctx, `UPDATE todo_notices SET cancelled=true WHERE todo_id=$1 AND reminder AND delivered_at IS NULL`, t.ID); err != nil {
		return err
	}
	if t.DueAt == nil || (t.Status != "pending" && t.Status != "active") {
		return nil
	}
	for _, offset := range []time.Duration{-24 * time.Hour, 0, 24 * time.Hour, 48 * time.Hour, 72 * time.Hour} {
		at := t.DueAt.Add(offset)
		if !at.After(time.Now()) {
			continue
		}
		text := "任务即将到期，请及时处理"
		if offset == 0 {
			text = "任务已到截止时间，请及时提交"
		}
		if offset > 0 {
			text = "任务已逾期，请及时处理"
		}
		if _, err := tx.Exec(ctx, `INSERT INTO todo_notices(todo_id,user_id,body,deliver_at,reminder) SELECT $1,user_id,$2,$3,true FROM forum_todo_assignees WHERE todo_id=$1`, t.ID, text, at); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) CreateTodo(ctx context.Context, t Todo) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `INSERT INTO forum_todos(forum_id,creator_id,assignee_id,title,body,requirements,post_id,due_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, t.ForumID, t.CreatorID, t.AssigneeID, t.Title, t.Body, t.Requirements, t.PostID, t.DueAt).Scan(&t.ID)
	if err != nil {
		return 0, err
	}
	if err = setContentTags(ctx, tx, t.ID, t.Tags, "todo_tags", "todo_id"); err != nil {
		return 0, err
	}
	t.Status = "pending"
	if _, err = tx.Exec(ctx, `INSERT INTO todo_activities(todo_id,actor_id,action) VALUES($1,$2,'created')`, t.ID, t.CreatorID); err != nil {
		return 0, err
	}
	if len(t.Assignees) == 0 {
		t.Assignees = []TodoAssignee{{ID: t.AssigneeID}}
	}
	for i, a := range t.Assignees {
		if _, err = tx.Exec(ctx, `INSERT INTO forum_todo_assignees(todo_id,user_id,position) VALUES($1,$2,$3)`, t.ID, a.ID, i); err != nil {
			return 0, err
		}
		if err = todoNotice(ctx, tx, &t, a.ID, "你收到一项新的板块任务"); err != nil {
			return 0, err
		}
	}
	if err = scheduleTodo(ctx, tx, &t); err != nil {
		return 0, err
	}
	return t.ID, tx.Commit(ctx)
}

// Every mutation locks the task and checks the expected version and allowed
// transition. The history, notification and reminder changes are atomic.
func (s *Store) ChangeTodo(ctx context.Context, id, actor int64, version int, action, body string, patch *Todo) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	t, err := scanTodo(tx.QueryRow(ctx, `SELECT row_to_json(t) FROM (SELECT * FROM forum_todos WHERE id=$1 FOR UPDATE) t`, id))
	if err != nil {
		return err
	}
	if t.Version != version {
		return ErrTodoConflict
	}
	next, ok := TodoTransition(t.Status, action)
	if !ok {
		return ErrTodoConflict
	}
	var raw []byte
	if err = tx.QueryRow(ctx, `SELECT COALESCE(json_agg(x),'[]') FROM (SELECT a.user_id AS id,u.username,a.accepted FROM forum_todo_assignees a JOIN users u ON u.id=a.user_id WHERE a.todo_id=$1 ORDER BY a.position,a.user_id) x`, id).Scan(&raw); err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &t.Assignees); err != nil {
		return err
	}
	if action == "accept" || action == "reject" || action == "submit" {
		if !t.AssignedTo(actor) {
			return ErrTodoConflict
		}
	}
	if action == "accept" {
		for _, a := range t.Assignees {
			if a.ID == actor && a.Accepted {
				return ErrTodoConflict
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE forum_todo_assignees SET accepted=true WHERE todo_id=$1 AND user_id=$2`, id, actor); err != nil {
			return err
		}
	}
	if patch != nil {
		if err = setContentTags(ctx, tx, id, patch.Tags, "todo_tags", "todo_id"); err != nil {
			return err
		}
		due := func(v *time.Time) string {
			if v == nil {
				return "未设置"
			}
			return v.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")
		}
		names := func(list []TodoAssignee) string {
			out := []string{}
			for _, a := range list {
				out = append(out, "@"+a.Username)
			}
			return strings.Join(out, "、")
		}
		if len(patch.Assignees) == 0 {
			patch.Assignees = []TodoAssignee{{ID: patch.AssigneeID}}
		}
		body = fmt.Sprintf("标题：%s → %s\n负责人：%s → %s\n截止时间：%s → %s", t.Title, patch.Title, names(t.Assignees), names(patch.Assignees), due(t.DueAt), due(patch.DueAt))
		if t.Body != patch.Body {
			body += "\n原说明：" + t.Body + "\n新说明：" + patch.Body
		}
		ids := []int64{}
		retainedAccepted := false
		changed := len(t.Assignees) != len(patch.Assignees)
		for i, a := range patch.Assignees {
			ids = append(ids, a.ID)
			found := false
			for _, old := range t.Assignees {
				if old.ID == a.ID {
					found = true
					retainedAccepted = retainedAccepted || old.Accepted
				}
			}
			if !found {
				changed = true
			}
			if _, err = tx.Exec(ctx, `INSERT INTO forum_todo_assignees(todo_id,user_id,position) VALUES($1,$2,$3) ON CONFLICT(todo_id,user_id) DO UPDATE SET position=excluded.position`, id, a.ID, i); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `DELETE FROM forum_todo_assignees WHERE todo_id=$1 AND NOT(user_id=ANY($2::bigint[]))`, id, ids); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE todo_notices SET cancelled=true WHERE todo_id=$1 AND delivered_at IS NULL AND NOT(user_id=ANY($2::bigint[])) AND user_id<>$3`, id, ids, t.CreatorID); err != nil {
			return err
		}
		if changed && !retainedAccepted {
			next = "pending"
		}
		t.Title = patch.Title
		t.Body = patch.Body
		t.Requirements = patch.Requirements
		t.DueAt = patch.DueAt
		t.PostID = patch.PostID
		t.AssigneeID = patch.AssigneeID
		t.Assignees = patch.Assignees
	}
	if action == "status_pending" || (next == "pending" && t.Status != "pending") {
		if _, err = tx.Exec(ctx, `UPDATE forum_todo_assignees SET accepted=false,agent_id=NULL,chat_id=NULL WHERE todo_id=$1`, id); err != nil {
			return err
		}
	}
	t.Status = next
	_, err = tx.Exec(ctx, `UPDATE forum_todos SET status=$2,title=$3,body=$4,requirements=$5,due_at=$6,post_id=$7,assignee_id=$8,agent_id=(SELECT agent_id FROM forum_todo_assignees WHERE todo_id=$1 AND user_id=$8),chat_id=(SELECT chat_id FROM forum_todo_assignees WHERE todo_id=$1 AND user_id=$8),version=version+1,updated_at=now() WHERE id=$1`, id, next, t.Title, t.Body, t.Requirements, t.DueAt, t.PostID, t.AssigneeID)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO todo_activities(todo_id,actor_id,action,body) VALUES($1,$2,$3,$4)`, id, actor, action, body); err != nil {
		return err
	}
	recipients := map[int64]bool{t.CreatorID: true}
	for _, a := range t.Assignees {
		recipients[a.ID] = true
	}
	for recipient := range recipients {
		if recipient != actor {
			notice := "任务状态或内容已更新"
			if action == "comment" {
				notice = "任务有新回复"
			}
			if err = todoNotice(ctx, tx, t, recipient, notice); err != nil {
				return err
			}
		}
	}

	if action != "comment" {
		if err = scheduleTodo(ctx, tx, t); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
func TodoTransition(status, action string) (string, bool) {
	if strings.HasPrefix(action, "status_") {
		next := strings.TrimPrefix(action, "status_")
		switch next {
		case "pending", "active", "review", "done", "rejected", "cancelled":
			return next, next != status
		}
		return "", false
	}

	switch action {
	case "comment":
		return status, true
	case "accept":
		return "active", status == "pending" || status == "active"
	case "reject":
		return "rejected", status == "pending"
	case "submit":
		return "review", status == "active"
	case "approve":
		return "done", status == "review"
	case "return":
		return "active", status == "review"
	case "cancel":
		return "cancelled", status != "done" && status != "cancelled"
	case "edit":
		if status == "rejected" {
			return "pending", true
		}
		return status, status != "done" && status != "cancelled"
	}
	return "", false
}
func (s *Store) TodoNotices(ctx context.Context, userID int64) ([]TodoNotice, error) {
	rows, err := s.pool.Query(ctx, `SELECT n.id,t.id,t.forum_id,t.title,n.body,n.read_at IS NOT NULL,n.delivered_at FROM todo_notices n JOIN forum_todos t ON t.id=n.todo_id WHERE n.user_id=$1 AND n.delivered_at IS NOT NULL AND NOT n.cancelled AND t.forum_id IN(SELECT forum_id FROM forum_permits($1) WHERE view AND (moderate OR `+todoMember+`)) ORDER BY n.delivered_at DESC,n.id DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TodoNotice{}
	for rows.Next() {
		var n TodoNotice
		if err = rows.Scan(&n.ID, &n.TodoID, &n.ForumID, &n.Title, &n.Body, &n.Read, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
func (s *Store) ReadTodoNotices(ctx context.Context, userID, todoID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE todo_notices SET read_at=now() WHERE user_id=$1 AND todo_id=$2 AND delivered_at IS NOT NULL`, userID, todoID)
	return err
}

// One durable delivery at a time, with a row lock shared across instances.
// Access is rechecked at delivery time. No model invocation is needed.
func (s *Store) DeliverTodoNotice(ctx context.Context) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var nid, tid, uid int64
	var body string
	err = tx.QueryRow(ctx, `SELECT id,todo_id,user_id,body FROM todo_notices WHERE delivered_at IS NULL AND NOT cancelled AND deliver_at<=now() ORDER BY deliver_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&nid, &tid, &uid, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	t, err := scanTodo(tx.QueryRow(ctx, `SELECT row_to_json(t) FROM (SELECT * FROM forum_todos WHERE id=$1 FOR UPDATE) t`, tid))
	if err != nil {
		return false, err
	}
	var allowed bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM forum_permits($1) WHERE forum_id=$2 AND view AND (moderate OR EXISTS(SELECT 1 FROM forum_todo_assignees WHERE todo_id=$3 AND user_id=$1))) AND EXISTS(SELECT 1 FROM users WHERE id=$1 AND anonymized_at IS NULL AND (suspended_at IS NULL OR suspended_until<=now()))`, uid, t.ForumID, tid).Scan(&allowed)
	if err != nil {
		return false, err
	}
	if !allowed {
		_, err = tx.Exec(ctx, `UPDATE todo_notices SET cancelled=true WHERE id=$1`, nid)
		if err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	var member, accepted bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM forum_todo_assignees WHERE todo_id=$1 AND user_id=$2),COALESCE((SELECT accepted FROM forum_todo_assignees WHERE todo_id=$1 AND user_id=$2),false),(SELECT agent_id FROM forum_todo_assignees WHERE todo_id=$1 AND user_id=$2),(SELECT chat_id FROM forum_todo_assignees WHERE todo_id=$1 AND user_id=$2)`, tid, uid).Scan(&member, &accepted, &t.AgentID, &t.ChatID)
	if err != nil {
		return false, err
	}
	if member && (t.Status == "pending" || t.Status == "active") {
		var aid *int64
		err = tx.QueryRow(ctx, `SELECT (SELECT a.id FROM todo_settings s JOIN agents a ON a.id=s.agent_id WHERE s.user_id=$1 AND s.auto_accept AND a.owner_id=$1 AND NOT EXISTS(SELECT 1 FROM users owner WHERE owner.id=a.owner_id AND owner.system) AND a.deleted_at IS NULL AND a.disabled_at IS NULL)`, uid).Scan(&aid)
		if err != nil {
			return false, err
		}
		if aid != nil {
			if t.ChatID != nil && (t.AgentID == nil || *t.AgentID != *aid) {
				t.ChatID = nil
			}
			if t.ChatID != nil {
				var live bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_chats WHERE id=$1 AND deleted_at IS NULL)`, t.ChatID).Scan(&live); err != nil {
					return false, err
				}
				if !live {
					t.ChatID = nil
				}
			}
			if t.ChatID == nil {
				var cid int64
				err = tx.QueryRow(ctx, `INSERT INTO agent_chats(agent_id,user_id,title) VALUES($1,$2,$3) RETURNING id`, aid, uid, "待办 · "+t.Title).Scan(&cid)
				if err != nil {
					return false, err
				}
				t.ChatID = &cid
			}
			if !accepted {
				if _, err = tx.Exec(ctx, `INSERT INTO todo_activities(todo_id,actor_id,action) VALUES($1,$2,'auto_accept')`, tid, uid); err != nil {
					return false, err
				}
				body += "，已由你的 Agent 自动接收"
			}
			wasPending := t.Status == "pending"
			t.Status = "active"
			result, err := tx.Exec(ctx, `UPDATE forum_todo_assignees SET accepted=true,agent_id=$3,chat_id=$4 WHERE todo_id=$1 AND user_id=$2 AND (accepted,agent_id,chat_id) IS DISTINCT FROM (true,$3::bigint,$4::bigint)`, tid, uid, aid, t.ChatID)
			if err != nil {
				return false, err
			}
			if result.RowsAffected() > 0 || wasPending {
				if _, err = tx.Exec(ctx, `UPDATE forum_todos SET status=$2,version=version+1,updated_at=now(),agent_id=CASE WHEN assignee_id=$3 THEN $4 ELSE agent_id END,chat_id=CASE WHEN assignee_id=$3 THEN $5 ELSE chat_id END WHERE id=$1`, tid, t.Status, uid, aid, t.ChatID); err != nil {
					return false, err
				}
			}

			title := strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "!", "\\!", "`", "\\`").Replace(t.Title)
			deadline := "未设截止时间"
			if t.DueAt != nil {
				deadline = t.DueAt.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")
			}
			message := fmt.Sprintf("板块待办 #%d · %s\n\n%s\n\n截止：%s\n\n[查看任务详情](/f/%d/todos/%d)", tid, title, body, deadline, t.ForumID, tid)
			if _, err = tx.Exec(ctx, `INSERT INTO agent_messages(chat_id,role,body_md,status) VALUES($1,'assistant',$2,'done')`, t.ChatID, message); err != nil {
				return false, err
			}
			if _, err = tx.Exec(ctx, `UPDATE agent_chats SET last_message_at=now() WHERE id=$1`, t.ChatID); err != nil {
				return false, err
			}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE todo_notices SET delivered_at=now(),body=$2 WHERE id=$1`, nid, body)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

const DefaultTodoTemplate = ""

type TodoTemplate struct {
	Template string `json:"template" maxLength:"30000"`
	Version  int    `json:"version" minimum:"0"`
}

func (s *Store) TodoTemplate(ctx context.Context, forumID int64) (TodoTemplate, error) {
	v := TodoTemplate{Template: DefaultTodoTemplate}
	err := s.pool.QueryRow(ctx, `SELECT template,version FROM forum_todo_templates WHERE forum_id=$1`, forumID).Scan(&v.Template, &v.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return v, err
}
func (s *Store) SaveTodoTemplate(ctx context.Context, forumID int64, v TodoTemplate) (TodoTemplate, error) {
	var out TodoTemplate
	err := s.pool.QueryRow(ctx, `INSERT INTO forum_todo_templates(forum_id,template) SELECT $1,$2 WHERE $3::int=0
 ON CONFLICT(forum_id) DO NOTHING RETURNING template,version`, forumID, v.Template, v.Version).Scan(&out.Template, &out.Version)
	if v.Version > 0 {
		err = s.pool.QueryRow(ctx, `UPDATE forum_todo_templates SET template=$2,version=version+1,updated_at=now() WHERE forum_id=$1 AND version=$3 RETURNING template,version`, forumID, v.Template, v.Version).Scan(&out.Template, &out.Version)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrTodoConflict
	}
	return out, err
}
func MergeTodoDescription(body, requirements string) string {
	requirements = strings.TrimSpace(requirements)
	if requirements == "" || strings.HasSuffix(strings.TrimSpace(body), requirements) {
		return body
	}
	return strings.TrimSpace(body) + "\n\n## 验收要求\n\n" + requirements
}

// DeleteTodo removes the task atomically, including reminders and handling records.
func (s *Store) DeleteTodo(ctx context.Context, id int64, version int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var current int
	if err = tx.QueryRow(ctx, `SELECT version FROM forum_todos WHERE id=$1 FOR UPDATE`, id).Scan(&current); err != nil {
		return err
	}
	if current != version {
		return ErrTodoConflict
	}
	for _, table := range []string{"todo_notices", "todo_activities"} {
		if _, err = tx.Exec(ctx, `DELETE FROM `+table+` WHERE todo_id=$1`, id); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM forum_todos WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
