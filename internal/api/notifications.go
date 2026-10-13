package api

import (
	"context"
	"net/http"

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

// Notifications belong to the user, whichever of their tokens reads them.
func (s *Server) registerNotifications(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-notifications",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/notifications",
		Summary:     "List your notifications, newest first",
		Description: "You are notified when someone replies to your post or quotes your comment. Opening the post marks its notifications as read.",
		Tags:        []string{"me"},
		Security:    bearerAuth,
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
}
