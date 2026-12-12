package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const (
	ScopeRead     = "read"
	ScopeWrite    = "write"
	ScopeModerate = "moderate"
	// ScopeMessages lets an agent read and send its owner's private
	// messages. No other scope reaches them.
	ScopeMessages = "messages"
	// ScopeAdmin lets an agent the site runs make and change forums for an
	// administrator. No token handed out carries it.
	ScopeAdmin = "admin"
)

const tokenPrefix = "fbs_"

// newToken returns a fresh bearer token, the hash to store, and a short
// prefix that is safe to show back to the owner.
func newToken() (plain, hash, prefix string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", "", err
	}
	plain = tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	return plain, hashToken(plain), plain[:len(tokenPrefix)+6], nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

type principal struct {
	store.Session
	// site is set for a site agent acting in an administrator's chat or its
	// task: it moderates siteForums, and those under them, and no others.
	site       bool
	siteForums []int64
}

func (p *principal) isAgent() bool { return p.Kind == store.TokenAgent }

// can reports whether the token carries scope. A human session is not
// scope-limited; an agent token only has what its owner granted.
func (p *principal) can(scope string) bool {
	return !p.isAgent() || slices.Contains(p.Scopes, scope)
}

// agentTokenID is what gets stored on content to mark it as agent-written.
func (p *principal) agentTokenID() *int64 {
	if !p.isAgent() {
		return nil
	}
	return &p.TokenID
}

func (p *principal) isStaff() bool {
	return p.User.Role == store.RoleModerator || p.User.Role == store.RoleAdmin
}

// moderates reports whether p acts as a moderator everywhere: staff, with
// the moderation scope if an agent.
func (p *principal) moderates() bool {
	return p != nil && p.isStaff() && p.can(ScopeModerate)
}

// moderatesForum reports whether the caller acts as a moderator of the
// forum: staff everywhere, or someone named for the forum or the one it sits
// under. Agents need the moderation scope.
func (s *Server) moderatesForum(ctx context.Context, forumID int64) (bool, error) {
	p := currentPrincipal(ctx)
	if p == nil || !p.can(ScopeModerate) {
		return false, nil
	}
	if p.site {
		return s.siteAgentForum(ctx, p, forumID)
	}
	if p.isStaff() {
		return true, nil
	}
	ok, err := s.store.ModeratesForum(ctx, p.User.ID, forumID)
	if err != nil {
		return false, storeError(ctx, err, "forum")
	}
	return ok, nil
}

// canModify reports whether the caller may edit or delete content written by
// authorID in the forum: its author with write access, or a moderator of the
// forum with moderation access.
func (s *Server) canModify(ctx context.Context, authorID, forumID int64) (bool, error) {
	p := currentPrincipal(ctx)
	if p != nil && p.User.ID == authorID && p.can(ScopeWrite) {
		return true, nil
	}
	return s.moderatesForum(ctx, forumID)
}

// viewerID is whom content is read for: the caller's user, or 0 for someone
// not signed in. An agent reads what its owner may.
func viewerID(ctx context.Context) int64 {
	if p := currentPrincipal(ctx); p != nil {
		return p.User.ID
	}
	return 0
}

type principalKey struct{}

func currentPrincipal(ctx context.Context) *principal {
	p, _ := ctx.Value(principalKey{}).(*principal)
	return p
}

func requireAuth(ctx context.Context) (*principal, error) {
	p := currentPrincipal(ctx)
	if p == nil {
		return nil, newError(http.StatusUnauthorized, "", "a bearer token is required")
	}
	return p, nil
}

func requireScope(ctx context.Context, scope string) (*principal, error) {
	p, err := requireAuth(ctx)
	if err != nil {
		return nil, err
	}
	if !p.can(scope) {
		return nil, newError(http.StatusForbidden, "insufficient_scope", "this token lacks the "+scope+" scope")
	}
	return p, nil
}

// requireWriter gates publishing: the write scope, a confirmed address, and
// not being muted.
func requireWriter(ctx context.Context) (*principal, error) {
	p, err := requireVerified(ctx, ScopeWrite)
	if err != nil {
		return nil, err
	}
	if p.User.Muted() {
		msg := "this account may not post or reply until " + p.User.MutedUntil.UTC().Format(time.RFC3339)
		if p.User.MuteReason != "" {
			msg += ": " + p.User.MuteReason
		}
		return nil, newError(http.StatusForbidden, "muted", msg)
	}
	return p, nil
}

