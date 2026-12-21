package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/blob"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

func uploadFile(t *testing.T, c client, name string, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	resp, raw := c.send("POST", "/api/v1/uploads?filename="+url.QueryEscape(name), data, "Content-Type", "application/octet-stream")
	var body map[string]any
	json.Unmarshal(raw, &body)
	return resp, body
}

// noRedirect fetches without following redirects.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func TestAttachments(t *testing.T) {
	s, _ := newSite(t)
	pdf := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("内容"), 1000)...)

	resp, body := uploadFile(t, s.user, "内核调试 笔记.pdf", pdf)
	if resp.StatusCode != 201 || !strings.HasPrefix(body["markdown"].(string), "[内核调试 笔记.pdf](/media/") ||
		!strings.HasSuffix(body["path"].(string), ".pdf") {
		t.Fatalf("attachment upload: %d %v", resp.StatusCode, body)
	}
	got, err := http.Get(s.anon.base + body["path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(got.Body)
	got.Body.Close()
	if !bytes.Equal(data, pdf) || got.Header.Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(got.Header.Get("Content-Disposition"), "attachment;") || got.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("attachment served as %s, %s, %d bytes", got.Header.Get("Content-Type"), got.Header.Get("Content-Disposition"), len(data))
	}

	// An executable, a web page or a file without a name is refused.
	for _, name := range []string{"setup.exe", "page.html", "", "noext"} {
		if resp, _ := uploadFile(t, s.user, name, []byte("MZ binary")); resp.StatusCode != 415 {
			t.Errorf("%q: status %d, want 415", name, resp.StatusCode)
		}
	}
	// Images keep their limit; files theirs.
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 6<<20)...)
	if resp, _ := uploadFile(t, s.user, "big.png", png); resp.StatusCode != 413 {
		t.Errorf("a 6 MB image: status %d, want 413", resp.StatusCode)
	}
	if resp, _ := uploadFile(t, s.user, "huge.zip", make([]byte, 21<<20)); resp.StatusCode != 413 {
		t.Errorf("a 21 MB file: status %d, want 413", resp.StatusCode)
	}

	// Without object storage there is no sending straight to it.
	s.user.do("POST", "/api/v1/uploads/direct", map[string]any{"filename": "a.zip", "size": 10}).want(t, 501, "no_object_storage")
	if limits := s.anon.do("GET", "/api/v1/site", nil).want(t, 200, "").body["limits"].(map[string]any); limits["direct_upload_bytes"] != float64(0) {
		t.Fatalf("limits = %v", limits)
	}
}

