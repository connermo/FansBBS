package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Model kinds separate chat endpoints from image-generation endpoints.
const (
	ModelChat  = "chat"
	ModelImage = "image"
)

// LLMModel is a registered model; chat models may be selected by agents.
type LLMModel struct {
	OpenRouterEndpoint       string    `json:"openrouter_endpoint"`
	OpenRouterAllowFallbacks bool      `json:"openrouter_allow_fallbacks"`
	Temperature              *float64  `json:"temperature"`
	TopP                     *float64  `json:"top_p"`
	ID                       int64     `json:"id"`
	Name                     string    `json:"name"`
	BaseURL                  string    `json:"base_url"`
	Model                    string    `json:"model"`
	Kind                     string    `json:"kind" enum:"chat,image" doc:"chat for conversations, image for image generation."`
	KeyHint                  string    `json:"key_hint" doc:"The API key's last characters; empty when there is none."`
	ContextWindow            int       `json:"context_window"`
	MaxOutput                int       `json:"max_output"`
	SupportsTools            bool      `json:"supports_tools"`
	Enabled                  bool      `json:"enabled"`
	Sort                     int       `json:"sort"`
	CreatedAt                time.Time `json:"created_at"`
	GroupIDs                 []int64   `json:"group_ids" doc:"The groups it is offered to."`
	Roles                    []string  `json:"roles" doc:"The roles it is offered to: moderator, admin."`
	MinTrust                 *int      `json:"min_trust" doc:"The trust level from which it is offered. Offered to no group, role or trust level, it is for everyone; otherwise to whoever matches any."`
	APIKeyEnc                string    `json:"-"`
}

const llmModelColumns = `id, name, base_url, model, kind, key_hint, context_window, max_output, supports_tools, enabled, sort, created_at, api_key_enc,
	ARRAY(SELECT mg.group_id FROM llm_model_groups mg WHERE mg.model_id = llm_models.id ORDER BY mg.group_id), roles, min_trust, temperature, top_p,
	openrouter_endpoint, openrouter_allow_fallbacks`

// modelOpenTo is the condition that the model in table (llm_models, or an
// alias of it) is offered to the user given by user.
func modelOpenTo(table, user string) string {
	return `((NOT EXISTS (SELECT 1 FROM llm_model_groups mg WHERE mg.model_id = ` + table + `.id)
	       AND cardinality(` + table + `.roles) = 0 AND ` + table + `.min_trust IS NULL)
	  OR EXISTS (SELECT 1 FROM llm_model_groups mg JOIN group_members gm ON gm.group_id = mg.group_id
	             WHERE mg.model_id = ` + table + `.id AND gm.user_id = ` + user + `)
	  OR EXISTS (SELECT 1 FROM users ou WHERE ou.id = ` + user + `
	             AND (ou.role = ANY(` + table + `.roles) OR ou.trust_level >= ` + table + `.min_trust)))`
}

func scanLLMModel(row pgx.Row) (*LLMModel, error) {
	var m LLMModel
	err := row.Scan(&m.ID, &m.Name, &m.BaseURL, &m.Model, &m.Kind, &m.KeyHint, &m.ContextWindow, &m.MaxOutput, &m.SupportsTools, &m.Enabled, &m.Sort, &m.CreatedAt, &m.APIKeyEnc, &m.GroupIDs, &m.Roles, &m.MinTrust, &m.Temperature, &m.TopP,
		&m.OpenRouterEndpoint, &m.OpenRouterAllowFallbacks)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &m, err
}

