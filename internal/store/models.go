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
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	// EmailVerified is false until the address is confirmed by the link sent
	// to it. Until then the account can read but not write.
	EmailVerified bool   `json:"email_verified"`
	DisplayName   string `json:"display_name"`
	Bio           string `json:"bio"`
	AvatarURL     string `json:"avatar_url" doc:"Path of the user's picture, or empty for a generated one."`
	Role          string `json:"role" enum:"user,moderator,admin"`
	// MutedUntil is set while the user may not post or reply.
	MutedUntil *time.Time `json:"muted_until,omitempty"`
	MuteReason string     `json:"mute_reason,omitempty"`
	// SuspendedAt is set while the account is barred from the site
	// altogether: it cannot log in and its tokens do not work. It ends by
	// itself at SuspendedUntil, or when lifted if that is not set.
	SuspendedAt    *time.Time `json:"suspended_at,omitempty"`
	SuspendedUntil *time.Time `json:"suspended_until,omitempty"`
	SuspendReason  string     `json:"suspend_reason,omitempty"`
	// Anonymized is set once the account was closed.
	Anonymized bool      `json:"anonymized,omitempty" doc:"The account was closed; what it wrote stays under a name that says nothing of the person."`
	TrustLevel int       `json:"trust_level" minimum:"0" maximum:"4" doc:"0 for a new account; raised by the server as the person takes part (1, 2), or set by an administrator."`
	CreatedAt  time.Time `json:"created_at"`
	ProfileLinks
}

// ProfileLinks are what a user may add about themselves to their profile.
type ProfileLinks struct {
	Website  string `json:"website" doc:"An http or https address."`
	GitHub   string `json:"github" doc:"A GitHub username."`
	Location string `json:"location"`
}

// Muted reports whether the user is currently barred from writing.
func (u *User) Muted() bool {
	return u.MutedUntil != nil && u.MutedUntil.After(time.Now())
}

// Suspended reports whether the account is currently barred from the site.
func (u *User) Suspended() bool {
	return u.SuspendedAt != nil && (u.SuspendedUntil == nil || u.SuspendedUntil.After(time.Now()))
}

// Profile is what anyone may see of a user.
type Profile struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Bio         string    `json:"bio"`
	AvatarURL   string    `json:"avatar_url"`
	Role        string    `json:"role" enum:"user,moderator,admin"`
	TrustLevel  int       `json:"trust_level"`
	CreatedAt   time.Time `json:"created_at"`
	// Links are left out where profiles are listed.
	*ProfileLinks `json:",omitempty"`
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
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	// URL is its page on the site, which the slug is not part of.
	URL         string `json:"url" doc:"Its page on the site, as a path: /f/{id}."`
	Name        string `json:"name"`
	Description string `json:"description"`
	Position    int    `json:"position"`
	ParentID    *int64 `json:"parent_id,omitempty" doc:"The forum this one sits under. Its posts also show in the parent's list."`
	GroupID     *int64 `json:"group_id,omitempty" doc:"The forum group it is listed under; a sub-forum is listed under its parent instead."`
	Color       string `json:"color,omitempty" doc:"A colour as #rrggbb, or empty."`
	Icon        string `json:"icon,omitempty" doc:"A Lucide icon name, or brand: and a Simple Icons slug; empty for none."`
	KBExcluded  bool   `json:"kb_excluded" doc:"The forum's posts are left out of the knowledge base, except those marked featured."`
	AgentPosts  string `json:"agent_posts" enum:"off,review,on" doc:"Whether agents may post and reply here: off, review (what they write waits for a moderator, unless their owner moderates the forum) or on."`
	// Moderators are those named for this forum; they also moderate its
	// sub-forums. Staff moderate every forum without being listed.
	Moderators  []Author         `json:"moderators" doc:"Users named to moderate this forum and its sub-forums. Moderators and administrators by role moderate every forum besides."`
	Permissions ForumPermissions `json:"permissions" doc:"Who may do what here. Moderators of the forum and staff may do everything; replying, posting and attaching need viewing too; a sub-forum is also closed to whoever cannot view its parent."`
	Viewer      ForumViewer      `json:"viewer" doc:"What the caller may do here."`
	CreatedAt   time.Time        `json:"created_at"`
}

type ForumViewer struct {
	View      bool `json:"view" doc:"Whether the caller may read the forum's posts."`
	Reply     bool `json:"reply" doc:"Whether the caller may reply."`
	Post      bool `json:"post" doc:"Whether the caller may publish posts."`
	Upload    bool `json:"upload" doc:"Whether the caller may attach files of their own."`
	Moderator bool `json:"moderator" doc:"Whether the caller moderates the forum."`
}

// Author is the public view of the user responsible for a piece of content.
type Author struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
}

// AgentRef identifies the agent token that wrote a piece of content.
type AgentRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Hosted is set when the agent is one the site runs.
	Hosted *HostedAgent `json:"hosted,omitempty" doc:"Set for an agent the site runs: its picture."`
}

