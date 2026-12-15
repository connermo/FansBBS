package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Settings an administrator changes while the site runs. Each has a
// default, from the environment where there is a variable for it, and a
// value set in the admin pages wins over that until it is reset. Every
// instance keeps the current values for a few seconds, and reads them
// again when one changes anywhere.

type settingDef struct {
	Key   string `json:"key"`
	Group string `json:"group" enum:"site,registration,new_accounts,spam,knowledge,links,media,agents,logs" doc:"What the setting is about."`
	Kind  string `json:"kind" enum:"text,int,bool,choice"`
	// Default is what applies when nothing was set, as a string like the value.
	Default string   `json:"default"`
	Min     int      `json:"min,omitempty" doc:"For an int."`
	Max     int      `json:"max,omitempty" doc:"For an int."`
	Choices []string `json:"choices,omitempty" doc:"For a choice."`
	// Long marks text that runs to several lines.
	Long bool `json:"long,omitempty"`
}

type settingItem struct {
	Key     string   `json:"key"`
	Group   string   `json:"group" enum:"site,registration,new_accounts,spam,knowledge,links,media,agents,logs"`
	Kind    string   `json:"kind" enum:"text,int,bool,choice"`
	Default string   `json:"default"`
	Min     int      `json:"min,omitempty"`
	Max     int      `json:"max,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Long    bool     `json:"long,omitempty"`
	Value   string   `json:"value" doc:"What applies now: the value set, or the default."`
	Changed bool     `json:"changed" doc:"Whether a value was set over the default."`
}

const (
	settingSiteName        = "site_name"
	settingSiteDescription = "site_description"
	settingSiteLogo        = "site_logo"
	settingSiteWordmark    = "site_wordmark"
	settingContactEmail    = "contact_email"
	settingTermsURL        = "terms_url"
	settingPrivacyURL      = "privacy_url"
	settingNotice          = "notice"
	settingLoginRequired   = "login_required"
	settingReview          = "review"
	settingHideAfter       = "hide_after_reports"
	settingMuteAfter       = "mute_after_reports"
	settingSockpuppet      = "sockpuppet_review"
	settingFastPost        = "fast_post_seconds"
	settingKBMinRunes      = "kb_min_runes"
	settingLogEventDays    = "log_event_days"
	settingLogRequestDays  = "log_request_days"
	settingLogMinuteDays   = "log_minute_days"
)

func boolString(b bool) string { return strconv.FormatBool(b) }

// If settings are unavailable, do not expose a potentially private site.
func (s *Server) privateRequired(ctx context.Context) bool {
	values, err := s.settings(ctx)
	return err != nil || values[settingLoginRequired] == "true"
}

// defineSettings lists every setting with its default under cfg.
func defineSettings(cfg Config) []settingDef {
	n := func(key, group string, def, max int) settingDef {
		return settingDef{Key: key, Group: group, Kind: "int", Default: strconv.Itoa(def), Max: max}
	}
	text := func(key string, def string) settingDef {
		return settingDef{Key: key, Group: "site", Kind: "text", Default: def}
	}
	return []settingDef{
		text(settingSiteName, siteName),
		text(settingSiteDescription, ""),
		text(settingSiteLogo, ""),
		text(settingSiteWordmark, ""),
		text(settingContactEmail, ""),
		text(settingTermsURL, ""),
		text(settingPrivacyURL, ""),
		{Key: settingNotice, Group: "site", Kind: "text", Long: true},
		{Key: settingLoginRequired, Group: "site", Kind: "bool", Default: "false"},
		n(settingAudioMB, "media", 100, 4096),
		n(settingVideoMB, "media", 512, 4096),
		n(settingMediaQuota, "media", 2048, 1048576),
		{Key: settingLinkPreviews, Group: "links", Kind: "bool", Default: "true"},

		{Key: store.SettingRegistration, Group: "registration", Kind: "choice", Default: store.RegistrationOpen, Choices: []string{store.RegistrationOpen, store.RegistrationInvite}},
		{Key: settingReview, Group: "registration", Kind: "choice", Default: "off", Choices: []string{"off", "new_users"}},
		n("signup_proof_bits", "registration", cfg.Signup.ProofBits, 30),
		n("signup_min_seconds", "registration", int(cfg.Signup.MinFill/time.Second), 600),
		n("signup_per_ip_hour", "registration", cfg.Signup.PerIPHour, 10000),
		n("signup_per_ip_day", "registration", cfg.Signup.PerIPDay, 10000),
		n("signup_per_network_day", "registration", cfg.Signup.PerNetDay, 10000),
		{Key: "signup_allow_disposable", Group: "registration", Kind: "bool", Default: boolString(!cfg.Signup.BlockDisposable)},

		n("new_account_hours", "new_accounts", int(cfg.NewAccounts.Age/time.Hour), 24*30),
		n("new_account_posts_per_hour", "new_accounts", cfg.NewAccounts.PostsPerHour, 10000),
		n("new_account_replies_per_hour", "new_accounts", cfg.NewAccounts.RepliesPerHour, 10000),
		n("new_account_max_links", "new_accounts", cfg.NewAccounts.MaxLinks, 1000),

		n(settingHideAfter, "spam", 3, 1000),
		n(settingMuteAfter, "spam", 5, 1000),
		{Key: settingSockpuppet, Group: "spam", Kind: "bool", Default: "false"},
		n(settingFastPost, "spam", 0, 600),

		n(settingKBMinRunes, "knowledge", cfg.KBMinRunes, 10000),

		{Key: settingAgents, Group: "agents", Kind: "bool", Default: "true"},
		{Key: settingAgentsPublic, Group: "agents", Kind: "bool", Default: "true"},
		{Key: settingAgentTokens, Group: "agents", Kind: "int", Default: "200000", Min: -1, Max: 1000000000},
		{Key: settingAgentImagesDaily, Group: "agents", Kind: "int", Default: "10", Min: -1, Max: 10000},
		{Key: settingAgentWeb, Group: "agents", Kind: "bool", Default: "true"},
		{Key: settingAgentScripts, Group: "agents", Kind: "bool", Default: "true"},
		{Key: "agent_max_rounds", Group: "agents", Kind: "int", Default: "32", Min: 1, Max: 128},
		{Key: "agent_task_max_rounds", Group: "agents", Kind: "int", Default: "64", Min: 1, Max: 128},
		{Key: settingAgentWebDaily, Group: "agents", Kind: "int", Default: "100", Min: -1, Max: 100000},
		{Key: settingAgentPostsDaily, Group: "agents", Kind: "int", Default: "5", Min: -1, Max: 10000},
		{Key: settingAgentRepliesDaily, Group: "agents", Kind: "int", Default: "30", Min: -1, Max: 10000},
		{Key: settingAgentOwnerPostsDaily, Group: "agents", Kind: "int", Default: "10", Min: -1, Max: 10000},
		{Key: settingAgentOwnerRepliesDaily, Group: "agents", Kind: "int", Default: "60", Min: -1, Max: 10000},
		{Key: settingAgentForumPostsDaily, Group: "agents", Kind: "int", Default: "20", Min: -1, Max: 10000},
		{Key: settingAgentDuplicateEnabled, Group: "agents", Kind: "bool", Default: "true"},
		{Key: settingAgentDuplicateDays, Group: "agents", Kind: "int", Default: strconv.Itoa(agentDuplicateDays), Min: 1, Max: 365},
		{Key: settingAgentDuplicateTitle, Group: "agents", Kind: "int", Default: strconv.Itoa(int(agentSimilarTitle * 100)), Min: 1, Max: 100},
		{Key: settingAgentDuplicateBody, Group: "agents", Kind: "int", Default: strconv.Itoa(int(agentSimilarMeaning * 100)), Min: 1, Max: 100},
		{Key: settingAgentTasksPerUser, Group: "agents", Kind: "int", Default: "10", Min: 0, Max: 1000},
		{Key: settingAgentTaskRunsDaily, Group: "agents", Kind: "int", Default: "24", Min: 0, Max: 1000},

		{Key: settingLogEventDays, Group: "logs", Kind: "int", Default: "180", Min: 1, Max: 3650},
		{Key: settingLogRequestDays, Group: "logs", Kind: "int", Default: "14", Min: 1, Max: 365},
		{Key: settingLogMinuteDays, Group: "logs", Kind: "int", Default: "400", Min: 1, Max: 3650},
	}
}

// settingsCache is the values every instance keeps, reread when any
// instance changes one or ten seconds have passed.
type settingsCache struct {
	mu      sync.Mutex
	values  map[string]string
	version int64
	at      time.Time
}

const settingsVersionKey = "settings"

func (s *Server) settingDef(key string) *settingDef {
	for i := range s.settingDefs {
		if s.settingDefs[i].Key == key {
			return &s.settingDefs[i]
		}
	}
	return nil
}

// settings returns every setting's current value, the default where
// nothing was set.
func (s *Server) settings(ctx context.Context) (map[string]string, error) {
	c := &s.settingValues
	c.mu.Lock()
	defer c.mu.Unlock()
	version, err := s.cache.Version(ctx, settingsVersionKey)
	if err != nil {
		version = -1
	}
	if c.values != nil && version == c.version && version >= 0 && time.Since(c.at) < 10*time.Second {
		return c.values, nil
	}
	set, err := s.store.ListSettings(ctx)
	if err != nil {
		if c.values != nil {
			return c.values, nil // the last known values beat failing
		}
		return nil, err
	}
	values := make(map[string]string, len(s.settingDefs))
	for _, d := range s.settingDefs {
		if v, ok := set[d.Key]; ok && s.checkSetting(&d, v) == nil {
			values[d.Key] = v
		} else {
			values[d.Key] = d.Default
		}
	}
	c.values, c.version, c.at = values, version, time.Now()
	return values, nil
}

// settingText is a setting's value; the default when it cannot be read.
func (s *Server) settingText(ctx context.Context, key string) string {
	if values, err := s.settings(ctx); err == nil {
		return values[key]
	}
	if d := s.settingDef(key); d != nil {
		return d.Default
	}
	return ""
}

func (s *Server) settingInt(ctx context.Context, key string) int {
	n, _ := strconv.Atoi(s.settingText(ctx, key))
	return n
}

func (s *Server) settingBool(ctx context.Context, key string) bool {
	return s.settingText(ctx, key) == "true"
}

// siteName is what the site calls itself, in mail and the API.
func (s *Server) siteName(ctx context.Context) string {
	return s.settingText(ctx, settingSiteName)
}

// signupLimits are the registration checks as set now.
func (s *Server) signupLimits(ctx context.Context) SignupConfig {
	return SignupConfig{
		ProofBits:       s.settingInt(ctx, "signup_proof_bits"),
		MinFill:         time.Duration(s.settingInt(ctx, "signup_min_seconds")) * time.Second,
		PerIPHour:       s.settingInt(ctx, "signup_per_ip_hour"),
		PerIPDay:        s.settingInt(ctx, "signup_per_ip_day"),
		PerNetDay:       s.settingInt(ctx, "signup_per_network_day"),
		BlockDisposable: !s.settingBool(ctx, "signup_allow_disposable"),
	}
}

// newAccountLimits are the limits on new accounts as set now.
func (s *Server) newAccountLimits(ctx context.Context) NewAccountConfig {
	return NewAccountConfig{
		Age:            time.Duration(s.settingInt(ctx, "new_account_hours")) * time.Hour,
		PostsPerHour:   s.settingInt(ctx, "new_account_posts_per_hour"),
		RepliesPerHour: s.settingInt(ctx, "new_account_replies_per_hour"),
		MaxLinks:       s.settingInt(ctx, "new_account_max_links"),
	}
}

// checkSetting reports whether value fits the setting.
func (s *Server) checkSetting(d *settingDef, value string) error {
	switch d.Kind {
	case "int":
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return newError(http.StatusUnprocessableEntity, "invalid_setting", d.Key+" must be a whole number")
		}
		if n < d.Min || n > d.Max {
			return newError(http.StatusUnprocessableEntity, "invalid_setting", d.Key+" must be between "+strconv.Itoa(d.Min)+" and "+strconv.Itoa(d.Max))
		}
	case "bool":
		if value != "true" && value != "false" {
			return newError(http.StatusUnprocessableEntity, "invalid_setting", d.Key+" must be true or false")
		}
	case "choice":
		if !slices.Contains(d.Choices, value) {
			return newError(http.StatusUnprocessableEntity, "invalid_setting", d.Key+" must be one of "+strings.Join(d.Choices, ", "))
		}
	case "text":
		limit := 200
		if d.Long {
			limit = 2000
		}
		if len([]rune(value)) > limit {
			return newError(http.StatusUnprocessableEntity, "invalid_setting", d.Key+" may have at most "+strconv.Itoa(limit)+" characters")
		}
		if strings.HasSuffix(d.Key, "_url") && value != "" && !webAddress(value) {
			return newError(http.StatusUnprocessableEntity, "invalid_setting", d.Key+" must be an http or https address")
		}
	}
	return nil
}

// setSetting sets a setting, or resets it to its default with value nil,
// checking the value, telling every instance and noting the change.
func (s *Server) setSetting(ctx context.Context, key string, value *string) (*settingItem, error) {
	d := s.settingDef(key)
	if d == nil {
		return nil, newError(http.StatusNotFound, "", "there is no setting "+key)
	}
	previous := s.settingText(ctx, key)
	if value != nil {
		v := strings.TrimSpace(*value)
		if d.Kind == "text" && d.Long {
			v = strings.TrimSpace(*value)
		} else if d.Kind == "int" {
			v = strings.TrimSpace(v)
		}
		if err := s.checkSetting(d, v); err != nil {
			return nil, err
		}
		if (key == settingSiteLogo || key == settingSiteWordmark) && v != "" {
			m := mediaPath.FindStringSubmatch(v)
			if m == nil {
				return nil, newError(http.StatusUnprocessableEntity, "invalid_setting", "logo must be an uploaded image")
			}
			upload, err := s.store.GetUpload(ctx, m[1])
			if err != nil || upload.Filename != "" || extOf(upload) != m[2] || !strings.HasPrefix(upload.ContentType, "image/") {
				return nil, newError(http.StatusUnprocessableEntity, "invalid_setting", "logo must be an uploaded image")
			}
		}
		if err := s.store.SetSetting(ctx, key, v); err != nil {
			return nil, storeError(ctx, err, "setting")
		}
	} else if err := s.store.DeleteSetting(ctx, key); err != nil {
		return nil, storeError(ctx, err, "setting")
	}
	s.settingsChanged(ctx)
	item, err := s.settingItem(ctx, key)
	if err != nil {
		return nil, err
	}
	if item.Value != previous {
		s.logAction(ctx, "setting.change", target{"setting", 0, key}, map[string]any{"value": item.Value, "previous": previous})
		if key == settingKBMinRunes {
			// Every post is weighed again against the new length.
			if err := s.store.EnqueueAllKB(context.WithoutCancel(ctx), 0); err != nil {
				return nil, storeError(ctx, err, "setting")
			}
			s.kb.Wake()
		}
	}
	return item, nil
}

func (s *Server) settingsChanged(ctx context.Context) {
	if err := s.cache.Bump(context.WithoutCancel(ctx), settingsVersionKey); err != nil {
		slog.WarnContext(ctx, "settings: tell instances", "err", err)
	}
	s.settingValues.mu.Lock()
	s.settingValues.values = nil
	s.settingValues.mu.Unlock()
}

func (s *Server) settingItem(ctx context.Context, key string) (*settingItem, error) {
	items, err := s.settingItems(ctx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].Key == key {
			return &items[i], nil
		}
	}
	return nil, newError(http.StatusNotFound, "", "there is no setting "+key)
}

func (s *Server) settingItems(ctx context.Context) ([]settingItem, error) {
	set, err := s.store.ListSettings(ctx)
	if err != nil {
		return nil, storeError(ctx, err, "setting")
	}
	values, err := s.settings(ctx)
	if err != nil {
		return nil, storeError(ctx, err, "setting")
	}
	items := make([]settingItem, 0, len(s.settingDefs))
	for _, d := range s.settingDefs {
		_, changed := set[d.Key]
		items = append(items, settingItem{
			Key: d.Key, Group: d.Group, Kind: d.Kind, Default: d.Default, Min: d.Min, Max: d.Max, Choices: d.Choices, Long: d.Long,
			Value: values[d.Key], Changed: changed && values[d.Key] != d.Default,
		})
	}
	return items, nil
}

type settingsOutput struct {
	Body struct {
		Items []settingItem `json:"items"`
	}
}

type setSettingInput struct {
	Key  string `path:"key" maxLength:"40"`
	Body struct {
		Value *string `json:"value" doc:"The new value, as text: numbers and true/false as written. null resets the setting to its default."`
	}
}

type settingOutput struct {
	Body settingItem
}

func (s *Server) registerSettings(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-settings",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/settings",
		Summary:     "Every setting with its value and default (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*settingsOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		items, err := s.settingItems(ctx)
		if err != nil {
			return nil, err
		}
		out := &settingsOutput{}
		out.Body.Items = items
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-setting",
		Method:      http.MethodPut,
		Path:        "/api/v1/admin/settings/{key}",
		Summary:     "Change a setting, or reset it to its default (administrators)",
		Description: "Takes effect on every instance within seconds. A setting whose default comes from an environment variable goes back to that when reset.",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *setSettingInput) (*settingOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		item, err := s.setSetting(ctx, in.Key, in.Body.Value)
		if err != nil {
			return nil, err
		}
		return &settingOutput{Body: *item}, nil
	})
}
