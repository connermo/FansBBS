package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrGroupClosed is returned when a message is sent to a group that takes
// messages only from its members.
var ErrGroupClosed = errors.New("group does not take messages from outside")

// GroupRef names a group.
type GroupRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Conversation is a private exchange between users and groups.
type Conversation struct {
	ID        int64      `json:"id"`
	Title     string     `json:"title"`
	CreatedBy Author     `json:"created_by"`
	Users     []Author   `json:"users" doc:"Users taking part, the one who started it included."`
	Groups    []GroupRef `json:"groups" doc:"Groups taking part: all their members can read and reply."`
	// LastMessage is the newest message that has not been deleted.
	LastMessage   *MessageExcerpt `json:"last_message,omitempty"`
	MessageCount  int             `json:"message_count"`
	UnreadCount   int             `json:"unread_count" doc:"Messages from others that you have not read."`
	CreatedAt     time.Time       `json:"created_at"`
	LastMessageAt time.Time       `json:"last_message_at"`
}

type MessageExcerpt struct {
	ID      int64  `json:"id"`
	Author  Author `json:"author"`
	Excerpt string `json:"excerpt"`
}

type Message struct {
	ID             int64     `json:"id"`
	ConversationID int64     `json:"conversation_id"`
	Body           string    `json:"body" doc:"Markdown source. Empty once deleted."`
	AuthorType     string    `json:"author_type" enum:"human,agent"`
	Author         Author    `json:"author"`
	Agent          *AgentRef `json:"agent,omitempty"`
	Deleted        bool      `json:"deleted"`
	CreatedAt      time.Time `json:"created_at"`
}

// takesPart is the condition that the user given by user takes part in
// the conversation given by conv: named, or in a group that is.
func takesPart(conv, user string) string {
	return `(EXISTS (SELECT 1 FROM conversation_users cu WHERE cu.conversation_id = ` + conv + ` AND cu.user_id = ` + user + `)
	 OR EXISTS (SELECT 1 FROM conversation_groups cg JOIN group_members gm ON gm.group_id = cg.group_id
	            WHERE cg.conversation_id = ` + conv + ` AND gm.user_id = ` + user + `))`
}

// unreadMessages counts the messages of conversation v that the user given
// by user has not read. What they wrote themselves does not count; what
// their agent wrote does.
func unreadMessages(user string) string {
	return `(SELECT count(*) FROM messages m WHERE m.conversation_id = v.id AND m.deleted_at IS NULL
	   AND (m.author_id <> ` + user + ` OR m.agent_token_id IS NOT NULL)
	   AND m.id > COALESCE((SELECT r.last_read_id FROM conversation_reads r WHERE r.conversation_id = v.id AND r.user_id = ` + user + `), 0))`
}

// conversationSelect is completed with the unread count for a user.
func conversationSelect(user string) string {
	return `SELECT v.id, v.title, v.created_at, v.last_message_at,
	cb.id, cb.username, cb.display_name, cb.avatar_url,
	(SELECT count(*) FROM messages m WHERE m.conversation_id = v.id AND m.deleted_at IS NULL),
	lm.id, la.id, la.username, la.display_name, la.avatar_url, left(lm.body_md, 160), ` + unreadMessages(user) + `
	FROM conversations v JOIN users cb ON cb.id = v.created_by
	LEFT JOIN LATERAL (SELECT * FROM messages m WHERE m.conversation_id = v.id AND m.deleted_at IS NULL ORDER BY m.id DESC LIMIT 1) lm ON true
	LEFT JOIN users la ON la.id = lm.author_id`
}

