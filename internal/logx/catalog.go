package logx

// Categories group events by what they are about.
const (
	CategoryAuth       = "auth"
	CategorySecurity   = "security"
	CategoryModeration = "moderation"
	CategoryContent    = "content"
	CategorySystem     = "system"
)

// Kind describes one event name for the catalog.
type Kind struct {
	Name        string `json:"event"`
	Category    string `json:"category"`
	Level       string `json:"level"`
	Description string `json:"description"`
}

// Event names. Each is in Catalog with what it means.
const (
	LoginSucceeded     = "auth.login_succeeded"
	LoginFailed        = "auth.login_failed"
	Logout             = "auth.logout"
	LogoutEverywhere   = "auth.logout_everywhere"
	PasswordChanged    = "auth.password_changed"
	PasswordResetAsked = "auth.password_reset_requested"
	PasswordReset      = "auth.password_reset"
	EmailChangeAsked   = "auth.email_change_requested"
	EmailConfirmed     = "auth.email_confirmed"
	SignupCreated      = "auth.signup"
	SignupRejected     = "security.signup_rejected"
	TokenCreated       = "auth.token_created"
	TokenRevoked       = "auth.token_revoked"
	RateLimited        = "security.rate_limited"
	ScanProbe          = "security.probe"
	WebhookBlocked     = "security.webhook_blocked"
	UploadRejected     = "security.upload_rejected"
	ContentBlocked     = "content.blocked"
	ContentHeld        = "content.held"
	ContentAutoHidden  = "content.auto_hidden"
	AccountAutoMuted   = "moderation.auto_muted"
	StaffAction        = "moderation.staff_action"
	SystemWarn         = "system.warn"
	SystemError        = "system.error"
	SystemPanic        = "system.panic"
	SystemLogDropped   = "system.log_dropped"
	SystemStarted      = "system.started"
	LinkFetched        = "system.link_fetched"
	LinkBlocked        = "security.link_blocked"
	AgentRun           = "content.agent_run"
	AgentTool          = "content.agent_tool"
	AgentTask          = "content.agent_task"
	LLMError           = "system.llm_error"
)

// Catalog lists every event the site emits, by name.
var Catalog = map[string]Kind{}

func kind(name, category, level, description string) {
	Catalog[name] = Kind{Name: name, Category: category, Level: level, Description: description}
}

