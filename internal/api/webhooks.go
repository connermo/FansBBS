package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const (
	maxWebhooksPerUser = 20
	webhookWorkers     = 8
	// webhookBatch events are sent per turn; the lease covers a turn in which
	// every one of them runs into the timeout.
	webhookBatch   = 20
	webhookTimeout = 10 * time.Second
	webhookLease   = 5 * time.Minute
	// After this many failures in a row, spread over several hours by the
	// growing delay between attempts, a webhook is switched off.
	webhookMaxFailures = 15
	webhookMaxDelay    = time.Hour
)

var eventTypes = []string{"post.created", "post.updated", "post.deleted", "comment.created", "comment.deleted"}

type createWebhookInput struct {
	Body struct {
		URL     string   `json:"url" format:"uri" maxLength:"2000" doc:"Where events are posted. http or https, reachable from the public internet."`
		Events  []string `json:"events,omitempty" maxItems:"5" enum:"post.created,post.updated,post.deleted,comment.created,comment.deleted" doc:"Event types to deliver. Omit for all."`
		ForumID *int64   `json:"forum_id,omitempty" minimum:"1" doc:"Only events of this forum."`
	}
}

type createdWebhook struct {
	store.Webhook
	Secret string `json:"secret" doc:"Key for checking the signature of deliveries. Shown only now."`
}

type createWebhookOutput struct {
	Body createdWebhook
}

type webhookOutput struct {
	Body store.Webhook
}

type webhookListOutput struct {
	Body struct {
		Items []store.Webhook `json:"items"`
	}
}

type webhookIDInput struct {
	ID int64 `path:"id"`
}

type updateWebhookInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Active bool `json:"active" doc:"false pauses deliveries. true resumes them from the present; events from the pause are not sent."`
	}
}

type testWebhookOutput struct {
	Body struct {
		OK     bool   `json:"ok"`
		Status int    `json:"status" doc:"HTTP status of the response; 0 when there was none."`
		Error  string `json:"error,omitempty"`
	}
}

const webhookDoc = "Each event is sent as a POST with the same JSON as the event stream. " +
	"X-Fansbbs-Event has the event type and X-Fansbbs-Delivery the event ID, which repeats when a delivery is retried. " +
	"X-Fansbbs-Signature is `t=<unix time>,v1=<hex>`, where the hex is HMAC-SHA256 over `<t>.<body>` with the webhook's secret. " +
	"Answer with a 2xx status within 10 seconds. Events arrive in order; a failed one is retried with growing delays, " +
	"and the webhook is switched off after 15 failures in a row."