func scanConversation(row pgx.Row, extra ...any) (*Conversation, error) {
	c := Conversation{Users: []Author{}, Groups: []GroupRef{}}
	var lastID, lastAuthorID *int64
	var lastUsername, lastName, lastAvatar, lastExcerpt *string
	err := row.Scan(append([]any{&c.ID, &c.Title, &c.CreatedAt, &c.LastMessageAt,
		&c.CreatedBy.ID, &c.CreatedBy.Username, &c.CreatedBy.DisplayName, &c.CreatedBy.AvatarURL,
		&c.MessageCount, &lastID, &lastAuthorID, &lastUsername, &lastName, &lastAvatar, &lastExcerpt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if lastID != nil {
		c.LastMessage = &MessageExcerpt{ID: *lastID, Excerpt: *lastExcerpt,
			Author: Author{ID: *lastAuthorID, Username: *lastUsername, DisplayName: *lastName, AvatarURL: *lastAvatar}}
	}
	return &c, nil
}

// fillParticipants adds who takes part in each conversation.
func (s *Store) fillParticipants(ctx context.Context, convs []Conversation) error {
	ids := make([]int64, len(convs))
	at := make(map[int64]int, len(convs))
	for i, c := range convs {
		ids[i] = c.ID
		at[c.ID] = i
	}
	rows, err := s.pool.Query(ctx,
		`SELECT cu.conversation_id, u.id, u.username, u.display_name, u.avatar_url
		 FROM conversation_users cu JOIN users u ON u.id = cu.user_id
		 WHERE cu.conversation_id = ANY($1) ORDER BY cu.created_at, u.id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var a Author
		if err := rows.Scan(&id, &a.ID, &a.Username, &a.DisplayName, &a.AvatarURL); err != nil {
			rows.Close()
			return err
		}
		c := &convs[at[id]]
		c.Users = append(c.Users, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.pool.Query(ctx,
		`SELECT cg.conversation_id, g.id, g.name FROM conversation_groups cg JOIN groups g ON g.id = cg.group_id
		 WHERE cg.conversation_id = ANY($1) ORDER BY lower(g.name)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var g GroupRef
		if err := rows.Scan(&id, &g.ID, &g.Name); err != nil {
			return err
		}
		c := &convs[at[id]]
		c.Groups = append(c.Groups, g)
	}
	return rows.Err()
}

// ListConversations returns the conversations the user takes part in, most
// recently active first; with started, only those the user began.
func (s *Store) ListConversations(ctx context.Context, userID int64, started bool, offset, limit int) ([]Conversation, error) {
	rows, err := s.pool.Query(ctx, conversationSelect("$1")+`
		WHERE `+takesPart("v.id", "$1")+` AND (NOT $2 OR v.created_by = $1)
		ORDER BY v.last_message_at DESC, v.id DESC OFFSET $3 LIMIT $4`, userID, started, offset, limit)
	if err != nil {
		return nil, err
	}
	convs, err := scanConversations(rows)
	if err != nil {
		return nil, err
	}
	return convs, s.fillParticipants(ctx, convs)
}

func scanConversations(rows pgx.Rows) ([]Conversation, error) {
	defer rows.Close()
	convs := []Conversation{}
	for rows.Next() {
		var unread int
		c, err := scanConversation(rows, &unread)
		if err != nil {
			return nil, err
		}
		c.UnreadCount = unread
		convs = append(convs, *c)
	}
	return convs, rows.Err()
}

// GetConversation returns the conversation if the user takes part in it.
func (s *Store) GetConversation(ctx context.Context, id, userID int64) (*Conversation, error) {
	rows, err := s.pool.Query(ctx, conversationSelect("$2")+`
		WHERE v.id = $1 AND `+takesPart("v.id", "$2"), id, userID)
	if err != nil {
		return nil, err
	}
	convs, err := scanConversations(rows)
	if err != nil {
		return nil, err
	}
	if len(convs) == 0 {
		return nil, ErrNotFound
	}
	return &convs[0], s.fillParticipants(ctx, convs)
}

// UnreadConversations counts the user's conversations with unread messages.
func (s *Store) UnreadConversations(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM conversations v WHERE `+takesPart("v.id", "$1")+` AND `+unreadMessages("$1")+` > 0`, userID).Scan(&n)
	return n, err
}

type NewConversation struct {
	AuthorID     int64
	AgentTokenID *int64
	// Staff may message any group; others their own groups and those that
	// take messages from everyone.
	Staff          bool
	Title, Body    string
	Usernames      []string
	GroupIDs       []int64
	IdempotencyKey string
}

// addParticipants names users and groups in the conversation, checking
// that each exists and that the actor may reach each group.
func addParticipants(ctx context.Context, tx pgx.Tx, convID, actorID int64, staff bool, usernames []string, groupIDs []int64) error {
	for _, name := range usernames {
		tag, err := tx.Exec(ctx,
			`INSERT INTO conversation_users (conversation_id, user_id)
			 SELECT $1, id FROM users WHERE lower(username) = lower($2) ON CONFLICT DO NOTHING`, convID, name)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($1))`, name).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrUnknownUser
			}
		}
	}
	for _, id := range groupIDs {
		var open bool
		err := tx.QueryRow(ctx,
			`SELECT g.messageable OR $3 OR EXISTS (SELECT 1 FROM group_members m WHERE m.group_id = g.id AND m.user_id = $2)
			 FROM groups g WHERE g.id = $1`, id, actorID, staff).Scan(&open)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnknownGroup
		}
		if err != nil {
			return err
		}
		if !open {
			return ErrGroupClosed
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO conversation_groups (conversation_id, group_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, convID, id); err != nil {
			return err
		}
	}
	return nil
}

