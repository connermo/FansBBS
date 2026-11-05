package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func TestLinkPreviews(t *testing.T) {
	asked := 0
	cover := testPNG(t, 10)
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cover.png" {
			w.Header().Set("Content-Type", "image/png")
			w.Write(cover)
			return
		}
		if r.URL.Path == "/gone" {
			http.NotFound(w, r)
			return
		}
		asked++
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><head><meta property="og:title" content="一篇文章"><meta property="og:site_name" content="某博客">
<meta property="og:description" content="讲内核的"><meta property="og:image" content="/cover.png"></head></html>`)
	}))
	defer page.Close()
	s, _ := newSiteWith(t, api.Config{LinkPreviewAllowPrivate: true})

	link := page.URL + "/post#part"
	previews := func(c client, links ...string) []any {
		q := url.Values{"url": links}
		return c.do("GET", "/api/v1/link-previews?"+q.Encode(), nil).want(t, 200, "").items()
	}

	// Nobody signed in has asked for it: nothing is fetched for a visitor.
	if got := previews(s.anon, link)[0].(map[string]any); got["status"] != "none" || asked != 0 {
		t.Fatalf("visitor first = %v", got)
	}
	// Someone signed in has it fetched, and waits for it.
	got := previews(s.user, link, page.URL+"/gone", "javascript:alert(1)")
	first := got[0].(map[string]any)
	if first["status"] != "ok" || first["url"] != link || first["kind"] != "page" || first["title"] != "一篇文章" ||
		first["site_name"] != "某博客" || first["description"] != "讲内核的" {
		t.Fatalf("previews = %v", got)
	}
	if got[1].(map[string]any)["status"] != "failed" || got[2].(map[string]any)["status"] != "none" {
		t.Fatalf("previews = %v", got)
	}
	// Now anyone is shown it, without it being fetched again; the
	// fragment does not make it another link.
	again := previews(s.anon, page.URL+"/post")[0].(map[string]any)
	if again["title"] != "一篇文章" || asked != 1 {
		t.Fatalf("visitor after = %v, fetched %d times", again, asked)
	}

	// The image comes from the site itself.
	image := first["image_url"].(string)
	if !strings.HasPrefix(image, "/media/links/") || !strings.Contains(image, "/image.jpg?v=") {
		t.Fatalf("image_url = %q", image)
	}
	resp, err := http.Get(strings.TrimSuffix(s.anon.base, "/") + image)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("image: %d %v", resp.StatusCode, resp.Header)
	}

	if resp.Header.Get("Cache-Control") != "public, max-age=604800" || resp.Header.Get("ETag") == "" {
		t.Fatalf("link image missing caching headers: %v", resp.Header)
	}
	conditional, _ := http.NewRequest(http.MethodGet, strings.TrimSuffix(s.anon.base, "/")+image, nil)
	conditional.Header.Set("If-None-Match", resp.Header.Get("ETag"))
	cached, err := http.DefaultClient.Do(conditional)
	if err != nil {
		t.Fatal(err)
	}
	cached.Body.Close()
	if cached.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional link image: %d", cached.StatusCode)
	}

	// The fetches are in the log, with who caused them.
	events := s.admin.do("GET", "/api/v1/admin/logs/events?event=system.link_fetched", nil).want(t, 200, "").items()
	codes := map[string]string{}
	for _, e := range events {
		e := e.(map[string]any)
		codes[e["code"].(string)] = e["username"].(string)
	}
	if codes["ok"] != "user" || codes["status_404"] != "user" {
		t.Fatalf("log = %v", events)
	}

	// An administrator can turn the cards off.
	s.admin.do("PUT", "/api/v1/admin/settings/link_previews", map[string]any{"value": "false"}).want(t, 200, "")
	if got := previews(s.user, link)[0].(map[string]any); got["status"] != "none" {
		t.Fatalf("turned off = %v", got)
	}

	s.anon.do("GET", "/api/v1/link-previews", nil).want(t, 422, "")
}
