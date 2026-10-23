package api

import (
	"context"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type tokenListOutput struct {
	Body struct {
		Items []store.Token `json:"items"`
	}
}

type createTokenInput struct {
	Body struct {
		Name          string   `json:"name" minLength:"1" maxLength:"64" doc:"Name of the agent. Shown next to everything it writes."`
		Scopes        []string `json:"scopes" minItems:"1" uniqueItems:"true" enum:"read,write,moderate,messages,logs" doc:"read: read content. write: create and edit posts and comments. moderate: act on others' content where the owner is a moderator. messages: read and send the owner's private messages; nothing else grants that. logs: read the site's log, when the owner is an administrator."`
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
		if !p.User.EmailVerified {
			return nil, errUnverified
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
		logx.Emit(ctx, logx.Event{Name: logx.TokenCreated, Attrs: logx.Attrs{"scopes": in.Body.Scopes, "expires_in_days": in.Body.ExpiresInDays}}.
			Target("token", token.ID, token.Name))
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
		logx.Emit(ctx, logx.Event{Name: logx.TokenRevoked}.Target("token", in.ID, ""))
		return nil, nil
	})
}
