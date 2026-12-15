package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Site-wide settings, and the invites that admit people when registration
// is closed to the public.

type siteBody struct {
	Name          string `json:"name"`
	Description   string `json:"description" doc:"A line about the site."`
	Logo          string `json:"logo,omitempty"`
	Wordmark      string `json:"wordmark,omitempty"`
	ContactEmail  string `json:"contact_email,omitempty"`
	TermsURL      string `json:"terms_url,omitempty"`
	PrivacyURL    string `json:"privacy_url,omitempty"`
	Notice        string `json:"notice,omitempty" doc:"An announcement shown across the top of every page while set."`
	LoginRequired bool   `json:"login_required"`
	NeedsSetup    bool   `json:"needs_setup" doc:"True on a fresh site before the first user registers; the first account becomes an administrator."`
	Registration  string `json:"registration" enum:"open,invite" doc:"open: anyone may register. invite: only with an invite code."`
	Review        string `json:"review" enum:"off,new_users" doc:"new_users: posts and replies of trust level 0 accounts wait for a moderator's approval."`
	// Mail tells clients whether addresses are confirmed by mail.
	Mail   bool          `json:"mail" doc:"Whether the site sends mail: confirmation links, password resets, notifications."`
	Forums []store.Forum `json:"forums" doc:"Every forum, as GET /api/v1/forums lists them."`
	// ForumGroups are the headings forums are listed under.
	ForumGroups []store.ForumGroup `json:"forum_groups"`
	Tags        []store.Tag        `json:"tags" doc:"Every tag, as GET /api/v1/tags lists them."`
	TagGroups   []store.TagGroup   `json:"tag_groups"`
	Limits      siteLimits         `json:"limits"`
}

type siteLimits struct {
	PostTags    int   `json:"post_tags" doc:"Most tags on one post."`
	TitleLength int   `json:"title_length" doc:"Most characters in a post title."`
	PostLength  int   `json:"post_length" doc:"Most characters in a post body."`
	ReplyLength int   `json:"reply_length" doc:"Most characters in a reply."`
	AudioBytes  int64 `json:"audio_upload_bytes" doc:"Maximum playable audio size; 0 disables audio uploads."`
	VideoBytes  int64 `json:"video_upload_bytes" doc:"Maximum playable video size; 0 disables video uploads."`
	UploadBytes int   `json:"upload_bytes" doc:"Largest image upload."`
	FileBytes   int   `json:"attachment_bytes" doc:"Largest other file sent through POST /api/v1/uploads."`
	// DirectBytes is 0 when the site has no object storage.
	DirectBytes  int64 `json:"direct_upload_bytes" doc:"Largest file sent straight to object storage; 0 when the site keeps files in its database."`
	AnonRequests int   `json:"anon_requests_per_minute"`
	AuthRequests int   `json:"auth_requests_per_minute" doc:"Per token."`
}

type siteOutput struct {
	Body siteBody
}

