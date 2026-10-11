package api

import (
	"context"
	"errors"
	"net/http"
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
	}
}

func (s *Server) registerAuth(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "register",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/register",
		Summary:       "Create an account",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *registerInput) (*sessionOutput, error) {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Body.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		displayName := in.Body.DisplayName
		if displayName == "" {
			displayName = in.Body.Username
		}
		user, err := s.store.CreateUser(ctx, in.Body.Username, in.Body.Email, displayName, string(hash))
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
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
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Body.Password)) != nil || user == nil {
			return nil, newError(http.StatusUnauthorized, "invalid_credentials", "wrong login or password")
		}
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
		return nil, nil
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
		return out, nil
	})
}

type tokenListOutput struct {
	Body struct {
		Items []store.Token `json:"items"`
	}
}

type createTokenInput struct {
	Body struct {
		Name          string   `json:"name" minLength:"1" maxLength:"64" doc:"Name of the agent. Shown next to everything it writes."`
		Scopes        []string `json:"scopes" minItems:"1" uniqueItems:"true" enum:"read,write,moderate" doc:"read: read content. write: create and edit posts and comments. moderate: act on others' content, if the owner is a moderator."`
		ExpiresInDays int      `json:"expires_in_days,omitempty" minimum:"1" maximum:"3650" doc:"Omit for a token that does not expire."`
	}
}

type createTokenOutput struct {
	Body struct {
		store.Token
		Secret string `json:"token" doc:"The bearer token. Shown only once; store it now."`
	}
}

type tokenIDInput struct {
	ID int64 `path:"id"`
}

func (s *Server) registerTokens(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-agent-tokens",
		Method:      http.MethodGet,
		Path:        "/api/v1/tokens",
		Summary:     "List your agent tokens",
		Tags:        []string{"tokens"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*tokenListOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		tokens, err := s.store.ListAgentTokens(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "token")
		}
		out := &tokenListOutput{}
		out.Body.Items = tokens
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-agent-token",
		Method:        http.MethodPost,
		Path:          "/api/v1/tokens",
		Summary:       "Create a token for an agent acting on your behalf",
		Description:   "An agent can do no more than you can, and only within the scopes granted here. Needs a login session; an agent token cannot create tokens.",
		Tags:          []string{"tokens"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createTokenInput) (*createTokenOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		plain, hash, prefix, err := newToken()
		if err != nil {
			return nil, storeError(ctx, err, "token")
		}
		nt := store.NewToken{
			UserID: p.User.ID, Kind: store.TokenAgent, Name: in.Body.Name,
			Hash: hash, Prefix: prefix, Scopes: in.Body.Scopes,
		}
		if in.Body.ExpiresInDays > 0 {
			expires := time.Now().AddDate(0, 0, in.Body.ExpiresInDays)
			nt.ExpiresAt = &expires
		}
		token, err := s.store.CreateToken(ctx, nt)
		if err != nil {
			return nil, storeError(ctx, err, "token")
		}
		out := &createTokenOutput{}
		out.Body.Token = *token
		out.Body.Secret = plain
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "revoke-agent-token",
		Method:        http.MethodDelete,
		Path:          "/api/v1/tokens/{id}",
		Summary:       "Revoke one of your tokens",
		Tags:          []string{"tokens"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *tokenIDInput) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.store.RevokeToken(ctx, p.User.ID, in.ID); err != nil {
			return nil, storeError(ctx, err, "token")
		}
		return nil, nil
	})
}
