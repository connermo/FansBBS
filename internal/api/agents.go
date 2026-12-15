package api

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Agents the site runs. Someone makes one with a prompt and a model, the
// site's or one at their own service, and talks to it; they may let
// everyone talk to it too. Chats are private to whoever has them.

const (
	settingAgents       = "agents_enabled"
	settingAgentsPublic = "agents_public_enabled"
	settingAgentTokens  = "agent_daily_tokens"

	maxAgentsPerUser = 20
	// What an agent may be given when nothing says otherwise.
	defaultContextWindow = 65536
	defaultMaxOutput     = 4096
)

var agentColors = []string{"", "green", "blue", "purple", "orange", "red", "pink", "gray"}

var openRouterEndpointPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*(/[a-zA-Z0-9][a-zA-Z0-9._-]*)*$`)

func isOpenRouterURL(u *url.URL) bool {
	return u.Scheme == "https" && slices.Contains([]string{"openrouter.ai", "us.openrouter.ai", "eu.openrouter.ai"}, strings.ToLower(u.Hostname()))
}

type agentBody struct {
	Name             string   `json:"name" minLength:"1" maxLength:"32"`
	AvatarEmoji      string   `json:"avatar_emoji,omitempty" maxLength:"32"`
	AvatarColor      string   `json:"avatar_color,omitempty" maxLength:"16" doc:"green, blue, purple, orange, red, pink or gray."`
	AvatarURL        string   `json:"avatar_url,omitempty" maxLength:"100" doc:"The path of an image from POST /api/v1/uploads, shown instead of the emoji; empty for none."`
	Description      string   `json:"description,omitempty" maxLength:"280"`
	SystemPrompt     string   `json:"system_prompt,omitempty" maxLength:"8000" doc:"What the agent is told before every chat."`
	Starters         []string `json:"starters,omitempty" maxItems:"4" doc:"Questions offered to someone starting a chat, up to 100 characters each."`
	ModelID          *int64   `json:"model_id,omitempty" doc:"One of the site's models; leave it out to use your own service."`
	CustomBaseURL    string   `json:"custom_base_url,omitempty" maxLength:"300" doc:"Your own OpenAI-compatible service, such as https://api.deepseek.com."`
	CustomModel      string   `json:"custom_model,omitempty" maxLength:"100"`
	CustomKey        *string  `json:"custom_key,omitempty" maxLength:"300" doc:"Your service's API key. Leave it out to keep the one set before."`
	Temperature      *float32 `json:"temperature,omitempty" minimum:"0" maximum:"2"`
	Tools            []string `json:"tools,omitempty" doc:"What it may do: read (the forum); web (search the web and read pages, when the site allows it); and only in your own chats, each change after you confirm it: write (post, reply and follow for you), edit (edit and delete what you wrote), moderate (manage community tasks, pin, move, close, lock, hide, and edit or delete others' content, where you moderate), messages (read and send your private messages), admin (make and change forums, while you are an administrator)."`
	Visibility       string   `json:"visibility,omitempty" enum:"private,public" default:"private"`
	PublicDailyLimit int      `json:"public_daily_limit,omitempty" minimum:"0" maximum:"10000" doc:"On your own service, messages a day each other person may send it."`
	Site             bool     `json:"site,omitempty" doc:"On making it, administrators only: the site's own agent, not yours, on a site model. It is ignored on a change."`
	ForumIDs         []int64  `json:"forum_ids,omitempty" maxItems:"100" doc:"For a site agent: the forums it moderates, with those under them, when it may moderate."`
}

type agentInput struct {
	Body agentBody
}

type agentOutput struct {
	Body *store.Agent
}

type chatTitleInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Title string `json:"title" maxLength:"80"`
	}
}

type chatModelInput struct {
	ID   int64 `path:"id"`
	Body struct {
		ModelID *int64 `json:"model_id,omitempty" doc:"A site model's id; leave it out for the agent's own."`
	}
}

type agentIDInput struct {
	ID int64 `path:"id"`
}

type updateAgentInput struct {
	ID   int64 `path:"id"`
	Body agentBody
}

type agentListInput struct {
	Scope  string `query:"scope" enum:"mine,public,site" default:"mine" doc:"mine: yours and those you talked to. public: everyone's that anyone may talk to. site: the site's own (administrators)."`
	Q      string `query:"q" maxLength:"64"`
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit" minimum:"1" maximum:"50" default:"30"`
}

type agentListOutput struct {
	Body struct {
		Items      []store.Agent `json:"items"`
		NextCursor string        `json:"next_cursor,omitempty"`
	}
}

type siteModel struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Model         string `json:"model"`
	SupportsTools bool   `json:"supports_tools"`
}

type siteModelsOutput struct {
	Body struct {
		Items []siteModel `json:"items"`
		// KeysAllowed tells whether you may give an agent your own key.
		KeysAllowed bool `json:"keys_allowed" doc:"Whether the site can keep an API key of yours; it cannot without FANSBBS_SECRET_KEY."`
		Enabled     bool `json:"enabled" doc:"Whether agents are on."`
		Public      bool `json:"public" doc:"Whether agents may be made public."`
		Web         bool `json:"web" doc:"Whether agents may go on the web, if theirs allow it."`
		WebSearch   bool `json:"web_search" doc:"Whether they can search it, besides reading pages."`
	}
}

type siteModelsInput struct {
	Kind string `query:"kind" enum:"chat,image" default:"chat"`
}

type agentOverviewInput struct {
	Zone string `query:"tz" maxLength:"64" default:"UTC" doc:"The IANA time zone days are counted in, such as Asia/Shanghai."`
}

type agentOverviewOutput struct {
	Body *store.AgentOverview
}

type agentUsageOutput struct {
	Body struct {
		TokensUsed  int64 `json:"tokens_used" doc:"Tokens of the site's models used today."`
		TokensLimit int64 `json:"tokens_limit" doc:"Tokens a day of the site's models; 0 with unlimited set means no limit, without it none."`
		Unlimited   bool  `json:"unlimited" doc:"There is no limit to the tokens a day."`
		Requests    int   `json:"requests"`
	}
}

type agentChatsOutput struct {
	Body struct {
		Items []store.AgentChat `json:"items"`
	}
}

type agentChatOutput struct {
	Body *store.AgentChat
}

type agentMessagesInput struct {
	ID     int64 `path:"id"`
	Before int64 `query:"before" doc:"A turn's ID: list those before it."`
	Limit  int   `query:"limit" minimum:"1" maximum:"200" default:"100"`
}

