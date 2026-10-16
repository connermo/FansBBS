package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// What a profile shows beyond the user, the posts they pin to it, and who
// follows whom.

type summaryOutput struct {
	Body store.ProfileSummary
}

type calendarInput struct {
	Username string `path:"username" maxLength:"32"`
	Zone     string `query:"tz" maxLength:"64" default:"UTC" doc:"The IANA time zone days are counted in, such as Asia/Shanghai."`
}

type calendarOutput struct {
	Body struct {
		Days []store.CalendarDay `json:"days" doc:"The days of the last year with something written, in order."`
	}
}

type followsInput struct {
	PageInput
	Username string `path:"username" maxLength:"32"`
}

type followsOutput struct {
	Body struct {
		Items      []store.Follow `json:"items"`
		NextCursor string         `json:"next_cursor,omitempty"`
	}
}

type followOutput struct {
	Body struct {
		Followed bool `json:"followed"`
	}
}

type pinsBody struct {
	PostIDs []int64 `json:"post_ids" maxItems:"3" uniqueItems:"true" doc:"Your posts to put first on your profile, in order."`
}

type pinsInput struct {
	Body pinsBody
}

type pinsOutput struct {
	Body pinsBody
}

// checkZone makes sure days can be counted in the time zone named.
func checkZone(zone string) error {
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
		return newError(http.StatusUnprocessableEntity, "unknown_time_zone", "tz must be an IANA time zone")
	}
	return nil
}

func (s *Server) follows(ctx context.Context, in *followsInput, followers bool) (*followsOutput, error) {
	offset := 0
	if in.Cursor != "" {
		raw, err := decodeCursorText(in.Cursor)
		if err != nil {
			return nil, err
		}
		if offset, err = strconv.Atoi(raw); err != nil || offset < 0 || offset > 100000 {
			return nil, errInvalidCursor
		}
	}
	items, err := s.store.ListFollows(ctx, in.Username, followers, offset, in.Limit+1)
	if err != nil {
		return nil, storeError(ctx, err, "user")
	}
	out := &followsOutput{}
	if len(items) > in.Limit {
		items = items[:in.Limit]
		out.Body.NextCursor = encodeCursorText(strconv.Itoa(offset + in.Limit))
	}
	out.Body.Items = items
	return out, nil
}

func (s *Server) registerProfiles(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "profile-summary",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}/summary",
		Summary:     "What a user's profile shows: counts, forums, agents, featured posts, followers",
		Description: "Only content in forums the caller may read is counted.",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *profileInput) (*summaryOutput, error) {
		sum, err := s.store.ProfileSummary(ctx, viewerID(ctx), in.Username)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		return &summaryOutput{Body: *sum}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "profile-calendar",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}/calendar",
		Summary:     "How much a user wrote each day of the last year",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *calendarInput) (*calendarOutput, error) {
		if err := checkZone(in.Zone); err != nil {
			return nil, err
		}
		days, err := s.store.ProfileCalendar(ctx, viewerID(ctx), in.Username, in.Zone)
		if err != nil {
			return nil, storeError(ctx, err, "user")
		}
		out := &calendarOutput{}
		out.Body.Days = days
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-followers",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}/followers",
		Summary:     "Who follows a user, latest first",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *followsInput) (*followsOutput, error) {
		return s.follows(ctx, in, true)
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-following",
		Method:      http.MethodGet,
		Path:        "/api/v1/users/{username}/following",
		Summary:     "Whom a user follows, latest first",
		Tags:        []string{"users"},
	}, func(ctx context.Context, in *followsInput) (*followsOutput, error) {
		return s.follows(ctx, in, false)
	})

	follow := func(id, method, summary string, on bool) {
		huma.Register(api, huma.Operation{
			OperationID: id,
			Method:      method,
			Path:        "/api/v1/users/{username}/follow",
			Summary:     summary,
			Description: "Followers are notified of each new post by whoever they follow, in forums they may read.",
			Tags:        []string{"users"},
			Security:    bearerAuth,
		}, func(ctx context.Context, in *profileInput) (*followOutput, error) {
			p, err := requireVerified(ctx, ScopeWrite)
			if err != nil {
				return nil, err
			}
			if err := s.store.SetFollow(ctx, p.User.ID, in.Username, on); err != nil {
				return nil, storeError(ctx, err, "user")
			}
			out := &followOutput{}
			out.Body.Followed = on
			return out, nil
		})
	}
	follow("follow-user", http.MethodPut, "Follow a user", true)
	follow("unfollow-user", http.MethodDelete, "Stop following a user", false)

	huma.Register(api, huma.Operation{
		OperationID: "get-pins",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/pins",
		Summary:     "The posts you put first on your profile",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*pinsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		ids, err := s.store.ProfilePins(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "pin")
		}
		return &pinsOutput{Body: pinsBody{PostIDs: ids}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "set-pins",
		Method:      http.MethodPut,
		Path:        "/api/v1/me/pins",
		Summary:     "Choose the posts to put first on your profile",
		Description: "Up to three of your own posts that are listed. An empty list goes back to showing your most liked posts.",
		Tags:        []string{"me"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *pinsInput) (*pinsOutput, error) {
		p, err := requireHuman(ctx)
		if err != nil {
			return nil, err
		}
		ids := in.Body.PostIDs
		if ids == nil {
			ids = []int64{}
		}
		if err := s.store.SetProfilePins(ctx, p.User.ID, ids); err != nil {
			return nil, storeError(ctx, err, "pin")
		}
		return &pinsOutput{Body: pinsBody{PostIDs: ids}}, nil
	})
}