// site describes the site in one answer, for a client starting up.
func (s *Server) site(ctx context.Context) (*siteOutput, error) {
	hasUsers, err := s.store.HasUsers(ctx)
	if err != nil {
		return nil, storeError(ctx, err, "site")
	}
	needsSetup := !hasUsers
	private := s.privateRequired(ctx)
	if private && currentPrincipal(ctx) == nil {
		return &siteOutput{Body: siteBody{Name: s.siteName(ctx), Description: s.settingText(ctx, settingSiteDescription), Logo: s.settingText(ctx, settingSiteLogo), Wordmark: s.settingText(ctx, settingSiteWordmark), TermsURL: s.settingText(ctx, settingTermsURL), PrivacyURL: s.settingText(ctx, settingPrivacyURL), Registration: s.settingText(ctx, store.SettingRegistration), LoginRequired: true, NeedsSetup: needsSetup, Mail: s.outbox != nil}}, nil
	}
	review, err := s.review(ctx)
	if err != nil {
		return nil, storeError(ctx, err, "site")
	}
	registration, err := s.registration(ctx)
	if err != nil {
		return nil, storeError(ctx, err, "site")
	}
	forums, err := s.forums(ctx, 0)
	if err != nil {
		return nil, err
	}
	tags, groups, err := s.store.ListTags(ctx, viewerID(ctx))
	if err != nil {
		return nil, storeError(ctx, err, "tag")
	}
	forumGroups, err := s.store.ListForumGroups(ctx)
	if err != nil {
		return nil, storeError(ctx, err, "forum group")
	}
	return &siteOutput{Body: siteBody{
		Name: s.siteName(ctx), Description: s.settingText(ctx, settingSiteDescription), Logo: s.settingText(ctx, settingSiteLogo), Wordmark: s.settingText(ctx, settingSiteWordmark), ContactEmail: s.settingText(ctx, settingContactEmail),
		TermsURL: s.settingText(ctx, settingTermsURL), PrivacyURL: s.settingText(ctx, settingPrivacyURL), Notice: s.settingText(ctx, settingNotice),
		Registration: registration, Review: review, Mail: s.outbox != nil, LoginRequired: private, NeedsSetup: needsSetup,
		Forums: forums, ForumGroups: forumGroups, Tags: tags, TagGroups: groups,
		Limits: siteLimits{
			PostTags: store.MaxPostTags, TitleLength: 200, PostLength: 100000, ReplyLength: 20000,
			AudioBytes: s.mediaLimit(ctx, settingAudioMB), VideoBytes: s.mediaLimit(ctx, settingVideoMB),
			UploadBytes: maxUploadBytes, FileBytes: maxAttachmentBytes, DirectBytes: s.directBytes(), AnonRequests: s.cfg.AnonRateLimit, AuthRequests: s.cfg.AuthRateLimit,
		},
	}}, nil
}

type updateSiteInput struct {
	Body struct {
		Name         *string `json:"name,omitempty" maxLength:"200"`
		Description  *string `json:"description,omitempty" maxLength:"200"`
		Logo         *string `json:"logo,omitempty" maxLength:"200"`
		Wordmark     *string `json:"wordmark,omitempty" maxLength:"200"`
		ContactEmail *string `json:"contact_email,omitempty" maxLength:"200"`
		TermsURL     *string `json:"terms_url,omitempty" maxLength:"200"`
		PrivacyURL   *string `json:"privacy_url,omitempty" maxLength:"200"`
		Notice       *string `json:"notice,omitempty" maxLength:"2000" doc:"Empty takes the announcement down."`
		Registration *string `json:"registration,omitempty" enum:"open,invite"`
		Review       *string `json:"review,omitempty" enum:"off,new_users" doc:"new_users holds posts and replies of trust level 0 accounts for approval."`
	}
}

type createInviteInput struct {
	Body struct {
		Note          string `json:"note,omitempty" maxLength:"200" doc:"Who or what the invite is for; shown only to administrators."`
		MaxUses       int    `json:"max_uses,omitempty" minimum:"0" maximum:"10000" default:"1" doc:"How many accounts the link may create. 0 for no limit."`
		ExpiresInDays int    `json:"expires_in_days,omitempty" minimum:"0" maximum:"365" doc:"Days until the link stops working. 0 for never."`
	}
}

type createInviteOutput struct {
	Body struct {
		store.Invite
		Code string `json:"code" doc:"The invite code. Shown once."`
		Link string `json:"link" doc:"A registration link carrying the code."`
	}
}

type inviteListOutput struct {
	Body struct {
		Items []store.Invite `json:"items"`
	}
}

type inviteIDInput struct {
	ID int64 `path:"id"`
}

type checkInviteInput struct {
	Code string `query:"code" minLength:"1" maxLength:"100"`
}

type checkInviteOutput struct {
	Body struct {
		Usable bool `json:"usable"`
	}
}

const invitePath = "/register"

// directBytes is how large a file may go straight to object storage, or 0
// without it.
func (s *Server) directBytes() int64 {
	if s.blobs == nil {
		return 0
	}
	return s.cfg.DirectUploadBytes
}

// review is whether new accounts' posts wait for approval.
func (s *Server) review(ctx context.Context) (string, error) {
	return s.settingText(ctx, settingReview), nil
}

