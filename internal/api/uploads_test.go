package api_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"git.cocotask.com/connermo/fansbbs/internal/api"
)

func testPNG(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = shade
	}
	img.Set(0, 0, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUploads(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{PublicURL: "https://bbs.example.com"})
	anon := client{t: t, base: srv.URL}
	user := anon.as(register(t, anon, "alice"))
	picture := testPNG(t, 10)

	upload := func(c client, body []byte) (int, map[string]any) {
		t.Helper()
		// The declared type is not trusted either way.
		resp, raw := c.send("POST", "/api/v1/uploads", body, "Content-Type", "text/plain")
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("upload: status %d, body %q", resp.StatusCode, raw)
		}
		return resp.StatusCode, out
	}

	if status, _ := upload(anon, picture); status != 401 {
		t.Errorf("anonymous upload: status %d", status)
	}
	status, out := upload(user, picture)
	if status != 201 {
		t.Fatalf("upload: status %d, %v", status, out)
	}
	path := out["path"].(string)
	if !strings.HasPrefix(path, "/media/") || !strings.HasSuffix(path, ".png") || out["content_type"] != "image/png" ||
		out["size"] != float64(len(picture)) || out["url"] != "https://bbs.example.com"+path || out["markdown"] != "![]("+path+")" {
		t.Errorf("upload result = %v", out)
	}
	// The same content has the same address.
	if _, again := upload(user, picture); again["path"] != path {
		t.Errorf("second upload of the same file: %v, want %s", again["path"], path)
	}

	resp, body := anon.send("GET", path, nil)
	if resp.StatusCode != 200 || !bytes.Equal(body, picture) || resp.Header.Get("Content-Type") != "image/png" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("GET %s: status %d, %d bytes, headers %v", path, resp.StatusCode, len(body), resp.Header)
	}
	if resp, _ := anon.send("GET", path, nil, "If-None-Match", resp.Header.Get("ETag")); resp.StatusCode != 304 {
		t.Errorf("conditional GET: status %d", resp.StatusCode)
	}
	for _, missing := range []string{
		strings.TrimSuffix(path, ".png") + ".jpg", // right content, wrong type
		"/media/" + strings.Repeat("0", 64) + ".png",
		"/media/nonsense.png",
	} {
		if resp, _ := anon.send("GET", missing, nil); resp.StatusCode != 404 || resp.Header.Get("Cache-Control") != "" {
			t.Errorf("GET %s: status %d, Cache-Control %q", missing, resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
	}

	// What is not an image is refused, whatever it claims to be.
	for name, body := range map[string][]byte{
		"text":   []byte("just some words"),
		"svg":    []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"html":   []byte("<html><body>hi</body></html>"),
		"script": []byte("GIF89a/*<script>*/"),
	} {
		status, out := upload(user, body)
		if name == "script" {
			// Starts like a GIF, so it is stored as one and can only ever be
			// served as image/gif.
			if status != 201 || out["content_type"] != "image/gif" {
				t.Errorf("%s: status %d, %v", name, status, out)
			}
			continue
		}
		if status != 415 || out["code"] != "unsupported_media_type" {
			t.Errorf("%s: status %d, %v", name, status, out)
		}
	}
	if status, out := upload(user, nil); status != 400 {
		t.Errorf("empty upload: status %d, %v", status, out)
	}
	big := append(testPNG(t, 20), make([]byte, 5<<20)...)
	if resp, _ := user.send("POST", "/api/v1/uploads", big); resp.StatusCode != 413 {
		t.Errorf("oversized upload: status %d", resp.StatusCode)
	}

	// An upload can be the user's picture; nothing else can.
	me := user.do("PATCH", "/api/v1/me", map[string]any{"avatar_url": path}).want(t, 200, "")
	if me.body["avatar_url"] != path {
		t.Errorf("avatar_url = %v", me.body["avatar_url"])
	}
	for _, bad := range []string{"https://evil.example/x.png", "/media/" + strings.Repeat("0", 64) + ".png", "javascript:alert(1)"} {
		user.do("PATCH", "/api/v1/me", map[string]any{"avatar_url": bad}).want(t, 422, "invalid_avatar")
	}
	if p := anon.do("GET", "/api/v1/users/alice", nil).want(t, 200, ""); p.body["avatar_url"] != path {
		t.Errorf("profile avatar_url = %v", p.body["avatar_url"])
	}
	// It shows on what the user writes.
	if _, err := user.do("GET", "/api/v1/me", nil).want(t, 200, "").body["user"].(map[string]any)["avatar_url"].(string); !err {
		t.Error("/me has no avatar_url")
	}
	me = user.do("PATCH", "/api/v1/me", map[string]any{"avatar_url": ""}).want(t, 200, "")
	if me.body["avatar_url"] != "" {
		t.Errorf("avatar_url after clearing = %v", me.body["avatar_url"])
	}
}