// LLMModels lists the site's models, the disabled ones too if all.
func (s *Store) LLMModels(ctx context.Context, all bool) ([]LLMModel, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+llmModelColumns+` FROM llm_models WHERE $1 OR enabled ORDER BY sort, id`, all)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LLMModel{}
	for rows.Next() {
		m, err := scanLLMModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// LLMModelsFor lists the enabled chat models offered to the user.
func (s *Store) LLMModelsFor(ctx context.Context, userID int64, kinds ...string) ([]LLMModel, error) {
	kind := ModelChat
	if len(kinds) > 0 {
		kind = kinds[0]
	}
	rows, err := s.pool.Query(ctx, `SELECT `+llmModelColumns+` FROM llm_models WHERE enabled AND kind = $2 AND `+modelOpenTo("llm_models", "$1")+` ORDER BY sort, id`, userID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LLMModel{}
	for rows.Next() {
		m, err := scanLLMModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// LLMModelOpen tells whether the model is offered to the user, enabled or
// not.
func (s *Store) LLMModelOpen(ctx context.Context, id, userID int64) (bool, error) {
	var open bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM llm_models WHERE id = $1 AND `+modelOpenTo("llm_models", "$2")+`)`, id, userID).Scan(&open)
	return open, err
}

func (s *Store) LLMModel(ctx context.Context, id int64) (*LLMModel, error) {
	return scanLLMModel(s.pool.QueryRow(ctx, `SELECT `+llmModelColumns+` FROM llm_models WHERE id = $1`, id))
}

// SaveLLMModel adds a model when m.ID is 0 and changes it otherwise, and
// offers it to m.GroupIDs, m.Roles and from m.MinTrust. The key is kept as it was when keyEnc is nil.
func (s *Store) SaveLLMModel(ctx context.Context, m LLMModel, keyEnc, keyHint *string) (*LLMModel, error) {
	if m.Kind == "" {
		m.Kind = ModelChat
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	id := m.ID
	if id == 0 {
		err = tx.QueryRow(ctx,
			`INSERT INTO llm_models (name, base_url, model, api_key_enc, key_hint, context_window, max_output, supports_tools, enabled, sort, roles, min_trust, kind, temperature, top_p,
			                         openrouter_endpoint, openrouter_allow_fallbacks)
			 VALUES ($1, $2, $3, COALESCE($4, ''), COALESCE($5, ''), $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17) RETURNING id`,
			m.Name, m.BaseURL, m.Model, keyEnc, keyHint, m.ContextWindow, m.MaxOutput, m.SupportsTools, m.Enabled, m.Sort, m.Roles, m.MinTrust, m.Kind, m.Temperature, m.TopP,
			m.OpenRouterEndpoint, m.OpenRouterAllowFallbacks).Scan(&id)
	} else {
		err = tx.QueryRow(ctx,
			`UPDATE llm_models SET name = $2, base_url = $3, model = $4, api_key_enc = COALESCE($5, api_key_enc), key_hint = COALESCE($6, key_hint),
			        context_window = $7, max_output = $8, supports_tools = $9, enabled = $10, sort = $11, roles = $12, min_trust = $13, kind = $14, temperature = $15, top_p = $16,
			        openrouter_endpoint = $17, openrouter_allow_fallbacks = $18
			 WHERE id = $1 RETURNING id`,
			m.ID, m.Name, m.BaseURL, m.Model, keyEnc, keyHint, m.ContextWindow, m.MaxOutput, m.SupportsTools, m.Enabled, m.Sort, m.Roles, m.MinTrust, m.Kind, m.Temperature, m.TopP,
			m.OpenRouterEndpoint, m.OpenRouterAllowFallbacks).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM llm_model_groups WHERE model_id = $1`, id); err != nil {
		return nil, err
	}
	if len(m.GroupIDs) > 0 {
		tag, err := tx.Exec(ctx, `INSERT INTO llm_model_groups (model_id, group_id) SELECT $1, g.id FROM groups g WHERE g.id = ANY($2)`, id, m.GroupIDs)
		if err != nil {
			return nil, err
		}
		if int(tag.RowsAffected()) != len(m.GroupIDs) {
			return nil, ErrNotFound
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.LLMModel(ctx, id)
}

func (s *Store) LLMModelInUse(ctx context.Context, id int64) (bool, error) {
	var used bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agents WHERE model_id = $1 AND deleted_at IS NULL)
	 OR EXISTS (SELECT 1 FROM agent_chats WHERE model_id = $1 AND deleted_at IS NULL)`, id).Scan(&used)
	return used, err
}

func (s *Store) SetLLMModelEnabled(ctx context.Context, id int64, enabled bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE llm_models SET enabled = $2 WHERE id = $1`, id, enabled)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteLLMModel preserves the legacy behavior of disabling a model an agent uses.
func (s *Store) DeleteLLMModel(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM llm_models WHERE id = $1 AND NOT EXISTS (SELECT 1 FROM agents WHERE model_id = $1)`, id)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	return s.SetLLMModelEnabled(ctx, id, false)
}

// DeleteUnusedLLMModel leaves all existing model selections intact.
// Lock the model before checking so a concurrent foreign key reference
// cannot be added between the check and the delete.
func (s *Store) DeleteUnusedLLMModel(ctx context.Context, id int64) (removed bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if err := tx.QueryRow(ctx, `SELECT id FROM llm_models WHERE id = $1 FOR UPDATE`, id).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM llm_models WHERE id = $1
		AND NOT EXISTS (SELECT 1 FROM agents WHERE model_id = $1)
		AND NOT EXISTS (SELECT 1 FROM agent_chats WHERE model_id = $1)`, id)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Agent is an agent the site runs.
type Agent struct {
	Unread      bool     `json:"unread" doc:"Whether this viewer has unread assistant messages in any accessible chat."`
	ProfileURL  string   `json:"profile_url"`
	ID          int64    `json:"id"`
	Owner       Author   `json:"owner"`
	Name        string   `json:"name"`
	AvatarEmoji string   `json:"avatar_emoji"`
	AvatarColor string   `json:"avatar_color"`
	AvatarURL   string   `json:"avatar_url,omitempty" doc:"An uploaded image; when set it is shown instead of the emoji."`
	Description string   `json:"description"`
	Starters    []string `json:"starters"`
	// ModelName is the site model's name, or the model at the owner's service.
	ModelName  string `json:"model_name"`
	Visibility string `json:"visibility" enum:"private,public"`
	Disabled   bool   `json:"disabled" doc:"Stopped by an administrator."`
	Site       bool   `json:"site" doc:"The site's own: it belongs to the site's account, posts in its name, and administrators look after it together."`
	ChatUsers  int    `json:"chat_users" doc:"How many people have talked to it."`
	// Status is how it stands for the viewer: idle, running (answering them
	// now), awaiting (a write waits for them to confirm), error (its last
	// answer failed), unavailable (its model is gone, or not offered to the
	// viewer's groups) or disabled.
	AwaitingChats int    `json:"awaiting_chats" doc:"Number of conversations with actions awaiting this viewer’s confirmation."`
	Status        string `json:"status" enum:"idle,running,awaiting,error,unavailable,disabled"`
	// What the viewer said or was told last, if they talked to it.
	LastExcerpt string     `json:"last_excerpt,omitempty"`
	LastAt      *time.Time `json:"last_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	// Only for the owner.
	Settings *AgentSettings `json:"settings,omitempty" doc:"How it is set up; only its owner sees this."`

	TokenID      int64  `json:"-"`
	ModelID      *int64 `json:"-"`
	CustomKeyEnc string `json:"-"`
}

// AgentSettings are what only an agent's owner sees.
type AgentSettings struct {
	SystemPrompt     string   `json:"system_prompt"`
	ModelID          *int64   `json:"model_id,omitempty" doc:"The site model it uses; unset when it uses the owner's own service."`
	CustomBaseURL    string   `json:"custom_base_url,omitempty"`
	CustomModel      string   `json:"custom_model,omitempty"`
	CustomKeyHint    string   `json:"custom_key_hint,omitempty"`
	Temperature      *float32 `json:"temperature,omitempty"`
	Tools            []string `json:"tools" doc:"What it may do when its owner talks to it: read, write."`
	PublicDailyLimit int      `json:"public_daily_limit" doc:"On the owner's own service, messages a day each other person may send it."`
	ForumIDs         []int64  `json:"forum_ids" doc:"For a site agent: the forums it moderates, and those under them."`
}

// Custom tells whether the agent runs on its owner's own service.
func (a *Agent) Custom() bool { return a.ModelID == nil }

// Task chats keep their history and execution status without contributing
// unread replies. The context marker also covers runs of deleted tasks.
const agentChatShowsUnread = `(c.task_context_start_id IS NULL AND NOT EXISTS (
	SELECT 1 FROM agent_tasks t WHERE t.agent_id = c.agent_id AND t.chat_id = c.id))`

func agentSelect(viewer string) string {
	// The viewer's chats with it; for a site agent and an administrator,
	// the site account's too, which its tasks run in.
	chatOf := `(c.user_id = ` + viewer + ` OR (o.system AND c.user_id = o.id AND EXISTS (SELECT 1 FROM users v WHERE v.id = ` + viewer + ` AND v.role = 'admin')))`
	return `SELECT a.id, o.id, o.username, o.display_name, o.avatar_url, a.name, a.avatar_emoji, a.avatar_color, a.avatar_url, a.description, a.starters,
	        COALESCE(m.name, a.custom_model), a.visibility, a.disabled_at IS NOT NULL,
	        (SELECT count(DISTINCT c.user_id) FROM agent_chats c WHERE c.agent_id = a.id),
	        lm.body_md, lm.created_at, a.created_at, a.updated_at,
	        CASE WHEN a.disabled_at IS NOT NULL THEN 'disabled'
	             WHEN a.model_id IS NOT NULL AND NOT COALESCE(m.enabled, false) THEN 'unavailable'
	             WHEN a.model_id IS NOT NULL AND NOT ` + modelOpenTo("m", viewer) + ` THEN 'unavailable'
	             WHEN ls.running THEN 'running'
	             WHEN pending.n > 0 THEN 'awaiting'
	             WHEN ls.status IN ('error', 'streaming') THEN 'error'
	             ELSE 'idle' END,
	        a.system_prompt, a.model_id, a.custom_base_url, a.custom_model, a.custom_key_hint, a.temperature, a.tools, a.public_daily_limit,
	        a.token_id, a.custom_key_enc, o.system, a.forum_ids, pending.n,
        EXISTS(SELECT 1 FROM agent_chats c JOIN agent_messages am ON am.chat_id=c.id
          LEFT JOIN agent_chat_reads r ON r.chat_id=c.id AND r.user_id=` + viewer + `
          WHERE c.agent_id=a.id AND ` + chatOf + ` AND c.deleted_at IS NULL
            AND ` + agentChatShowsUnread + ` AND am.role='assistant' AND am.status<>'streaming' AND (am.body_md<>'' OR am.error<>'' OR am.image_generated)
            AND am.id>COALESCE(r.message_id,0))
	 FROM agents a JOIN users o ON o.id = a.owner_id LEFT JOIN llm_models m ON m.id = a.model_id
	 LEFT JOIN LATERAL (SELECT left(am.body_md, 160) AS body_md, am.created_at FROM agent_messages am JOIN agent_chats c ON c.id = am.chat_id
	                    WHERE c.agent_id = a.id AND ` + chatOf + ` AND c.deleted_at IS NULL AND am.role <> 'tool' AND am.body_md <> ''
	                    ORDER BY am.id DESC LIMIT 1) lm ON true
	 LEFT JOIN LATERAL (SELECT am.status, COALESCE(c.running_since > now() - interval '` + agentRunLease + `', false) AS running
	                    FROM agent_messages am JOIN agent_chats c ON c.id = am.chat_id
	                    WHERE c.agent_id = a.id AND ` + chatOf + ` AND c.deleted_at IS NULL AND am.role = 'assistant'
	                    ORDER BY am.id DESC LIMIT 1) ls ON true
 LEFT JOIN LATERAL (SELECT count(*) AS n FROM agent_chats c
                    WHERE c.agent_id = a.id AND ` + chatOf + ` AND c.deleted_at IS NULL
                    AND (SELECT am.status FROM agent_messages am WHERE am.chat_id = c.id AND am.role = 'assistant' ORDER BY am.id DESC LIMIT 1) = 'awaiting') pending ON true`
}

func scanAgent(row pgx.Row) (*Agent, error) {
	var a Agent
	var set AgentSettings
	var excerpt *string
	err := row.Scan(&a.ID, &a.Owner.ID, &a.Owner.Username, &a.Owner.DisplayName, &a.Owner.AvatarURL, &a.Name, &a.AvatarEmoji, &a.AvatarColor, &a.AvatarURL, &a.Description, &a.Starters,
		&a.ModelName, &a.Visibility, &a.Disabled, &a.ChatUsers, &excerpt, &a.LastAt, &a.CreatedAt, &a.UpdatedAt, &a.Status,
		&set.SystemPrompt, &set.ModelID, &set.CustomBaseURL, &set.CustomModel, &set.CustomKeyHint, &set.Temperature, &set.Tools, &set.PublicDailyLimit,
		&a.TokenID, &a.CustomKeyEnc, &a.Site, &set.ForumIDs, &a.AwaitingChats, &a.Unread)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if excerpt != nil {
		a.LastExcerpt = *excerpt
	}
	a.ProfileURL = "/a/" + strconv.FormatInt(a.TokenID, 10)
	a.ModelID = set.ModelID
	a.Settings = &set
	return &a, nil
}

func scanAgents(rows pgx.Rows) ([]Agent, error) {
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// Agent returns an agent that was not deleted, with what viewer last said
// to it. Settings are filled in; leaving them out for others is the caller's.
func (s *Store) Agent(ctx context.Context, id, viewer int64) (*Agent, error) {
	return scanAgent(s.pool.QueryRow(ctx, agentSelect("$2")+` WHERE a.id = $1 AND a.deleted_at IS NULL`, id, viewer))
}

// MyAgents lists the agents the user made and those they talked to, most
// recently used first.
func (s *Store) MyAgents(ctx context.Context, userID int64) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, agentSelect("$1")+`
	 WHERE a.deleted_at IS NULL AND (a.owner_id = $1 OR (a.visibility = 'public' AND EXISTS
	       (SELECT 1 FROM agent_chats c WHERE c.agent_id = a.id AND c.user_id = $1 AND c.deleted_at IS NULL)))
	 ORDER BY GREATEST(lm.created_at, CASE WHEN a.owner_id = $1 THEN a.updated_at END) DESC NULLS LAST, a.id DESC
	 LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	return scanAgents(rows)
}

// PublicAgents lists agents anyone may talk to, those talked to most
// recently first, matching q in name or description when it is given.
func (s *Store) PublicAgents(ctx context.Context, viewer int64, q string, offset, limit int) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, agentSelect("$1")+`
	 WHERE a.deleted_at IS NULL AND a.visibility = 'public' AND a.disabled_at IS NULL AND o.suspended_at IS NULL
	   AND ($2 = '' OR a.name ILIKE '%' || $2 || '%' OR a.description ILIKE '%' || $2 || '%')
	 ORDER BY (SELECT max(c.last_message_at) FROM agent_chats c WHERE c.agent_id = a.id) DESC NULLS LAST, a.id DESC
	 OFFSET $3 LIMIT $4`, viewer, q, offset, limit)
	if err != nil {
		return nil, err
	}
	return scanAgents(rows)
}

// SiteAgents lists the site's own agents, those changed or talked to
// most recently first, with what the viewer, an administrator, last said
// to each or what its tasks did.
func (s *Store) SiteAgents(ctx context.Context, viewer int64) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, agentSelect("$1")+`
	 WHERE a.deleted_at IS NULL AND o.system
	 ORDER BY GREATEST(lm.created_at, a.updated_at) DESC, a.id DESC LIMIT 200`, viewer)
	if err != nil {
		return nil, err
	}
	return scanAgents(rows)
}

