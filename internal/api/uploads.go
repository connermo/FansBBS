package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const (
	maxUploadBytes   = 5 << 20
	maxUploadsPerDay = 200
)

// Only raster images are accepted. SVG can carry scripts, and is left out.
var uploadExtensions = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/gif":  "gif",
	"image/webp": "webp",
}

var mediaPath = regexp.MustCompile(`^/media/([0-9a-f]{64})\.(png|jpg|gif|webp)$`)

type uploadInput struct {
	RawBody []byte `contentType:"application/octet-stream"`
}

type uploadOutput struct {
	Body struct {
		Path        string `json:"path" doc:"Site-relative address of the image. Use this in Markdown."`
		URL         string `json:"url" doc:"The same address, absolute when the site's public URL is configured."`
		Markdown    string `json:"markdown" doc:"Markdown that shows the image."`
		ContentType string `json:"content_type"`
		Size        int    `json:"size"`
	}
}

func (s *Server) registerUploads(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "upload-image",
		Method:      http.MethodPost,
		Path:        "/api/v1/uploads",
		Summary:     "Upload an image",
		Description: "Send the file itself as the request body. PNG, JPEG, GIF and WebP are accepted, up to 5 MB; " +
			"the type is read from the content, not from the Content-Type header. " +
			"The response has the path to put in a post or comment as Markdown, or to set as your picture.",
		Tags:          []string{"uploads"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
		MaxBodyBytes:  maxUploadBytes,
		// Uploads from a slow connection take longer than a JSON body.
		BodyReadTimeout: 25 * time.Second,
	}, func(ctx context.Context, in *uploadInput) (*uploadOutput, error) {
		p, err := requireWriter(ctx)
		if err != nil {
			return nil, err
		}
		data := in.RawBody
		if len(data) == 0 {
			return nil, newError(http.StatusUnprocessableEntity, "", "the request body must be the image file")
		}
		contentType := http.DetectContentType(data)
		ext, ok := uploadExtensions[contentType]
		if !ok {
			return nil, newError(http.StatusUnsupportedMediaType, "unsupported_media_type",
				"only PNG, JPEG, GIF and WebP images can be uploaded")
		}
		recent, err := s.store.UploadsSince(ctx, p.User.ID, time.Now().Add(-24*time.Hour))
		if err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		if recent >= maxUploadsPerDay {
			return nil, newError(http.StatusTooManyRequests, "upload_quota", "too many uploads in the last 24 hours")
		}
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		if err := s.store.SaveUpload(ctx, store.NewUpload{
			UserID: p.User.ID, AgentTokenID: p.agentTokenID(), SHA256: hash, ContentType: contentType, Data: data,
		}); err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		out := &uploadOutput{}
		out.Body.Path = "/media/" + hash + "." + ext
		out.Body.URL = s.cfg.PublicURL + out.Body.Path
		out.Body.Markdown = "![](" + out.Body.Path + ")"
		out.Body.ContentType = contentType
		out.Body.Size = len(data)
		return out, nil
	})
}

// serveMedia serves an uploaded image. The address contains the hash of the
// content, so a response never goes stale.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	m := mediaPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		writeError(w, newError(http.StatusNotFound, "", "no such file"))
		return
	}
	etag := `"` + m[1] + `"`
	h := w.Header()
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	upload, err := s.store.GetUpload(r.Context(), m[1])
	if err != nil || uploadExtensions[upload.ContentType] != m[2] {
		h.Del("Cache-Control")
		h.Del("ETag")
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			writeError(w, newError(http.StatusInternalServerError, "", "internal error"))
			return
		}
		writeError(w, newError(http.StatusNotFound, "", "no such file"))
		return
	}
	// The file is user content: it is only ever to be shown as an image.
	h.Set("Content-Type", upload.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(upload.Data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if r.Method != http.MethodHead {
		w.Write(upload.Data)
	}
}

// checkAvatar accepts the path of an uploaded image, or nothing.
func (s *Server) checkAvatar(ctx context.Context, path string) error {
	if path == "" {
		return nil
	}
	m := mediaPath.FindStringSubmatch(path)
	if m == nil {
		return newError(http.StatusUnprocessableEntity, "invalid_avatar", "avatar_url must be the path of an uploaded image")
	}
	contentType, err := s.store.UploadType(ctx, m[1])
	if errors.Is(err, store.ErrNotFound) || (err == nil && uploadExtensions[contentType] != m[2]) {
		return newError(http.StatusUnprocessableEntity, "invalid_avatar", "avatar_url must be the path of an uploaded image")
	}
	if err != nil {
		return storeError(ctx, err, "upload")
	}
	return nil
}
