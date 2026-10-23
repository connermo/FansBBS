package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// logSink stores the log in the database, kept as long as the settings say.
type logSink struct{ s *Server }

func (l logSink) Prepare(ctx context.Context, now time.Time) error {
	return l.s.store.PrepareLogs(ctx, now, store.LogRetention{
		EventDays:   l.s.settingInt(ctx, settingLogEventDays),
		RequestDays: l.s.settingInt(ctx, settingLogRequestDays),
		MinuteDays:  l.s.settingInt(ctx, settingLogMinuteDays),
	})
}

func (l logSink) WriteEvents(ctx context.Context, events []logx.Event) error {
	return l.s.store.WriteLogEvents(ctx, events)
}

func (l logSink) WriteRequests(ctx context.Context, requests []*logx.Request) error {
	return l.s.store.WriteLogRequests(ctx, requests)
}

func (l logSink) AddMinutes(ctx context.Context, minutes []logx.Minute) error {
	return l.s.store.AddLogMinutes(ctx, minutes)
}

// Routes of what is not an API operation. An API operation's route is its
// path pattern, set once the operation is known.
const (
	routeWeb       = "web"
	routeUnmatched = "unmatched"
	routeDocs      = "api-docs"
)

// defaultRoute is the route of a request before an operation claims it.
func defaultRoute(path string) string {
	switch {
	case path == "/mcp" || strings.HasPrefix(path, "/mcp/"):
		return "/mcp"
	case path == "/api/v1/events":
		return path
	case strings.HasPrefix(path, "/media/"):
		return "/media/{name}"
	case path == "/llms.txt" || path == "/healthz":
		return path
	case path == "/openapi.json" || path == "/openapi.yaml" || path == "/docs" || strings.HasPrefix(path, "/schemas/") || strings.HasPrefix(path, "/openapi"):
		return routeDocs
	case strings.HasPrefix(path, "/api/"):
		return routeUnmatched
	}
	return routeWeb
}

// secretParams are query parameters whose values are not logged.
var secretParams = regexp.MustCompile(`(?i)token|secret|password|passwd|code|key|sig|signature|credential|auth`)

// loggedPath is the path and query of u, with secrets in the query masked
// and the whole cut to a length.
func loggedPath(u *url.URL) string {
	p := u.EscapedPath()
	if u.RawQuery != "" {
		q := u.Query()
		for k := range q {
			if secretParams.MatchString(k) {
				q[k] = []string{"***"}
			}
		}
		p += "?" + q.Encode()
	}
	return truncate(p, 1000)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n-- // not inside a UTF-8 sequence
	}
	return s[:n]
}

// probePath matches what only scanners ask a forum for.
var probePath = regexp.MustCompile(`(?i)(^|/)\.(env|git|svn|hg|ds_store|aws|ssh|htaccess|htpasswd|vscode|idea)(/|$|\.)` +
	`|wp-(admin|login|content|includes|config)|xmlrpc\.php|\.(php|asp|aspx|jsp|cgi)(/|$|\?)|phpmyadmin|/cgi-bin/|/actuator` +
	`|/vendor/phpunit|/etc/passwd|\.\./|%2e%2e|/boaform|/hnap1|/solr/|/jenkins|/manager/html|/server-status|/console/|/druid/`)

// logWriter notes what is written: the status, the size, and the start of
// an error response for its code.
type logWriter struct {
	http.ResponseWriter
	status  int
	bytes   int64
	errBody []byte
}