type agentMessagesOutput struct {
	Body struct {
		Items   []store.AgentMessage `json:"items"`
		More    bool                 `json:"more" doc:"Whether there are earlier turns."`
		Running bool                 `json:"running" doc:"Whether the agent is answering now; ask again to see more of it."`
	}
}

type llmModelBody struct {
	OpenRouterEndpoint       *string  `json:"openrouter_endpoint,omitempty" maxLength:"120" doc:"OpenRouter endpoint slug, such as inference-net/us. Empty restores automatic routing; omitted keeps the saved value."`
	OpenRouterAllowFallbacks *bool    `json:"openrouter_allow_fallbacks,omitempty" doc:"Allow OpenRouter to try other endpoints if the selected endpoint fails."`
	Temperature              *float64 `json:"temperature,omitempty" required:"false" nullable:"true" minimum:"0" maximum:"2"`
	TopP                     *float64 `json:"top_p,omitempty" required:"false" nullable:"true" minimum:"0" maximum:"1"`
	Name                     string   `json:"name" minLength:"1" maxLength:"64"`
	BaseURL                  string   `json:"base_url" minLength:"1" maxLength:"300"`
	Model                    string   `json:"model" minLength:"1" maxLength:"100"`
	Kind                     *string  `json:"kind,omitempty" enum:"chat,image" doc:"Defaults to chat on creation; omitted on update keeps the existing type."`
	APIKey                   *string  `json:"api_key,omitempty" maxLength:"300" doc:"Leave it out to keep the key set before; empty to remove it."`
	ContextWindow            int      `json:"context_window,omitempty" minimum:"0" maximum:"10000000"`
	MaxOutput                int      `json:"max_output,omitempty" minimum:"0" maximum:"1000000"`
	SupportsTools            *bool    `json:"supports_tools,omitempty"`
	Enabled                  *bool    `json:"enabled,omitempty"`
	Sort                     int      `json:"sort,omitempty"`
	GroupIDs                 []int64  `json:"group_ids,omitempty" maxItems:"100" doc:"Offer it to these groups."`
	Roles                    []string `json:"roles,omitempty" maxItems:"2" enum:"moderator,admin" doc:"Offer it to these roles."`
	MinTrust                 *int     `json:"min_trust,omitempty" minimum:"0" maximum:"4" doc:"Offer it from this trust level up. With no group, role or trust level it is for everyone; otherwise for whoever matches any."`
}

type agentQuotasOutput struct {
	Body struct {
		DailyTokens int                `json:"daily_tokens" doc:"The site's tokens a day; -1 is no limit, 0 none."`
		WebDaily    int                `json:"web_daily" doc:"The site's uses of the web a day; -1 is no limit, 0 none."`
		Groups      []store.GroupQuota `json:"groups"`
		Rules       []store.QuotaRule  `json:"rules" doc:"By role (moderator, admin), and by trust level (0 to 4)."`
	}
}

type quotaBody struct {
	DailyTokens *int `json:"daily_tokens" required:"false" minimum:"-1" maximum:"1000000000" nullable:"true" doc:"Null follows the site's setting, -1 is no limit, 0 is none."`
	WebDaily    *int `json:"web_daily" required:"false" minimum:"-1" maximum:"100000" nullable:"true" doc:"Null follows the site's setting, -1 is no limit, 0 is none."`
}

type groupQuotaInput struct {
	ID   int64 `path:"id"`
	Body quotaBody
}

type ruleQuotaInput struct {
	Kind string `path:"kind" enum:"role,trust"`
	Ref  string `path:"ref" doc:"moderator or admin; or a trust level, 0 to 4."`
	Body quotaBody
}

type ruleQuotaOutput struct {
	Body *store.QuotaRule
}

type groupQuotaOutput struct {
	Body *store.GroupQuota
}

type discoverModelsInput struct {
	Body struct {
		BaseURL string `json:"base_url" minLength:"1" maxLength:"300"`
		APIKey  string `json:"api_key,omitempty" maxLength:"300"`
	}
}
type discoverModelsOutput struct {
	Body struct {
		Items []llm.CatalogModel `json:"items"`
	}
}

type llmModelInput struct {
	Body llmModelBody
}

type updateLLMModelInput struct {
	ID   int64 `path:"id"`
	Body llmModelBody
}

type llmModelOutput struct {
	Body *store.LLMModel
}

type llmModelsOutput struct {
	Body struct {
		Items       []store.LLMModel `json:"items"`
		KeysAllowed bool             `json:"keys_allowed"`
	}
}

type testOutput struct {
	Body struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
		Answer  string `json:"answer,omitempty"`
		Ms      int64  `json:"ms"`
	}
}

type adminAgentsOutput struct {
	Body struct {
		Items []store.Agent `json:"items"`
	}
}

type disableAgentInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Disabled bool `json:"disabled"`
	}
}

