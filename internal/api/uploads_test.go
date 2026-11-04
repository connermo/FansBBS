package api_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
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

func TestSiteLogo(t *testing.T) {
	s, _ := newSiteWith(t, api.Config{})
	resp, raw := s.admin.send("POST", "/api/v1/uploads", testPNG(t, 42))
	if resp.StatusCode != 201 {
		t.Fatalf("upload: %d %s", resp.StatusCode, raw)
	}
	var uploaded struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &uploaded); err != nil {
		t.Fatal(err)
	}
	s.user.do("PATCH", "/api/v1/site", map[string]any{"logo": uploaded.Path}).want(t, 403, "")
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"logo": "https://example.com/logo.png"}).want(t, 422, "invalid_setting")
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"logo": uploaded.Path}).want(t, 200, "")
	s.admin.do("PUT", "/api/v1/admin/settings/login_required", map[string]any{"value": "true"}).want(t, 200, "")
	if got := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body["logo"]; got != uploaded.Path {
		t.Fatalf("logo = %v", got)
	}
	if resp, _ := s.anon.send("GET", uploaded.Path, nil); resp.StatusCode != 200 {
		t.Fatalf("public logo: %d", resp.StatusCode)
	}
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"logo": ""}).want(t, 200, "")
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"wordmark": uploaded.Path}).want(t, 200, "")
	if resp, _ := s.anon.send("GET", uploaded.Path, nil); resp.StatusCode != 200 {
		t.Fatalf("public wordmark: %d", resp.StatusCode)
	}
	s.admin.do("PATCH", "/api/v1/site", map[string]any{"wordmark": ""}).want(t, 200, "")
	if resp, _ := s.anon.send("GET", uploaded.Path, nil); resp.StatusCode != 401 {
		t.Fatalf("old logo: %d", resp.StatusCode)
	}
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

// Pages show an image through a copy no larger than 1600 on a side, made
// once; one small enough is shown as it is.
func TestPreviews(t *testing.T) {
	srv, _ := newTestServer(t, api.Config{})
	anon := client{t: t, base: srv.URL}
	user := anon.as(register(t, anon, "alice"))
	noise := image.NewRGBA(image.Rect(0, 0, 2000, 1000))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range noise.Pix {
		noise.Pix[i] = byte(r.Uint32())
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, noise, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	resp, raw := user.send("POST", "/api/v1/uploads", photo.Bytes())
	var up map[string]any
	if json.Unmarshal(raw, &up); resp.StatusCode != 201 {
		t.Fatalf("upload: %d %s", resp.StatusCode, raw)
	}
	path := up["path"].(string)

	for i := range 2 {
		resp, body := anon.send("GET", path+"?w=1600", nil)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/jpeg" || len(body) >= photo.Len() {
			t.Fatalf("preview %d: status %d, %s, %d bytes", i, resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
		}
		img, _, err := image.Decode(bytes.NewReader(body))
		if err != nil || img.Bounds().Dx() != 1600 || img.Bounds().Dy() != 800 {
			t.Fatalf("preview %d: %v, %v", i, err, img.Bounds())
		}
		if resp, _ := anon.send("GET", path+"?w=1600", nil, "If-None-Match", resp.Header.Get("ETag")); resp.StatusCode != 304 {
			t.Errorf("conditional preview GET: %d", resp.StatusCode)
		}
	}
	for range 2 {
		resp, body := anon.send("GET", path+"?w=120", nil)
		if resp.StatusCode != 200 || len(body) >= photo.Len() {
			t.Fatalf("list thumbnail: %d, %d bytes", resp.StatusCode, len(body))
		}
		img, _, err := image.Decode(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 120 || img.Bounds().Dy() != 120 {
			t.Fatal(img.Bounds())
		}
		if resp, _ := anon.send("GET", path+"?w=120", nil, "If-None-Match", resp.Header.Get("ETag")); resp.StatusCode != 304 {
			t.Fatal("thumbnail cache validator", resp.StatusCode)
		}
	}
	// Any other width is the original.
	if _, body := anon.send("GET", path+"?w=800", nil); !bytes.Equal(body, photo.Bytes()) {
		t.Error("an unknown width was not the original")
	}
	small := testPNG(t, 10)
	resp, raw = user.send("POST", "/api/v1/uploads", small)
	json.Unmarshal(raw, &up)
	if _, body := anon.send("GET", up["path"].(string)+"?w=1600", nil); !bytes.Equal(body, small) {
		t.Error("a small image was not shown as it is")
	}

	hash := strings.TrimSuffix(strings.TrimPrefix(path, "/media/"), ".jpg")
	if info := anon.do("GET", "/api/v1/media/"+hash, nil).want(t, 200, ""); info.body["size"] != float64(photo.Len()) || info.body["content_type"] != "image/jpeg" {
		t.Errorf("media info = %v", info.body)
	}
	anon.do("GET", "/api/v1/media/"+strings.Repeat("0", 64), nil).want(t, 404, "")
}
