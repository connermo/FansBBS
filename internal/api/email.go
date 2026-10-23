package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// An email address is confirmed by opening a link sent to it. Until then the
// account can read but not write. A site that sends no mail has nothing to
// confirm with, and takes addresses as given.

const (
	verifyLinkTTL = 24 * time.Hour
	// How often a user can be sent a link.
	mailGap     = time.Minute
	mailsPerDay = 5
	// siteName is what the site is called until an administrator names it.
	siteName   = "LinuxFans"
	verifyPath = "/verify-email"
)

var errUnverified = newError(http.StatusForbidden, "email_unverified",
	"confirm your email address first: open the link sent to it, or ask for a new one with POST /api/v1/me/email/verification")

// newLinkToken returns the secret for a link and the hash to store.
func newLinkToken() (plain, hash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(raw)
	return plain, hashToken(plain), nil
}

// mailAllowed limits how often a user is sent links for a purpose: a few a
// day, and when asking again for the same one, not more than once a minute.
func (s *Server) mailAllowed(ctx context.Context, userID int64, purpose string, again bool) error {
	if again {
		recent, err := s.store.EmailTokensSince(ctx, userID, purpose, time.Now().Add(-mailGap))
		if err != nil {
			return storeError(ctx, err, "user")
		}
		if recent > 0 {
			return newError(http.StatusTooManyRequests, "", "a link was sent less than a minute ago")
		}
	}
	today, err := s.store.EmailTokensSince(ctx, userID, purpose, time.Now().Add(-24*time.Hour))
	if err != nil {
		return storeError(ctx, err, "user")
	}
	if today >= mailsPerDay {
		return newError(http.StatusTooManyRequests, "", "five links were sent in the last day; try again tomorrow")
	}
	return nil
}

// sendVerification mails a link that confirms email for user. When oldEmail
// is set the address is being changed, and the old one is told.
func (s *Server) sendVerification(ctx context.Context, user *store.User, email, oldEmail string) error {
	plain, hash, err := newLinkToken()
	if err != nil {
		return storeError(ctx, err, "user")
	}
	link := s.cfg.PublicURL + verifyPath + "?token=" + url.QueryEscape(plain)
	siteName := s.siteName(ctx)
	mails := []store.Mail{{
		To:      email,
		Subject: "验证你在 " + siteName + " 的邮箱",
		Body: user.DisplayName + "，你好：\n\n" +
			"请打开下面的链接，确认这是你的邮箱：\n\n" + link + "\n\n" +
			"链接 24 小时内有效，只能使用一次。如果你没有在 " + siteName + " 注册或更改邮箱，忽略这封邮件即可。\n",
	}}
	if oldEmail != "" {
		mails = append(mails, store.Mail{
			To:      oldEmail,
			Subject: "你的 " + siteName + " 账号正在更改邮箱",
			Body: user.DisplayName + "，你好：\n\n" +
				"账号 @" + user.Username + " 申请把邮箱改为 " + email + "。新邮箱确认后才会生效，在那之前仍使用这个地址。\n\n" +
				"如果这不是你本人的操作，请尽快登录并修改密码。\n",
		})
	}
	err = s.store.IssueEmailToken(ctx, store.NewEmailToken{
		UserID: user.ID, Purpose: store.PurposeVerifyEmail, Email: email, Hash: hash,
		ExpiresAt: time.Now().Add(verifyLinkTTL),
	}, mails...)
	if err != nil {
		return storeError(ctx, err, "user")
	}
	s.outbox.Wake()
	return nil
}

// requireVerified gates writing on scope and a confirmed address.
func requireVerified(ctx context.Context, scope string) (*principal, error) {
	p, err := requireScope(ctx, scope)
	if err != nil {
		return nil, err
	}
	if !p.User.EmailVerified {
		return nil, errUnverified
	}
	return p, nil
}

type verifyEmailInput struct {
	Body struct {
		Token string `json:"token" minLength:"1" maxLength:"100" doc:"The token from the link in the mail."`
	}
}

type changeEmailInput struct {
	Body struct {
		Email    string `json:"email" format:"email" maxLength:"254"`
		Password string `json:"password" minLength:"1" maxLength:"72" doc:"The account's current password."`
	}
}

type emailOutput struct {
	Body struct {
		User         store.User `json:"user"`
		PendingEmail string     `json:"pending_email,omitempty" doc:"An address waiting to be confirmed. The account keeps its current one until then."`
	}
}

