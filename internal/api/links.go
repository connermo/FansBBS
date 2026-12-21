package api

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// Pages show a card in place of a link that is on a line of its own in a
// post or reply: what the page it leads to is called, says and shows. The
// server fetches that and keeps it, and pages ask the server, never the
// other site. A link is first fetched when someone signed in asks for it,
// which the one who wrote it does on seeing their post; after that anyone
// is shown what was found.

const (
	settingLinkPreviews = "link_previews"
	// How many links one account may have fetched for the first time in a
	// minute.
	linkPreviewsPerMinute = 30
	// How long a fetch may hold a link before another may try.
	linkFetchLease = 2 * time.Minute
	// How long a request waits for links fetched for it.
	linkFetchWait = 4 * time.Second
)

// linkRetry is how long after failing a link is tried again.
func linkRetry(failures int) time.Duration {
	return min(time.Hour<<min(failures-1, 10), 7*24*time.Hour)
}

type linkPreviewsInput struct {
	URLs []string `query:"url,explode" required:"true" minItems:"1" maxItems:"20" doc:"The links, as written in the post; url=…&url=…"`
}

type linkPreviewItem struct {
	URL    string `json:"url" doc:"The link as asked for."`
	Status string `json:"status" enum:"ok,pending,failed,none" doc:"ok: what was found is here. pending: being fetched; ask again in a few seconds. failed: it could not be fetched. none: never fetched, and only someone signed in has it fetched; or not a link the server fetches."`
	Kind   string `json:"kind,omitempty" doc:"audio, page, github_repo, github_issue, github_pull, bilibili or youtube."`

	SiteName    string         `json:"site_name,omitempty"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description,omitempty"`
	Details     map[string]any `json:"details,omitempty" doc:"By kind. audio: optional artist, album, album_artist, composer, lyricist, genre, date, track, disc, label, isrc, other tags, sample_rate (Hz), channels, bits_per_sample, duration (seconds). github_repo: stars, forks, language, license, archived, topics. github_issue, github_pull: repo, number, state (open, closed, merged, draft), state_reason, author, comments, created_at, labels. bilibili: author, duration in seconds, views. youtube: author."`
	ImageURL    string         `json:"image_url,omitempty" doc:"A small copy of the page's image, served by this site."`
	FetchedAt   *time.Time     `json:"fetched_at,omitempty"`
}

type linkPreviewsOutput struct {
	Body struct {
		Items []linkPreviewItem `json:"items"`
	}
}

func (s *Server) registerLinks(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-link-previews",
		Method:      http.MethodGet,
		Path:        "/api/v1/link-previews",
		Summary:     "What links lead to, for the cards shown in their place",
		Description: "Pages show a card for a link alone on a line of a post. What is known is answered at once; " +
			"a link not known yet, or due to be fetched again, is fetched when someone signed in asks, and waited on for a few seconds.",
		Tags: []string{"posts"},
	}, func(ctx context.Context, in *linkPreviewsInput) (*linkPreviewsOutput, error) {
		out := &linkPreviewsOutput{}
		out.Body.Items = make([]linkPreviewItem, len(in.URLs))
		normal := make([]string, len(in.URLs))
		var valid []string
		on := s.settingBool(ctx, settingLinkPreviews)
		for i, raw := range in.URLs {
			out.Body.Items[i] = linkPreviewItem{URL: raw, Status: "none"}
			if !on {
				continue
			}
			if u, err := s.links.normalize(raw); err == nil {
				normal[i] = u
				valid = append(valid, u)
			}
		}
		if len(valid) == 0 {
			return out, nil
		}
		known, err := s.store.LinkPreviews(ctx, valid)
		if err != nil {
			return nil, storeError(ctx, err, "link")
		}
		if waits := s.fetchLinks(ctx, valid, known); len(waits) > 0 {
			timer := time.NewTimer(linkFetchWait)
		wait:
			for _, done := range waits {
				select {
				case <-done:
				case <-timer.C:
					break wait
				}
			}
			timer.Stop()
			if known, err = s.store.LinkPreviews(ctx, valid); err != nil {
				return nil, storeError(ctx, err, "link")
			}
		}
		for i, u := range normal {
			if p := known[u]; p != nil {
				out.Body.Items[i] = previewItem(in.URLs[i], p)
			}
		}
		return out, nil
	})
}