// insertMessage adds a message and moves the conversation up. A person has
// read what they wrote; what their agent wrote, they have not seen yet.
func insertMessage(ctx context.Context, tx pgx.Tx, convID, authorID int64, agentTokenID *int64, body string) (int64, error) {
	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO messages (conversation_id, author_id, agent_token_id, body_md) VALUES ($1, $2, $3, $4) RETURNING id`,
		convID, authorID, agentTokenID, body).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE conversations SET last_message_at = now() WHERE id = $1`, convID); err != nil {
		return 0, err
	}
	if agentTokenID == nil {
		if err := markConversationRead(ctx, tx, convID, authorID, id); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func markConversationRead(ctx context.Context, tx pgx.Tx, convID, userID, upTo int64) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO conversation_reads (conversation_id, user_id, last_read_id) VALUES ($1, $2, $3)
		 ON CONFLICT (conversation_id, user_id) DO UPDATE SET last_read_id = GREATEST(conversation_reads.last_read_id, $3)`,
		convID, userID, upTo)
	return err
}

// CreateConversation starts a conversation with its first message and
// returns its ID.
func (s *Store) CreateConversation(ctx context.Context, n NewConversation) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if n.IdempotencyKey != "" {
		existing, err := claimIdempotencyKey(ctx, tx, n.AuthorID, n.IdempotencyKey, "conversation")
		if err != nil || existing != 0 {
			return existing, err
		}
	}
	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO conversations (title, created_by) VALUES ($1, $2) RETURNING id`, n.Title, n.AuthorID).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO conversation_users (conversation_id, user_id) VALUES ($1, $2)`, id, n.AuthorID); err != nil {
		return 0, err
	}
	if err := addParticipants(ctx, tx, id, n.AuthorID, n.Staff, n.Usernames, n.GroupIDs); err != nil {
		return 0, err
	}
	if _, err := insertMessage(ctx, tx, id, n.AuthorID, n.AgentTokenID, n.Body); err != nil {
		return 0, err
	}
	if n.IdempotencyKey != "" {
		if err := fulfilIdempotencyKey(ctx, tx, n.AuthorID, n.IdempotencyKey, id); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit(ctx)
}

// AddParticipants brings more users and groups into a conversation the
// actor takes part in.
func (s *Store) AddParticipants(ctx context.Context, convID, actorID int64, staff bool, usernames []string, groupIDs []int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := addParticipants(ctx, tx, convID, actorID, staff, usernames, groupIDs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LeaveConversation takes the user's name off the conversation. Someone
// who takes part through a group still does.
func (s *Store) LeaveConversation(ctx context.Context, convID, userID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM conversation_users WHERE conversation_id = $1 AND user_id = $2`, convID, userID)
	return err
}

// AddMessage replies in a conversation and returns the message's ID.
func (s *Store) AddMessage(ctx context.Context, convID, authorID int64, agentTokenID *int64, body, idempotencyKey string) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if idempotencyKey != "" {
		existing, err := claimIdempotencyKey(ctx, tx, authorID, idempotencyKey, "message")
		if err != nil || existing != 0 {
			return existing, err
		}
	}
	id, err := insertMessage(ctx, tx, convID, authorID, agentTokenID, body)
	if err != nil {
		return 0, err
	}
	if idempotencyKey != "" {
		if err := fulfilIdempotencyKey(ctx, tx, authorID, idempotencyKey, id); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit(ctx)
}

var messageSelect = `SELECT m.id, m.conversation_id, CASE WHEN m.deleted_at IS NULL THEN m.body_md ELSE '' END,
	m.deleted_at IS NOT NULL, m.created_at, u.id, u.username, u.display_name, u.avatar_url, t.id, ` + agentName("t") + `
	FROM messages m JOIN users u ON u.id = m.author_id LEFT JOIN tokens t ON t.id = m.agent_token_id`

func scanMessage(row pgx.Row) (*Message, error) {
	var m Message
	var agentID *int64
	var agentName *string
	err := row.Scan(&m.ID, &m.ConversationID, &m.Body, &m.Deleted, &m.CreatedAt,
		&m.Author.ID, &m.Author.Username, &m.Author.DisplayName, &m.Author.AvatarURL, &agentID, &agentName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.AuthorType, m.Agent = agentRef(agentID, agentName)
	return &m, nil
}

func (s *Store) GetMessage(ctx context.Context, id int64) (*Message, error) {
	return scanMessage(s.pool.QueryRow(ctx, messageSelect+` WHERE m.id = $1`, id))
}

// ListMessages returns up to limit messages of the conversation, oldest
// first, with IDs above after. Deleted ones stay, without their text.
func (s *Store) ListMessages(ctx context.Context, convID, after int64, limit int) ([]Message, error) {
	rows, err := s.pool.Query(ctx, messageSelect+` WHERE m.conversation_id = $1 AND m.id > $2 ORDER BY m.id LIMIT $3`,
		convID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// DeleteMessage removes the text of one of the user's own messages.
func (s *Store) DeleteMessage(ctx context.Context, id, authorID int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE messages SET deleted_at = now() WHERE id = $1 AND author_id = $2 AND deleted_at IS NULL`, id, authorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkConversationRead marks every message of the conversation read for
// the user.
func (s *Store) MarkConversationRead(ctx context.Context, convID, userID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var last int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(max(id), 0) FROM messages WHERE conversation_id = $1`, convID).Scan(&last); err != nil {
		return err
	}
	if err := markConversationRead(ctx, tx, convID, userID, last); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
