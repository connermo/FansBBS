package api

import (
	"context"
	"errors"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/crypto/bcrypt"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// A forgotten password is replaced through a link mailed to the account's
// address; a known one is changed with the old one in hand. Either way every
// other login session ends, so that whoever had the old password is out.

const (
	resetLinkTTL = time.Hour
	resetPath    = "/reset-password"
)

type resetRequestInput struct {
	Body struct {
		Login string `json:"login" minLength:"1" maxLength:"254" doc:"Username or email."`
	}
}

type resetConfirmInput struct {
	Body struct {
		Token    string `json:"token" minLength:"1" maxLength:"100" doc:"The token from the link in the mail."`
		Password string `json:"password" minLength:"8" maxLength:"72"`
	}
}

type changePasswordInput struct {
	Body struct {
		CurrentPassword string `json:"current_password" minLength:"1" maxLength:"72"`
		NewPassword     string `json:"new_password" minLength:"8" maxLength:"72"`
	}
}

// sendReset mails the user a link that sets a new password.
func (s *Server) sendReset(ctx context.Context, user *store.User) error {
	plain, hash, err := newLinkToken()
	if err != nil {
		return err
	}
	link := s.cfg.PublicURL + resetPath + "?token=" + url.QueryEscape(plain)
	siteName := s.siteName(ctx)
	err = s.store.IssueEmailToken(ctx, store.NewEmailToken{
		UserID: user.ID, Purpose: store.PurposeResetPassword, Email: user.Email, Hash: hash,
		ExpiresAt: time.Now().Add(resetLinkTTL),
	}, store.Mail{
		To:      user.Email,
		Subject: "重设你在 " + siteName + " 的密码",
		Body: user.DisplayName + "，你好：\n\n" +
			"有人为账号 @" + user.Username + " 申请重设密码。如果是你，请打开下面的链接设置新密码：\n\n" + link + "\n\n" +
			"链接 1 小时内有效，只能使用一次。如果不是你申请的，忽略这封邮件即可，密码不会改变。\n",
	})
	if err != nil {
		return err
	}
	s.outbox.Wake()
	return nil
}

func (s *Server) registerPassword(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "request-password-reset",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/password-reset",
		Summary:       "Mail a link that sets a new password",
		Description:   "Answers 202 whether or not the account exists, so that addresses cannot be probed. At most once a minute and five times a day per account.",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *resetRequestInput) (*struct{}, error) {
		if s.outbox == nil {
			return nil, newError(http.StatusConflict, "no_mail", "this site sends no mail; ask an administrator to reset the password")
		}
		user, _, err := s.store.UserForLogin(ctx, strings.TrimSpace(in.Body.Login))
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, storeError(ctx, err, "user")
		}
		asked := logx.Event{Name: logx.PasswordResetAsked, Attrs: logx.Attrs{"known": user != nil, "login": maskEmail(truncate(in.Body.Login, 100))}}
		if user != nil {
			asked = asked.Target("user", user.ID, user.Username)
		}
		logx.Emit(ctx, asked)
		if user == nil {
			return nil, nil
		}
		// Over the limit is also answered with 202: it is no one else's
		// business, and the mail already sent still works.
		if err := s.mailAllowed(ctx, user.ID, store.PurposeResetPassword, true); err != nil {
			return nil, nil
		}
		if err := s.sendReset(ctx, user); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "confirm-password-reset",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/password-reset/confirm",
		Summary:     "Set a new password with the token from the mail",
		Description: "Logs the account out everywhere and returns a fresh session. A link works once and for an hour.",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *resetConfirmInput) (*sessionOutput, error) {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Body.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		user, err := s.store.ResetPassword(ctx, hashToken(strings.TrimSpace(in.Body.Token)), string(hash))
		if errors.Is(err, store.ErrNotFound) {
			return nil, newError(http.StatusBadRequest, "invalid_link", "the link is invalid, used or expired; ask for a new one")
		}
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		signedIn(ctx, user)
		logx.Emit(ctx, logx.Event{Name: logx.PasswordReset})
		return s.newSession(ctx, user)
	})

	huma.Register(api, huma.Operation{
		OperationID:   "change-password",
		Method:        http.MethodPut,
		Path:          "/api/v1/me/password",
		Summary:       "Change your password",
		Description:   "Needs the current password. Every other login session is revoked; this one stays.",
		Tags:          []string{"auth"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *changePasswordInput) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		current, err := s.store.PasswordHash(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		if bcrypt.CompareHashAndPassword([]byte(current), []byte(in.Body.CurrentPassword)) != nil {
			return nil, newError(http.StatusForbidden, "wrong_password", "the current password is not right")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Body.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		if err := s.store.ChangePassword(ctx, p.User.ID, string(hash), p.TokenID); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		logx.Emit(ctx, logx.Event{Name: logx.PasswordChanged})
		return nil, nil
	})
}
