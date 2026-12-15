package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/blob"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const (
	maxUploadBytes     = 5 << 20  // an image
	maxAttachmentBytes = 20 << 20 // another file, sent through the server
	maxUploadsPerDay   = 200
	// Signed links last long enough to load a page or send a large file.
	mediaLinkTTL  = time.Hour
	directLinkTTL = time.Hour
)

// Raster images are shown in posts. SVG can carry scripts, and is left out.
var uploadExtensions = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/gif":  "gif",
	"image/webp": "webp",
}

// imageTypes are uploadExtensions the other way round.
var imageTypes = map[string]string{"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif", "webp": "image/webp"}

// attachmentExtensions are the other files that may be attached. They are
// only ever downloaded, never shown in the page.
var attachmentExtensions = map[string]bool{
	"pdf": true, "txt": true, "log": true, "md": true, "csv": true, "json": true, "yaml": true, "yml": true, "toml": true,
	"conf": true, "ini": true, "patch": true, "diff": true,
	"zip": true, "gz": true, "tgz": true, "tar": true, "xz": true, "bz2": true, "zst": true, "7z": true,
	"docx": true, "xlsx": true, "pptx": true, "odt": true, "ods": true, "odp": true,
}

var mediaPath = regexp.MustCompile(`^/media/([0-9a-f]{64})\.([a-z0-9]{1,8})$`)

type uploadInput struct {
	Filename string `query:"filename" maxLength:"200" doc:"The file's name. Needed for files other than images, which are downloaded under it."`
	RawBody  []byte `contentType:"application/octet-stream"`
}

// UploadBody says where an uploaded file is and how to put it in a post.
type UploadBody struct {
	Path        string `json:"path" doc:"Site-relative address of the file. Use this in Markdown."`
	URL         string `json:"url" doc:"The same address, absolute when the site's public URL is configured."`
	Markdown    string `json:"markdown" doc:"Markdown that shows the image, or links to the file."`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

type uploadOutput struct {
	Body UploadBody
}

type directUploadInput struct {
	Body struct {
		Filename string `json:"filename" minLength:"1" maxLength:"200"`
		Size     int64  `json:"size" minimum:"1" doc:"Exact size in bytes; the file sent must match it."`
	}
}

type directUploadOutput struct {
	Body struct {
		UploadBody
		Key       string    `json:"key" doc:"Pass to the complete call once the file is sent."`
		UploadURL string    `json:"upload_url" doc:"Resolve against the site's origin if relative, then PUT the raw bytes without forum authorization."`
		ExpiresAt time.Time `json:"expires_at" doc:"When upload_url stops working."`
	}
}

type completeUploadInput struct {
	Key string `path:"key" pattern:"^[0-9a-f]{64}$"`
}

// uploadRejected notes a refused upload and returns why it was.
func uploadRejected(ctx context.Context, filename string, size int64, err error) error {
	e := logx.Event{Name: logx.UploadRejected, Attrs: logx.Attrs{"filename": truncate(filename, 200), "size": size}}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		e.Code, e.Message = apiErr.Code, apiErr.Message
	}
	logx.Emit(ctx, e)
	return err
}

func fileKind(filename string, data []byte) (ext, contentType string, image bool, err error) {
	ext = strings.TrimPrefix(strings.ToLower(path.Ext(filename)), ".")
	if t, ok := playableTypes[ext]; ok {
		if data != nil && !mediaSignature(ext, data) {
			return "", "", false, newError(415, "unsupported_media_type", "invalid media container")
		}
		return ext, t, false, nil
	}
	if data != nil {
		if ext, ok := uploadExtensions[http.DetectContentType(data)]; ok {
			return ext, http.DetectContentType(data), true, nil
		}
	}
	if data == nil {
		if t, ok := imageTypes[ext]; ok {
			return uploadExtensions[t], t, true, nil
		}
	}
	if !attachmentExtensions[ext] {
		return "", "", false, newError(http.StatusUnsupportedMediaType, "unsupported_media_type",
			"unsupported image, audio, video or attachment type")
	}
	return ext, "application/octet-stream", false, nil
}

func (s *Server) uploadBody(hash, ext, contentType, filename string, image bool, size int64) UploadBody {
	b := UploadBody{Path: "/media/" + hash + "." + ext, ContentType: contentType, Size: size}
	b.URL = s.cfg.PublicURL + b.Path
	if playable(contentType) {
		b.Markdown = "[" + b.Path + "](" + b.Path + ")"
	} else if image {
		b.Markdown = "![](" + b.Path + ")"
	} else {
		name := strings.NewReplacer("[", "", "]", "", "\n", " ").Replace(filename)
		b.Markdown = "[" + name + "](" + b.Path + ")"
	}
	return b
}

