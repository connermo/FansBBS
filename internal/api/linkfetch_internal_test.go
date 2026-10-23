package api

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func testPNG(t *testing.T, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, x%h, color.RGBA{200, 30, 30, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLinkNormalize(t *testing.T) {
	strict := newLinkFetcher(false, "")
	for raw, want := range map[string]string{
		"https://Example.com/a?b=1#top":  "https://example.com/a?b=1",
		"http://example.com":             "http://example.com/",
		"https://example.com:443/x":      "https://example.com:443/x",
		"ftp://example.com/":             "",
		"https://user:pw@example.com/":   "",
		"https://example.com:8080/":      "",
		"http://127.0.0.1/":              "",
		"http://[::1]/":                  "",
		"http://169.254.169.254/latest/": "",
		"http://localhost/":              "",
		"http://router.local/":           "",
		"javascript:alert(1)":            "",
		"":                               "",
	} {
		got, err := strict.normalize(raw)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("normalize(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	// A name that resolves to the server's own network is refused when
	// the connection is made.
	if _, err := strict.Fetch(context.Background(), "http://127.0.0.1.nip.io/"); !errors.Is(err, errPrivateAddress) && linkErrorCode(err) != "blocked" {
		// Without a resolver for the name the check is not reached.
		if !strings.Contains(err.Error(), "no such host") && !strings.Contains(err.Error(), "lookup") {
			t.Errorf("fetch of a private name: %v", err)
		}
	}
	if err := strict.checkDial("tcp", "192.168.3.1:80", nil); !errors.Is(err, errPrivateAddress) {
		t.Errorf("dial to a private address: %v", err)
	}
}

func TestLinkFetch(t *testing.T) {
	big := testPNG(t, 1200, 600)
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String(`<html><head><meta charset="gbk"><title>标题备用</title>
<meta property="og:title" content="内核  调度器
详解"><meta name="description" content="讲 CFS 和 EEVDF"><meta property="og:image" content="/cover.png">
</head><body><meta property="og:title" content="正文里的不算"></body></html>`)
	var gh *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/gbk", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(gbk))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/gbk", http.StatusFound) })
	mux.HandleFunc("/plain", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<title>只有标题</title>`))
	})
	mux.HandleFunc("/file.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.Write([]byte("PK"))
	})
	mux.HandleFunc("/cover.png", func(w http.ResponseWriter, r *http.Request) { w.Write(big) })
	mux.HandleFunc("/avatar.png", func(w http.ResponseWriter, r *http.Request) { w.Write(testPNG(t, 96, 96)) })
	mux.HandleFunc("/repos/torvalds/linux", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gh-token" {
			t.Errorf("GitHub call without the token")
		}
		w.Write([]byte(`{"full_name":"torvalds/linux","description":"Linux kernel source tree","stargazers_count":190000,"forks_count":55000,
			"language":"C","license":{"spdx_id":"NOASSERTION"},"topics":[],"owner":{"avatar_url":"` + gh.URL + `/avatar.png"}}`))
	})
	mux.HandleFunc("/repos/torvalds/linux/issues/7", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"title":"Fix the scheduler","body":"**Why**: it was slow","state":"closed","comments":3,"user":{"login":"alice"},
			"labels":[{"name":"bug"}],"pull_request":{"merged_at":"2026-01-02T00:00:00Z"}}`))
	})
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bvid") != "BV1GJ411x7h7" {
			w.Write([]byte(`{"code":-400,"message":"bad"}`))
			return
		}
		w.Write([]byte(`{"code":0,"data":{"title":"官方 MV","desc":"-","pic":"` + gh.URL + `/cover.png","duration":213,"owner":{"name":"索尼音乐"},"stat":{"view":12345}}}`))
	})
	mux.HandleFunc("/oembed", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("url") != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" {
			t.Errorf("oembed url = %q", r.URL.Query().Get("url"))
		}
		w.Write([]byte(`{"title":"Never Gonna Give You Up","author_name":"Rick Astley"}`))
	})
	gh = httptest.NewServer(mux)
	defer gh.Close()

	f := newLinkFetcher(true, "gh-token")
	f.githubAPI, f.bilibiliAPI, f.youtubeOEmbed = gh.URL, gh.URL, gh.URL+"/oembed"
	ctx := context.Background()

	got, err := f.Fetch(ctx, gh.URL+"/moved")
	if err != nil || got.Kind != "page" || got.Title != "内核 调度器 详解" || got.Description != "讲 CFS 和 EEVDF" ||
		!strings.HasPrefix(got.SiteName, "127.0.0.1") || got.refresh != 7*24*time.Hour {
		t.Fatalf("page = %+v, %v", got, err)
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(got.Image)); err != nil || c.Width != linkImageSide {
		t.Fatalf("image %s: %v %v", got.ImageType, c, err)
	}
	if got, err := mustFetch(f, gh.URL+"/plain"); err != nil || got.Title != "只有标题" || got.Image != nil {
		t.Fatalf("plain = %+v, %v", got, err)
	}
	if _, err := mustFetch(f, gh.URL+"/file.zip"); linkErrorCode(err) != "not_a_page" {
		t.Fatalf("zip: %v", err)
	}
	if _, err := mustFetch(f, gh.URL+"/missing"); linkErrorCode(err) != "status_404" {
		t.Fatalf("missing: %v", err)
	}

	// GitHub, Bilibili and YouTube links are read from their APIs, which
	// the fetcher is pointed at here.
	repo, err := fetchVia(f, "https://github.com/torvalds/linux")
	if err != nil || repo.Kind != "github_repo" || repo.Title != "torvalds/linux" || repo.Details["stars"] != 190000 ||
		repo.Details["language"] != "C" || repo.Details["license"] != nil || len(repo.Image) == 0 {
		t.Fatalf("repo = %+v, %v", repo, err)
	}
	pull, err := fetchVia(f, "https://github.com/torvalds/linux/pull/7/files")
	if err != nil || pull.Kind != "github_pull" || pull.Details["state"] != "merged" || pull.Description != "Why: it was slow" ||
		pull.Details["author"] != "alice" {
		t.Fatalf("pull = %+v, %v", pull, err)
	}
	// With the API out of reach, GitHub's page is shown, and the API is
	// tried again soon.
	mux.HandleFunc("/repos/busy/repo", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) })
	mux.HandleFunc("/busy/repo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<meta property="og:title" content="busy/repo on GitHub">`))
	})
	f.githubPage = gh.URL
	busy, err := fetchVia(f, "https://github.com/busy/repo")
	if err != nil || busy.Kind != "page" || busy.refresh != time.Hour || !strings.Contains(busy.note, "status 403") {
		t.Fatalf("busy = %+v, %v", busy, err)
	}
	video, err := fetchVia(f, "https://www.bilibili.com/video/BV1GJ411x7h7/?p=1")
	if err != nil || video.Kind != "bilibili" || video.Title != "官方 MV" || video.Description != "" || video.Details["author"] != "索尼音乐" || len(video.Image) == 0 {
		t.Fatalf("bilibili = %+v, %v", video, err)
	}
	if _, err := fetchVia(f, "https://www.bilibili.com/video/BV1xx411c7mD"); err == nil {
		t.Fatal("a video Bilibili does not know was fetched")
	}
	yt, err := fetchVia(f, "https://youtu.be/dQw4w9WgXcQ?t=42")
	if err != nil || yt.Kind != "youtube" || yt.Details["author"] != "Rick Astley" {
		t.Fatalf("youtube = %+v, %v", yt, err)
	}
}

func mustFetch(f *linkFetcher, link string) (*fetched, error) {
	return f.Fetch(context.Background(), link)
}

// fetchVia fetches a link of one of the known sites, whose APIs the
// fetcher is pointed at.
func fetchVia(f *linkFetcher, link string) (*fetched, error) { return mustFetch(f, link) }
