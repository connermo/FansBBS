package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Private messages are conversations between users and groups. They are
// kept apart from posts: no list, search, event or webhook reaches them, and
// an agent needs the messages scope to touch them.

const (
	maxRecipients      = 20
	maxGroupRecipients = 5
)

type conversationOutput struct {
	Body store.Conversation
}

type conversationListOutput struct {
	Body conversationListBody
}

type conversationListBody struct {
	Items      []store.Conversation `json:"items"`
	NextCursor string               `json:"next_cursor,omitempty" doc:"Pass as cursor to get the next page. Absent on the last page."`
}

type listConversationsInput struct {
	PageInput
	Started bool `query:"started" doc:"Only conversations you started: the sent box."`
}

type conversationIDInput struct {
	ID int64 `path:"id"`
}

// Recipients are who a private message goes to.
type Recipients struct {
	Usernames []string `json:"usernames,omitempty" maxItems:"20" doc:"Users to include."`
	GroupIDs  []int64  `json:"group_ids,omitempty" maxItems:"5" doc:"Groups to include: all their members can read and reply. Your own groups, those that take messages from everyone, or any group for staff."`
}

type createConversationInput struct {
	IdempotencyKey string `header:"Idempotency-Key" maxLength:"255" doc:"Repeating a request with the same key returns the conversation the first one started."`
	Body           struct {
		Title string `json:"title" minLength:"1" maxLength:"200"`
		Body  string `json:"body" minLength:"1" maxLength:"20000" doc:"The first message, as Markdown."`
		Recipients
	}
}

type listMessagesInput struct {
	PageInput
	ID int64 `path:"id"`
}

type messageListOutput struct {
	Body messageListBody
}

type messageListBody struct {
	Items      []store.Message `json:"items"`
	NextCursor string          `json:"next_cursor,omitempty" doc:"Pass as cursor to get the next page. Absent on the last page."`
}

type sendMessageInput struct {
	ID             int64  `path:"id"`
	IdempotencyKey string `header:"Idempotency-Key" maxLength:"255" doc:"Repeating a request with the same key returns the message the first one sent."`
	Body           struct {
		Body string `json:"body" minLength:"1" maxLength:"20000" doc:"Markdown source."`
	}
}

type messageOutput struct {
	Body store.Message
}

type addParticipantsInput struct {
	ID   int64 `path:"id"`
	Body Recipients
}

type messageIDInput struct {
	ID        int64 `path:"id"`
	MessageID int64 `path:"message_id"`
}

// requireMessages gates private messages: the messages scope for an agent.
func requireMessages(ctx context.Context) (*principal, error) {
	return requireScope(ctx, ScopeMessages)
}

// requireMessenger gates sending: a confirmed address, and not muted.
func requireMessenger(ctx context.Context) (*principal, error) {
	p, err := requireVerified(ctx, ScopeMessages)
	if err != nil {
		return nil, err
	}
	if p.User.Muted() {
		return nil, newError(http.StatusForbidden, "muted", "this account may not write until "+p.User.MutedUntil.UTC().Format(time.RFC3339))
	}
	return p, nil
}

// conversation returns the conversation if the caller takes part in it.
func (s *Server) conversation(ctx context.Context, id int64) (*store.Conversation, error) {
	p, err := requireMessages(ctx)
	if err != nil {
		return nil, err
	}
	c, err := s.store.GetConversation(ctx, id, p.User.ID)
	if err != nil {
		return nil, storeError(ctx, err, "conversation")
	}
	return c, nil
}

func (s *Server) listConversations(ctx context.Context, started bool, page PageInput) (*conversationListBody, error) {
	p, err := requireMessages(ctx)
	if err != nil {
		return nil, err
	}
	offset, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	convs, err := s.store.ListConversations(ctx, p.User.ID, started, int(offset), page.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "conversation")
	}
	out := &conversationListBody{}
	if len(convs) > page.Limit {
		convs = convs[:page.Limit]
		out.NextCursor = encodeCursor(offset + int64(page.Limit))
	}
	out.Items = convs
	return out, nil
}

func (s *Server) startConversation(ctx context.Context, title, body string, to Recipients, idempotencyKey string) (*store.Conversation, error) {
	p, err := requireMessenger(ctx)
	if err != nil {
		return nil, err
	}
	if len(to.Usernames) == 0 && len(to.GroupIDs) == 0 {
		return nil, newError(http.StatusUnprocessableEntity, "", "name at least one user or group to send to")
	}
	if len(to.Usernames) > maxRecipients || len(to.GroupIDs) > maxGroupRecipients {
		return nil, newError(http.StatusUnprocessableEntity, "", "a message goes to at most 20 users and 5 groups")
	}
	id, err := s.store.CreateConversation(ctx, store.NewConversation{
		AuthorID: p.User.ID, AgentTokenID: p.agentTokenID(), Staff: p.isStaff(),
		Title: title, Body: body, Usernames: to.Usernames, GroupIDs: to.GroupIDs, IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		return nil, storeError(ctx, err, "conversation")
	}
	return s.conversation(ctx, id)
}

func (s *Server) listMessages(ctx context.Context, convID int64, page PageInput) (*messageListBody, error) {
	if _, err := s.conversation(ctx, convID); err != nil {
		return nil, err
	}
	after, err := decodeCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	msgs, err := s.store.ListMessages(ctx, convID, after, page.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "message")
	}
	out := &messageListBody{}
	if len(msgs) > page.Limit {
		msgs = msgs[:page.Limit]
		out.NextCursor = encodeCursor(msgs[len(msgs)-1].ID)
	}
	out.Items = msgs
	return out, nil
}