func (w *logWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *logWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.status >= 400 && len(w.errBody) < 512 {
		w.errBody = append(w.errBody, b[:min(len(b), 512-len(w.errBody))]...)
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Flush and Unwrap keep streaming responses, such as the event stream and
// MCP, working through the wrapper.
func (w *logWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *logWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *logWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, errors.New("hijacking is not supported")
}

// errorCode is the code of an error response's body, if it has one.
func errorCode(body []byte) string {
	var e struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &e) != nil && len(body) >= 512 {
		// Cut off: the code comes early in the body.
		if i := strings.Index(string(body), `"code":"`); i >= 0 {
			rest := string(body[i+8:])
			if j := strings.IndexByte(rest, '"'); j >= 0 {
				return truncate(rest[:j], 64)
			}
		}
	}
	return truncate(e.Code, 64)
}

// withLog gives each request an ID, makes the log reach everything that
// serves it, records it when it is done, and turns a crash into a 500.
func (s *Server) withLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		forwarded := r.Header.Get("X-Forwarded-For")
		req := &logx.Request{
			ID: logx.NewID(), Time: start,
			IP: s.clientIP(r.RemoteAddr, forwarded), Forwarded: truncate(forwarded, 300),
			UserAgent: truncate(r.UserAgent(), 300), Method: r.Method,
			Route: defaultRoute(r.URL.Path), Path: loggedPath(r.URL),
		}
		if r.ContentLength > 0 {
			req.BytesIn = r.ContentLength
		}
		w.Header().Set("X-Request-Id", req.ID)
		ctx := logx.WithRequest(logx.WithRecorder(r.Context(), s.logs), req)
		lw := &logWriter{ResponseWriter: w}

		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				logx.Emit(ctx, logx.Event{Name: logx.SystemPanic, Message: fmt.Sprint(v),
					Attrs: logx.Attrs{"panic": fmt.Sprint(v), "stack": truncate(string(debug.Stack()), 8000)}})
				if lw.status == 0 {
					writeError(lw, newError(http.StatusInternalServerError, "", "internal error"))
				}
			}
			req.DurationMS = int(time.Since(start).Milliseconds())
			req.Status = lw.status
			if req.Status == 0 {
				req.Status = http.StatusOK
			}
			req.BytesOut = lw.bytes
			if req.Status >= 400 {
				req.Code = errorCode(lw.errBody)
			}
			if probePath.MatchString(r.URL.Path) || probePath.MatchString(r.URL.RawQuery) {
				s.noteProbe(ctx, req)
			}
			// Pages and files of the web app and media are counted, and
			// kept one by one only when something went wrong.
			quiet := (req.Route == routeWeb || req.Route == "/media/{name}") &&
				req.Status < 400 && (r.Method == http.MethodGet || r.Method == http.MethodHead)
			s.logs.Request(req, !quiet)
		}()
		next.ServeHTTP(lw, r.WithContext(ctx))
	})
}

// noteProbe emits a probe event, a few a minute per address at most: a
// scanner asks for hundreds of paths, which are kept with the requests.
func (s *Server) noteProbe(ctx context.Context, req *logx.Request) {
	n, _, err := s.cache.Incr(ctx, "log-probe:"+req.IP, time.Minute)
	if err != nil || n > 5 {
		return
	}
	logx.Emit(ctx, logx.Event{Name: logx.ScanProbe, Code: fmt.Sprint(req.Status), Attrs: logx.Attrs{"path": req.Path, "method": req.Method}})
}

// noteRateLimited emits a rate limit event once a minute per caller.
func (s *Server) noteRateLimited(ctx context.Context, key string, limit int) {
	n, _, err := s.cache.Incr(ctx, "log-rate:"+key, time.Minute)
	if err != nil || n > 1 {
		return
	}
	kind, _, _ := strings.Cut(key, ":")
	logx.Emit(ctx, logx.Event{Name: logx.RateLimited, Code: kind, Attrs: logx.Attrs{"key": kind, "limit": limit}})
}

// noteActor records on the request who makes it.
func noteActor(ctx context.Context, p *principal) {
	req := logx.RequestFrom(ctx)
	if req == nil || p == nil {
		return
	}
	var token int64
	if p.isAgent() {
		token = p.TokenID
	}
	req.SetActor(p.User.ID, p.User.Username, token, p.isAgent())
}

// maskEmail keeps enough of an address to tell it apart: a…e@example.com.
func maskEmail(s string) string {
	local, domain, ok := strings.Cut(s, "@")
	if !ok {
		return s
	}
	r := []rune(local)
	if len(r) <= 2 {
		return string(r[:1]) + "…@" + domain
	}
	return string(r[0]) + "…" + string(r[len(r)-1]) + "@" + domain
}