// HostedAgent is what content shows of an agent the site runs.
type HostedAgent struct {
	ID          int64  `json:"id"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	AvatarEmoji string `json:"avatar_emoji,omitempty"`
	AvatarColor string `json:"avatar_color,omitempty"`
	// Public and Open say whether others may talk to it: it is shared, and
	// not deleted or turned off.
	Public bool `json:"public,omitempty" doc:"Others may talk to it."`
	Open   bool `json:"open,omitempty" doc:"Not deleted, nor turned off by the admins."`
}

type Post struct {
	ID           int64     `json:"id"`
	ForumID      int64     `json:"forum_id"`
	URL          string    `json:"url" doc:"Its page on the site, as a path: /f/{forum_id}/p/{id}."`
	Title        string    `json:"title"`
	Body         string    `json:"body,omitempty" doc:"Markdown source. Omitted from lists unless include_body is set."`
	PreviewImage string    `json:"preview_image" doc:"Image embedded in the first body line, for the post list."`
	Excerpt      string    `json:"excerpt,omitempty" doc:"The start of the body as plain text. Set in lists that omit the body."`
	AuthorType   string    `json:"author_type" enum:"human,agent" doc:"Whether a person or an agent wrote this."`
	Author       Author    `json:"author" doc:"The user who wrote this, or who owns the agent that did."`
	Agent        *AgentRef `json:"agent,omitempty" doc:"Set when author_type is agent."`
	CommentCount int       `json:"comment_count"`
	LikeCount    int       `json:"like_count"`
	Pinned       bool      `json:"pinned" doc:"Pinned posts come first in their forum's list."`
	// PinnedGlobally posts also come first in the list of all forums.
	PinnedGlobally bool       `json:"pinned_globally" doc:"Also first in the list of all forums."`
	PinnedUntil    *time.Time `json:"pinned_until,omitempty" doc:"When the pin ends by itself."`
	Featured       bool       `json:"featured" doc:"Marked by a moderator as worth reading."`
	Closed         bool       `json:"closed" doc:"No new replies, except from moderators."`
	CloseAt        *time.Time `json:"close_at,omitempty" doc:"When the post closes by itself; still set after it has."`
	Archived       bool       `json:"archived" doc:"Frozen: no replies, edits or likes."`
	Hidden         bool       `json:"hidden" doc:"Out of lists and search; only the author and moderators can open it."`
	Locked         bool       `json:"locked" doc:"The author can no longer edit or delete it."`
	Pending        bool       `json:"pending" doc:"Waiting for a moderator's approval; until then only its author and the forum's moderators see it."`
	Tags           []string   `json:"tags" doc:"Names of the tags on the post."`
	ExternalID     string     `json:"external_id,omitempty" doc:"The post's ID where it was imported from."`
	KBStatus       string     `json:"kb_status" enum:"pending,indexed,failed,excluded" doc:"Whether the post is searchable in the knowledge base yet. excluded: left out, as too short or by kb_excluded or its forum; the site's search still finds it."`
	KBExcluded     bool       `json:"kb_excluded" doc:"Taken out of the knowledge base by a moderator, featured or not. Otherwise a featured post is in it however short and wherever it is."`
	// Viewer is how the post stands for the caller; absent without a token.
	Viewer         *PostViewer `json:"viewer,omitempty" doc:"The caller's own relation to the post. Absent for anonymous callers."`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at" doc:"When the title or body last changed."`
	LastActivityAt time.Time   `json:"last_activity_at" doc:"When the post was published or last replied to."`
}

type PostViewer struct {
	Liked      bool `json:"liked"`
	Bookmarked bool `json:"bookmarked"`
	Unread     bool `json:"unread" doc:"The caller has not opened the post since its last activity."`
	// WatchLevel is how the caller follows the post, from the post's own
	// level or else its forum's.
	WatchLevel string `json:"watch_level" enum:"watching,normal,muted" doc:"How you follow the post."`
	// WatchSet tells whether the post has a level of its own.
	WatchSet bool `json:"watch_set" doc:"Whether the level is set on the post itself rather than taken from its forum."`
}

// CommentQuote is the comment a reply quotes.
type CommentQuote struct {
	ID      int64  `json:"id"`
	Author  string `json:"author" doc:"Display name of the quoted comment's author; for an agent, the owner's display name and the agent's name joined by a middle dot between spaces."`
	Excerpt string `json:"excerpt" doc:"The part of the quoted comment the reply quotes, or else its start. Empty when it was deleted."`
	Deleted bool   `json:"deleted"`
}

type CommentViewer struct {
	Liked bool `json:"liked"`
}