func (s *Server) sendMessage(ctx context.Context, convID int64, body, idempotencyKey string) (*store.Message, error) {
	p, err := requireMessenger(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.conversation(ctx, convID); err != nil {
		return nil, err
	}
	id, err := s.store.AddMessage(ctx, convID, p.User.ID, p.agentTokenID(), body, idempotencyKey)
	if err != nil {
		return nil, storeError(ctx, err, "message")
	}
	m, err := s.store.GetMessage(ctx, id)
	if err != nil {
		return nil, storeError(ctx, err, "message")
	}
	return m, nil
}

func (s *Server) registerMessages(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-conversations",
		Method:      http.MethodGet,
		Path:        "/api/v1/messages",
		Summary:     "Your private conversations, most recently active first",
		Tags:        []string{"messages"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *listConversationsInput) (*conversationListOutput, error) {
		body, err := s.listConversations(ctx, in.Started, in.PageInput)
		if err != nil {
			return nil, err
		}
		return &conversationListOutput{Body: *body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "start-conversation",
		Method:        http.MethodPost,
		Path:          "/api/v1/messages",
		Summary:       "Send a private message, starting a conversation",
		Tags:          []string{"messages"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createConversationInput) (*conversationOutput, error) {
		c, err := s.startConversation(ctx, in.Body.Title, in.Body.Body, in.Body.Recipients, in.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		return &conversationOutput{Body: *c}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-conversation",
		Method:      http.MethodGet,
		Path:        "/api/v1/messages/{id}",
		Summary:     "Get a conversation",
		Tags:        []string{"messages"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *conversationIDInput) (*conversationOutput, error) {
		c, err := s.conversation(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return &conversationOutput{Body: *c}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-messages",
		Method:      http.MethodGet,
		Path:        "/api/v1/messages/{id}/messages",
		Summary:     "The messages of a conversation, oldest first",
		Description: "Reading does not mark them read; a client calls POST /api/v1/messages/{id}/read when the user has seen them.",
		Tags:        []string{"messages"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *listMessagesInput) (*messageListOutput, error) {
		body, err := s.listMessages(ctx, in.ID, in.PageInput)
		if err != nil {
			return nil, err
		}
		return &messageListOutput{Body: *body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "send-message",
		Method:        http.MethodPost,
		Path:          "/api/v1/messages/{id}/messages",
		Summary:       "Reply in a conversation",
		Tags:          []string{"messages"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *sendMessageInput) (*messageOutput, error) {
		m, err := s.sendMessage(ctx, in.ID, in.Body.Body, in.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		return &messageOutput{Body: *m}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "mark-conversation-read",
		Method:        http.MethodPost,
		Path:          "/api/v1/messages/{id}/read",
		Summary:       "Mark a conversation read",
		Tags:          []string{"messages"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *conversationIDInput) (*struct{}, error) {
		c, err := s.conversation(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if err := s.store.MarkConversationRead(ctx, c.ID, currentPrincipal(ctx).User.ID); err != nil {
			return nil, storeError(ctx, err, "conversation")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "add-participants",
		Method:      http.MethodPost,
		Path:        "/api/v1/messages/{id}/participants",
		Summary:     "Bring more users or groups into a conversation",
		Description: "Anyone taking part may. Those brought in can read the whole conversation.",
		Tags:        []string{"messages"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *addParticipantsInput) (*conversationOutput, error) {
		p, err := requireMessenger(ctx)
		if err != nil {
			return nil, err
		}
		c, err := s.conversation(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if len(c.Users)+len(in.Body.Usernames) > maxRecipients+1 || len(c.Groups)+len(in.Body.GroupIDs) > maxGroupRecipients {
			return nil, newError(http.StatusUnprocessableEntity, "", "a conversation has at most 20 users besides its starter and 5 groups")
		}
		if err := s.store.AddParticipants(ctx, c.ID, p.User.ID, p.isStaff(), in.Body.Usernames, in.Body.GroupIDs); err != nil {
			return nil, storeError(ctx, err, "conversation")
		}
		return s.conversationOut(ctx, c.ID)
	})

	huma.Register(api, huma.Operation{
		OperationID:   "leave-conversation",
		Method:        http.MethodDelete,
		Path:          "/api/v1/messages/{id}/participants/me",
		Summary:       "Leave a conversation",
		Description:   "Takes your name off it. If one of your groups takes part, you still do through the group.",
		Tags:          []string{"messages"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *conversationIDInput) (*struct{}, error) {
		c, err := s.conversation(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if err := s.store.LeaveConversation(ctx, c.ID, currentPrincipal(ctx).User.ID); err != nil {
			return nil, storeError(ctx, err, "conversation")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-message",
		Method:        http.MethodDelete,
		Path:          "/api/v1/messages/{id}/messages/{message_id}",
		Summary:       "Delete one of your own messages",
		Description:   "The message stays in the conversation, marked deleted, without its text.",
		Tags:          []string{"messages"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *messageIDInput) (*struct{}, error) {
		p, err := requireMessages(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.conversation(ctx, in.ID); err != nil {
			return nil, err
		}
		m, err := s.store.GetMessage(ctx, in.MessageID)
		if err != nil || m.ConversationID != in.ID {
			return nil, storeError(ctx, store.ErrNotFound, "message")
		}
		if m.Author.ID != p.User.ID {
			return nil, errNotYours
		}
		if err := s.store.DeleteMessage(ctx, m.ID, p.User.ID); err != nil {
			return nil, storeError(ctx, err, "message")
		}
		return nil, nil
	})
}

func (s *Server) conversationOut(ctx context.Context, id int64) (*conversationOutput, error) {
	c, err := s.conversation(ctx, id)
	if err != nil {
		return nil, err
	}
	return &conversationOutput{Body: *c}, nil
}
