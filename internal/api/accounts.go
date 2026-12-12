package api

import (
	"context"
	"errors"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/crypto/bcrypt"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// dummyHash is compared against when a login names no existing user, so that
// the response time does not reveal whether the account exists.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("fansbbs-dummy-password"), bcrypt.DefaultCost)

type sessionBody struct {
	User      store.User `json:"user"`
	Token     string     `json:"token" doc:"Session token. Send it as: Authorization: Bearer <token>."`
	ExpiresAt time.Time  `json:"expires_at"`
}

type sessionOutput struct {
	Body sessionBody
}

func (s *Server) newSession(ctx context.Context, user *store.User) (*sessionOutput, error) {
	plain, hash, prefix, err := newToken()
	if err != nil {
		return nil, storeError(ctx, err, "token")
	}
	expires := time.Now().Add(s.cfg.SessionTTL)
	if _, err := s.store.CreateToken(ctx, store.NewToken{
		UserID: user.ID, Kind: store.TokenSession, Hash: hash, Prefix: prefix, ExpiresAt: &expires,
	}); err != nil {
		return nil, storeError(ctx, err, "token")
	}
	return &sessionOutput{Body: sessionBody{User: *user, Token: plain, ExpiresAt: expires}}, nil
}

type registerInput struct {
	Body struct {
		Username    string `json:"username" pattern:"^[A-Za-z0-9_-]{3,32}$" doc:"3-32 letters, digits, underscores or hyphens."`
		Email       string `json:"email" format:"email" maxLength:"254"`
		Password    string `json:"password" minLength:"8" maxLength:"72"`
		DisplayName string `json:"display_name,omitempty" maxLength:"64" doc:"Shown next to content. Defaults to the username."`
		Invite      string `json:"invite,omitempty" maxLength:"100" doc:"An invite code. Required when the site's registration setting is invite."`
		Challenge   string `json:"challenge,omitempty" maxLength:"500" doc:"From POST /api/v1/auth/challenge, when the site asks for one."`
		Solution    string `json:"solution,omitempty" maxLength:"20" doc:"The challenge's solution, a decimal number."`
		Website     string `json:"website,omitempty" maxLength:"200" doc:"Leave out. A registration that fills it in is refused."`
	}
}

type loginInput struct {
	Body struct {
		Login    string `json:"login" minLength:"1" maxLength:"254" doc:"Username or email."`
		Password string `json:"password" minLength:"1" maxLength:"72"`
	}
}

type meOutput struct {
	Body struct {
		User store.User `json:"user"`
		// Token describes the credential in use, so an agent can discover
		// what it is allowed to do.
		Token struct {
			Kind   string   `json:"kind" enum:"session,agent"`
			Name   string   `json:"name,omitempty"`
			Scopes []string `json:"scopes" doc:"Scopes of an agent token. A session is not scope-limited."`
		} `json:"token"`
		PendingEmail string `json:"pending_email,omitempty" doc:"An address the user is changing to and has not confirmed yet."`
	}
}

// signedIn notes on the request whom it signed in, for its log.
func signedIn(ctx context.Context, user *store.User) {
	if req := logx.RequestFrom(ctx); req != nil {
		req.SetActor(user.ID, user.Username, 0, false)
	}
}

// rejectSignup notes a registration refused by the checks against scripts.
func rejectSignup(ctx context.Context, in *registerInput, err error) error {
	ev := logx.Event{Name: logx.SignupRejected, Attrs: logx.Attrs{
		"username": truncate(in.Body.Username, 64), "email": maskEmail(truncate(in.Body.Email, 200)),
	}}
	var e *APIError
	if errors.As(err, &e) {
		ev.Code, ev.Message = e.Code, e.Message
	}
	logx.Emit(ctx, ev)
	return err
}

func (s *Server) registerAuth(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "register",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/register",
		Summary:     "Create an account",
		Description: "When the site sends mail, a link to confirm the address is mailed to it; the account can read but not write until it is opened. " +
			"A registration needs a solved challenge from POST /api/v1/auth/challenge, at least a few seconds old; " +
			"only a few are accepted from one address or network in a day, and addresses at throwaway mail services are refused.",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *registerInput) (*sessionOutput, error) {
		registration, err := s.registration(ctx)
		if err != nil {
			return nil, storeError(ctx, err, "site")
		}
		invite := strings.TrimSpace(in.Body.Invite)
		if registration == store.RegistrationInvite && invite == "" {
			return nil, rejectSignup(ctx, in, newError(http.StatusForbidden, "invite_required", "this site registers by invitation only; use an invite link"))
		}
		used, err := s.checkSignup(ctx, in)
		if err != nil {
			return nil, rejectSignup(ctx, in, err)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Body.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		n := store.NewUser{
			Username: in.Body.Username, Email: in.Body.Email, DisplayName: in.Body.DisplayName,
			PasswordHash: string(hash), Verified: s.outbox == nil, SignupIP: requestIP(ctx),
		}
		if n.DisplayName == "" {
			n.DisplayName = in.Body.Username
		}
		// An invite given on an open site is still checked and spent: the
		// link was handed out for a reason.
		if invite != "" {
			n.InviteHash = hashToken(invite)
		}
		if err := checkUsername(in.Body.Username); err != nil {
			return nil, err
		}
		user, err := s.store.CreateUser(ctx, n)
		if err != nil {
			if errors.Is(err, store.ErrInvalidInvite) {
				return nil, rejectSignup(ctx, in, storeError(ctx, err, "user"))
			}
			return nil, storeError(ctx, err, "user")
		}
		signedIn(ctx, user)
		if user.Role == store.RoleAdmin {
			s.contentChanged(ctx)
		}
		logx.Emit(ctx, logx.Event{Name: logx.SignupCreated, Attrs: logx.Attrs{"invite": invite != "", "email": maskEmail(user.Email)}}.
			Target("user", user.ID, user.Username))
		s.spendChallenge(ctx, used)
		s.welcome(ctx, user)
		return s.newSession(ctx, user)
	})

	huma.Register(api, huma.Operation{
		OperationID: "login",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/login",
		Summary:     "Log in and get a session token",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *loginInput) (*sessionOutput, error) {
		user, hash, err := s.store.UserForLogin(ctx, in.Body.Login)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, storeError(ctx, err, "user")
		}
		if user == nil {
			hash = string(dummyHash)
		}
		failed := func(e *APIError) error {
			ev := logx.Event{Name: logx.LoginFailed, Code: e.Code, Attrs: logx.Attrs{"login": maskEmail(truncate(in.Body.Login, 100))}}
			if user != nil {
				ev = ev.Target("user", user.ID, user.Username)
			}
			logx.Emit(ctx, ev)
			return e
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Body.Password)) != nil || user == nil {
			return nil, failed(newError(http.StatusUnauthorized, "invalid_credentials", "wrong login or password"))
		}
		if user.Suspended() {
			return nil, failed(errSuspended(user))
		}
		known, err := s.store.KnownLoginIP(ctx, user.ID, requestIP(ctx))
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		signedIn(ctx, user)
		logx.Emit(ctx, logx.Event{Name: logx.LoginSucceeded, Attrs: logx.Attrs{"known_ip": known}})
		return s.newSession(ctx, user)
	})

	huma.Register(api, huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/logout",
		Summary:       "Revoke the session token in use",
		Tags:          []string{"auth"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.store.RevokeToken(ctx, p.User.ID, p.TokenID); err != nil {
			return nil, storeError(ctx, err, "token")
		}
		logx.Emit(ctx, logx.Event{Name: logx.Logout})
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "logout-everywhere",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/logout-all",
		Summary:     "Log out on every device",
		Description: "Revokes every login session of the user, the one in use included. Agent tokens keep working.",
		Tags:        []string{"auth"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*revokedOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		n, err := s.store.RevokeSessions(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "token")
		}
		logx.Emit(ctx, logx.Event{Name: logx.LogoutEverywhere, Attrs: logx.Attrs{"sessions": n}})
		out := &revokedOutput{}
		out.Body.Revoked = n
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/api/v1/me",
		Summary:     "Who the token belongs to and what it may do",
		Tags:        []string{"auth"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		out := &meOutput{}
		out.Body.User = p.User
		out.Body.Token.Kind = p.Kind
		out.Body.Token.Name = p.Name
		out.Body.Token.Scopes = p.Scopes
		if out.Body.PendingEmail, err = s.store.PendingEmail(ctx, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return out, nil
	})
}