func previewItem(raw string, p *store.LinkPreview) linkPreviewItem {
	item := linkPreviewItem{URL: raw, Status: p.Status}
	if p.Status != store.LinkOK {
		return item
	}
	item.Kind, item.SiteName, item.Title, item.Description = p.Kind, p.SiteName, p.Title, p.Description
	if len(p.Details) > 0 {
		item.Details = p.Details
	}
	item.FetchedAt = p.FetchedAt
	if p.HasImage && p.FetchedAt != nil {
		item.ImageURL = fmt.Sprintf("/media/links/%d/image.jpg?v=%d", p.ID, p.FetchedAt.Unix())
	}
	return item
}

// fetchLinks starts fetching the links that someone signed in asks for and
// that are not known yet or are due again. It returns what to wait on:
// those that have nothing to show yet.
func (s *Server) fetchLinks(ctx context.Context, links []string, known map[string]*store.LinkPreview) []<-chan struct{} {
	p := currentPrincipal(ctx)
	if p == nil {
		return nil
	}
	var waits []<-chan struct{}
	seen := map[string]bool{}
	now := time.Now()
	for _, link := range links {
		k := known[link]
		if seen[link] || (k != nil && k.RefreshAt.After(now)) {
			continue
		}
		seen[link] = true
		if k == nil {
			if _, _, ok := s.allow(ctx, "link-preview:"+strconv.FormatInt(p.User.ID, 10), linkPreviewsPerMinute); !ok {
				continue
			}
		}
		claimed, err := s.store.ClaimLinkPreview(ctx, link, linkFetchLease)
		if err != nil || !claimed {
			continue
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			// For whoever asks next, even if this request goes away.
			s.fetchLink(context.WithoutCancel(ctx), link)
		}()
		if k == nil || k.Status != store.LinkOK {
			waits = append(waits, done)
		}
	}
	return waits
}

// fetchLink fetches one link and keeps what it found, noting it in the log.
func (s *Server) fetchLink(ctx context.Context, link string) {
	s.links.slots <- struct{}{}
	defer func() { <-s.links.slots }()
	start := time.Now()
	got, err := s.links.Fetch(ctx, link)
	attrs := logx.Attrs{"url": link, "ms": time.Since(start).Milliseconds()}
	if err != nil {
		code := linkErrorCode(err)
		if code == "blocked" {
			logx.Emit(ctx, logx.Event{Name: logx.LinkBlocked, Attrs: attrs})
		}
		logx.Emit(ctx, logx.Event{Name: logx.LinkFetched, Code: code, Message: truncate(err.Error(), 300), Attrs: attrs})
		if err := s.store.FailLinkPreview(ctx, link, truncate(err.Error(), 300), linkRetry); err != nil {
			logx.Emit(ctx, logx.Event{Name: logx.SystemError, Message: "link preview: save failure: " + err.Error()})
		}
		return
	}
	attrs["kind"], attrs["image"] = got.Kind, len(got.Image) > 0
	logx.Emit(ctx, logx.Event{Name: logx.LinkFetched, Code: "ok", Message: got.note, Attrs: attrs})
	if err := s.store.SaveLinkPreview(ctx, link, got.FetchedLink, time.Now().Add(got.refresh)); err != nil {
		logx.Emit(ctx, logx.Event{Name: logx.SystemError, Message: "link preview: save: " + err.Error()})
	}
}

// serveLinkImage serves the small copy of a link's image.
func (s *Server) serveLinkImage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	contentType, data, err := s.store.LinkPreviewImage(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeError(w, newError(http.StatusInternalServerError, "", "internal error"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	// The address changes when the image does.
	h.Set("Cache-Control", "public, max-age=604800")
	if s.settingBool(r.Context(), settingLoginRequired) {
		h.Set("Cache-Control", "private, no-store")
	}
	etag := fmt.Sprintf(`"%x"`, sha256.Sum256(data))
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if r.Method != http.MethodHead {
		w.Write(data)
	}
}