// newLLMClients makes the clients for the site's models, which may be on
// its own network, and for people's own services, which may not.
func newLLMClients(allowPrivate bool) (site, own *llm.Client) {
	site = &llm.Client{HTTP: &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 3 * time.Minute, IdleConnTimeout: time.Minute,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	check := func(_, address string, _ syscall.RawConn) error {
		if allowPrivate {
			return nil
		}
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !publicAddress(ap.Addr()) {
			return errPrivateAddress
		}
		return nil
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: check}
	own = &llm.Client{HTTP: &http.Client{Transport: &http.Transport{
		// No proxy: the address check has to see the real target.
		DialContext: dialer.DialContext, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 90 * time.Second, IdleConnTimeout: time.Minute,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	return site, own
}

// checkServiceURL vets the address of someone's own model service.
func (s *Server) checkServiceURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return newError(http.StatusUnprocessableEntity, "bad_service_url", "the service address must be an http(s) URL, such as https://api.deepseek.com")
	}
	if s.cfg.LLMAllowPrivate {
		return nil
	}
	if u.Scheme != "https" {
		return newError(http.StatusUnprocessableEntity, "bad_service_url", "the service address must use https")
	}
	host := u.Hostname()
	if addr, err := netip.ParseAddr(host); err == nil && !publicAddress(addr) {
		return newError(http.StatusUnprocessableEntity, "bad_service_url", "the service must be on the public internet")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || !strings.Contains(host, ".") {
		return newError(http.StatusUnprocessableEntity, "bad_service_url", "the service must be on the public internet")
	}
	return nil
}

// agentFor is an agent as the viewer may see it, or not found.
func (s *Server) agentFor(ctx context.Context, p *principal, id int64) (*store.Agent, error) {
	a, err := s.store.Agent(ctx, id, p.User.ID)
	if err != nil {
		return nil, storeError(ctx, err, "agent")
	}
	if manages(p, a) {
		return a, nil
	}
	if a.Visibility != "public" || (a.Disabled && p.User.Role != store.RoleAdmin) {
		return nil, newError(http.StatusNotFound, "", "agent not found")
	}
	a.Settings = nil
	return a, nil
}

// hideSettings leaves out what only those who look after them see.
func hideSettings(items []store.Agent, p *principal) {
	for i := range items {
		if !manages(p, &items[i]) {
			items[i].Settings = nil
		}
	}
}

func (s *Server) agentInputFrom(ctx context.Context, b agentBody, current *store.Agent) (store.AgentInput, *string, *string, error) {
	in := store.AgentInput{
		Name: strings.TrimSpace(b.Name), AvatarEmoji: strings.TrimSpace(b.AvatarEmoji), AvatarColor: b.AvatarColor, AvatarURL: strings.TrimSpace(b.AvatarURL),
		Description: strings.TrimSpace(b.Description), SystemPrompt: strings.TrimSpace(b.SystemPrompt),
		Temperature: b.Temperature, Visibility: b.Visibility, PublicDailyLimit: b.PublicDailyLimit,
	}
	if in.Name == "" {
		return in, nil, nil, newError(http.StatusUnprocessableEntity, "", "name must not be blank")
	}
	if err := s.checkAvatar(ctx, in.AvatarURL); err != nil {
		return in, nil, nil, err
	}
	if !slices.Contains(agentColors, in.AvatarColor) {
		return in, nil, nil, newError(http.StatusUnprocessableEntity, "", "avatar_color must be one of "+strings.Join(agentColors[1:], ", "))
	}
	if in.Visibility == "" {
		in.Visibility = "private"
	}
	if in.Visibility == "public" && !s.settingBool(ctx, settingAgentsPublic) && (current == nil || current.Visibility != "public") {
		return in, nil, nil, newError(http.StatusForbidden, "public_agents_off", "this site does not let agents be public")
	}
	for _, st := range b.Starters {
		if st = strings.TrimSpace(st); st != "" {
			if len([]rune(st)) > 100 {
				return in, nil, nil, newError(http.StatusUnprocessableEntity, "", "a starter may be 100 characters at most")
			}
			in.Starters = append(in.Starters, st)
		}
	}
	for _, t := range b.Tools {
		if _, owner := agentOwnerKinds[t]; !owner && t != "read" && t != "web" {
			return in, nil, nil, newError(http.StatusUnprocessableEntity, "", "tools may be read, write, edit, moderate, messages, admin and web")
		}
		if !slices.Contains(in.Tools, t) {
			in.Tools = append(in.Tools, t)
		}
	}
	var keyEnc, keyHint *string
	if b.ModelID != nil {
		m, err := s.store.LLMModel(ctx, *b.ModelID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && !m.Enabled && (current == nil || current.ModelID == nil || *current.ModelID != m.ID)) {
			return in, nil, nil, newError(http.StatusUnprocessableEntity, "", "model_id is not one of the site's models")
		}
		if err != nil {
			return in, nil, nil, storeError(ctx, err, "model")
		}
		if m.Kind != store.ModelChat {
			return in, nil, nil, newError(http.StatusUnprocessableEntity, "model_not_chat", "生图模型不能作为 Agent 的聊天模型")
		}
		if current == nil || current.ModelID == nil || *current.ModelID != m.ID {
			if p := currentPrincipal(ctx); p != nil {
				open, err := s.store.LLMModelOpen(ctx, m.ID, p.User.ID)
				if err != nil {
					return in, nil, nil, storeError(ctx, err, "model")
				}
				if !open {
					return in, nil, nil, newError(http.StatusUnprocessableEntity, "model_closed", "this model is not offered to your groups")
				}
			}
		}
		in.ModelID = b.ModelID
		return in, nil, nil, nil
	}
	in.CustomBaseURL, in.CustomModel = strings.TrimSpace(b.CustomBaseURL), strings.TrimSpace(b.CustomModel)
	if in.CustomBaseURL == "" || in.CustomModel == "" {
		return in, nil, nil, newError(http.StatusUnprocessableEntity, "", "choose one of the site's models, or give your service's address and model")
	}
	if err := s.checkServiceURL(in.CustomBaseURL); err != nil {
		return in, nil, nil, err
	}
	if b.CustomKey != nil {
		key := strings.TrimSpace(*b.CustomKey)
		if key != "" {
			if s.secrets == nil {
				return in, nil, nil, newError(http.StatusConflict, "keys_unavailable", "this site cannot keep API keys: it was not given FANSBBS_SECRET_KEY")
			}
			enc, err := s.secrets.Seal(key)
			if err != nil {
				return in, nil, nil, newError(http.StatusInternalServerError, "", "internal error")
			}
			hint := keyHintOf(key)
			keyEnc, keyHint = &enc, &hint
		} else {
			empty := ""
			keyEnc, keyHint = &empty, &empty
		}
	}
	return in, keyEnc, keyHint, nil
}

func keyHintOf(key string) string {
	if len(key) <= 4 {
		return "••••"
	}
	return "••••" + key[len(key)-4:]
}

// requireAgentMaker gates making and changing agents: a person with a
// confirmed address, on a site with agents on.
func (s *Server) requireAgentMaker(ctx context.Context) (*principal, error) {
	p, err := requireHuman(ctx)
	if err != nil {
		return nil, err
	}
	if !p.User.EmailVerified {
		return nil, errUnverified
	}
	if !s.settingBool(ctx, settingAgents) {
		return nil, newError(http.StatusForbidden, "agents_off", "agents are turned off on this site")
	}
	return p, nil
}

func (s *Server) registerAgents(api huma.API) {
	tags := []string{"agents"}

	huma.Register(api, huma.Operation{
		OperationID: "list-agents", Method: http.MethodGet, Path: "/api/v1/agents",
		Summary: "List agents: yours, or everyone's public ones", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentListInput) (*agentListOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		out := &agentListOutput{}
		if in.Scope == "public" {
			if !s.settingBool(ctx, settingAgentsPublic) {
				out.Body.Items = []store.Agent{}
				return out, nil
			}
			offset := store.ParseOffset(in.Cursor)
			items, err := s.store.PublicAgents(ctx, p.User.ID, strings.TrimSpace(in.Q), offset, in.Limit+1)
			if err != nil {
				return nil, storeError(ctx, err, "agent")
			}
			if len(items) > in.Limit {
				items = items[:in.Limit]
				out.Body.NextCursor = strconv.Itoa(offset + in.Limit)
			}
			hideSettings(items, p)
			out.Body.Items = items
			return out, nil
		}
		if in.Scope == "site" {
			if p.User.Role != store.RoleAdmin {
				return nil, newError(http.StatusForbidden, "", "only administrators can do this")
			}
			if out.Body.Items, err = s.store.SiteAgents(ctx, p.User.ID); err != nil {
				return nil, storeError(ctx, err, "agent")
			}
			return out, nil
		}
		items, err := s.store.MyAgents(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		// Others' agents they made private or that were stopped drop out.
		kept := items[:0]
		for _, a := range items {
			if a.Owner.ID == p.User.ID || (a.Visibility == "public" && !a.Disabled) {
				kept = append(kept, a)
			}
		}
		hideSettings(kept, p)
		out.Body.Items = kept
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "create-agent", Method: http.MethodPost, Path: "/api/v1/agents",
		Summary: "Make an agent", Tags: tags, Security: bearerAuth, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *agentInput) (*agentOutput, error) {
		p, err := s.requireAgentMaker(ctx)
		if err != nil {
			return nil, err
		}
		owner := p.User.ID
		if in.Body.Site {
			if p.User.Role != store.RoleAdmin {
				return nil, newError(http.StatusForbidden, "", "only administrators can make the site's agents")
			}
			if in.Body.ModelID == nil {
				return nil, newError(http.StatusUnprocessableEntity, "", "a site agent runs on one of the site's models")
			}
			if owner = s.siteUserID(ctx, true); owner == 0 {
				return nil, newError(http.StatusInternalServerError, "", "the site has no account of its own")
			}
		}
		n, err := s.store.CountAgents(ctx, owner)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		if n >= maxAgentsPerUser && !in.Body.Site {
			return nil, newError(http.StatusConflict, "too_many_agents", "you have as many agents as one may: "+strconv.Itoa(maxAgentsPerUser))
		}
		ai, keyEnc, keyHint, err := s.agentInputFrom(ctx, in.Body, nil)
		if err != nil {
			return nil, err
		}
		if in.Body.Tools == nil {
			ai.Tools = []string{"read", "web"}
		}
		if in.Body.PublicDailyLimit == 0 {
			ai.PublicDailyLimit = 20
		}
		_, hash, prefix, err := newToken()
		if err != nil {
			return nil, newError(http.StatusInternalServerError, "", "internal error")
		}
		enc, hint := "", ""
		if keyEnc != nil {
			enc, hint = *keyEnc, *keyHint
		}
		if in.Body.Site {
			if ai.ForumIDs, err = s.siteAgentForums(ctx, in.Body.ForumIDs); err != nil {
				return nil, err
			}
		}
		id, err := s.store.CreateAgent(ctx, owner, ai, hash, prefix, enc, hint)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		a, err := s.store.Agent(ctx, id, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		return &agentOutput{Body: a}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-agent", Method: http.MethodGet, Path: "/api/v1/agents/{id}",
		Summary: "Get an agent", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*agentOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.agentFor(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		return &agentOutput{Body: a}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-agent", Method: http.MethodPut, Path: "/api/v1/agents/{id}",
		Summary: "Change your agent", Description: "Everything is set as given, but for the key, which stays unless custom_key is given.",
		Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *updateAgentInput) (*agentOutput, error) {
		p, err := s.requireAgentMaker(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.store.Agent(ctx, in.ID, p.User.ID)
		if err != nil || !manages(p, a) {
			return nil, newError(http.StatusNotFound, "", "agent not found")
		}
		ai, keyEnc, keyHint, err := s.agentInputFrom(ctx, in.Body, a)
		if err != nil {
			return nil, err
		}
		if a.Site {
			if ai.ModelID == nil {
				return nil, newError(http.StatusUnprocessableEntity, "", "a site agent runs on one of the site's models")
			}
			if ai.ForumIDs, err = s.siteAgentForums(ctx, in.Body.ForumIDs); err != nil {
				return nil, err
			}
		}
		if ai.ModelID == nil && keyEnc == nil && a.ModelID != nil {
			empty := ""
			keyEnc, keyHint = &empty, &empty
		}
		if err := s.store.UpdateAgent(ctx, a.ID, ai, keyEnc, keyHint); err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		a, err = s.store.Agent(ctx, a.ID, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		return &agentOutput{Body: a}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-agent", Method: http.MethodDelete, Path: "/api/v1/agents/{id}",
		Summary: "Delete your agent", Description: "What it posted stays, marked as written by an agent.",
		Tags: tags, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *agentIDInput) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.store.Agent(ctx, in.ID, p.User.ID)
		if err != nil || !manages(p, a) {
			return nil, newError(http.StatusNotFound, "", "agent not found")
		}
		return nil, storeErrorOrNil(ctx, s.store.DeleteAgent(ctx, a.ID), "agent")
	})

	huma.Register(api, huma.Operation{
		OperationID: "test-agent", Method: http.MethodPost, Path: "/api/v1/agents/{id}/test",
		Summary: "Check that your agent's model answers", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*testOutput, error) {
		p, err := s.requireAgentMaker(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.store.Agent(ctx, in.ID, p.User.ID)
		if err != nil || !manages(p, a) {
			return nil, newError(http.StatusNotFound, "", "agent not found")
		}
		if _, _, ok := s.allow(ctx, "agent-test:"+strconv.FormatInt(p.User.ID, 10), 6); !ok {
			return nil, newError(http.StatusTooManyRequests, "", "too many tests; wait a minute")
		}
		ep, client, _, err := s.agentEndpoint(ctx, a, nil)
		if err != nil {
			return nil, err
		}
		return s.testModel(ctx, client, ep), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-site-models", Method: http.MethodGet, Path: "/api/v1/llm-models",
		Summary: "The site's models an agent may use", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *siteModelsInput) (*siteModelsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		models, err := s.store.LLMModelsFor(ctx, p.User.ID, in.Kind)
		if err != nil {
			return nil, storeError(ctx, err, "model")
		}
		out := &siteModelsOutput{}
		out.Body.Items = []siteModel{}
		for _, m := range models {
			out.Body.Items = append(out.Body.Items, siteModel{ID: m.ID, Name: m.Name, Model: m.Model, SupportsTools: m.SupportsTools})
		}
		out.Body.KeysAllowed = s.secrets != nil
		out.Body.Enabled = s.settingBool(ctx, settingAgents)
		out.Body.Public = s.settingBool(ctx, settingAgentsPublic)
		out.Body.Web = s.settingBool(ctx, settingAgentWeb)
		_, out.Body.WebSearch = s.agentTools["web_search"]
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-agent-usage", Method: http.MethodGet, Path: "/api/v1/me/agent-usage",
		Summary: "What you used of the site's models today", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*agentUsageOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		requests, tokens, err := s.store.LLMUsageToday(ctx, p.User.ID, 0)
		if err != nil {
			return nil, storeError(ctx, err, "usage")
		}
		out := &agentUsageOutput{}
		out.Body.TokensUsed, out.Body.Requests = tokens, requests
		limit, _ := s.agentLimits(ctx, p.User.ID)
		out.Body.Unlimited = limit < 0
		out.Body.TokensLimit = max(limit, 0)
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-agent-overview", Method: http.MethodGet, Path: "/api/v1/me/agent-overview",
		Summary: "What your agents did, and what you did with agents", Tags: tags, Security: bearerAuth,
		Description: "Counts for the last 30 days, day by day, each of your agents, and the latest of what happened: posts and replies your agents wrote, and your chats.",
	}, func(ctx context.Context, in *agentOverviewInput) (*agentOverviewOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err := checkZone(in.Zone); err != nil {
			return nil, err
		}
		o, err := s.store.AgentOverview(ctx, p.User.ID, in.Zone)
		if err != nil {
			return nil, storeError(ctx, err, "agent overview")
		}
		return &agentOverviewOutput{Body: o}, nil
	})

	// Chats.

	huma.Register(api, huma.Operation{
		OperationID: "list-agent-chats", Method: http.MethodGet, Path: "/api/v1/agents/{id}/chats",
		Summary: "Your chats with an agent, the latest first", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*agentChatsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.agentFor(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		chats, err := s.store.AgentChats(ctx, in.ID, p.User.ID, s.chatOwners(ctx, p, a)...)
		if err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		out := &agentChatsOutput{}
		out.Body.Items = chats
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "create-agent-chat", Method: http.MethodPost, Path: "/api/v1/agents/{id}/chats",
		Summary: "Start a chat with an agent", Tags: tags, Security: bearerAuth, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *agentIDInput) (*agentChatOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		a, err := s.agentFor(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		if err := s.mayChat(ctx, p, a); err != nil {
			return nil, err
		}
		chat, err := s.store.CreateAgentChat(ctx, a.ID, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		return &agentChatOutput{Body: chat}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-agent-chat", Method: http.MethodGet, Path: "/api/v1/agent-chats/{id}",
		Summary: "Get one of your chats", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*agentChatOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		chat, err := s.ownChat(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		return &agentChatOutput{Body: chat}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "rename-agent-chat", Method: http.MethodPut, Path: "/api/v1/agent-chats/{id}",
		Summary: "Rename one of your chats", Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *chatTitleInput) (*agentChatOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		chat, err := s.ownChat(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		title := strings.TrimSpace(in.Body.Title)
		if title == "" {
			return nil, newError(http.StatusUnprocessableEntity, "", "a title is needed")
		}
		if err := s.store.TitleAgentChat(ctx, chat.ID, title, false); err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		chat.Title = title
		return &agentChatOutput{Body: chat}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-agent-chat", Method: http.MethodDelete, Path: "/api/v1/agent-chats/{id}",
		Summary: "Delete one of your chats", Tags: tags, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *agentIDInput) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.ownChat(ctx, p, in.ID); err != nil {
			return nil, err
		}
		return nil, storeErrorOrNil(ctx, s.store.DeleteAgentChat(ctx, in.ID), "chat")
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-agent-chat-model", Method: http.MethodPut, Path: "/api/v1/agent-chats/{id}/model",
		Summary:     "Choose the model a chat talks to",
		Description: "One of the site's models, or none for the agent's own. Its use counts against the site's daily quota.",
		Tags:        tags, Security: bearerAuth,
	}, func(ctx context.Context, in *chatModelInput) (*agentChatOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		chat, err := s.ownChat(ctx, p, in.ID)
		if err != nil {
			return nil, err
		}
		if in.Body.ModelID != nil {
			m, err := s.store.LLMModel(ctx, *in.Body.ModelID)
			if errors.Is(err, store.ErrNotFound) || (err == nil && !m.Enabled) {
				return nil, newError(http.StatusUnprocessableEntity, "", "the site offers no such model")
			}
			if err != nil {
				return nil, storeError(ctx, err, "model")
			}
			if m.Kind != store.ModelChat {
				return nil, newError(http.StatusUnprocessableEntity, "model_not_chat", "生图模型不能作为对话的聊天模型")
			}
			if open, err := s.store.LLMModelOpen(ctx, m.ID, p.User.ID); err != nil {
				return nil, storeError(ctx, err, "model")
			} else if !open {
				return nil, newError(http.StatusUnprocessableEntity, "model_closed", "this model is not offered to your groups")
			}
		}
		if err := s.store.SetAgentChatModel(ctx, chat.ID, in.Body.ModelID); err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		chat.ModelID = in.Body.ModelID
		return &agentChatOutput{Body: chat}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "read-agent-chat", Method: http.MethodPost, Path: "/api/v1/agent-chats/{id}/read",
		Summary: "Mark received agent messages as read", Tags: tags, Security: bearerAuth, DefaultStatus: 204,
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		Body struct {
			MessageID int64 `json:"message_id" minimum:"1"`
		}
	}) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err = s.ownChat(ctx, p, in.ID); err != nil {
			return nil, err
		}
		if err = s.store.MarkAgentChatRead(ctx, in.ID, p.User.ID, in.Body.MessageID); err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-agent-messages", Method: http.MethodGet, Path: "/api/v1/agent-chats/{id}/messages",
		Summary: "A chat's turns, oldest first",
		Description: "Send a message with POST to the same path: the answer streams back as server-sent events " +
			"(message, delta, done), and may also be read here while it is written.",
		Tags: tags, Security: bearerAuth,
	}, func(ctx context.Context, in *agentMessagesInput) (*agentMessagesOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.ownChat(ctx, p, in.ID); err != nil {
			return nil, err
		}
		if err := s.store.ExpireAgentImageJobs(ctx); err != nil {
			return nil, storeError(ctx, err, "image")
		}
		items, err := s.store.AgentMessages(ctx, in.ID, in.Before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "message")
		}
		out := &agentMessagesOutput{}
		if len(items) > in.Limit {
			items = items[1:]
			out.Body.More = true
		}
		running, err := s.store.AgentChatRunning(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		for i := range items {
			// An answer no one is writing any more was cut off.
			staleAfter := 2 * time.Minute
			if items[i].ImageGenerated {
				staleAfter = 4 * time.Minute
			}
			if items[i].Status == "streaming" && (!running || time.Since(items[i].UpdatedAt) > staleAfter) {
				items[i].Status, items[i].Error = "error", "回复中断了"
			}
		}
		out.Body.Items, out.Body.Running = items, running
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "stop-agent", Method: http.MethodPost, Path: "/api/v1/agent-chats/{id}/stop",
		Summary: "Stop the answer being written, or give up on a write waiting to be confirmed",
		Tags:    tags, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *agentIDInput) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.ownChat(ctx, p, in.ID); err != nil {
			return nil, err
		}
		if err := s.store.RequestAgentStop(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "chat")
		}
		m, err := s.store.LatestAgentMessage(ctx, in.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, storeError(ctx, err, "message")
		}
		if err := s.cache.Set(ctx, agentStopKey(m.ID), []byte("1"), 10*time.Minute); err != nil {
			return nil, newError(http.StatusServiceUnavailable, "", "cannot stop it now; try again")
		}
		if err := s.store.SettleAwaiting(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "message")
		}
		return nil, nil
	})

	// Administration.

	huma.Register(api, huma.Operation{
		OperationID: "admin-list-llm-models", Method: http.MethodGet, Path: "/api/v1/admin/llm-models",
		Summary: "The site's models", Tags: []string{"admin"}, Security: bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*llmModelsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		models, err := s.store.LLMModels(ctx, true)
		if err != nil {
			return nil, storeError(ctx, err, "model")
		}
		out := &llmModelsOutput{}
		out.Body.Items, out.Body.KeysAllowed = models, s.secrets != nil
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-discover-llm-models", Method: http.MethodPost, Path: "/api/v1/admin/llm-models/discover",
		Summary: "Read an OpenAI-compatible provider model catalog", Tags: []string{"admin"}, Security: bearerAuth,
	}, func(ctx context.Context, in *discoverModelsInput) (*discoverModelsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		base := strings.TrimRight(strings.TrimSpace(in.Body.BaseURL), "/")
		u, err := url.Parse(base)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, newError(http.StatusUnprocessableEntity, "bad_service_url", "请输入有效的 HTTP(S) 接口地址")
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		items, err := s.llmSite.ListModels(ctx, llm.Endpoint{BaseURL: base, APIKey: strings.TrimSpace(in.Body.APIKey)})
		if err != nil {
			return nil, newError(http.StatusBadGateway, "catalog_unavailable", modelErrorWords(err))
		}
		out := &discoverModelsOutput{}
		out.Body.Items = items
		return out, nil
	})

	saveModel := func(ctx context.Context, id int64, b llmModelBody) (*llmModelOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		m := store.LLMModel{Temperature: b.Temperature, TopP: b.TopP, ID: id, Name: strings.TrimSpace(b.Name), BaseURL: strings.TrimSpace(b.BaseURL), Model: strings.TrimSpace(b.Model), Kind: store.ModelChat,
			ContextWindow: b.ContextWindow, MaxOutput: b.MaxOutput, SupportsTools: true, Enabled: true, Sort: b.Sort, GroupIDs: []int64{}, Roles: []string{}, MinTrust: b.MinTrust}
		defaultAccess := b.Roles == nil && b.GroupIDs == nil && b.MinTrust == nil
		if id == 0 && defaultAccess {
			m.Roles = []string{"admin"}
		}
		if id != 0 {
			current, err := s.store.LLMModel(ctx, id)
			if err != nil {
				return nil, storeError(ctx, err, "model")
			}
			m.Kind = current.Kind
			if defaultAccess {
				m.Roles, m.GroupIDs, m.MinTrust = current.Roles, current.GroupIDs, current.MinTrust
			}
			m.OpenRouterEndpoint = current.OpenRouterEndpoint
			m.OpenRouterAllowFallbacks = current.OpenRouterAllowFallbacks
		}
		if b.Kind != nil {
			m.Kind = *b.Kind
		}
		if id != 0 && m.Kind == store.ModelImage {
			used, err := s.store.LLMModelInUse(ctx, id)
			if err != nil {
				return nil, storeError(ctx, err, "model")
			}
			if used {
				return nil, newError(http.StatusConflict, "model_in_use", "已有 Agent 或对话使用此模型，不能改为生图类型")
			}
		}
		for _, role := range b.Roles {
			if !slices.Contains(m.Roles, role) {
				m.Roles = append(m.Roles, role)
			}
		}
		for _, g := range b.GroupIDs {
			if !slices.Contains(m.GroupIDs, g) {
				m.GroupIDs = append(m.GroupIDs, g)
			}
		}
		u, err := url.Parse(m.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, newError(http.StatusUnprocessableEntity, "bad_service_url", "base_url must be an http(s) URL, such as https://api.deepseek.com")
		}
		if b.OpenRouterEndpoint != nil {
			m.OpenRouterEndpoint = strings.TrimSpace(*b.OpenRouterEndpoint)
			if m.OpenRouterEndpoint != "" &&
				(!openRouterEndpointPattern.MatchString(m.OpenRouterEndpoint) || m.Kind != store.ModelChat || !isOpenRouterURL(u)) {
				return nil, newError(http.StatusUnprocessableEntity, "bad_openrouter_endpoint", "OpenRouter 聊天模型需要有效的推理端点标识，例如 inference-net/us")
			}
		}
		if b.OpenRouterAllowFallbacks != nil {
			m.OpenRouterAllowFallbacks = *b.OpenRouterAllowFallbacks
		}
		if m.Kind != store.ModelChat || !isOpenRouterURL(u) {
			m.OpenRouterEndpoint = ""
		}
		if m.OpenRouterEndpoint == "" {
			m.OpenRouterAllowFallbacks = false
		}
		if m.ContextWindow == 0 {
			m.ContextWindow = defaultContextWindow
		}
		if m.MaxOutput == 0 {
			m.MaxOutput = defaultMaxOutput
		}
		if b.SupportsTools != nil {
			m.SupportsTools = *b.SupportsTools
		}
		if m.Kind == store.ModelImage {
			m.ContextWindow, m.MaxOutput, m.SupportsTools = 0, 0, false
			m.Temperature, m.TopP = nil, nil
		}
		if b.Enabled != nil {
			m.Enabled = *b.Enabled
		}
		var keyEnc, keyHint *string
		if b.APIKey != nil {
			key := strings.TrimSpace(*b.APIKey)
			enc, hint := "", ""
			if key != "" {
				if s.secrets == nil {
					return nil, newError(http.StatusConflict, "keys_unavailable", "the site cannot keep API keys: set FANSBBS_SECRET_KEY")
				}
				var err error
				if enc, err = s.secrets.Seal(key); err != nil {
					return nil, newError(http.StatusInternalServerError, "", "internal error")
				}
				hint = keyHintOf(key)
			}
			keyEnc, keyHint = &enc, &hint
		}
		saved, err := s.store.SaveLLMModel(ctx, m, keyEnc, keyHint)
		if errors.Is(err, store.ErrNotFound) && id == 0 {
			return nil, newError(http.StatusUnprocessableEntity, "", "group_ids names a group that does not exist")
		}
		if err != nil {
			return nil, storeError(ctx, err, "model or group")
		}
		return &llmModelOutput{Body: saved}, nil
	}

	huma.Register(api, huma.Operation{
		OperationID: "admin-create-llm-model", Method: http.MethodPost, Path: "/api/v1/admin/llm-models",
		Summary: "Register a chat or image model", Tags: []string{"admin"}, Security: bearerAuth, DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *llmModelInput) (*llmModelOutput, error) {
		return saveModel(ctx, 0, in.Body)
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-update-llm-model", Method: http.MethodPut, Path: "/api/v1/admin/llm-models/{id}",
		Summary: "Change a model", Tags: []string{"admin"}, Security: bearerAuth,
	}, func(ctx context.Context, in *updateLLMModelInput) (*llmModelOutput, error) {
		return saveModel(ctx, in.ID, in.Body)
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-set-llm-model-enabled", Method: http.MethodPut, Path: "/api/v1/admin/llm-models/{id}/enabled",
		Summary: "Enable or disable a model", Tags: []string{"admin"}, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		ID   int64 `path:"id"`
		Body struct {
			Enabled bool `json:"enabled"`
		}
	}) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		return nil, storeErrorOrNil(ctx, s.store.SetLLMModelEnabled(ctx, in.ID, in.Body.Enabled), "model")
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-delete-llm-model", Method: http.MethodDelete, Path: "/api/v1/admin/llm-models/{id}",
		Summary: "Remove a model", Description: "With permanent=true, delete only an unreferenced model and return 409 otherwise. The legacy default disables a model agents use.",
		Tags: []string{"admin"}, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *struct {
		ID        int64 `path:"id"`
		Permanent bool  `query:"permanent"`
	}) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if !in.Permanent {
			return nil, storeErrorOrNil(ctx, s.store.DeleteLLMModel(ctx, in.ID), "model")
		}
		removed, err := s.store.DeleteUnusedLLMModel(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "model")
		}
		if !removed {
			return nil, newError(http.StatusConflict, "model_in_use", "已有 Agent 或对话使用此模型，无法删除")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-test-llm-model", Method: http.MethodPost, Path: "/api/v1/admin/llm-models/{id}/test",
		Summary: "Check a chat reply or an image model's catalog availability", Tags: []string{"admin"}, Security: bearerAuth,
	}, func(ctx context.Context, in *agentIDInput) (*testOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		m, err := s.store.LLMModel(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "model")
		}
		ep, err := s.siteEndpoint(m)
		if err != nil {
			return nil, err
		}
		if m.Kind == store.ModelImage {
			return s.testImageModel(ctx, ep), nil
		}
		return s.testModel(ctx, s.llmSite, ep), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-list-agent-quotas", Method: http.MethodGet, Path: "/api/v1/admin/agent-quotas",
		Summary: "What each group's members may use a day", Tags: []string{"admin"}, Security: bearerAuth,
		Description: "The site's daily quotas, and the own of each group, role and trust level. Someone gets the most of what their groups, role and trust level give; the site's when none of them sets one.",
	}, func(ctx context.Context, _ *struct{}) (*agentQuotasOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		groups, err := s.store.GroupQuotas(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		out := &agentQuotasOutput{}
		out.Body.DailyTokens, out.Body.WebDaily = s.settingInt(ctx, settingAgentTokens), s.settingInt(ctx, settingAgentWebDaily)
		out.Body.Groups = groups
		if out.Body.Rules, err = s.store.QuotaRules(ctx); err != nil {
			return nil, storeError(ctx, err, "quota")
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-set-rule-agent-quota", Method: http.MethodPut, Path: "/api/v1/admin/agent-quotas/{kind}/{ref}",
		Summary: "Give a role or a trust level its own daily quotas", Tags: []string{"admin"}, Security: bearerAuth,
		Description: "kind is role (moderator, admin) or trust (0 to 4). Null follows the site's setting; -1 is no limit, 0 is none.",
	}, func(ctx context.Context, in *ruleQuotaInput) (*ruleQuotaOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if !slices.Contains(store.QuotaRoles, in.Ref) && in.Kind == "role" || !slices.Contains(store.QuotaTrust, in.Ref) && in.Kind == "trust" {
			return nil, newError(http.StatusNotFound, "", "no such role or trust level")
		}
		if err := s.store.SetQuotaRule(ctx, in.Kind, in.Ref, in.Body.DailyTokens, in.Body.WebDaily); err != nil {
			return nil, storeError(ctx, err, "quota")
		}
		rules, err := s.store.QuotaRules(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "quota")
		}
		for i := range rules {
			if rules[i].Kind == in.Kind && rules[i].Ref == in.Ref {
				return &ruleQuotaOutput{Body: &rules[i]}, nil
			}
		}
		return nil, newError(http.StatusNotFound, "", "no such role or trust level")
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-set-group-agent-quota", Method: http.MethodPut, Path: "/api/v1/admin/agent-quotas/groups/{id}",
		Summary: "Give a group its own daily quotas", Tags: []string{"admin"}, Security: bearerAuth,
		Description: "Null follows the site's setting; -1 is no limit, 0 is none.",
	}, func(ctx context.Context, in *groupQuotaInput) (*groupQuotaOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		q, err := s.store.SetGroupQuota(ctx, in.ID, in.Body.DailyTokens, in.Body.WebDaily)
		if err != nil {
			return nil, storeError(ctx, err, "group")
		}
		return &groupQuotaOutput{Body: q}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-list-agents", Method: http.MethodGet, Path: "/api/v1/admin/agents",
		Summary: "Public agents", Tags: []string{"admin"}, Security: bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*adminAgentsOutput, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		items, err := s.store.AdminAgents(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "agent")
		}
		hideSettings(items, &principal{})
		out := &adminAgentsOutput{}
		out.Body.Items = items
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "admin-disable-agent", Method: http.MethodPut, Path: "/api/v1/admin/agents/{id}/disabled",
		Summary: "Stop a public agent, or let it run again", Tags: []string{"admin"}, Security: bearerAuth, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *disableAgentInput) (*struct{}, error) {
		if err := requireStaff(ctx); err != nil {
			return nil, err
		}
		return nil, storeErrorOrNil(ctx, s.store.DisableAgent(ctx, in.ID, in.Body.Disabled), "agent")
	})
}

// ownChat is one of the caller's chats.
func (s *Server) ownChat(ctx context.Context, p *principal, id int64) (*store.AgentChat, error) {
	chat, err := s.store.AgentChat(ctx, id)
	if err != nil {
		return nil, storeError(ctx, err, "chat")
	}
	if chat.UserID != p.User.ID && !(p.User.Role == store.RoleAdmin && chat.UserID == s.siteUserID(ctx)) {
		return nil, newError(http.StatusNotFound, "", "chat not found")
	}
	return chat, nil
}

// mayChat tells whether the caller may talk to the agent now.
func (s *Server) mayChat(ctx context.Context, p *principal, a *store.Agent) error {
	if !s.settingBool(ctx, settingAgents) {
		return newError(http.StatusForbidden, "agents_off", "agents are turned off on this site")
	}
	if a.Disabled {
		return newError(http.StatusForbidden, "agent_disabled", "an administrator stopped this agent")
	}
	if !manages(p, a) && (a.Visibility != "public" || !s.settingBool(ctx, settingAgentsPublic)) {
		return newError(http.StatusNotFound, "", "agent not found")
	}
	return nil
}

// agentLimits is what the user may use a day, -1 for no limit and 0 for
// none: tokens of the site's models, and uses of the web. Their groups',
// role's and trust level's own come before the site's.
func (s *Server) agentLimits(ctx context.Context, userID int64) (tokens int64, web int) {
	tokens, web = int64(s.settingInt(ctx, settingAgentTokens)), s.settingInt(ctx, settingAgentWebDaily)
	t, w, err := s.store.AgentQuota(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "agent quota", "err", err)
		return tokens, web
	}
	if t != nil {
		tokens = int64(*t)
	}
	if w != nil {
		web = *w
	}
	return tokens, web
}

func (s *Server) siteEndpoint(m *store.LLMModel) (llm.Endpoint, error) {
	ep := llm.Endpoint{BaseURL: m.BaseURL, Model: m.Model, Temperature: m.Temperature, TopP: m.TopP}
	if m.OpenRouterEndpoint != "" {
		ep.Provider = &llm.ProviderRouting{
			Order:          []string{m.OpenRouterEndpoint},
			AllowFallbacks: m.OpenRouterAllowFallbacks,
		}
	}
	if m.APIKeyEnc != "" {
		key, err := s.secrets.Open(m.APIKeyEnc)
		if err != nil {
			return ep, newError(http.StatusServiceUnavailable, "model_unavailable", "the model's key cannot be read: was FANSBBS_SECRET_KEY changed?")
		}
		ep.APIKey = key
	}
	return ep, nil
}

// agentEndpoint is the model an agent talks to and how, or with modelID the
// site model a chat chose instead; model is nil for someone's own service.
func (s *Server) agentEndpoint(ctx context.Context, a *store.Agent, modelID *int64) (llm.Endpoint, *llm.Client, *store.LLMModel, error) {
	if modelID == nil {
		modelID = a.ModelID
	}
	if modelID != nil {
		m, err := s.store.LLMModel(ctx, *modelID)
		if err != nil {
			return llm.Endpoint{}, nil, nil, storeError(ctx, err, "model")
		}
		if !m.Enabled || m.Kind != store.ModelChat {
			return llm.Endpoint{}, nil, nil, newError(http.StatusServiceUnavailable, "model_unavailable", "the site no longer offers this agent's model")
		}
		ep, err := s.siteEndpoint(m)
		return ep, s.llmSite, m, err
	}
	set := a.Settings
	ep := llm.Endpoint{BaseURL: set.CustomBaseURL, Model: set.CustomModel}
	if a.CustomKeyEnc != "" {
		key, err := s.secrets.Open(a.CustomKeyEnc)
		if err != nil {
			return ep, nil, nil, newError(http.StatusServiceUnavailable, "model_unavailable", "the agent's key cannot be read; its owner should set it again")
		}
		ep.APIKey = key
	}
	if err := s.checkServiceURL(ep.BaseURL); err != nil {
		return ep, nil, nil, err
	}
	return ep, s.llmOwn, nil, nil
}

func (s *Server) testImageModel(ctx context.Context, ep llm.Endpoint) *testOutput {
	out := &testOutput{}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := s.llmSite.CheckModel(ctx, ep)
	out.Body.Ms = time.Since(start).Milliseconds()
	if err != nil {
		out.Body.Message = modelErrorWords(err)
		return out
	}
	out.Body.OK = true
	out.Body.Message = "渠道已列出此生图模型（未生成图片）"
	return out
}

func (s *Server) testModel(ctx context.Context, client *llm.Client, ep llm.Endpoint) *testOutput {
	out := &testOutput{}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := client.Stream(ctx, ep, llm.Request{Messages: []llm.Message{{Role: "user", Content: "请只回复：连接成功"}}, MaxTokens: 1024}, nil)
	out.Body.Ms = time.Since(start).Milliseconds()
	if err != nil {
		out.Body.Message = modelErrorWords(err)
		return out
	}
	out.Body.OK, out.Body.Answer = true, truncate(res.Content, 200)
	out.Body.Message = "模型可以正常回答"
	return out
}

func modelErrorWords(err error) string {
	var e *llm.Error
	if errors.As(err, &e) {
		return e.Words()
	}
	if errors.Is(err, errPrivateAddress) || strings.Contains(err.Error(), errPrivateAddress.Error()) {
		return "模型服务必须在公网上"
	}
	return "暂时无法连接模型服务"
}