// With object storage, files go there and are served by signed links at
// the same addresses; large ones go straight from the client. Runs when
// TEST_S3_ENDPOINT names an S3 service with TEST_S3_ACCESS_KEY and
// TEST_S3_SECRET_KEY.
func TestObjectStorage(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT not set")
	}
	ctx := context.Background()
	blobs, err := blob.Open(ctx, blob.Config{
		Endpoint: endpoint, Bucket: "fansbbs-test-" + time.Now().Format("150405"), Insecure: true,
		AccessKey: os.Getenv("TEST_S3_ACCESS_KEY"), SecretKey: os.Getenv("TEST_S3_SECRET_KEY"),
	})
	if err != nil {
		t.Fatal(err)
	}
	s, st := newSiteWith(t, api.Config{Blobs: blobs, DirectUploadBytes: 1 << 20})
	follow := func(path string) (*http.Response, []byte) {
		t.Helper()
		first, err := noRedirect.Get(s.anon.base + path)
		if err != nil {
			t.Fatal(err)
		}
		if first.StatusCode == http.StatusOK {
			data, _ := io.ReadAll(first.Body)
			first.Body.Close()
			if first.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || first.Header.Get("ETag") == "" {
				t.Fatalf("image missing immutable caching: %v", first.Header)
			}
			check, _ := http.NewRequest(http.MethodGet, s.anon.base+path, nil)
			check.Header.Set("If-None-Match", first.Header.Get("ETag"))
			cached, err := noRedirect.Do(check)
			if err != nil {
				t.Fatal(err)
			}
			cached.Body.Close()
			if cached.StatusCode != http.StatusNotModified {
				t.Fatalf("conditional image: %d", cached.StatusCode)
			}
			return first, data
		}
		first.Body.Close()
		if first.StatusCode != http.StatusFound {
			t.Fatalf("%s: status %d, want a redirect", path, first.StatusCode)
		}
		resp, err := http.Get(first.Header.Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, data
	}

	// An image through the server goes to the bucket and is served from it.
	img := append([]byte("\x89PNG\r\n\x1a\n"), []byte("像素")...)
	resp, body := uploadFile(t, s.user, "", img)
	if resp.StatusCode != 201 {
		t.Fatalf("image upload: %d %v", resp.StatusCode, body)
	}
	if got, data := follow(body["path"].(string)); !bytes.Equal(data, img) || got.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("image from the bucket: %s, %q", got.Header.Get("Content-Type"), data)
	}

	// A large file straight from the client, then completed.
	file := bytes.Repeat([]byte("日志行\n"), 30000)
	start := s.user.do("POST", "/api/v1/uploads/direct", map[string]any{"filename": "dmesg.log", "size": len(file)}).want(t, 201, "")
	key, path := start.body["key"].(string), start.body["path"].(string)
	s.user.do("POST", "/api/v1/uploads/direct", map[string]any{"filename": "big.log", "size": 2 << 20}).want(t, 413, "")
	s.user.do("POST", "/api/v1/uploads/direct/"+key+"/complete", nil).want(t, 409, "upload_missing")
	if r, _ := http.Get(s.anon.base + path); r.StatusCode != 404 {
		t.Fatalf("an unfinished upload is served: %d", r.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodPut, start.body["upload_url"].(string), bytes.NewReader(file))
	put, err := http.DefaultClient.Do(req)
	if err != nil || put.StatusCode != 200 {
		t.Fatalf("PUT to the bucket: %v %v", put, err)
	}
	put.Body.Close()
	s.mod.do("POST", "/api/v1/uploads/direct/"+key+"/complete", nil).want(t, 404, "")
	done := s.user.do("POST", "/api/v1/uploads/direct/"+key+"/complete", nil).want(t, 200, "")
	if done.body["markdown"] != "[dmesg.log]("+path+")" {
		t.Fatalf("completed: %v", done.body)
	}
	if got, data := follow(path); !bytes.Equal(data, file) || !strings.Contains(got.Header.Get("Content-Disposition"), "dmesg.log") {
		t.Fatalf("file from the bucket: %s, %d bytes", got.Header.Get("Content-Disposition"), len(data))
	}

	// What arrives at another size than announced does not stay.
	short := s.user.do("POST", "/api/v1/uploads/direct", map[string]any{"filename": "short.txt", "size": 100}).want(t, 201, "")
	req, _ = http.NewRequest(http.MethodPut, short.body["upload_url"].(string), strings.NewReader("too short"))
	if put, err := http.DefaultClient.Do(req); err == nil {
		put.Body.Close()
	}
	s.user.do("POST", "/api/v1/uploads/direct/"+short.body["key"].(string)+"/complete", nil).want(t, 422, "upload_size")

	// Direct uploads are checked before publishing and support seeking through the app.
	video := []byte("\x1a\x45\xdf\xa3\x87webm-container")
	media := func() map[string]any {
		return s.user.do("POST", "/api/v1/uploads/direct", map[string]any{"filename": "movie.webm", "size": len(video)}).want(t, 201, "").body
	}
	v := media()
	endpointPath := "/api/v1/uploads/direct/" + v["key"].(string)
	s.mod.do("DELETE", endpointPath, nil).want(t, 404, "")
	s.user.do("DELETE", endpointPath, nil).want(t, 204, "")
	s.user.do("POST", endpointPath+"/complete", nil).want(t, 404, "")
	for _, valid := range []bool{false, true} {
		v = media()
		data := video
		if !valid {
			data = bytes.Repeat([]byte("x"), len(video))
		}
		req, _ := http.NewRequest(http.MethodPut, v["upload_url"].(string), bytes.NewReader(data))
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatal(err, resp)
		}
		resp.Body.Close()
		done := s.user.do("POST", "/api/v1/uploads/direct/"+v["key"].(string)+"/complete", nil)
		if !valid {
			done.want(t, 415, "unsupported_media_type")
			continue
		}
		done.want(t, 200, "")
		checkRange(t, s.anon, v["path"].(string), data)
	}
	// A file kept in the database moves to the bucket and keeps its address.
	old := []byte("GIF89a 旧图片")
	if err := st.SaveUpload(ctx, store.NewUpload{UserID: 1, SHA256: strings.Repeat("a", 64), ContentType: "image/gif", Data: old}); err != nil {
		t.Fatal(err)
	}
	moving, err := st.UploadsInDB(ctx, 10)
	if err != nil || len(moving) != 1 {
		t.Fatalf("files in the database: %d %v", len(moving), err)
	}
	if err := blobs.Put(ctx, moving[0].SHA256, bytes.NewReader(moving[0].Data), int64(len(moving[0].Data)), moving[0].ContentType); err != nil {
		t.Fatal(err)
	}
	if err := st.MovedToS3(ctx, moving[0].SHA256); err != nil {
		t.Fatal(err)
	}
	if _, data := follow("/media/" + strings.Repeat("a", 64) + ".gif"); !bytes.Equal(data, old) {
		t.Fatalf("moved file: %q", data)
	}
	// Private sites must keep images behind authentication and out of shared caches.
	s.admin.do("PUT", "/api/v1/admin/settings/login_required", map[string]any{"value": "true"}).want(t, 200, "")
	s.anon.do("GET", body["path"].(string), nil).want(t, 401, "session_required")
	private, _ := s.user.send("GET", body["path"].(string), nil)
	if private.StatusCode != 200 || private.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("private image: %d %v", private.StatusCode, private.Header)
	}

}