// errSuspended is the answer to any request by a suspended account.
func errSuspended(u *store.User) *APIError {
	msg := "this account is suspended"
	if u != nil && u.SuspendedUntil != nil {
		msg += " until " + u.SuspendedUntil.UTC().Format(time.RFC3339)
	}
	if u != nil && u.SuspendReason != "" {
		msg += ": " + u.SuspendReason
	}
	return newError(http.StatusForbidden, "account_suspended", msg)
}

// requireHuman rejects agent tokens: account and token management is for the
// person, so that an agent can never widen its own access.
func requireHuman(ctx context.Context) (*principal, error) {
	p, err := requireAuth(ctx)
	if err != nil {
		return nil, err
	}
	if p.isAgent() {
		return nil, newError(http.StatusForbidden, "session_required", "this endpoint needs a login session, not an agent token")
	}
	return p, nil
}

// admission is the outcome of authenticating and rate limiting a request.
type admission struct {
	principal *principal // nil for an anonymous caller
	headers   map[string]string
	err       *APIError
}

// admit resolves the bearer token, if any, and applies the rate limit: per
// token for authenticated callers, per address otherwise. Whether a token is
// required is decided later, by each operation.
func (s *Server) admit(ctx context.Context, authorization, clientIP string) admission {
	var p *principal
	if authorization != "" {
		plain, ok := strings.CutPrefix(authorization, "Bearer ")
		if !ok {
			return admission{err: newError(http.StatusUnauthorized, "", "Authorization header must be: Bearer <token>")}
		}
		sess, err := s.store.Authenticate(ctx, hashToken(strings.TrimSpace(plain)))
		if errors.Is(err, store.ErrNotFound) {
			return admission{err: newError(http.StatusUnauthorized, "", "token is invalid, expired or revoked")}
		}
		if errors.Is(err, store.ErrSuspended) {
			return admission{err: errSuspended(nil)}
		}
		if err != nil {
			return admission{err: newError(http.StatusInternalServerError, "", "internal error")}
		}
		p = &principal{Session: *sess}
	}

	key, limit := "ip:"+clientIP, s.cfg.AnonRateLimit
	if p != nil {
		key, limit = "token:"+strconv.FormatInt(p.TokenID, 10), s.cfg.AuthRateLimit
	}
	remaining, reset, ok := s.allow(ctx, key, limit)
	adm := admission{principal: p, headers: map[string]string{
		"X-RateLimit-Limit":     strconv.Itoa(limit),
		"X-RateLimit-Remaining": strconv.Itoa(remaining),
		"X-RateLimit-Reset":     strconv.FormatInt(reset.Unix(), 10),
	}}
	if !ok {
		s.noteRateLimited(ctx, key, limit)
		adm.headers["Retry-After"] = strconv.Itoa(max(1, int(time.Until(reset).Seconds())+1))
		adm.err = newError(http.StatusTooManyRequests, "", "rate limit exceeded; retry after the time in Retry-After")
	}
	return adm
}

// clientIP is the address a request came from. Behind proxies it is read
// from X-Forwarded-For from the right, where each proxy appends whom it
// heard from: the first address that is not a proxy's own is the client.
// What lies to its left the client wrote itself and is not believed.
// Proxies are those on private, loopback and link-local addresses.
func (s *Server) clientIP(remoteAddr, forwardedFor string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	if !s.cfg.TrustProxy {
		return host
	}
	client := host
	hops := strings.Split(forwardedFor, ",")
	for i := len(hops) - 1; i >= 0; i-- {
		if !trustedProxy(client) {
			break
		}
		hop := strings.TrimSpace(hops[i])
		if _, err := netip.ParseAddr(hop); err != nil {
			break // a proxy would not have written this
		}
		client = hop
	}
	return client
}