// registration is the current registration setting.
func (s *Server) registration(ctx context.Context) (string, error) {
	return s.settingText(ctx, store.SettingRegistration), nil
}

func (s *Server) registerSite(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-site",
		Method:      http.MethodGet,
		Path:        "/api/v1/site",
		Summary:     "How the site is set up",
		Description: "Forums, tags, settings and limits in one answer, for a client or agent starting up.",
		Tags:        []string{"site"},
	}, func(ctx context.Context, _ *struct{}) (*siteOutput, error) {
		return s.site(ctx)
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-site",
		Method:      http.MethodPatch,
		Path:        "/api/v1/site",
		Summary:     "Change site settings (administrators)",
		Tags:        []string{"site"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateSiteInput) (*siteOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		b := in.Body
		for _, c := range []struct {
			key   string
			value *string
		}{
			{settingSiteName, b.Name}, {settingSiteDescription, b.Description}, {settingSiteLogo, b.Logo}, {settingSiteWordmark, b.Wordmark}, {settingContactEmail, b.ContactEmail},
			{settingTermsURL, b.TermsURL}, {settingPrivacyURL, b.PrivacyURL}, {settingNotice, b.Notice},
			{settingReview, b.Review}, {store.SettingRegistration, b.Registration},
		} {
			if c.value == nil {
				continue
			}
			if _, err := s.setSetting(ctx, c.key, c.value); err != nil {
				return nil, err
			}
		}
		return s.site(ctx)
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-invite",
		Method:        http.MethodPost,
		Path:          "/api/v1/invites",
		Summary:       "Make an invite link (administrators)",
		Description:   "The code is returned once; only a hash is kept. A link works while it is not revoked, expired or used up.",
		Tags:          []string{"site"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createInviteInput) (*createInviteOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		code, hash, err := newLinkToken()
		if err != nil {
			return nil, storeError(ctx, err, "invite")
		}
		n := store.NewInvite{
			Hash: hash, Prefix: code[:8], CreatedBy: currentPrincipal(ctx).User.ID,
			Note: strings.TrimSpace(in.Body.Note), MaxUses: in.Body.MaxUses,
		}
		if in.Body.ExpiresInDays > 0 {
			expires := time.Now().AddDate(0, 0, in.Body.ExpiresInDays)
			n.ExpiresAt = &expires
		}
		invite, err := s.store.CreateInvite(ctx, n)
		if err != nil {
			return nil, storeError(ctx, err, "invite")
		}
		s.logAction(ctx, "invite.create", target{"invite", invite.ID, invite.Prefix}, map[string]any{"note": n.Note, "max_uses": n.MaxUses, "expires_at": n.ExpiresAt})
		out := &createInviteOutput{}
		out.Body.Invite = *invite
		out.Body.Code = code
		out.Body.Link = s.cfg.PublicURL + invitePath + "?invite=" + code
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-invites",
		Method:      http.MethodGet,
		Path:        "/api/v1/invites",
		Summary:     "List invites (administrators)",
		Tags:        []string{"site"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*inviteListOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		invites, err := s.store.ListInvites(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "invite")
		}
		out := &inviteListOutput{}
		out.Body.Items = invites
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "revoke-invite",
		Method:        http.MethodDelete,
		Path:          "/api/v1/invites/{id}",
		Summary:       "Revoke an invite (administrators)",
		Tags:          []string{"site"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *inviteIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.RevokeInvite(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "invite")
		}
		s.logAction(ctx, "invite.revoke", target{"invite", in.ID, ""}, nil)
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "check-invite",
		Method:      http.MethodGet,
		Path:        "/api/v1/invites/check",
		Summary:     "Whether an invite code can still be used",
		Description: "For a registration form to tell before it is filled in.",
		Tags:        []string{"site"},
	}, func(ctx context.Context, in *checkInviteInput) (*checkInviteOutput, error) {
		ok, err := s.store.InviteUsable(ctx, hashToken(strings.TrimSpace(in.Code)))
		if err != nil {
			return nil, storeError(ctx, err, "invite")
		}
		out := &checkInviteOutput{}
		out.Body.Usable = ok
		return out, nil
	})
}
