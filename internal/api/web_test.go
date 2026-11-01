package api_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func TestWebHandler(t *testing.T) {
	script := strings.Repeat("console.log('fansbbs');", 100)
	h, err := api.NewWebHandler(fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><title>LinuxFans</title>")},
		"favicon.svg":       {Data: []byte("<svg/>")},
		"assets/index-a.js": {Data: []byte(script)},
		".gitkeep":          {},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// The transport must not undo the compression behind the test's back.
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	get := func(method, path, acceptEncoding string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		if acceptEncoding != "" {
			req.Header.Set("Accept-Encoding", acceptEncoding)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body io.Reader = resp.Body
		if resp.Header.Get("Content-Encoding") == "gzip" {
			if body, err = gzip.NewReader(resp.Body); err != nil {
				t.Fatal(err)
			}
		}
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(data)
	}

	// Paths that belong to the router in the browser all get the page.
	for _, path := range []string{"/", "/f/1", "/f/1/p/2", "/p/2", "/settings/tokens", "/index.html"} {
		resp, body := get("GET", path, "")
		if resp.StatusCode != 200 || !strings.Contains(body, "<title>LinuxFans</title>") {
			t.Errorf("GET %s = %d %q, want the page", path, resp.StatusCode, body)
		}
		csp := resp.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self' https://static.cloudflareinsights.com;") ||
			!strings.Contains(csp, "connect-src 'self' https://cloudflareinsights.com;") ||
			strings.Contains(csp, "'unsafe-eval'") {
			t.Errorf("GET %s: unexpected analytics CSP = %q", path, csp)
		}
		if resp.Header.Get("Cache-Control") != "no-cache" || resp.Header.Get("Content-Security-Policy") == "" {
			t.Errorf("GET %s: page headers = %v", path, resp.Header)
		}
	}

	resp, body := get("GET", "/assets/index-a.js", "gzip, br")
	if resp.StatusCode != 200 || body != script {
		t.Fatalf("asset = %d, %d bytes", resp.StatusCode, len(body))
	}
	if resp.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") ||
		!strings.Contains(resp.Header.Get("Content-Type"), "javascript") {
		t.Errorf("asset headers = %v", resp.Header)
	}
	if resp.ContentLength >= int64(len(script)) {
		t.Errorf("asset was sent as %d bytes, want fewer than %d", resp.ContentLength, len(script))
	}
	if resp, body := get("GET", "/assets/index-a.js", ""); resp.Header.Get("Content-Encoding") != "" || body != script {
		t.Errorf("asset without Accept-Encoding: encoding %q, %d bytes", resp.Header.Get("Content-Encoding"), len(body))
	}
	if resp, body := get("HEAD", "/assets/index-a.js", ""); resp.StatusCode != 200 || body != "" {
		t.Errorf("HEAD asset = %d with %d bytes of body", resp.StatusCode, len(body))
	}

	for path, want := range map[string]int{
		"/assets/missing.js": 404, // not the page: a script tag would choke on HTML
		"/.gitkeep":          404,
		"/api/v1/nope":       404,
	} {
		if resp, body := get("GET", path, ""); resp.StatusCode != want || strings.Contains(body, "<title>") {
			t.Errorf("GET %s = %d %q, want %d", path, resp.StatusCode, body, want)
		}
	}
	if resp, body := get("GET", "/api/v1/nope", ""); !strings.Contains(body, `"code":"not_found"`) ||
		!strings.Contains(resp.Header.Get("Content-Type"), "json") {
		t.Errorf("unknown API path = %q, want the API's error shape", body)
	}
	if resp, _ := get("POST", "/f/1", ""); resp.StatusCode != 405 {
		t.Errorf("POST to a page = %d, want 405", resp.StatusCode)
	}

	if _, err := api.NewWebHandler(fstest.MapFS{".gitkeep": {}}); err == nil {
		t.Error("a build without index.html must be reported")
	}
}
