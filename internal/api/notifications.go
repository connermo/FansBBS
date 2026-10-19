package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type listNotificationsInput struct {
	PageInput
	Unread bool `query:"unread" doc:"Only notifications that have not been read."`
}

type notificationListOutput struct {
	Body struct {
		Items       []store.Notification `json:"items"`
		NextCursor  string               `json:"next_cursor,omitempty"`
		UnreadCount int                  `json:"unread_count" doc:"How many of all your notifications are unread."`
	}
}

type readNotificationsInput struct {
	Body struct {
		IDs []int64 `json:"ids,omitempty" maxItems:"200" doc:"The notifications to mark. Omit to mark all of them."`
	}
}

type mailSettingsInput struct {
	Body struct {
		Mail []string `json:"mail" uniqueItems:"true" maxItems:"7" doc:"Kinds of notification you are also sent by mail, a while after they arrive, unless read on the site by then: reply, quote, mention, like, watching, new_post, following. Others are ignored."`
	}
}

type mailSettingsOutput struct {
	Body struct {
		Mail          []string `json:"mail" doc:"Kinds of notification you are also sent by mail."`
		SiteSendsMail bool     `json:"site_sends_mail" doc:"Without it, no notification is mailed whatever the setting."`
	}
}

// mailNotifications mails the notifications that have waited out
// NotifyMailDelay unread, one mail per user, until ctx ends.
func (s *Server) mailNotifications(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.NotifyMailEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for {
			due, err := s.store.TakeMailable(ctx, s.cfg.NotifyMailDelay, 100)
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "taking notifications to mail", "err", err)
				}
				break
			}
			if len(due) == 0 {
				break
			}
			if err := s.store.EnqueueMails(ctx, s.notificationMails(ctx, due)); err != nil {
				slog.ErrorContext(ctx, "queueing notification mail", "err", err)
				break
			}
			s.outbox.Wake()
		}
	}
}

// What a notification says, after who caused it.
var notificationVerbs = map[string]string{
	"reply":     "回复了你的帖子",
	"quote":     "引用了你的回复",
	"mention":   "提到了你",
	"like":      "赞了你的",
	"watching":  "回复了你关注的帖子",
	"new_post":  "在你关注的版块发了新帖",
	"following": "发了新帖",
}

func notificationLine(n store.Notification) string {
	who := n.Author.DisplayName
	if n.Agent != nil {
		who += " · " + n.Agent.Name + "（Agent）"
	}
	verb := notificationVerbs[n.Kind]
	if n.Kind == "like" {
		verb += map[bool]string{true: "回复", false: "帖子"}[n.CommentID != nil]
	}
	return who + " " + verb + "「" + n.Title + "」"
}

// notificationMails groups the notifications, which come ordered by user,
// into one mail per user.
func (s *Server) notificationMails(ctx context.Context, due []store.MailableNotification) []store.Mail {
	var mails []store.Mail
	for start := 0; start < len(due); {
		end := start
		for end < len(due) && due[end].Email == due[start].Email {
			end++
		}
		group := due[start:end]
		var body strings.Builder
		body.WriteString(group[0].Recipient + "，你好：\n\n")
		for _, n := range group {
			body.WriteString(notificationLine(n.Notification) + "\n")
			if n.Excerpt != "" && n.Kind != "like" {
				body.WriteString("  " + strings.ReplaceAll(excerptOf(n.Excerpt), "\n", " ") + "\n")
			}
			body.WriteString("  " + s.postURL(n.ForumID, n.PostID) + "\n\n")
		}
		body.WriteString("不想收到这类邮件？在这里修改：" + s.cfg.PublicURL + "/settings/profile\n")
		subject := notificationLine(group[0].Notification)
		if len(group) > 1 {
			subject = s.siteName(ctx) + "：你有 " + strconv.Itoa(len(group)) + " 条新通知"
		}
		mails = append(mails, store.Mail{To: group[0].Email, Subject: subject, Body: body.String()})
		start = end
	}
	return mails
}

// Notifications belong to the user, whichever of their tokens reads them.
func (s *Server) registerNotifications(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-notifications",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/notifications",
		Summary:     "List your notifications, newest first",
		Description: "You are notified when someone replies to your post, quotes your comment, mentions you with @ or likes what you wrote, " +
			"and of new replies and posts in what you watch. Opening the post marks its notifications as read.",
		Tags:     []string{"me"},
		Security: bearerAuth,
	}, func(ctx context.Context, in *listNotificationsInput) (*notificationListOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		before, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		items, err := s.store.ListNotifications(ctx, p.User.ID, in.Unread, before, in.Limit+1)
		if err != nil {
			return nil, storeError(ctx, err, "notification")
		}
		out := &notificationListOutput{}
		if len(items) > in.Limit {
			items = items[:in.Limit]
			out.Body.NextCursor = encodeCursor(items[len(items)-1].ID)
		}
		out.Body.Items = items
		if out.Body.UnreadCount, err = s.store.UnreadNotifications(ctx, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "notification")
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "mark-notifications-read",
		Method:        http.MethodPost,
		Path:          "/api/v1/me/notifications/read",
		Summary:       "Mark notifications as read",
		Tags:          []string{"me"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *readNotificationsInput) (*struct{}, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.store.MarkNotificationsRead(ctx, p.User.ID, in.Body.IDs); err != nil {
			return nil, storeError(ctx, err, "notification")
		}
		return nil, nil
	})

	mailSettings := func(ctx context.Context, userID int64) (*mailSettingsOutput, error) {
		kinds, err := s.store.MailKinds(ctx, userID)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		out := &mailSettingsOutput{}
		out.Body.Mail = kinds
		out.Body.SiteSendsMail = s.outbox != nil
		return out, nil
	}

	huma.Register(api, huma.Operation{
		OperationID: "get-notification-settings",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/notification-settings",
		Summary:     "Which notifications you are also sent by mail",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*mailSettingsOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		return mailSettings(ctx, p.User.ID)
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-notification-settings",
		Method:      http.MethodPut,
		Path:        "/api/v1/me/notification-settings",
		Summary:     "Choose which notifications you are also sent by mail",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *mailSettingsInput) (*mailSettingsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		kinds := []string{}
		for _, kind := range store.NotificationKinds {
			if slices.Contains(in.Body.Mail, kind) {
				kinds = append(kinds, kind)
			}
		}
		if err := s.store.SetMailKinds(ctx, p.User.ID, kinds); err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return mailSettings(ctx, p.User.ID)
	})
}
