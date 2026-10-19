package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// The site's outgoing mail, for administrators: what waits, what went out
// and what was given up on, a test mail, and a second try.

type mailStatusOutput struct {
	Body struct {
		Configured bool `json:"configured" doc:"Whether the site sends mail at all (FANSBBS_MAIL_URL is set)."`
		Queued     int  `json:"queued" doc:"Mails waiting to go, or to be tried again."`
		Failed     int  `json:"failed" doc:"Mails given up on after repeated failures."`
	}
}

type listMailInput struct {
	PageInput
	State string `query:"state" enum:"queued,sent,failed" default:"queued"`
}

type mailListOutput struct {
	Body struct {
		Items      []store.MailEntry `json:"items"`
		NextCursor string            `json:"next_cursor,omitempty"`
	}
}

type testMailInput struct {
	Body struct {
		To string `json:"to" format:"email" maxLength:"254"`
	}
}

type mailIDInput struct {
	ID int64 `path:"id"`
}

func (s *Server) registerMailAdmin(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-mail-status",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/mail/status",
		Summary:     "Whether the site sends mail, and how much waits or failed (administrators)",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*mailStatusOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		out := &mailStatusOutput{}
		out.Body.Configured = s.outbox != nil
		var err error
		if out.Body.Queued, out.Body.Failed, err = s.store.MailCounts(ctx); err != nil {
			return nil, storeError(ctx, err, "mail")
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-mail",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/mail",
		Summary:     "Outgoing mail, newest first (administrators)",
		Description: "Mail that waits to go, that went out in the last 30 days, or that was given up on in the last 90. Bodies are not included.",
		Tags:        []string{"administration"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *listMailInput) (*mailListOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		entries, err := s.store.ListMail(ctx, in.State, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "mail")
		}
		out := &mailListOutput{}
		if len(entries) > in.Limit {
			entries = entries[:in.Limit]
			out.Body.NextCursor = encodeCursor(entries[len(entries)-1].ID)
		}
		out.Body.Items = entries
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "send-test-mail",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/mail/test",
		Summary:       "Send a test mail (administrators)",
		Description:   "Queued like any other mail and sent at once; look for it under sent or failed.",
		Tags:          []string{"administration"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *testMailInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if s.outbox == nil {
			return nil, newError(http.StatusUnprocessableEntity, "mail_not_configured", "the site sends no mail: set FANSBBS_MAIL_URL first")
		}
		to := strings.TrimSpace(in.Body.To)
		if err := s.store.EnqueueMail(ctx, store.Mail{
			To:      to,
			Subject: s.siteName(ctx) + " 测试邮件",
			Body: "这是 " + s.siteName(ctx) + " 的管理员从管理后台发出的测试邮件，发送时间 " + time.Now().Format("2006-01-02 15:04:05") + "。\n\n" +
				"收到它说明站点的发信设置正常。\n",
		}); err != nil {
			return nil, storeError(ctx, err, "mail")
		}
		s.outbox.Wake()
		s.logAction(ctx, "mail.test", target{kind: "mail"}, map[string]any{"to": to})
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "retry-mail",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/mail/{id}/retry",
		Summary:       "Try again to send a mail that was given up on (administrators)",
		Tags:          []string{"administration"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *mailIDInput) (*struct{}, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		if err := s.store.RetryMail(ctx, in.ID); err != nil {
			return nil, storeError(ctx, err, "mail")
		}
		if s.outbox != nil {
			s.outbox.Wake()
		}
		s.logAction(ctx, "mail.retry", target{"mail", in.ID, ""}, nil)
		return nil, nil
	})
}