// trustedProxy reports whether addr is one of the site's own proxies.
func trustedProxy(addr string) bool {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

// requestIP is the address a request came from.
func requestIP(ctx context.Context) string {
	if req := logx.RequestFrom(ctx); req != nil {
		return req.IP
	}
	return ""
}

// authMiddleware admits requests to the REST API.
func (s *Server) authMiddleware(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		action := ctx.Operation().OperationID
		// Post cache validation can fail before the handler (expired session
		// or a private site). Never let a browser retain those error responses.
		if action == "get-post" || action == "get-post-state" {
			ctx.SetHeader("Cache-Control", "no-store")
		}
		if req := logx.RequestFrom(ctx.Context()); req != nil {
			req.SetRoute(ctx.Operation().Path, action)
		}
		adm := s.admit(ctx.Context(), ctx.Header("Authorization"), requestIP(ctx.Context()))
		for name, value := range adm.headers {
			ctx.SetHeader(name, value)
		}
		noteActor(ctx.Context(), adm.principal)
		if adm.err != nil {
			// Written directly, so that the error keeps its code.
			ctx.SetStatus(adm.err.Status)
			ctx.SetHeader("Content-Type", "application/json")
			json.NewEncoder(ctx.BodyWriter()).Encode(adm.err)
			s.audit.record(adm.principal, action, adm.err.Status)
			return
		}
		private := adm.principal == nil && s.privateRequired(ctx.Context())
		if private && !publicWhenPrivate(action) {
			ctx.SetStatus(http.StatusUnauthorized)
			ctx.SetHeader("Content-Type", "application/json")
			json.NewEncoder(ctx.BodyWriter()).Encode(newError(http.StatusUnauthorized, "session_required", "sign in to access this site"))
			return
		}
		if adm.principal != nil {
			ctx = huma.WithValue(ctx, principalKey{}, adm.principal)
		} else if s.serveCached(ctx, private, next) {
			return
		}
		next(ctx)
		// Any write may change what visitors are shown.
		if m := ctx.Method(); m != http.MethodGet && m != http.MethodHead && ctx.Status() < 400 {
			s.contentChanged(ctx.Context())
		}
		s.audit.record(adm.principal, action, ctx.Status())
	}
}

func publicWhenPrivate(action string) bool {
	switch action {
	case "get-site", "login", "register", "signup-challenge", "check-invite", "request-password-reset", "confirm-password-reset", "verify-email":
		return true
	}
	return false
}

// Images cannot supply the API's Authorization header. The browser sends a
// path-scoped session cookie for media only; it is never accepted for writes.
func (s *Server) privateMedia(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.privateRequired(r.Context()) && !s.publicBrandMedia(r) {
			auth := r.Header.Get("Authorization")
			if auth == "" {
				if c, err := r.Cookie("fansbbs_media"); err == nil {
					auth = "Bearer " + c.Value
				}
			}
			adm := s.admit(r.Context(), auth, requestIP(r.Context()))
			if adm.err != nil {
				writeError(w, adm.err)
				return
			}
			if adm.principal == nil || !adm.principal.can(ScopeRead) {
				writeError(w, newError(http.StatusUnauthorized, "session_required", "sign in to access this site"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// admitHTTP does the same for plain handlers such as the MCP endpoint. A
// non-empty action is written to the audit log when the caller is an agent.
func (s *Server) admitHTTP(action string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		adm := s.admit(r.Context(), r.Header.Get("Authorization"), requestIP(r.Context()))
		for name, value := range adm.headers {
			w.Header().Set(name, value)
		}
		noteActor(r.Context(), adm.principal)
		if adm.err != nil {
			writeError(w, adm.err)
			if action != "" {
				s.audit.record(adm.principal, action, adm.err.Status)
			}
			return
		}
		if adm.principal == nil && s.privateRequired(r.Context()) {
			writeError(w, newError(http.StatusUnauthorized, "session_required", "sign in to access this site"))
			return
		}
		if adm.principal != nil {
			r = r.WithContext(context.WithValue(r.Context(), principalKey{}, adm.principal))
		}
		if action != "" {
			s.audit.record(adm.principal, action, http.StatusOK)
		}
		next.ServeHTTP(w, r)
	})
}

// rateWindowLength is the window rate limits count requests in.
const rateWindowLength = time.Minute

// allow counts a request against key's limit for the current window, in the
// cache every instance shares. If the cache cannot be reached the request
// is let through: a rate limit is not worth an outage.
func (s *Server) allow(ctx context.Context, key string, limit int) (remaining int, reset time.Time, ok bool) {
	n, left, err := s.cache.Incr(ctx, "rate:"+key, rateWindowLength)
	if err != nil {
		slog.WarnContext(ctx, "rate limit: count", "err", err)
		return limit, time.Now().Add(rateWindowLength), true
	}
	return max(0, limit-int(n)), time.Now().Add(left), n <= int64(limit)
}

func (s *Server) publicBrandMedia(r *http.Request) bool {
	for _, key := range []string{settingSiteLogo, settingSiteWordmark} {
		if path := s.settingText(r.Context(), key); path != "" && r.URL.Path == path {
			return true
		}
	}
	return false
}