func TestPlayableUploads(t *testing.T) {
	s, _ := newSite(t)
	wav := []byte("RIFF\x1a\x00\x00\x00WAVELIST\x0e\x00\x00\x00INFOINAM\x02\x00\x00\x00Hi")
	if res, _ := uploadFile(t, s.anon, "a.wav", wav); res.StatusCode != 401 {
		t.Fatal(res.StatusCode)
	}
	for _, name := range []string{"fake.mp3", "fake.mp4", "fake.webm", "fake.ogg", "fake.m4a", "fake.wav", "fake.dsf", "fake.dff"} {
		if res, _ := uploadFile(t, s.user, name, []byte("<html>not media</html>")); res.StatusCode != 415 {
			t.Fatal(name, res.StatusCode)
		}
	}
	res, body := uploadFile(t, s.user, "song.WAV", wav)
	if res.StatusCode != 201 || body["content_type"] != "audio/wav" {
		t.Fatal(res.StatusCode, body)
	}
	url := body["path"].(string)

	if info := s.anon.do("GET", "/api/v1/media/"+strings.TrimSuffix(strings.TrimPrefix(url, "/media/"), ".wav"), nil).want(t, 200, "").body["audio"].(map[string]any); info["title"] != "Hi" {
		t.Fatal(info)
	}
	checkRange(t, s.anon, url, wav)
	s.admin.do("PUT", "/api/v1/admin/settings/audio_upload_mb", map[string]any{"value": "0"}).want(t, 200, "")
	if res, _ := uploadFile(t, s.user, "again.wav", wav); res.StatusCode != 403 {
		t.Fatal(res.StatusCode)
	}
	s.admin.do("PUT", "/api/v1/admin/settings/video_upload_mb", map[string]any{"value": "1"}).want(t, 200, "")
	movie := append([]byte("\x00\x00\x00\x18ftypisom"), make([]byte, 1<<20)...)
	if res, _ := uploadFile(t, s.user, "a.mp4", movie); res.StatusCode != 413 {
		t.Fatal(res.StatusCode)
	}
	s.admin.do("PUT", "/api/v1/admin/settings/media_quota_mb", map[string]any{"value": "1"}).want(t, 200, "")
	if res, body := uploadFile(t, s.user, "a.mp4", movie[:1<<20]); res.StatusCode != 429 || body["code"] != "media_quota" {
		t.Fatal(res.StatusCode, body)
	}
	s.admin.do("PUT", "/api/v1/admin/settings/login_required", map[string]any{"value": "true"}).want(t, 200, "")
	s.anon.do("GET", url, nil).want(t, 401, "session_required")
	checkRange(t, s.user, url, wav)
}

func checkRange(t *testing.T, c client, url string, data []byte) {
	t.Helper()
	res, part := c.send("GET", url, nil, "Range", "bytes=1-6")
	if res.StatusCode != 206 || res.Header.Get("Content-Disposition") != "" || res.Header.Get("Accept-Ranges") != "bytes" || !bytes.Equal(part, data[1:7]) {
		t.Fatalf("range: %d %q", res.StatusCode, part)
	}
}
