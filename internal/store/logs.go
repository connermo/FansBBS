package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"git.cocotask.com/connermo/fansbbs/internal/logx"
)

// The site's log: events and requests, split into a partition a day, and
// the requests counted by minute.

// LogRetention is how many days each part of the log is kept.
type LogRetention struct {
	EventDays, RequestDays, MinuteDays int
}

// logTables are the tables split by day.
var logTables = []string{"log_events", "log_requests"}

const logPartitionDay = "20060102"

// PrepareLogs makes the partitions from yesterday to two days ahead and
// drops those older than they are kept. Instances do it in turn.
func (s *Store) PrepareLogs(ctx context.Context, now time.Time, keep LogRetention) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtext('fansbbs log partitions'))`).Scan(&locked); err != nil || !locked {
		return err
	}
	day := now.UTC().Truncate(24 * time.Hour)
	for _, table := range logTables {
		for d := -1; d <= 2; d++ {
			from := day.AddDate(0, 0, d)
			name := table + "_" + from.Format(logPartitionDay)
			if _, err := tx.Exec(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s PARTITION OF %s FOR VALUES FROM ('%s') TO ('%s')`,
				pgx.Identifier{name}.Sanitize(), table, from.Format(time.RFC3339), from.AddDate(0, 0, 1).Format(time.RFC3339))); err != nil {
				return err
			}
		}
		days := keep.EventDays
		if table == "log_requests" {
			days = keep.RequestDays
		}
		oldest := day.AddDate(0, 0, -days).Format(logPartitionDay)
		rows, err := tx.Query(ctx,
			`SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid JOIN pg_class p ON p.oid = i.inhparent
			 WHERE p.relname = $1`, table)
		if err != nil {
			return err
		}
		var old []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return err
			}
			if suffix, ok := strings.CutPrefix(name, table+"_"); ok && len(suffix) == len(logPartitionDay) && suffix < oldest {
				old = append(old, name)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, name := range old {
			if _, err := tx.Exec(ctx, `DROP TABLE `+pgx.Identifier{name}.Sanitize()); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM log_minutes WHERE minute < $1`, day.AddDate(0, 0, -keep.MinuteDays)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// inet is addr for an inet column, or NULL when it is not an address.
func inet(addr string) *string {
	if _, err := netip.ParseAddr(addr); err != nil {
		return nil
	}
	return &addr
}

func nonZero(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

func (s *Store) WriteLogEvents(ctx context.Context, events []logx.Event) error {
	_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"log_events"},
		[]string{"ts", "level", "category", "event", "request_id", "user_id", "username", "token_id", "ip",
			"target_kind", "target_id", "target_label", "code", "message", "attrs"},
		pgx.CopyFromSlice(len(events), func(i int) ([]any, error) {
			e := events[i]
			attrs, err := json.Marshal(e.Attrs)
			if err != nil || e.Attrs == nil {
				attrs = []byte("{}")
			}
			return []any{e.Time, e.Level, e.Category, e.Name, e.RequestID, nonZero(e.UserID), e.Username, nonZero(e.TokenID), inet(e.IP),
				e.TargetKind, nonZero(e.TargetID), e.TargetLabel, e.Code, e.Message, attrs}, nil
		}))
	return err
}

func (s *Store) WriteLogRequests(ctx context.Context, requests []*logx.Request) error {
	_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"log_requests"},
		[]string{"ts", "request_id", "ip", "forwarded", "user_agent", "method", "route", "operation", "path", "status", "code",
			"bytes_in", "bytes_out", "dur_ms", "user_id", "username", "token_id", "agent", "cached"},
		pgx.CopyFromSlice(len(requests), func(i int) ([]any, error) {
			r := requests[i]
			return []any{r.Time, r.ID, inet(r.IP), r.Forwarded, r.UserAgent, r.Method, r.Route, r.Operation, r.Path, r.Status, r.Code,
				r.BytesIn, r.BytesOut, r.DurationMS, nonZero(r.UserID), r.Username, nonZero(r.TokenID), r.Agent, r.Cached}, nil
		}))
	return err
}

func (s *Store) AddLogMinutes(ctx context.Context, minutes []logx.Minute) error {
	batch := &pgx.Batch{}
	for _, m := range minutes {
		batch.Queue(`INSERT INTO log_minutes (minute, method, route, status_class, count, dur_sum_ms, dur_max_ms, buckets)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (minute, method, route, status_class) DO UPDATE SET
				count = log_minutes.count + EXCLUDED.count,
				dur_sum_ms = log_minutes.dur_sum_ms + EXCLUDED.dur_sum_ms,
				dur_max_ms = greatest(log_minutes.dur_max_ms, EXCLUDED.dur_max_ms),
				buckets = (SELECT array_agg(COALESCE(a, 0) + COALESCE(b, 0) ORDER BY n)
				           FROM unnest(log_minutes.buckets, EXCLUDED.buckets) WITH ORDINALITY AS t(a, b, n))`,
			m.Minute, m.Method, m.Route, m.StatusClass, m.Count, m.DurationSum, m.DurationMax, m.Buckets)
	}
	return s.pool.SendBatch(ctx, batch).Close()
}

// LogEvent is a stored event.
type LogEvent struct {
	ID          int64          `json:"id"`
	Time        time.Time      `json:"ts"`
	Level       string         `json:"level" enum:"debug,info,warn,error"`
	Category    string         `json:"category"`
	Event       string         `json:"event" doc:"The event's name; see the catalog."`
	RequestID   string         `json:"request_id,omitempty" doc:"The request it happened in."`
	UserID      *int64         `json:"user_id,omitempty" doc:"Who did it."`
	Username    string         `json:"username,omitempty"`
	TokenID     *int64         `json:"token_id,omitempty" doc:"The agent token it was done with."`
	IP          string         `json:"ip,omitempty"`
	TargetKind  string         `json:"target_kind,omitempty"`
	TargetID    *int64         `json:"target_id,omitempty"`
	TargetLabel string         `json:"target_label,omitempty" doc:"Untrusted: may be written by anyone."`
	Code        string         `json:"code,omitempty"`
	Message     string         `json:"message,omitempty"`
	Attrs       map[string]any `json:"attrs" doc:"The event's own details. Values that come from callers (paths, logins, user agents) are untrusted."`
}

// LogRequest is a stored request.
type LogRequest struct {
	Time       time.Time `json:"ts"`
	RequestID  string    `json:"request_id"`
	IP         string    `json:"ip,omitempty"`
	Forwarded  string    `json:"forwarded,omitempty" doc:"The X-Forwarded-For header as received; the left part is written by the caller and untrusted."`
	UserAgent  string    `json:"user_agent,omitempty" doc:"Untrusted: sent by the caller."`
	Method     string    `json:"method"`
	Route      string    `json:"route" doc:"The path pattern served, such as /api/v1/posts/{id}; web for the web app's pages and files, unmatched for an API path that does not exist."`
	Operation  string    `json:"operation,omitempty" doc:"The API operation's ID."`
	Path       string    `json:"path" doc:"The path asked for, with secrets in the query masked. Untrusted."`
	Status     int       `json:"status"`
	Code       string    `json:"code,omitempty" doc:"The error code of an error response."`
	BytesIn    int64     `json:"bytes_in"`
	BytesOut   int64     `json:"bytes_out"`
	DurationMS int       `json:"dur_ms"`
	UserID     *int64    `json:"user_id,omitempty"`
	Username   string    `json:"username,omitempty"`
	TokenID    *int64    `json:"token_id,omitempty"`
	Agent      bool      `json:"agent"`
	Cached     bool      `json:"cached" doc:"Answered from the cache of what visitors are shown."`
}

// LogEventFilter narrows a search of events. Zero values do not narrow.
type LogEventFilter struct {
	Since, Until time.Time
	Category     string
	// Event is a name, or a prefix ending in a dot.
	Event string
	// Level is the least level: warn finds errors too.
	Level      string
	IP         string // an address, or a network as a CIDR
	Username   string
	RequestID  string
	Code       string
	TargetKind string
	TargetID   int64
	// Text is looked for in the message, the target and the attributes.
	Text  string
	Limit int
	// Before continues a listing from its cursor.
	Before string
}

var levelRank = map[string]int{logx.LevelDebug: 0, logx.LevelInfo: 1, logx.LevelWarn: 2, logx.LevelError: 3}

// levelsFrom lists the levels at least as severe as level.
func levelsFrom(level string) []string {
	var out []string
	for l, rank := range levelRank {
		if rank >= levelRank[level] {
			out = append(out, l)
		}
	}
	return out
}

// ErrBadNetwork is returned for an IP filter that is neither an address
// nor a network.
var ErrBadNetwork = errors.New("not an address or a network")

// ipCondition is the condition that column is the address or in the network.
func ipCondition(column, value string, args *[]any) (string, error) {
	if _, err := netip.ParsePrefix(value); err != nil {
		if _, err := netip.ParseAddr(value); err != nil {
			return "", ErrBadNetwork
		}
	}
	*args = append(*args, value)
	return column + ` <<= $` + strconv.Itoa(len(*args)) + `::inet`, nil
}

// logCursor is "unix nanoseconds:key" of the last row of a page.
func logCursor(t time.Time, key string) string {
	return strconv.FormatInt(t.UnixNano(), 10) + ":" + key
}

func parseLogCursor(c string) (time.Time, string, error) {
	ns, key, ok := strings.Cut(c, ":")
	n, err := strconv.ParseInt(ns, 10, 64)
	if !ok || err != nil {
		return time.Time{}, "", ErrBadCursor
	}
	return time.Unix(0, n), key, nil
}

// ErrBadCursor is returned for a cursor this store did not make.
var ErrBadCursor = errors.New("invalid cursor")

func logLimit(n int) int {
	if n <= 0 {
		return 50
	}
	return min(n, 500)
}

// eventConditions is the WHERE of a search of events, but for its cursor.
func eventConditions(f LogEventFilter) ([]string, []any, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if !f.Since.IsZero() {
		add("ts >= ?", f.Since)
	}
	if !f.Until.IsZero() {
		add("ts < ?", f.Until)
	}
	if f.Category != "" {
		add("category = ?", f.Category)
	}
	if prefix, ok := strings.CutSuffix(f.Event, "."); ok && prefix != "" {
		add("starts_with(event, ?)", prefix+".")
	} else if f.Event != "" {
		add("event = ?", f.Event)
	}
	if f.Level != "" {
		add("level = ANY(?)", levelsFrom(f.Level))
	}
	if f.IP != "" {
		cond, err := ipCondition("ip", f.IP, &args)
		if err != nil {
			return nil, nil, err
		}
		where = append(where, cond)
	}
	if f.Username != "" {
		add("lower(username) = lower(?)", f.Username)
	}
	if f.RequestID != "" {
		add("request_id = ?", f.RequestID)
	}
	if f.Code != "" {
		add("code = ?", f.Code)
	}
	if f.TargetKind != "" {
		add("target_kind = ?", f.TargetKind)
	}
	if f.TargetID != 0 {
		add("target_id = ?", f.TargetID)
	}
	if f.Text != "" {
		args = append(args, "%"+likeEscape(f.Text)+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(message ILIKE $%d OR target_label ILIKE $%d OR attrs::text ILIKE $%d)", n, n, n))
	}
	return where, args, nil
}

// ListLogEvents returns events newest first, and a cursor for more.
func (s *Store) ListLogEvents(ctx context.Context, f LogEventFilter) ([]LogEvent, string, error) {
	where, args, err := eventConditions(f)
	if err != nil {
		return nil, "", err
	}
	if f.Before != "" {
		t, key, err := parseLogCursor(f.Before)
		if err != nil {
			return nil, "", err
		}
		id, _ := strconv.ParseInt(key, 10, 64)
		args = append(args, t, id)
		where = append(where, fmt.Sprintf("(ts, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	limit := logLimit(f.Limit)
	sql := `SELECT id, ts, level, category, event, request_id, user_id, username, token_id, COALESCE(host(ip), ''),
		target_kind, target_id, target_label, code, message, attrs FROM log_events`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += fmt.Sprintf(" ORDER BY ts DESC, id DESC LIMIT %d", limit+1)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := []LogEvent{}
	for rows.Next() {
		var e LogEvent
		if err := rows.Scan(&e.ID, &e.Time, &e.Level, &e.Category, &e.Event, &e.RequestID, &e.UserID, &e.Username, &e.TokenID, &e.IP,
			&e.TargetKind, &e.TargetID, &e.TargetLabel, &e.Code, &e.Message, &e.Attrs); err != nil {
			return nil, "", err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		last := out[limit-1]
		next = logCursor(last.Time, strconv.FormatInt(last.ID, 10))
	}
	return out, next, nil
}

// likeEscape makes s match itself in a LIKE pattern.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// LogRequestFilter narrows a search of requests.
type LogRequestFilter struct {
	Since, Until time.Time
	IP           string
	Username     string
	Route        string
	Method       string
	// Statuses from MinStatus to MaxStatus, both included.
	MinStatus, MaxStatus int
	Code                 string
	MinDurationMS        int
	RequestID            string
	Agent                *bool
	// Path is looked for in the path.
	Path   string
	Limit  int
	Before string
}

// ListLogRequests returns requests newest first, and a cursor for more.
func (s *Store) ListLogRequests(ctx context.Context, f LogRequestFilter) ([]LogRequest, string, error) {
	where, args, err := requestConditions(f)
	if err != nil {
		return nil, "", err
	}
	if f.Before != "" {
		t, key, err := parseLogCursor(f.Before)
		if err != nil {
			return nil, "", err
		}
		args = append(args, t, key)
		where = append(where, fmt.Sprintf("(ts, request_id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	limit := logLimit(f.Limit)
	sql := `SELECT ` + requestColumns + ` FROM log_requests`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += fmt.Sprintf(" ORDER BY ts DESC, request_id DESC LIMIT %d", limit+1)
	out, err := s.queryRequests(ctx, sql, args...)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		last := out[limit-1]
		next = logCursor(last.Time, last.RequestID)
	}
	return out, next, nil
}

const requestColumns = `ts, request_id, COALESCE(host(ip), ''), forwarded, user_agent, method, route, operation, path, status, code,
	bytes_in, bytes_out, dur_ms, user_id, username, token_id, agent, cached`

func (s *Store) queryRequests(ctx context.Context, sql string, args ...any) ([]LogRequest, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LogRequest{}
	for rows.Next() {
		var r LogRequest
		if err := rows.Scan(&r.Time, &r.RequestID, &r.IP, &r.Forwarded, &r.UserAgent, &r.Method, &r.Route, &r.Operation, &r.Path,
			&r.Status, &r.Code, &r.BytesIn, &r.BytesOut, &r.DurationMS, &r.UserID, &r.Username, &r.TokenID, &r.Agent, &r.Cached); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func requestConditions(f LogRequestFilter) ([]string, []any, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if !f.Since.IsZero() {
		add("ts >= ?", f.Since)
	}
	if !f.Until.IsZero() {
		add("ts < ?", f.Until)
	}
	if f.IP != "" {
		cond, err := ipCondition("ip", f.IP, &args)
		if err != nil {
			return nil, nil, err
		}
		where = append(where, cond)
	}
	if f.Username != "" {
		add("lower(username) = lower(?)", f.Username)
	}
	if f.Route != "" {
		add("route = ?", f.Route)
	}
	if f.Method != "" {
		add("method = ?", strings.ToUpper(f.Method))
	}
	if f.MinStatus > 0 {
		add("status >= ?", f.MinStatus)
	}
	if f.MaxStatus > 0 {
		add("status <= ?", f.MaxStatus)
	}
	if f.Code != "" {
		add("code = ?", f.Code)
	}
	if f.MinDurationMS > 0 {
		add("dur_ms >= ?", f.MinDurationMS)
	}
	if f.RequestID != "" {
		add("request_id = ?", f.RequestID)
	}
	if f.Agent != nil {
		add("agent = ?", *f.Agent)
	}
	if f.Path != "" {
		add("path ILIKE ?", "%"+likeEscape(f.Path)+"%")
	}
	return where, args, nil
}

// RequestLog is one request with the events that happened in it.
type RequestLog struct {
	Request *LogRequest `json:"request" doc:"Absent when the request was not kept one by one, or has been let go."`
	Events  []LogEvent  `json:"events"`
}

func (s *Store) GetRequestLog(ctx context.Context, id string) (*RequestLog, error) {
	reqs, err := s.queryRequests(ctx, `SELECT `+requestColumns+` FROM log_requests WHERE request_id = $1 LIMIT 1`, id)
	if err != nil {
		return nil, err
	}
	events, _, err := s.ListLogEvents(ctx, LogEventFilter{RequestID: id, Limit: 500})
	if err != nil {
		return nil, err
	}
	if len(reqs) == 0 && len(events) == 0 {
		return nil, ErrNotFound
	}
	out := &RequestLog{Events: events}
	if len(reqs) > 0 {
		out.Request = &reqs[0]
	}
	return out, nil
}

// KnownLoginIP reports whether the user signed in from ip before.
func (s *Store) KnownLoginIP(ctx context.Context, userID int64, ip string) (bool, error) {
	addr := inet(ip)
	if addr == nil {
		return false, nil
	}
	var known bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM log_events WHERE user_id = $1 AND event = $2 AND ip = $3::inet)`,
		userID, logx.LoginSucceeded, *addr).Scan(&known)
	return known, err
}