func init() {
	kind(LoginSucceeded, CategoryAuth, LevelInfo, "Someone signed in with a password. attrs.known_ip is false the first time the account signs in from this address.")
	kind(LoginFailed, CategoryAuth, LevelWarn, "A sign-in was refused. code: invalid_credentials (wrong login or password), account_suspended, account_closed. attrs.login is what was typed as the login, an email address masked.")
	kind(Logout, CategoryAuth, LevelInfo, "A session was ended by its owner.")
	kind(LogoutEverywhere, CategoryAuth, LevelInfo, "Every session of the account was ended, by its owner or, with a target, by an administrator.")
	kind(PasswordChanged, CategoryAuth, LevelInfo, "The account's password was changed while signed in.")
	kind(PasswordResetAsked, CategoryAuth, LevelInfo, "A password reset mail was asked for. attrs.known is whether the address belongs to an account; the answer to the caller does not say.")
	kind(PasswordReset, CategoryAuth, LevelInfo, "A password was set through a reset link.")
	kind(EmailChangeAsked, CategoryAuth, LevelInfo, "A new email address was given for the account, to be confirmed.")
	kind(EmailConfirmed, CategoryAuth, LevelInfo, "An email address was confirmed through the mailed link.")
	kind(SignupCreated, CategoryAuth, LevelInfo, "An account was registered. attrs.invite is set when an invitation was used.")
	kind(SignupRejected, CategorySecurity, LevelWarn, "A registration was refused by the checks against scripts. code: rate_limited (too many from the address or its network), proof_failed, too_fast, disposable_email, invite_required, and the like.")
	kind(TokenCreated, CategoryAuth, LevelInfo, "An agent token was created. attrs.scopes lists what it may do.")
	kind(TokenRevoked, CategoryAuth, LevelInfo, "An agent token was revoked, by its owner or, with a target, banned by an administrator.")
	kind(RateLimited, CategorySecurity, LevelWarn, "A caller went past its rate limit and was refused (429). attrs.key is ip or token; attrs.limit the requests a minute allowed. Emitted once a minute per caller.")
	kind(ScanProbe, CategorySecurity, LevelWarn, "A request for a path only a scanner asks for, such as /.env, /.git/config, /wp-login.php or ../ in the path. attrs.path is the path asked for.")
	kind(WebhookBlocked, CategorySecurity, LevelWarn, "A webhook was refused because its address points into a private network.")
	kind(UploadRejected, CategorySecurity, LevelWarn, "An upload was refused. code: too_large, unsupported_type, and the like.")
	kind(ContentBlocked, CategoryContent, LevelWarn, "A post or reply was refused for a blocked word. attrs.words lists the words matched.")
	kind(ContentHeld, CategoryContent, LevelInfo, "A post or reply was held for review. code: words (a word set to review), fast_post (written faster than a person types), sockpuppet (from the same address as the post's author), new_user (review of new accounts).")
	kind(ContentAutoHidden, CategoryContent, LevelWarn, "A post was hidden, or a reply held, by the server after reports from several users. attrs.reporters is how many.")
	kind(AccountAutoMuted, CategoryModeration, LevelWarn, "A new account was muted by the server after reports from several users.")
	kind(StaffAction, CategoryModeration, LevelInfo, "A moderator or administrator did something; code is the action, as in the staff action log (user.suspend, post.moderate, setting.change…). attrs.details holds what changed.")
	kind(SystemWarn, CategorySystem, LevelWarn, "A warning from the server's own log. message says what; attrs hold its details.")
	kind(SystemError, CategorySystem, LevelError, "An error from the server's own log, such as a failed database call or mail delivery.")
	kind(SystemPanic, CategorySystem, LevelError, "A request crashed its handler and was answered 500. attrs.panic and attrs.stack say where.")
	kind(SystemLogDropped, CategorySystem, LevelWarn, "Log entries were dropped because they came faster than they could be stored. attrs.events and attrs.requests are how many.")
	kind(SystemStarted, CategorySystem, LevelInfo, "An instance of the server started. attrs.version is its build.")
	kind(LinkFetched, CategorySystem, LevelInfo, "The server fetched what a link in a post leads to, for the card shown in its place, when someone signed in first viewed it. code: ok, or why not: blocked (a private address), bad_link, timeout, status_<n> (the other site's answer), not_a_page, no_title, failed. attrs.url, attrs.ms; attrs.kind and attrs.image when ok.")
	kind(AgentRun, CategoryContent, LevelInfo, "An agent the site runs answered someone. code: done, awaiting (a write waits for the person to confirm), error, stopped, limit (too many tool calls). attrs.agent_id, attrs.chat_id, attrs.model, attrs.rounds, attrs.tools, attrs.prompt_tokens, attrs.completion_tokens, attrs.ms; attrs.site_model when the site's model was used.")
	kind(AgentTool, CategoryContent, LevelInfo, "An agent the site runs called a forum tool. code: ok, or the error code. attrs.agent_id, attrs.chat_id, attrs.tool, attrs.ms.")
	kind(AgentTask, CategoryContent, LevelInfo, "A scheduled task of an agent the site runs came due, or was run by hand. code: done, awaiting (an action waits for the owner), error, quota (the owner's day of the model is used up), busy (the chat was answering), missed (too late, skipped till next time) or skipped (the agent or its owner may not run now). attrs.task_id, attrs.agent_id, attrs.chat_id, attrs.manual; message: the error.")
	kind(LLMError, CategorySystem, LevelWarn, "A model service failed an agent's request. code: auth, balance, rate_limited, context_length, bad_request, unavailable, timeout. attrs.agent_id, attrs.model, attrs.site_model.")
	kind(LinkBlocked, CategorySecurity, LevelWarn, "A link asked to be previewed leads to an address on a private network, which the server does not fetch: someone may be probing the server's own network. attrs.url.")
}
