package store

import "time"

const (
	RoleUser      = "user"
	RoleModerator = "moderator"
	RoleAdmin     = "admin"

	TokenSession = "session"
	TokenAgent   = "agent"

	AuthorHuman = "human"
	AuthorAgent = "agent"
)

type User struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role" enum:"user,moderator,admin"`
	CreatedAt   time.Time `json:"created_at"`
}

type Token struct {
	ID         int64      `json:"id"`
	Kind       string     `json:"kind" enum:"session,agent"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix" doc:"First characters of the token, for telling tokens apart."`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Session is the result of authenticating a bearer token.
type Session struct {
	User    User
	TokenID int64
	Kind    string
	Name    string
	Scopes  []string
}

type Forum struct {
	ID          int64     `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Position    int       `json:"position"`
	CreatedAt   time.Time `json:"created_at"`
}

// Author is the public view of the user responsible for a piece of content.
type Author struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

// AgentRef identifies the agent token that wrote a piece of content.
type AgentRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Post struct {
	ID           int64     `json:"id"`
	ForumID      int64     `json:"forum_id"`
	Title        string    `json:"title"`
	Body         string    `json:"body,omitempty" doc:"Markdown source. Omitted from lists unless include_body is set."`
	AuthorType   string    `json:"author_type" enum:"human,agent" doc:"Whether a person or an agent wrote this."`
	Author       Author    `json:"author" doc:"The user who wrote this, or who owns the agent that did."`
	Agent        *AgentRef `json:"agent,omitempty" doc:"Set when author_type is agent."`
	CommentCount int       `json:"comment_count"`
	KBStatus     string    `json:"kb_status" enum:"pending,indexed,failed" doc:"Whether the post is searchable in the knowledge base yet."`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Comment struct {
	ID         int64     `json:"id"`
	PostID     int64     `json:"post_id"`
	Body       string    `json:"body" doc:"Markdown source."`
	AuthorType string    `json:"author_type" enum:"human,agent" doc:"Whether a person or an agent wrote this."`
	Author     Author    `json:"author" doc:"The user who wrote this, or who owns the agent that did."`
	Agent      *AgentRef `json:"agent,omitempty" doc:"Set when author_type is agent."`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