func (s *Server) registerEmail(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "verify-email",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/verify-email",
		Summary:     "Confirm an email address",
		Description: "Takes the token from the link mailed to the address. Needs no login, as the link may be opened anywhere. " +
			"A link works once and for 24 hours.",
		Tags: []string{"auth"},
	}, func(ctx context.Context, in *verifyEmailInput) (*userOutput, error) {
		user, err := s.store.ConfirmEmail(ctx, hashToken(strings.TrimSpace(in.Body.Token)))
		if errors.Is(err, store.ErrNotFound) {
			return nil, newError(http.StatusBadRequest, "invalid_link", "the link is invalid, used or expired; ask for a new one")
		}
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		logx.Emit(ctx, logx.Event{Name: logx.EmailConfirmed, Attrs: logx.Attrs{"email": maskEmail(user.Email)}}.Target("user", user.ID, user.Username))
		return &userOutput{Body: *user}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "resend-verification",
		Method:        http.MethodPost,
		Path:          "/api/v1/me/email/verification",
		Summary:       "Send the confirmation link again",
		Description:   "At most once a minute and five times a day. Earlier links stop working.",
		Tags:          []string{"auth"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if s.outbox == nil {
			return nil, newError(http.StatusConflict, "no_mail", "this site sends no mail; addresses need no confirming")
		}
		if p.User.EmailVerified {
			return nil, newError(http.StatusConflict, "already_verified", "the address is already confirmed")
		}
		if err := s.mailAllowed(ctx, p.User.ID, store.PurposeVerifyEmail, true); err != nil {
			return nil, err
		}
		return nil, s.sendVerification(ctx, &p.User, p.User.Email, "")
	})

	huma.Register(api, huma.Operation{
		OperationID: "change-email",
		Method:      http.MethodPut,
		Path:        "/api/v1/me/email",
		Summary:     "Change your email address",
		Description: "A confirmed address is only replaced once the new one is confirmed by the link mailed to it; " +
			"until then it is returned as pending_email. An unconfirmed address is replaced at once, and the link goes to the new one.",
		Tags:     []string{"auth"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *changeEmailInput) (*emailOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.checkPassword(ctx, p.User.ID, in.Body.Password); err != nil {
			return nil, err
		}
		email := strings.TrimSpace(in.Body.Email)
		out := &emailOutput{}
		out.Body.User = p.User
		switch {
		case strings.EqualFold(email, p.User.Email):
			// Nothing to change.
		case s.outbox == nil:
			user, err := s.store.SetEmail(ctx, p.User.ID, email, true)
			if err != nil {
				return nil, storeError(ctx, err, "user")
			}
			out.Body.User = *user
		case !p.User.EmailVerified:
			if err := s.mailAllowed(ctx, p.User.ID, store.PurposeVerifyEmail, false); err != nil {
				return nil, err
			}
			user, err := s.store.SetEmail(ctx, p.User.ID, email, false)
			if err != nil {
				return nil, storeError(ctx, err, "user")
			}
			if err := s.sendVerification(ctx, user, email, ""); err != nil {
				return nil, err
			}
			out.Body.User = *user
		default:
			taken, err := s.store.EmailTaken(ctx, email, p.User.ID)
			if err != nil {
				return nil, storeError(ctx, err, "user")
			}
			if taken {
				return nil, storeError(ctx, &store.ConflictError{Field: "email"}, "user")
			}
			if err := s.mailAllowed(ctx, p.User.ID, store.PurposeVerifyEmail, false); err != nil {
				return nil, err
			}
			if err := s.sendVerification(ctx, &p.User, email, p.User.Email); err != nil {
				return nil, err
			}
		}
		if out.Body.PendingEmail, err = s.store.PendingEmail(ctx, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		if !strings.EqualFold(email, p.User.Email) {
			logx.Emit(ctx, logx.Event{Name: logx.EmailChangeAsked, Attrs: logx.Attrs{"from": maskEmail(p.User.Email), "to": maskEmail(email)}})
		}
		return out, nil
	})
}

// welcome mails a new account its link. A failure leaves the account in
// place; the link can be asked for again.
func (s *Server) welcome(ctx context.Context, user *store.User) {
	if s.outbox == nil {
		return
	}
	if err := s.sendVerification(ctx, user, user.Email, ""); err != nil {
		slog.ErrorContext(ctx, "queue verification mail", "user", user.ID, "err", err)
	}
}