func (s *Server) registerWebhooks(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-webhook",
		Method:        http.MethodPost,
		Path:          "/api/v1/webhooks",
		Summary:       "Register a webhook",
		Description:   webhookDoc,
		Tags:          []string{"webhooks"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *createWebhookInput) (*createWebhookOutput, error) {
		p, err := requireVerified(ctx, ScopeWrite)
		if err != nil {
			return nil, err
		}
		if err := s.webhooks.checkURL(in.Body.URL); err != nil {
			var e *APIError
			if errors.As(err, &e) && strings.Contains(e.Message, "public internet") {
				logx.Emit(ctx, logx.Event{Name: logx.WebhookBlocked, Code: "private_address", Attrs: logx.Attrs{"url": truncate(in.Body.URL, 300)}})
			}
			return nil, err
		}
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return nil, newError(http.StatusInternalServerError, "", "internal error")
		}
		events := slices.Compact(slices.Sorted(slices.Values(in.Body.Events)))
		hook, err := s.store.CreateWebhook(ctx, store.NewWebhook{
			UserID: p.User.ID, URL: in.Body.URL, Events: events, ForumID: in.Body.ForumID,
			Secret: "whsec_" + base64.RawURLEncoding.EncodeToString(raw),
		}, maxWebhooksPerUser)
		if errors.Is(err, store.ErrTooMany) {
			return nil, newError(http.StatusConflict, "webhook_limit",
				fmt.Sprintf("you already have %d webhooks; delete one first", maxWebhooksPerUser))
		}
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &createWebhookOutput{Body: createdWebhook{Webhook: *hook, Secret: hook.Secret}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-webhooks",
		Method:      http.MethodGet,
		Path:        "/api/v1/webhooks",
		Summary:     "List your webhooks",
		Tags:        []string{"webhooks"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*webhookListOutput, error) {
		p, err := requireAuth(ctx)
		if err != nil {
			return nil, err
		}
		hooks, err := s.store.ListWebhooks(ctx, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "webhook")
		}
		out := &webhookListOutput{}
		out.Body.Items = hooks
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-webhook",
		Method:      http.MethodPatch,
		Path:        "/api/v1/webhooks/{id}",
		Summary:     "Pause or resume a webhook",
		Tags:        []string{"webhooks"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *updateWebhookInput) (*webhookOutput, error) {
		p, err := requireScope(ctx, ScopeWrite)
		if err != nil {
			return nil, err
		}
		hook, err := s.store.SetWebhookActive(ctx, p.User.ID, in.ID, in.Body.Active)
		if err != nil {
			return nil, storeError(ctx, err, "webhook")
		}
		return &webhookOutput{Body: *hook}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-webhook",
		Method:        http.MethodDelete,
		Path:          "/api/v1/webhooks/{id}",
		Summary:       "Delete a webhook",
		Tags:          []string{"webhooks"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *webhookIDInput) (*struct{}, error) {
		p, err := requireScope(ctx, ScopeWrite)
		if err != nil {
			return nil, err
		}
		if err := s.store.DeleteWebhook(ctx, p.User.ID, in.ID); err != nil {
			return nil, storeError(ctx, err, "webhook")
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "test-webhook",
		Method:      http.MethodPost,
		Path:        "/api/v1/webhooks/{id}/test",
		Summary:     "Send a ping event to a webhook now",
		Description: "The ping has type \"ping\" and is signed like any delivery. The result does not count towards the webhook's failures.",
		Tags:        []string{"webhooks"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *webhookIDInput) (*testWebhookOutput, error) {
		p, err := requireScope(ctx, ScopeWrite)
		if err != nil {
			return nil, err
		}
		hook, err := s.store.GetWebhook(ctx, p.User.ID, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "webhook")
		}
		status, err := s.webhooks.send(ctx, hook, store.Event{Type: "ping", CreatedAt: time.Now().UTC()})
		out := &testWebhookOutput{}
		out.Body.Status = status
		out.Body.OK = err == nil
		if err != nil {
			out.Body.Error = err.Error()
		}
		return out, nil
	})
}

// webhookSender delivers events to registered URLs. Any instance may pick a
// webhook up; a lease in the database keeps two from working on the same one.
type webhookSender struct {
	store        *store.Store
	client       *http.Client
	allowPrivate bool
	wake         chan struct{}
	events       chan struct{}
}

func newWebhookSender(ctx context.Context, st *store.Store, allowPrivate bool) *webhookSender {
	d := &webhookSender{store: st, allowPrivate: allowPrivate, wake: make(chan struct{}, 1), events: make(chan struct{}, 1)}
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: d.checkDial}
	d.client = &http.Client{
		Timeout: webhookTimeout,
		Transport: &http.Transport{
			// No proxy: the address check below has to see the real target.
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: webhookTimeout,
			MaxIdleConnsPerHost:   2,
			IdleConnTimeout:       time.Minute,
		},
		// A redirect is an answer, not somewhere else to send the event.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	go d.run(ctx)
	return d
}

var errPrivateAddress = errors.New("the address is not on the public internet")

// Ranges that are neither private nor loopback by the standard library's
// definition, but still not somewhere a webhook should reach.
var reservedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64: wraps an IPv4 address
	netip.MustParsePrefix("2002::/16"),    // 6to4: likewise
}

func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, prefix := range reservedPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// checkDial runs when a connection is about to be made, on the address the
// name resolved to, so that a name cannot be pointed at the server's own
// network after it was registered.
func (d *webhookSender) checkDial(_, address string, _ syscall.RawConn) error {
	if d.allowPrivate {
		return nil
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !publicAddress(ap.Addr()) {
		return errPrivateAddress
	}
	return nil
}

// checkURL rejects what can be told from the URL alone.
func (d *webhookSender) checkURL(raw string) error {
	invalid := func(msg string) error {
		return newError(http.StatusUnprocessableEntity, "invalid_webhook_url", msg)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return invalid("url must be an http or https URL")
	}
	if u.User != nil {
		return invalid("url must not contain a username or password")
	}
	if d.allowPrivate {
		return nil
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !publicAddress(ip) {
		return invalid("url must be reachable from the public internet")
	}
	if u.Hostname() == "localhost" {
		return invalid("url must be reachable from the public internet")
	}
	return nil
}

func (d *webhookSender) run(ctx context.Context) {
	slots := make(chan struct{}, webhookWorkers)
	fallback := time.NewTicker(changeFallback)
	defer fallback.Stop()
	var timer *time.Timer
	var due <-chan time.Time
	var dueAt time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	active := false
	stopTimer := func() {
		if timer != nil {
			timer.Stop()
		}
		due = nil
	}
	arm := func(delay time.Duration) {
		when := time.Now().Add(max(delay, eventSettle+10*time.Millisecond))
		if due != nil && !when.Before(dueAt) {
			return
		}
		stopTimer()
		dueAt = when
		timer = time.NewTimer(time.Until(when))
		due = timer.C
	}
	check := func() {
		free := cap(slots) - len(slots)
		if free == 0 {
			stopTimer()
			return
		}
		if active {
			hooks, err := d.store.ClaimWebhooks(ctx, eventSettle, webhookLease, free)
			if err != nil {
				if ctx.Err() == nil {
					slog.ErrorContext(ctx, "webhooks: claim", "err", err)
				}
				return
			}
			for _, hook := range hooks {
				slots <- struct{}{}
				go func(hook store.Webhook) {
					defer func() { <-slots; signalChange(d.wake) }()
					d.work(ctx, &hook)
				}(hook)
			}
		}
		enabled, next, err := d.store.WebhookSchedule(ctx)
		if err != nil {
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "webhooks: schedule", "err", err)
			}
			return
		}
		active = enabled
		stopTimer()
		if next != nil && len(slots) < cap(slots) {
			arm(time.Until(*next))
		}
	}
	// Read configuration once, then only on notifications or the fallback.
	check()
	for {
		select {
		case <-ctx.Done():
			return
		case <-fallback.C:
			check()
		case <-d.wake:
			check()
		case <-d.events:
			if active {
				arm(eventSettle)
			}
		case <-due:
			due = nil
			check()
		}
	}
}

// work sends a webhook its waiting events, in order, stopping at the first
// that fails.
func (d *webhookSender) work(ctx context.Context, hook *store.Webhook) {
	result := store.WebhookResult{Position: hook.Position}
	events, err := d.store.EventsAfter(ctx, hook.Position, eventSettle, webhookBatch)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("webhooks: read events", "err", err)
		}
		return // the lease runs out and the webhook is picked up again
	}
	// A webhook gets what its owner may read.
	readable, err := d.store.ReadableForums(ctx, hook.UserID)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("webhooks: read access", "err", err)
		}
		return
	}
	for _, e := range events {
		wanted := (hook.ForumID == nil || *hook.ForumID == e.ForumID) && readable[e.ForumID] &&
			(len(hook.Events) == 0 || slices.Contains(hook.Events, e.Type))
		if wanted {
			status, err := d.send(ctx, hook, e)
			if ctx.Err() != nil {
				return
			}
			result.Attempted, result.Status, result.Error = true, status, ""
			if err != nil {
				failures := hook.Failures + 1
				result.Error = err.Error()
				result.RetryAfter = min(webhookMaxDelay, 5*time.Second<<min(failures, 20))
				result.Disable = failures >= webhookMaxFailures
				break
			}
		}
		result.Position = e.ID
	}
	if err := d.store.FinishWebhook(context.WithoutCancel(ctx), hook.ID, result); err != nil {
		slog.Error("webhooks: record result", "err", err)
	}
}

