package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/logx"
)

// Sources of log statistics.
const (
	StatsMinutes  = "minutes"
	StatsEvents   = "events"
	StatsRequests = "requests"
)

// network is the /24 of an IPv4 address and the /64 of an IPv6 one.
const network = `host(network(set_masklen(ip, CASE WHEN family(ip) = 4 THEN 24 ELSE 64 END))) || CASE WHEN family(ip) = 4 THEN '/24' ELSE '/64' END`

// statsKeys are what each source can be grouped by, and how.
var statsKeys = map[string]map[string]string{
	StatsMinutes: {
		"route": "route", "method": "method", "status_class": "status_class::text",
	},
	StatsEvents: {
		"event": "event", "category": "category", "level": "level", "code": "code", "ip": "COALESCE(host(ip), '')",
		"network": "COALESCE(" + network + ", '')", "username": "username", "target": "target_kind || ':' || COALESCE(target_id::text, target_label)", "message": "message",
	},
	StatsRequests: {
		"ip": "COALESCE(host(ip), '')", "network": "COALESCE(" + network + ", '')", "username": "username", "route": "route",
		"method": "method", "status": "status::text", "code": "code", "user_agent": "user_agent", "agent": "agent::text", "operation": "operation",
	},
}

// StatsKeys lists what a source can be grouped by, besides time.
func StatsKeys(source string) []string {
	var out []string
	for k := range statsKeys[source] {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// StatsQuery asks for counts of one source, grouped.
type StatsQuery struct {
	Source string
	// By are the keys to group by; "time" groups by Interval.
	By       []string
	Interval string // minute, hour or day
	Since    time.Time
	Until    time.Time
	// Filters, as for listing.
	Events   LogEventFilter
	Requests LogRequestFilter
	Limit    int
}

// StatRow is one group: its keys and its numbers.
type StatRow struct {
	Keys map[string]string `json:"keys" doc:"The values grouped by; time as RFC 3339. Values from callers (user agents, usernames) are untrusted."`
	// Count is the requests or events in the group.
	Count int64 `json:"count"`
	// For requests:
	ClientErrors int64 `json:"client_errors,omitempty" doc:"Requests answered 4xx."`
	ServerErrors int64 `json:"server_errors,omitempty" doc:"Requests answered 5xx."`
	AvgMS        int64 `json:"avg_ms,omitempty"`
	MaxMS        int64 `json:"max_ms,omitempty"`
	P95MS        int64 `json:"p95_ms,omitempty" doc:"Approximate: the upper bound of the latency bucket the 95th percentile falls in."`
	// For events and requests kept one by one:
	IPs int64 `json:"ips,omitempty" doc:"Distinct addresses in the group."`
}

var ErrBadStats = errors.New("bad statistics query")

func (s *Store) LogStats(ctx context.Context, q StatsQuery) ([]StatRow, error) {
	keys, ok := statsKeys[q.Source]
	if !ok {
		return nil, fmt.Errorf("%w: source must be minutes, events or requests", ErrBadStats)
	}
	interval := q.Interval
	if interval == "" {
		interval = "hour"
	}
	if interval != "minute" && interval != "hour" && interval != "day" {
		return nil, fmt.Errorf("%w: interval must be minute, hour or day", ErrBadStats)
	}
	timeColumn := "ts"
	if q.Source == StatsMinutes {
		timeColumn = "minute"
	}
	var names, exprs []string
	byTime := false
	for _, by := range q.By {
		if slices.Contains(names, by) {
			continue
		}
		var expr string
		if by == "time" {
			byTime = true
			expr = fmt.Sprintf("to_char(date_trunc('%s', %s AT TIME ZONE 'UTC'), 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"')", interval, timeColumn)
		} else if expr, ok = keys[by]; !ok {
			return nil, fmt.Errorf("%w: %s cannot be grouped by %s; it can by time, %s", ErrBadStats, q.Source, by, strings.Join(StatsKeys(q.Source), ", "))
		}
		names = append(names, by)
		exprs = append(exprs, expr)
	}

	var where []string
	var args []any
	var err error
	switch q.Source {
	case StatsEvents:
		f := q.Events
		f.Since, f.Until, f.Before, f.Limit = q.Since, q.Until, "", 0
		where, args, err = eventConditions(f)
	case StatsRequests:
		f := q.Requests
		f.Since, f.Until, f.Before, f.Limit = q.Since, q.Until, "", 0
		where, args, err = requestConditions(f)
	case StatsMinutes:
		add := func(cond string, v any) {
			args = append(args, v)
			where = append(where, fmt.Sprintf(cond, len(args)))
		}
		if !q.Since.IsZero() {
			add("minute >= $%d", q.Since)
		}
		if !q.Until.IsZero() {
			add("minute < $%d", q.Until)
		}
		if q.Requests.Route != "" {
			add("route = $%d", q.Requests.Route)
		}
		if q.Requests.Method != "" {
			add("method = $%d", strings.ToUpper(q.Requests.Method))
		}
	}
	if err != nil {
		return nil, err
	}

	var metrics string
	table := map[string]string{StatsMinutes: "log_minutes", StatsEvents: "log_events", StatsRequests: "log_requests"}[q.Source]
	switch q.Source {
	case StatsMinutes:
		metrics = `COALESCE(sum(count), 0), sum(count) FILTER (WHERE status_class = 4), sum(count) FILTER (WHERE status_class = 5),
			(sum(dur_sum_ms) / greatest(sum(count), 1))::bigint, max(dur_max_ms)::bigint, 0::bigint,
			array_agg(array_to_string(buckets, ','))`
	case StatsEvents:
		metrics = `count(*), 0::bigint, 0::bigint, 0::bigint, 0::bigint, count(DISTINCT ip), NULL::bigint[]`
	case StatsRequests:
		metrics = `count(*), count(*) FILTER (WHERE status BETWEEN 400 AND 499), count(*) FILTER (WHERE status >= 500),
			avg(dur_ms)::bigint, max(dur_ms), count(DISTINCT ip), NULL::bigint[]`
	}
	sql := "SELECT "
	for _, e := range exprs {
		sql += e + ", "
	}
	sql += metrics + " FROM " + table
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	if len(exprs) > 0 {
		groups := make([]string, len(exprs))
		for i := range exprs {
			groups[i] = fmt.Sprint(i + 1)
		}
		sql += " GROUP BY " + strings.Join(groups, ", ")
	}
	count := len(exprs) + 1
	switch {
	case byTime && len(names) == 1:
		sql += " ORDER BY 1"
	case byTime:
		sql += fmt.Sprintf(" ORDER BY %d, %d DESC", slices.Index(names, "time")+1, count)
	default:
		sql += fmt.Sprintf(" ORDER BY %d DESC", count)
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 100
	}
	sql += fmt.Sprintf(" LIMIT %d", min(limit, 2000))

	// Each group's latency buckets come as one text per minute, summed in
	// Go: PostgreSQL has no sum of arrays by position.
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatRow{}
	for rows.Next() {
		values := make([]string, len(exprs))
		dest := make([]any, 0, len(exprs)+7)
		for i := range values {
			dest = append(dest, &values[i])
		}
		var r StatRow
		var client, server, avg, maxMS, ips *int64
		var buckets []string
		var noBuckets []int64
		dest = append(dest, &r.Count, &client, &server, &avg, &maxMS, &ips)
		if q.Source == StatsMinutes {
			dest = append(dest, &buckets)
		} else {
			dest = append(dest, &noBuckets)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		r.Keys = map[string]string{}
		for i, name := range names {
			r.Keys[name] = values[i]
		}
		r.ClientErrors, r.ServerErrors, r.AvgMS, r.MaxMS, r.IPs = deref(client), deref(server), deref(avg), deref(maxMS), deref(ips)
		if q.Source == StatsMinutes {
			r.P95MS = p95(buckets, r.MaxMS)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// p95 finds the bucket the 95th percentile falls in from the bucket counts
// of each minute, each written as comma-separated numbers.
func p95(minutes []string, maxMS int64) int64 {
	sums := make([]int64, len(logx.LatencyBounds)+1)
	var total int64
	for _, m := range minutes {
		for i, n := range strings.Split(m, ",") {
			var v int64
			fmt.Sscan(n, &v)
			if i < len(sums) {
				sums[i] += v
				total += v
			}
		}
	}
	if total == 0 {
		return 0
	}
	seen := int64(0)
	for i, n := range sums {
		seen += n
		if seen*100 >= total*95 {
			if i < len(logx.LatencyBounds) {
				return min(int64(logx.LatencyBounds[i]), maxMS)
			}
			return maxMS
		}
	}
	return maxMS
}