// uploadQuota refuses a user who has uploaded too much lately.
func (s *Server) uploadQuota(ctx context.Context, userID int64) error {
	recent, err := s.store.UploadsSince(ctx, userID, time.Now().Add(-24*time.Hour))
	if err != nil {
		return storeError(ctx, err, "upload")
	}
	if recent >= maxUploadsPerDay {
		return newError(http.StatusTooManyRequests, "upload_quota", "too many uploads in the last 24 hours")
	}
	return nil
}

func (s *Server) registerUploads(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "cancel-media-upload", Method: http.MethodDelete, Path: "/api/v1/uploads/direct/{key}", Summary: "Cancel a pending audio or video upload", Tags: []string{"uploads"}, Security: bearerAuth, DefaultStatus: 204}, func(ctx context.Context, in *completeUploadInput) (*struct{}, error) {
		p, err := requireWriter(ctx)
		if err != nil {
			return nil, err
		}
		if s.blobs == nil {
			return nil, newError(501, "no_object_storage", "object storage unavailable")
		}
		u, err := s.store.PendingUpload(ctx, in.Key, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		if !playable(u.ContentType) {
			return nil, newError(404, "", "not a pending media upload")
		}
		if err = s.store.DropUpload(ctx, in.Key); err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		s.blobs.Delete(ctx, in.Key+".part")
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "upload-image",
		Method:      http.MethodPost,
		Path:        "/api/v1/uploads",
		Summary:     "Upload an image or a file",
		Description: "Send the file itself as the request body. PNG, JPEG, GIF and WebP images, up to 5 MB, are shown in posts; " +
			"the type is read from the content. Other files, up to 20 MB, are attached for download under the name given as filename: " +
			"audio and video for playback, documents, archives, text, logs and patches. Larger files go straight to object storage with POST /api/v1/uploads/direct. " +
			"The response has the Markdown to put in a post or comment.",
		Tags:          []string{"uploads"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
		MaxBodyBytes:  maxAttachmentBytes,
		// Uploads from a slow connection take longer than a JSON body.
		BodyReadTimeout: 60 * time.Second,
	}, func(ctx context.Context, in *uploadInput) (*uploadOutput, error) {
		p, err := requireWriter(ctx)
		if err != nil {
			return nil, err
		}
		data := in.RawBody
		if len(data) == 0 {
			return nil, newError(http.StatusUnprocessableEntity, "", "the request body must be the file")
		}
		ext, contentType, image, err := fileKind(in.Filename, data)
		if err != nil {
			return nil, uploadRejected(ctx, in.Filename, int64(len(data)), err)
		}
		if image && len(data) > maxUploadBytes {
			return nil, uploadRejected(ctx, in.Filename, int64(len(data)), newError(http.StatusRequestEntityTooLarge, "", "images can be at most 5 MB"))
		}
		if err := s.uploadQuota(ctx, p.User.ID); err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		u := store.NewUpload{
			UserID: p.User.ID, AgentTokenID: p.agentTokenID(), SHA256: hash, ContentType: contentType,
			Filename: path.Base(in.Filename), Size: int64(len(data)), Data: data,
		}
		if playable(contentType) {
			if err := s.saveMedia(ctx, u); err != nil {
				return nil, err
			}
			return &uploadOutput{Body: s.uploadBody(hash, ext, contentType, u.Filename, false, u.Size)}, nil
		}
		if image {
			u.Filename = ""
		}
		if s.blobs != nil {
			if err := s.blobs.Put(ctx, hash, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
				slog.ErrorContext(ctx, "upload: object storage", "err", err)
				return nil, newError(http.StatusBadGateway, "", "the file could not be stored; try again")
			}
			u.Data, u.Storage = nil, store.StorageS3
		}
		if err := s.store.SaveUpload(ctx, u); err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		return &uploadOutput{Body: s.uploadBody(hash, ext, contentType, u.Filename, image, u.Size)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "start-direct-upload",
		Method:      http.MethodPost,
		Path:        "/api/v1/uploads/direct",
		Summary:     "Send a large file straight to object storage",
		Description: "For sites with object storage. Returns a link to PUT the file to and the Markdown it will have; " +
			"then call POST /api/v1/uploads/direct/{key}/complete. The file is not served until completed.",
		Tags:          []string{"uploads"},
		Security:      bearerAuth,
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *directUploadInput) (*directUploadOutput, error) {
		p, err := requireWriter(ctx)
		if err != nil {
			return nil, err
		}
		if s.blobs == nil {
			return nil, newError(http.StatusNotImplemented, "no_object_storage", "this site keeps files in its database; upload with POST /api/v1/uploads")
		}
		if max := s.cfg.DirectUploadBytes; in.Body.Size > max {
			return nil, uploadRejected(ctx, in.Body.Filename, in.Body.Size,
				newError(http.StatusRequestEntityTooLarge, "", "the file is larger than this site takes: "+strconv.FormatInt(max>>20, 10)+" MB"))
		}
		ext, contentType, image, err := fileKind(in.Body.Filename, nil)
		if err != nil {
			return nil, uploadRejected(ctx, in.Body.Filename, in.Body.Size, err)
		}
		if err := s.uploadQuota(ctx, p.User.ID); err != nil {
			return nil, err
		}
		raw := make([]byte, 32)
		rand.Read(raw)
		key := hex.EncodeToString(raw)
		filename := path.Base(in.Body.Filename)
		if image {
			filename = ""
		}
		u := store.NewUpload{
			UserID: p.User.ID, AgentTokenID: p.agentTokenID(), SHA256: key, ContentType: contentType, Filename: filename,
			Size: in.Body.Size, Storage: store.StorageS3, Pending: true,
		}
		target := key
		if playable(contentType) {
			if err := s.saveMedia(ctx, u); err != nil {
				return nil, err
			}
			target += ".part"
		} else if err := s.store.SaveUpload(ctx, u); err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		link, err := s.blobs.PutURL(ctx, requestOrigin(ctx), target, directLinkTTL)
		if err != nil {
			s.store.DropUpload(ctx, key)
			return nil, storeError(ctx, err, "upload")
		}
		out := &directUploadOutput{}
		out.Body.UploadBody = s.uploadBody(key, ext, contentType, filename, image, in.Body.Size)
		out.Body.Key, out.Body.UploadURL, out.Body.ExpiresAt = key, link, time.Now().Add(directLinkTTL)
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "complete-direct-upload",
		Method:      http.MethodPost,
		Path:        "/api/v1/uploads/direct/{key}/complete",
		Summary:     "Tell the site a file sent straight to object storage has arrived",
		Description: "The file is checked to be there, of the size announced; then it is served at its path.",
		Tags:        []string{"uploads"},
		Security:    bearerAuth,
	}, func(ctx context.Context, in *completeUploadInput) (*uploadOutput, error) {
		p, err := requireWriter(ctx)
		if err != nil {
			return nil, err
		}
		if s.blobs == nil {
			return nil, newError(http.StatusNotImplemented, "no_object_storage", "this site keeps files in its database")
		}
		u, err := s.store.PendingUpload(ctx, in.Key, p.User.ID)
		if err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		if playable(u.ContentType) {
			return s.finishMedia(ctx, u, p.User.ID)
		}
		size, err := s.blobs.Size(ctx, in.Key)
		if errors.Is(err, blob.ErrNotFound) {
			return nil, newError(http.StatusConflict, "upload_missing", "the file has not arrived; PUT it to upload_url first")
		}
		if err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		if size != u.Size {
			// What arrived is not what was announced: it does not stay.
			s.blobs.Delete(ctx, in.Key)
			s.store.DropUpload(ctx, in.Key)
			return nil, newError(http.StatusUnprocessableEntity, "upload_size", "the file sent is not of the size announced; start again")
		}
		if err := s.store.CompleteUpload(ctx, in.Key); err != nil {
			return nil, storeError(ctx, err, "upload")
		}
		ext, contentType, image, _ := fileKind(u.Filename, nil)
		if u.Filename == "" {
			for e, t := range imageTypes {
				if t == u.ContentType && uploadExtensions[t] == e {
					ext, contentType, image = e, t, true
				}
			}
		}
		return &uploadOutput{Body: s.uploadBody(in.Key, ext, contentType, u.Filename, image, size)}, nil
	})
}

// extOf is the extension an upload's address ends in.
func extOf(u *store.Upload) string {
	if ext, ok := uploadExtensions[u.ContentType]; ok && u.Filename == "" {
		return ext
	}
	return strings.TrimPrefix(strings.ToLower(path.Ext(u.Filename)), ".")
}

// disposition is the Content-Disposition of a file downloaded under its
// name.
func disposition(filename string) string {
	return mime.FormatMediaType("attachment", map[string]string{"filename": filename})
}

// serveMedia serves an uploaded file. The address of what is kept here
// contains the hash of the content, so a response never goes stale; what
// is served at this stable address even when its bytes are in object storage.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	m := mediaPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		writeError(w, newError(http.StatusNotFound, "", "no such file"))
		return
	}
	upload, err := s.store.GetUpload(r.Context(), m[1])
	if err != nil || extOf(upload) != m[2] {
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			writeError(w, newError(http.StatusInternalServerError, "", "internal error"))
			return
		}
		writeError(w, newError(http.StatusNotFound, "", "no such file"))
		return
	}
	if playable(upload.ContentType) {
		s.servePlayable(w, r, upload)
		return
	}
	if s.servePreview(w, r, upload) {
		return
	}
	attachment := upload.Filename != ""
	h := w.Header()
	if upload.Storage == store.StorageS3 {
		if s.blobs == nil {
			writeError(w, newError(http.StatusServiceUnavailable, "", "the file is in object storage, which this server is not set up for"))
			return
		}
		if !attachment || s.settingBool(r.Context(), settingLoginRequired) {
			obj, err := s.blobs.Open(r.Context(), upload.SHA256)
			if err != nil {
				writeError(w, newError(http.StatusBadGateway, "", "object storage did not answer"))
				return
			}
			defer obj.Close()
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
			if s.settingBool(r.Context(), settingLoginRequired) {
				h.Set("Cache-Control", "private, no-store")
			}
			etag := `"` + m[1] + `"`
			h.Set("ETag", etag)
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			h.Set("Content-Length", strconv.FormatInt(upload.Size, 10))
			h.Set("Content-Type", upload.ContentType)
			if attachment {
				h.Set("Content-Disposition", disposition(upload.Filename))
			}
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
			if r.Method != http.MethodHead {
				io.Copy(w, obj)
			}
			return
		}
		d := ""
		if attachment {
			d = disposition(upload.Filename)
		}
		link, err := s.blobs.GetURL(r.Context(), requestOrigin(r.Context()), upload.SHA256, upload.ContentType, d, mediaLinkTTL)
		if err != nil {
			writeError(w, newError(http.StatusBadGateway, "", "object storage did not answer"))
			return
		}
		// Shorter than the link, so that a cached redirect still works.
		h.Set("Cache-Control", "private, max-age=1800")
		http.Redirect(w, r, link, http.StatusFound)
		return
	}
	etag := `"` + m[1] + `"`
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	if s.settingBool(r.Context(), settingLoginRequired) {
		h.Set("Cache-Control", "private, no-store")
	}
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	// The file is user content: an image is only ever shown as one, and
	// anything else is downloaded.
	h.Set("Content-Type", upload.ContentType)
	if attachment {
		h.Set("Content-Disposition", disposition(upload.Filename))
	}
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
	if errors.Is(err, store.ErrNotFound) || (err == nil && (!strings.HasPrefix(contentType, "image/") || uploadExtensions[contentType] != m[2])) {
		return newError(http.StatusUnprocessableEntity, "invalid_avatar", "avatar_url must be the path of an uploaded image")
	}
	if err != nil {
		return storeError(ctx, err, "upload")
	}
	return nil
}

// mediaLink is a link to an uploaded file in what someone writes.
var mediaLink = regexp.MustCompile(`/media/([0-9a-f]{64})\.`)

var errNoUploads = newError(http.StatusForbidden, "forum_no_uploads", "you may not attach files of your own in this forum")

// checkUploads says whether the caller may publish body in the forum as
// far as its files go: those they uploaded themselves need the forum to let
// them attach files. Files of others, quoted or linked to, do not count.
func (s *Server) checkUploads(ctx context.Context, forumID int64, body string) error {
	found := mediaLink.FindAllStringSubmatch(body, 200)
	if len(found) == 0 {
		return nil
	}
	access, err := s.forumAccess(ctx, forumID)
	if err != nil || access.Upload {
		return err
	}
	hashes := make([]string, len(found))
	for i, m := range found {
		hashes[i] = m[1]
	}
	owns, err := s.store.OwnsAnyUpload(ctx, viewerID(ctx), hashes)
	if err != nil {
		return err
	}
	if owns {
		return errNoUploads
	}
	return nil
}