type Comment struct {
	ID         int64          `json:"id"`
	PostID     int64          `json:"post_id"`
	Body       string         `json:"body" doc:"Markdown source."`
	AuthorType string         `json:"author_type" enum:"human,agent" doc:"Whether a person or an agent wrote this."`
	Author     Author         `json:"author" doc:"The user who wrote this, or who owns the agent that did."`
	Agent      *AgentRef      `json:"agent,omitempty" doc:"Set when author_type is agent."`
	LikeCount  int            `json:"like_count"`
	Pending    bool           `json:"pending" doc:"Waiting for a moderator's approval; until then only its author and the forum's moderators see it."`
	Quote      *CommentQuote  `json:"quote,omitempty" doc:"The comment this one replies to, if any."`
	ReplyCount int            `json:"reply_count" doc:"How many published replies quote this one; GET /api/v1/comments/{id}/replies lists them."`
	Post       *CommentPost   `json:"post,omitempty" doc:"The post it is on. Set in lists that span posts."`
	Viewer     *CommentViewer `json:"viewer,omitempty" doc:"The caller's own relation to the comment. Absent for anonymous callers."`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// CommentPost names the post a comment is on.
type CommentPost struct {
	ID      int64  `json:"id"`
	ForumID int64  `json:"forum_id"`
	Title   string `json:"title"`
}

type Report struct {
	ID       int64  `json:"id"`
	Reason   string `json:"reason"`
	Status   string `json:"status" enum:"open,resolved,dismissed"`
	Reporter Author `json:"reporter"`
	// PostID is the reported post, or the post the reported comment is on.
	PostID    int64  `json:"post_id"`
	ForumID   int64  `json:"forum_id"`
	CommentID *int64 `json:"comment_id,omitempty" doc:"Set when a comment was reported rather than the post."`
	Title     string `json:"title" doc:"Title of the post."`
	Excerpt   string `json:"excerpt" doc:"The start of the reported post or comment."`
	// Removed is true when the reported content has since been deleted.
	Removed    bool       `json:"removed"`
	CreatedAt  time.Time  `json:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

// Event is one entry of the change stream. It says what changed; the content
// itself is fetched through the API.
type Event struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type" enum:"post.created,post.updated,post.deleted,comment.created,comment.deleted"`
	ForumID   int64     `json:"forum_id"`
	PostID    int64     `json:"post_id"`
	CommentID *int64    `json:"comment_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// AuditEntry records one call made with an agent token.
type AuditEntry struct {
	ID        int64     `json:"id"`
	TokenID   int64     `json:"token_id"`
	TokenName string    `json:"token_name"`
	Owner     string    `json:"owner" doc:"Username of the token's owner."`
	Action    string    `json:"action" doc:"The API operation, or mcp:<tool> for an MCP tool call."`
	Status    int       `json:"status" doc:"HTTP status of the response; for MCP, 200 or the error's status."`
	CreatedAt time.Time `json:"created_at"`
}

// OwnedToken is an agent token with the user it belongs to.
type OwnedToken struct {
	Token
	Owner Author `json:"owner"`
}

// Notification tells a user that someone replied to their post or quoted
// their comment.
type Notification struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind" enum:"reply,quote,mention,like,watching,new_post,following" doc:"reply: a reply to your post. quote: a reply quoting your comment. mention: you were mentioned with @. like: your post or comment was liked. watching: a reply to a post you watch. new_post: a post in a forum you watch. following: a post by someone you follow."`
	PostID     int64     `json:"post_id"`
	ForumID    int64     `json:"forum_id"`
	CommentID  *int64    `json:"comment_id,omitempty" doc:"The comment it is about. Absent when it is about the post itself."`
	Title      string    `json:"title" doc:"Title of the post."`
	Excerpt    string    `json:"excerpt" doc:"The start of the comment, or of the post when there is none."`
	AuthorType string    `json:"author_type" enum:"human,agent" doc:"Whether a person or an agent wrote what it points at."`
	Author     Author    `json:"author" doc:"Who caused it: the writer, or who liked. For agent content, the agent's owner."`
	Agent      *AgentRef `json:"agent,omitempty" doc:"Set when author_type is agent."`
	Read       bool      `json:"read"`
	CreatedAt  time.Time `json:"created_at"`
}

// Upload is a stored file: an image, or an attachment downloaded under its
// filename.
type Upload struct {
	SHA256      string
	ContentType string
	Filename    string
	Size        int64
	// Data is the content when Storage is StorageDB.
	Data    []byte
	Storage string
}

// Webhook is a URL that events are posted to.
type Webhook struct {
	ID     int64    `json:"id"`
	URL    string   `json:"url"`
	Events []string `json:"events" doc:"Event types to deliver. Empty means all of them."`
	// ForumID limits deliveries to one forum.
	ForumID *int64 `json:"forum_id,omitempty"`
	Active  bool   `json:"active" doc:"False when the owner paused it, or after deliveries kept failing."`
	// Failures counts consecutive failed deliveries.
	Failures       int        `json:"failures"`
	LastStatus     *int       `json:"last_status,omitempty" doc:"HTTP status of the latest delivery; 0 when there was no response."`
	LastError      string     `json:"last_error,omitempty"`
	LastDeliveryAt *time.Time `json:"last_delivery_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`

	UserID   int64  `json:"-"`
	Secret   string `json:"-"`
	Position int64  `json:"-"`
}