// send posts one event and reports the response status, with an error unless
// it was a 2xx.
func (d *webhookSender) send(ctx context.Context, hook *store.Webhook, e store.Event) (int, error) {
	body, _ := json.Marshal(e)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(hook.Secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("the URL is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "fansbbs-webhook/1")
	req.Header.Set("X-Fansbbs-Event", e.Type)
	req.Header.Set("X-Fansbbs-Delivery", strconv.FormatInt(e.ID, 10))
	req.Header.Set("X-Fansbbs-Signature", "t="+timestamp+",v1="+hex.EncodeToString(mac.Sum(nil)))

	res, err := d.client.Do(req)
	if err != nil {
		// The cause is shown to the webhook's owner; keep it to what they
		// can act on, without the server's own addresses.
		switch {
		case errors.Is(err, errPrivateAddress):
			// The name resolved to a private address only when called.
			logx.Emit(ctx, logx.Event{Name: logx.WebhookBlocked, Code: "resolves_private", System: true,
				Attrs: logx.Attrs{"url": truncate(hook.URL, 300), "owner_id": hook.UserID}}.Target("webhook", hook.ID, ""))
			return 0, errPrivateAddress
		case errors.Is(err, context.DeadlineExceeded):
			return 0, errors.New("no response within 10 seconds")
		default:
			var dns *net.DNSError
			if errors.As(err, &dns) {
				return 0, errors.New("the host name could not be resolved")
			}
			return 0, errors.New("could not connect")
		}
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return res.StatusCode, fmt.Errorf("the endpoint answered %d", res.StatusCode)
	}
	return res.StatusCode, nil
}
