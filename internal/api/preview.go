package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"git.cocotask.com/connermo/fansbbs/internal/store"
	"git.cocotask.com/connermo/fansbbs/internal/thumb"
)

// Pages show uploaded images through a smaller copy, at
// /media/<hash>.<ext>?w=1600: no larger than that on a side, made the first
// time it is asked for and kept. An original small enough is shown as it is.
const previewSide = 1600
const listPreviewSide = 120

// previewSlots bounds how many copies are made at once: decoding a large
// photo takes a lot of memory for a moment.
var previewSlots = make(chan struct{}, 2)

// The most read of an original in object storage to make a copy of.
const previewSourceBytes = 64 << 20

// preview returns the copy of an uploaded image to show, or nil to show
// the original.
func (s *Server) preview(ctx context.Context, upload *store.Upload, side int) *store.Preview {
	p, err := s.store.GetPreview(ctx, upload.SHA256, side)
	if err == nil {
		return p
	}
	if !errors.Is(err, store.ErrNotFound) {
		slog.WarnContext(ctx, "preview: look up", "err", err)
		return nil
	}
	made, _, _ := s.counting.Do("preview:"+upload.SHA256+":"+strconv.Itoa(side), func() (any, error) {
		// Made for whoever asks next, even if this request goes away.
		ctx := context.WithoutCancel(ctx)
		data := upload.Data
		if upload.Storage == store.StorageS3 {
			if s.blobs == nil {
				return (*store.Preview)(nil), nil
			}
			if data, err = s.blobs.Get(ctx, upload.SHA256, previewSourceBytes); err != nil {
				slog.WarnContext(ctx, "preview: read original", "err", err)
				return (*store.Preview)(nil), nil
			}
		}
		previewSlots <- struct{}{}
		makePreview := thumb.Make
		if side == listPreviewSide {
			makePreview = thumb.Square
		}
		out, kind, err := makePreview(data, side)
		<-previewSlots
		if err != nil {
			slog.WarnContext(ctx, "preview: make", "sha256", upload.SHA256, "err", err)
			out = nil
		}
		p := &store.Preview{ContentType: kind, Data: out}
		if err := s.store.SavePreview(ctx, upload.SHA256, side, *p); err != nil {
			slog.WarnContext(ctx, "preview: save", "err", err)
		}
		return p, nil
	})
	return made.(*store.Preview)
}

// servePreview answers a request for the smaller copy of an image, and
// reports false when the original is to be served instead.
func (s *Server) servePreview(w http.ResponseWriter, r *http.Request, upload *store.Upload) bool {
	side, _ := strconv.Atoi(r.URL.Query().Get("w"))
	if (side != previewSide && side != listPreviewSide) || upload.Filename != "" || !strings.HasPrefix(upload.ContentType, "image/") {
		return false
	}
	p := s.preview(r.Context(), upload, side)
	if p == nil || p.Data == nil {
		if side == listPreviewSide {
			http.NotFound(w, r)
			return true
		}
		return false
	}
	h := w.Header()
	etag := `"` + upload.SHA256 + "-" + strconv.Itoa(side) + `"`
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	if s.settingBool(r.Context(), settingLoginRequired) {
		h.Set("Cache-Control", "private, no-store")
	}
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	h.Set("Content-Type", p.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(p.Data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if r.Method != http.MethodHead {
		w.Write(p.Data)
	}
	return true
}

type mediaInfoInput struct {
	Hash string `path:"hash" pattern:"^[0-9a-f]{64}$"`
}

type mediaInfoOutput struct {
	Body struct {
		Size        int64            `json:"size" doc:"The original's size in bytes."`
		ContentType string           `json:"content_type"`
		Audio       *linkPreviewItem `json:"audio,omitempty"`
	}
}

func (s *Server) registerMedia(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-media-info",
		Method:      http.MethodGet,
		Path:        "/api/v1/media/{hash}",
		Summary:     "What an uploaded file is, without its content",
		Description: "For an image, /media/<hash>.<ext>?w=" + strconv.Itoa(previewSide) +
			" is a copy no larger than that on a side, which pages show; this tells how large the original is to fetch.",
		Tags: []string{"uploads"},
	}, func(ctx context.Context, in *mediaInfoInput) (*mediaInfoOutput, error) {
		u, err := s.store.UploadInfo(ctx, in.Hash)
		if err != nil {
			return nil, storeError(ctx, err, "file")
		}
		out := &mediaInfoOutput{}
		out.Body.Size, out.Body.ContentType = u.Size, u.ContentType
		if strings.HasPrefix(u.ContentType, "audio/") {
			link := "/media/" + u.SHA256 + "." + extOf(u)
			item := linkPreviewItem{Kind: "audio", Status: "ok", URL: link}
			if cached, err := s.store.LinkPreviews(ctx, []string{link}); err == nil && cached[link] != nil && cached[link].Status == store.LinkOK {
				item = previewItem(link, cached[link])
			}
			if item.Title == "" {
				item.Title = strings.TrimSuffix(u.Filename, path.Ext(u.Filename))
			}
			out.Body.Audio = &item
		}
		return out, nil
	})
}