// MoveAgentToSite gives the agent to the site's account: it writes in that
// name from now on, and its tasks run in the site account's chats. What it
// wrote before stays under its owner, as do their own chats with it.
func (s *Store) MoveAgentToSite(ctx context.Context, id, siteUserID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var tokenID int64
	if err := tx.QueryRow(ctx, `UPDATE agents SET owner_id = $2, visibility = 'private', custom_key_enc = '', custom_key_hint = '', updated_at = now()
	 WHERE id = $1 AND deleted_at IS NULL RETURNING token_id`, id, siteUserID).Scan(&tokenID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tokens SET user_id = $2 WHERE id = $1`, tokenID, siteUserID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE agent_chats SET user_id = $2 WHERE id IN (SELECT chat_id FROM agent_tasks WHERE agent_id = $1 AND chat_id IS NOT NULL)`, id, siteUserID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// AdminAgents lists every public agent for administrators.
func (s *Store) AdminAgents(ctx context.Context) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, agentSelect("0")+` WHERE a.deleted_at IS NULL AND a.visibility = 'public' ORDER BY a.id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	return scanAgents(rows)
}

// AgentInput is what makes an agent, apart from its key.
type AgentInput struct {
	Name, AvatarEmoji, AvatarColor, AvatarURL, Description, SystemPrompt string
	Starters                                                             []string
	ModelID                                                              *int64
	CustomBaseURL, CustomModel                                           string
	Temperature                                                          *float32
	Tools                                                                []string
	Visibility                                                           string
	PublicDailyLimit                                                     int
	ForumIDs                                                             []int64
}

// agentScopes are the token scopes for what an agent may do.
func agentScopes(tools []string) []string {
	scopes := []string{"read"}
	for _, t := range tools {
		if t == "write" {
			scopes = append(scopes, "write")
		}
	}
	return scopes
}

// CreateAgent makes an agent and the token that marks what it writes.
// keyEnc and keyHint are for the owner's own service, if it uses one.
func (s *Store) CreateAgent(ctx context.Context, ownerID int64, in AgentInput, tokenHash, tokenPrefix, keyEnc, keyHint string) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var tokenID, id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO tokens (user_id, kind, name, token_hash, token_prefix, scopes) VALUES ($1, 'agent', $2, $3, $4, $5) RETURNING id`,
		ownerID, in.Name, tokenHash, tokenPrefix, agentScopes(in.Tools)).Scan(&tokenID); err != nil {
		return 0, err
	}
	if err := tx.QueryRow(ctx,
		`INSERT INTO agents (owner_id, token_id, name, avatar_emoji, avatar_color, description, system_prompt, starters, model_id,
		                     custom_base_url, custom_model, custom_key_enc, custom_key_hint, temperature, tools, visibility, public_daily_limit, avatar_url, forum_ids)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19) RETURNING id`,
		ownerID, tokenID, in.Name, in.AvatarEmoji, in.AvatarColor, in.Description, in.SystemPrompt, nonNil(in.Starters), in.ModelID,
		in.CustomBaseURL, in.CustomModel, keyEnc, keyHint, in.Temperature, nonNil(in.Tools), in.Visibility, in.PublicDailyLimit, in.AvatarURL, nonNilIDs(in.ForumIDs)).Scan(&id); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func nonNilIDs(s []int64) []int64 {
	if s == nil {
		return []int64{}
	}
	return s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// UpdateAgent changes an agent; its key stays as it was when keyEnc is nil,
// and is cleared when the agent moves to a site model.
func (s *Store) UpdateAgent(ctx context.Context, id int64, in AgentInput, keyEnc, keyHint *string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var tokenID int64
	if err := tx.QueryRow(ctx,
		`UPDATE agents SET name = $2, avatar_emoji = $3, avatar_color = $4, description = $5, system_prompt = $6, starters = $7, model_id = $8,
		        custom_base_url = $9, custom_model = $10,
		        custom_key_enc = CASE WHEN $8::bigint IS NOT NULL THEN '' ELSE COALESCE($11, custom_key_enc) END,
		        custom_key_hint = CASE WHEN $8::bigint IS NOT NULL THEN '' ELSE COALESCE($12, custom_key_hint) END,
		        temperature = $13, tools = $14, visibility = $15, public_daily_limit = $16, avatar_url = $17, forum_ids = $18, updated_at = now()
		 WHERE id = $1 AND deleted_at IS NULL RETURNING token_id`,
		id, in.Name, in.AvatarEmoji, in.AvatarColor, in.Description, in.SystemPrompt, nonNil(in.Starters), in.ModelID,
		in.CustomBaseURL, in.CustomModel, keyEnc, keyHint, in.Temperature, nonNil(in.Tools), in.Visibility, in.PublicDailyLimit, in.AvatarURL, nonNilIDs(in.ForumIDs)).Scan(&tokenID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tokens SET name = $2, scopes = $3 WHERE id = $1`, tokenID, in.Name, agentScopes(in.Tools)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteAgent removes an agent and revokes its token; what it wrote stays.
func (s *Store) DeleteAgent(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var tokenID int64
	if err := tx.QueryRow(ctx, `UPDATE agents SET deleted_at = now(), custom_key_enc = '' WHERE id = $1 AND deleted_at IS NULL RETURNING token_id`, id).Scan(&tokenID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1`, tokenID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DisableAgent stops or restarts an agent, by an administrator.
func (s *Store) DisableAgent(ctx context.Context, id int64, disabled bool) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE agents SET disabled_at = CASE WHEN $2 THEN COALESCE(disabled_at, now()) END WHERE id = $1 AND deleted_at IS NULL`, id, disabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AgentChat is one person's conversation with an agent.
type AgentChat struct {
	ID             int64     `json:"id"`
	AgentID        int64     `json:"agent_id"`
	Title          string    `json:"title"`
	MessageCount   int       `json:"message_count"`
	Unread         bool      `json:"unread" doc:"Whether this reader has unread received assistant messages in this chat."`
	Status         string    `json:"status,omitempty" enum:"idle,running,awaiting,error,stopped" doc:"Execution state, included when listing chats."`
	LastReceivedID int64     `json:"last_received_id" doc:"Newest received assistant message eligible for the read cursor."`
	CreatedAt      time.Time `json:"created_at"`
	LastMessageAt  time.Time `json:"last_message_at"`
	ModelID        *int64    `json:"model_id,omitempty" doc:"The site model it talks to instead of its agent's own."`
	// Summary stands for the messages up to SummaryUpto, which the model is
	// no longer given.
	Summary            string `json:"summary,omitempty" doc:"What the model remembers of the chat's earlier part, which it is no longer given."`
	SummaryUpto        *int64 `json:"summary_upto,omitempty" doc:"The last message the summary stands for."`
	TaskContextStartID *int64 `json:"-"` // First message of the latest independent task run.
	Titled             bool   `json:"-"`
	UserID             int64  `json:"-"`
}

const agentChatColumns = `c.id, c.agent_id, c.title, (SELECT count(*) FROM agent_messages m WHERE m.chat_id = c.id AND m.role <> 'tool'),
	c.created_at, c.last_message_at, c.model_id, c.summary, c.summary_upto, c.titled, c.user_id, c.task_context_start_id`

func scanAgentChat(row pgx.Row, extra ...any) (*AgentChat, error) {
	var c AgentChat
	dest := []any{&c.ID, &c.AgentID, &c.Title, &c.MessageCount, &c.CreatedAt, &c.LastMessageAt, &c.ModelID, &c.Summary, &c.SummaryUpto, &c.Titled, &c.UserID, &c.TaskContextStartID}
	err := row.Scan(append(dest, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

func (s *Store) CreateAgentChat(ctx context.Context, agentID, userID int64) (*AgentChat, error) {
	return scanAgentChat(s.pool.QueryRow(ctx,
		`WITH c AS (INSERT INTO agent_chats (agent_id, user_id) VALUES ($1, $2) RETURNING *) SELECT `+agentChatColumns+` FROM c`, agentID, userID))
}

// AgentChat returns a chat that was not deleted.
func (s *Store) AgentChat(ctx context.Context, id int64) (*AgentChat, error) {
	return scanAgentChat(s.pool.QueryRow(ctx, `SELECT `+agentChatColumns+` FROM agent_chats c WHERE c.id = $1 AND c.deleted_at IS NULL`, id))
}

// AgentChats lists the user's chats with an agent, the latest first.
// More users' chats may be asked for: the site account's, for a site agent.
func (s *Store) AgentChats(ctx context.Context, agentID, viewerID int64, userIDs ...int64) ([]AgentChat, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+agentChatColumns+`,
      `+agentChatShowsUnread+` AND COALESCE(received.id,0)>COALESCE(cr.message_id,0),
      CASE WHEN c.running_since > now()-interval '`+agentRunLease+`' THEN 'running'
           WHEN latest.status='awaiting' THEN 'awaiting'
           WHEN latest.status IN ('error','streaming') THEN 'error'
           WHEN latest.status='stopped' THEN 'stopped' ELSE 'idle' END,
      COALESCE(received.id,0)
      FROM agent_chats c
      LEFT JOIN agent_chat_reads cr ON cr.chat_id=c.id AND cr.user_id=$3
      LEFT JOIN LATERAL (SELECT m.status FROM agent_messages m WHERE m.chat_id=c.id AND m.role='assistant' ORDER BY m.id DESC LIMIT 1) latest ON true
      LEFT JOIN LATERAL (SELECT m.id FROM agent_messages m WHERE m.chat_id=c.id AND m.role='assistant'
        AND m.status<>'streaming' AND (m.body_md<>'' OR m.error<>'' OR m.image_generated) ORDER BY m.id DESC LIMIT 1) received ON true
      WHERE c.agent_id=$1 AND c.user_id=ANY($2) AND c.deleted_at IS NULL
      ORDER BY c.last_message_at DESC,c.id DESC LIMIT 100`, agentID, userIDs, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentChat{}
	for rows.Next() {
		var unread bool
		var status string
		var lastReceivedID int64
		c, err := scanAgentChat(rows, &unread, &status, &lastReceivedID)
		if err != nil {
			return nil, err
		}
		c.Unread, c.Status, c.LastReceivedID = unread, status, lastReceivedID
		out = append(out, *c)
	}
	return out, rows.Err()
}

// SetAgentChatModel has the chat talk to a site model, or with nil to its
// agent's own again.
func (s *Store) SetAgentChatModel(ctx context.Context, id int64, modelID *int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_chats SET model_id = $2 WHERE id = $1 AND deleted_at IS NULL`, id, modelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// TitleAgentChat names a chat. With auto, for its model naming it after its
// first exchange, it leaves a chat its owner named alone.
func (s *Store) TitleAgentChat(ctx context.Context, id int64, title string, auto bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_chats SET title = $2, titled = true WHERE id = $1 AND deleted_at IS NULL AND NOT ($3 AND titled)`, id, title, auto)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 && !auto {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteAgentChat(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_chats SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AgentMessage is one turn of a chat: what the person said, what the agent
// answered, or what a tool it called gave back.
type AgentMessage struct {
	ID               int64             `json:"id"`
	ChatID           int64             `json:"chat_id"`
	Role             string            `json:"role" enum:"user,assistant,tool"`
	Body             string            `json:"body" doc:"Markdown. For a tool, what it gave back, shortened."`
	Reasoning        string            `json:"reasoning,omitempty" doc:"What a thinking model thought first."`
	ToolCalls        json.RawMessage   `json:"tool_calls,omitempty" doc:"For an assistant turn, the tools it called."`
	ToolCallID       string            `json:"tool_call_id,omitempty"`
	ToolName         string            `json:"tool_name,omitempty"`
	Status           string            `json:"status" enum:"done,streaming,awaiting,error,stopped"`
	Error            string            `json:"error,omitempty"`
	Model            string            `json:"model,omitempty"`
	ImageGenerated   bool              `json:"image_generated,omitempty"`
	PromptTokens     int               `json:"prompt_tokens,omitempty"`
	CompletionTokens int               `json:"completion_tokens,omitempty"`
	Attachments      []AgentAttachment `json:"attachments,omitempty" doc:"Text the person attached to what they said."`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// AgentAttachment is a text file, or long text pasted, given with a message.
type AgentAttachment struct {
	Name string `json:"name" doc:"The file's name; empty for pasted text."`
	Text string `json:"text"`
}

const agentMessageColumns = `id, chat_id, role, body_md, reasoning, tool_calls, tool_call_id, tool_name, status, error, model,
	prompt_tokens, completion_tokens, attachments, created_at, updated_at, image_generated`

func scanAgentMessage(row pgx.Row) (*AgentMessage, error) {
	var m AgentMessage
	var calls, files []byte
	err := row.Scan(&m.ID, &m.ChatID, &m.Role, &m.Body, &m.Reasoning, &calls, &m.ToolCallID, &m.ToolName, &m.Status, &m.Error, &m.Model,
		&m.PromptTokens, &m.CompletionTokens, &files, &m.CreatedAt, &m.UpdatedAt, &m.ImageGenerated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if len(files) > 0 {
		json.Unmarshal(files, &m.Attachments)
	}
	if len(calls) > 0 {
		m.ToolCalls = calls
	}
	return &m, err
}

// AddAgentMessage adds a turn to a chat, naming the chat after the first
// thing said in it.
func (s *Store) AddAgentMessage(ctx context.Context, m AgentMessage) (*AgentMessage, error) {
	var calls any
	if len(m.ToolCalls) > 0 {
		calls = m.ToolCalls
	}
	if m.Status == "" {
		m.Status = "done"
	}
	var files any
	if len(m.Attachments) > 0 {
		files, _ = json.Marshal(m.Attachments)
	}
	out, err := scanAgentMessage(s.pool.QueryRow(ctx,
		`INSERT INTO agent_messages (chat_id, role, body_md, reasoning, tool_calls, tool_call_id, tool_name, status, error, model, attachments)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING `+agentMessageColumns,
		m.ChatID, m.Role, m.Body, m.Reasoning, calls, m.ToolCallID, m.ToolName, m.Status, m.Error, m.Model, files))
	if err != nil {
		return nil, err
	}
	title := ""
	if m.Role == "user" {
		title = m.Body
		if title == "" && len(m.Attachments) > 0 {
			title = m.Attachments[0].Name
		}
		title = strings.Join(strings.Fields(title), " ")
		if r := []rune(title); len(r) > 40 {
			title = string(r[:40]) + "…"
		}
	}
	_, err = s.pool.Exec(ctx, `UPDATE agent_chats SET last_message_at = now(), title = CASE WHEN title = '' THEN $2 ELSE title END WHERE id = $1`, m.ChatID, title)
	return out, err
}

// StartAgentTaskContext keeps the transcript but makes this run independent.
// The boundary is persisted so confirmation and later continuation use the same run.
func (s *Store) StartAgentTaskContext(ctx context.Context, chatID, messageID int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_chats SET task_context_start_id = $2, summary = '', summary_upto = NULL
 WHERE id = $1 AND deleted_at IS NULL AND EXISTS (
 SELECT 1 FROM agent_messages WHERE id = $2 AND chat_id = $1 AND role = 'user')`, chatID, messageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SaveAgentMessage writes how an agent's turn stands now.
func (s *Store) SaveAgentMessage(ctx context.Context, m *AgentMessage) error {
	var calls any
	if len(m.ToolCalls) > 0 {
		calls = m.ToolCalls
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE agent_messages SET body_md = $2, reasoning = $3, tool_calls = $4, status = $5, error = $6, model = $7,
		        prompt_tokens = $8, completion_tokens = $9, updated_at = now() WHERE id = $1`,
		m.ID, m.Body, m.Reasoning, calls, m.Status, m.Error, m.Model, m.PromptTokens, m.CompletionTokens)
	return err
}

func (s *Store) AgentMessage(ctx context.Context, id int64) (*AgentMessage, error) {
	return scanAgentMessage(s.pool.QueryRow(ctx, `SELECT `+agentMessageColumns+` FROM agent_messages WHERE id = $1`, id))
}

// AgentMessages lists a chat's turns oldest first: the last limit of
// them before the turn given by before, or the last ones when it is 0.
func (s *Store) AgentMessages(ctx context.Context, chatID, before int64, limit int) ([]AgentMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT * FROM (SELECT `+agentMessageColumns+` FROM agent_messages
	 WHERE chat_id = $1 AND ($2 = 0 OR id < $2) ORDER BY id DESC LIMIT $3) m ORDER BY id`, chatID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentMessage{}
	for rows.Next() {
		m, err := scanAgentMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// DeleteAgentMessagesFrom removes a chat's turns from the one given by id
// on, to answer again.
// SummarizeAgentChat keeps a summary of a chat up to a message, unless
// another has been kept since the one it was written from (from).
func (s *Store) SummarizeAgentChat(ctx context.Context, id int64, summary string, upto int64, from *int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_chats SET summary = $2, summary_upto = $3
	 WHERE id = $1 AND summary_upto IS NOT DISTINCT FROM $4 AND task_context_start_id IS NULL`, id, summary, upto, from)
	return tag.RowsAffected() == 1, err
}

func (s *Store) DeleteAgentMessagesFrom(ctx context.Context, chatID, id int64) error {
	// A summary of what is taken away is let go too.
	if _, err := s.pool.Exec(ctx, `UPDATE agent_chats SET summary = '', summary_upto = NULL WHERE id = $1 AND summary_upto >= $2`, chatID, id); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM agent_messages WHERE chat_id = $1 AND id >= $2`, chatID, id)
	return err
}

// AddLLMUsage counts a request against the user for the day: against the
// site's models when agentID is 0, or else against an agent of someone's
// own service.
func (s *Store) AddLLMUsage(ctx context.Context, userID, agentID int64, requests, prompt, completion int) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO llm_usage (user_id, day, agent_id, requests, prompt_tokens, completion_tokens) VALUES ($1, current_date, $2, $3, $4, $5)
		 ON CONFLICT (user_id, day, agent_id) DO UPDATE SET requests = llm_usage.requests + $3,
		   prompt_tokens = llm_usage.prompt_tokens + $4, completion_tokens = llm_usage.completion_tokens + $5`,
		userID, agentID, requests, prompt, completion)
	return err
}

// LLMUsageToday is what the user used today: requests and tokens.
func (s *Store) LLMUsageToday(ctx context.Context, userID, agentID int64) (requests int, tokens int64, err error) {
	err = s.pool.QueryRow(ctx, `SELECT COALESCE(sum(requests), 0), COALESCE(sum(prompt_tokens + completion_tokens), 0)
	 FROM llm_usage WHERE user_id = $1 AND day = current_date AND agent_id = $2`, userID, agentID).Scan(&requests, &tokens)
	return
}

// ParseOffset reads a cursor that is a plain offset.
func ParseOffset(cursor string) int {
	n, err := strconv.Atoi(cursor)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// agentRunLease is how long a claim on a chat holds if whoever made it
// went away without letting go.
const agentRunLease = "12 minutes"

// ClaimAgentChat marks a chat as being answered, unless it is already.
func (s *Store) ClaimAgentChat(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE agent_chats SET running_since = now(), stop_requested = false
	 WHERE id = $1 AND (running_since IS NULL OR running_since < now() - interval '`+agentRunLease+`')`, id)
	return tag.RowsAffected() > 0, err
}

func (s *Store) ReleaseAgentChat(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_chats SET running_since = NULL WHERE id = $1`, id)
	return err
}

// AgentChatRunning tells whether an answer is being written in the chat.
func (s *Store) AgentChatRunning(ctx context.Context, id int64) (bool, error) {
	var running bool
	err := s.pool.QueryRow(ctx, `SELECT running_since IS NOT NULL AND running_since > now() - interval '`+agentRunLease+`'
	 FROM agent_chats WHERE id = $1`, id).Scan(&running)
	return running, err
}

// SettleAwaiting gives up on writes in the chat still waiting for the person
// to confirm them, as when they say something else instead.
func (s *Store) SettleAwaiting(ctx context.Context, chatID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE agent_messages SET status = 'done', updated_at = now() WHERE chat_id = $1 AND status = 'awaiting'`, chatID)
	return err
}

// LatestAgentMessage is the chat's newest turn by the agent, if any.
func (s *Store) LatestAgentMessage(ctx context.Context, chatID int64) (*AgentMessage, error) {
	return scanAgentMessage(s.pool.QueryRow(ctx, `SELECT `+agentMessageColumns+` FROM agent_messages
	 WHERE chat_id = $1 AND role = 'assistant' ORDER BY id DESC LIMIT 1`, chatID))
}

// LastUserMessage is what the person said last in the chat.
func (s *Store) LastUserMessage(ctx context.Context, chatID int64) (*AgentMessage, error) {
	return scanAgentMessage(s.pool.QueryRow(ctx, `SELECT `+agentMessageColumns+` FROM agent_messages
	 WHERE chat_id = $1 AND role = 'user' ORDER BY id DESC LIMIT 1`, chatID))
}

// CountAgents is how many agents the user has.
func (s *Store) CountAgents(ctx context.Context, ownerID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM agents WHERE owner_id = $1 AND deleted_at IS NULL`, ownerID).Scan(&n)
	return n, err
}

// MarkAgentChatRead only advances through messages actually delivered to the
// reader. Never use a current maximum here: a concurrent reply stays unread.
func (s *Store) MarkAgentChatRead(ctx context.Context, chatID, userID, messageID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO agent_chat_reads(chat_id,user_id,message_id)
 SELECT $1,$2,COALESCE(max(id),0) FROM agent_messages WHERE chat_id=$1 AND id<=$3
 ON CONFLICT(chat_id,user_id) DO UPDATE SET message_id=GREATEST(agent_chat_reads.message_id,excluded.message_id)`, chatID, userID, messageID)
	return err
}
