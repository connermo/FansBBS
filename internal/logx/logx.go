// Package logx is the site's one log: what happened (events) and what was
// asked of it (requests), in one shape, written as JSON lines to standard
// output and kept in the database where administrators and their agents
// search it.
//
// An event is emitted with Emit and named from the catalog. Whatever the
// context knows is filled in: the request it happened in, who made it and
// from where. Records of the standard log at warn and above become events
// too, so that errors logged anywhere are found in the same place.
package logx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"sync"
	"time"
)

const (
	LevelDebug = "debug"
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Attrs are an event's own details, by name.
type Attrs map[string]any

// Event is one thing that happened.
type Event struct {
	Time     time.Time `json:"ts"`
	Level    string    `json:"level"`
	Category string    `json:"category"`
	Name     string    `json:"event"`
	// RequestID ties the event to the request it happened in.
	RequestID string `json:"request_id,omitempty"`
	// Who did it, and from where.
	UserID   int64  `json:"user_id,omitempty"`
	Username string `json:"username,omitempty"`
	TokenID  int64  `json:"token_id,omitempty"`
	IP       string `json:"ip,omitempty"`
	// What it was done to.
	TargetKind  string `json:"target_kind,omitempty"`
	TargetID    int64  `json:"target_id,omitempty"`
	TargetLabel string `json:"target_label,omitempty"`
	// Code is a short machine-readable reason, such as an error code.
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	Attrs   Attrs  `json:"attrs,omitempty"`
	// System marks what the server did by itself, by a rule: the request
	// it happened in does not name who did it.
	System bool `json:"-"`
}

// Target names what an event concerns.
func (e Event) Target(kind string, id int64, label string) Event {
	e.TargetKind, e.TargetID, e.TargetLabel = kind, id, label
	return e
}

// Request is one HTTP request, filled in as it is served.
type Request struct {
	ID        string    `json:"request_id"`
	Time      time.Time `json:"ts"`
	IP        string    `json:"ip"`
	Forwarded string    `json:"forwarded,omitempty"`
	UserAgent string    `json:"ua,omitempty"`
	Method    string    `json:"method"`
	// Route is the path pattern served, such as /api/v1/posts/{id};
	// Operation the API operation's ID.
	Route     string `json:"route"`
	Operation string `json:"operation,omitempty"`
	Path      string `json:"path"`
	Status    int    `json:"status"`
	// Code is the error code of an error response.
	Code       string `json:"code,omitempty"`
	BytesIn    int64  `json:"bytes_in,omitempty"`
	BytesOut   int64  `json:"bytes_out"`
	DurationMS int    `json:"dur_ms"`
	UserID     int64  `json:"user_id,omitempty"`
	Username   string `json:"username,omitempty"`
	TokenID    int64  `json:"token_id,omitempty"`
	Agent      bool   `json:"agent,omitempty"`
	Cached     bool   `json:"cached,omitempty"`

	mu sync.Mutex
}

// SetActor records who made the request, once it is known.
func (r *Request) SetActor(userID int64, username string, tokenID int64, agent bool) {
	r.mu.Lock()
	r.UserID, r.Username, r.TokenID, r.Agent = userID, username, tokenID, agent
	r.mu.Unlock()
}

// SetRoute records what served the request.
func (r *Request) SetRoute(route, operation string) {
	r.mu.Lock()
	r.Route, r.Operation = route, operation
	r.mu.Unlock()
}

// SetCached marks a request answered from the response cache.
func (r *Request) SetCached() {
	r.mu.Lock()
	r.Cached = true
	r.mu.Unlock()
}

// actor reads who made the request.
func (r *Request) actor() (int64, string, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.UserID, r.Username, r.TokenID
}

// NewID returns a request ID: the time, so that IDs sort, and randomness.
func NewID() string {
	var b [6]byte
	rand.Read(b[:])
	return time.Now().UTC().Format("060102150405") + hex.EncodeToString(b[:])
}

type requestKey struct{}
type recorderKey struct{}

// WithRequest makes ctx carry the request it serves.
func WithRequest(ctx context.Context, r *Request) context.Context {
	return context.WithValue(ctx, requestKey{}, r)
}

// RequestFrom is the request ctx serves, or nil.
func RequestFrom(ctx context.Context) *Request {
	r, _ := ctx.Value(requestKey{}).(*Request)
	return r
}

// WithRecorder makes events emitted under ctx go to rec.
func WithRecorder(ctx context.Context, rec *Recorder) context.Context {
	return context.WithValue(ctx, recorderKey{}, rec)
}

func recorderFrom(ctx context.Context) *Recorder {
	rec, _ := ctx.Value(recorderKey{}).(*Recorder)
	return rec
}

// Emit records an event. Its category, level and description come from
// the catalog; the time, request and actor from ctx where not given.
// Without a recorder in ctx the event is dropped.
func Emit(ctx context.Context, e Event) {
	rec := recorderFrom(ctx)
	if rec == nil {
		return
	}
	rec.Emit(ctx, e)
}

// Flush waits until what was emitted under ctx is in the database.
func Flush(ctx context.Context) {
	if rec := recorderFrom(ctx); rec != nil {
		rec.Flush(ctx)
	}
}

// complete fills in what e leaves out from the catalog and ctx.
func complete(ctx context.Context, e Event) Event {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	if d, ok := Catalog[e.Name]; ok {
		if e.Category == "" {
			e.Category = d.Category
		}
		if e.Level == "" {
			e.Level = d.Level
		}
	}
	if e.Category == "" {
		e.Category = CategorySystem
	}
	if e.Level == "" {
		e.Level = LevelInfo
	}
	if r := RequestFrom(ctx); r != nil {
		if e.RequestID == "" {
			e.RequestID = r.ID
		}
		if e.IP == "" {
			e.IP = r.IP
		}
		if e.UserID == 0 && !e.System {
			e.UserID, e.Username, e.TokenID = r.actor()
		}
	}
	if len(e.Attrs) > 0 {
		e.Attrs = maps.Clone(e.Attrs)
	}
	return e
}

// writeLine writes v as one JSON line, kind telling events from requests.
func writeLine(w io.Writer, mu *sync.Mutex, kind string, v any) {
	if w == nil {
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	line := make([]byte, 0, len(raw)+24)
	line = append(line, `{"log":"`...)
	line = append(line, kind...)
	line = append(line, `",`...)
	line = append(line, raw[1:]...)
	line = append(line, '\n')
	mu.Lock()
	w.Write(line)
	mu.Unlock()
}
