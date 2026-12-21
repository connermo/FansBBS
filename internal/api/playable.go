package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/blob"
	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const (
	settingAudioMB    = "audio_upload_mb"
	settingVideoMB    = "video_upload_mb"
	settingMediaQuota = "media_quota_mb"
)

var playableTypes = map[string]string{
	"mp3": "audio/mpeg", "flac": "audio/flac", "m4a": "audio/mp4", "ogg": "audio/ogg", "opus": "audio/ogg", "wav": "audio/wav", "aac": "audio/aac",
	"dsf": "audio/x-dsf", "dff": "audio/x-dff",
	"mp4": "video/mp4", "webm": "video/webm",
}

func playable(t string) bool { return strings.HasPrefix(t, "audio/") || strings.HasPrefix(t, "video/") }

// Check container signatures instead of trusting the browser's Content-Type.
func mediaSignature(ext string, b []byte) bool {
	if len(b) < 12 {
		return false
	}
	switch ext {
	case "dsf":
		return len(b) >= 92 && string(b[:4]) == "DSD " && binary.LittleEndian.Uint64(b[4:]) == 28 && string(b[28:32]) == "fmt " && string(b[80:84]) == "data"
	case "dff":
		return len(b) >= 28 && string(b[:4]) == "FRM8" && string(b[12:16]) == "DSD " && binary.BigEndian.Uint64(b[4:]) >= 16
	case "mp3":
		return string(b[:3]) == "ID3" && b[3] >= 2 && b[3] <= 4 || b[0] == 0xff && b[1]&0xe6 == 0xe2
	case "aac":
		return b[0] == 0xff && b[1]&0xf6 == 0xf0 || string(b[:4]) == "ADIF" || string(b[:3]) == "ID3"
	case "flac":
		return string(b[:4]) == "fLaC"
	case "wav":
		return string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE"
	case "ogg", "opus":
		return string(b[:4]) == "OggS" && (bytes.Contains(b[:min(len(b), 512)], []byte("OpusHead")) || ext == "ogg" && bytes.Contains(b[:min(len(b), 512)], []byte("\x01vorbis")))
	case "m4a", "mp4":
		return string(b[4:8]) == "ftyp" && (http.DetectContentType(b) == "video/mp4" || strings.HasPrefix(string(b[8:12]), "M4A") || string(b[8:12]) == "isom")
	case "webm":
		return string(b[:4]) == "\x1a\x45\xdf\xa3" && bytes.Contains(b[:min(len(b), 512)], []byte("webm"))
	}
	return false
}

func (s *Server) mediaLimit(ctx context.Context, key string) int64 {
	return min(int64(s.settingInt(ctx, key))<<20, max(int64(maxAttachmentBytes), s.directBytes()))
}

func (s *Server) checkMedia(ctx context.Context, typ string, size int64) error {
	key := settingAudioMB
	if strings.HasPrefix(typ, "video/") {
		key = settingVideoMB
	}
	limit := s.mediaLimit(ctx, key)
	if limit == 0 {
		return newError(403, "media_disabled", "this media type is disabled")
	}
	if size > limit {
		return newError(413, "media_too_large", "media exceeds the site limit")
	}
	return nil
}

func (s *Server) saveMedia(ctx context.Context, u store.NewUpload) error {
	if err := s.checkMedia(ctx, u.ContentType, u.Size); err != nil {
		return err
	}
	quota := int64(s.settingInt(ctx, settingMediaQuota)) << 20
	if s.blobs != nil {
		u.Storage = store.StorageS3
	}
	data := u.Data
	if u.Storage == store.StorageS3 {
		u.Data = nil
	}
	err := s.store.SaveMedia(ctx, u, quota, func() error {
		if u.Storage == store.StorageS3 && !u.Pending {
			return s.blobs.Put(ctx, u.SHA256, bytes.NewReader(data), u.Size, u.ContentType)
		}
		return nil
	})
	if errors.Is(err, store.ErrMediaQuota) {
		return newError(429, "media_quota", "media storage quota exceeded")
	}
	if err != nil {
		return storeError(ctx, err, "upload")
	}
	if !u.Pending {
		s.saveAudioTags(ctx, u.ContentType, u.SHA256, u.Filename, data, readAudioTail(data, nil))
	}
	return nil
}

func (s *Server) saveAudioTags(ctx context.Context, typ, key, filename string, data, tail []byte) {
	if !strings.HasPrefix(typ, "audio/") {
		return
	}
	got, err := audioMetadata(data, tail)
	if err != nil {
		return
	}
	link := "/media/" + key + strings.ToLower(path.Ext(filename))
	if claimed, _ := s.store.ClaimLinkPreview(ctx, link, linkFetchLease); claimed {
		_ = s.store.SaveLinkPreview(ctx, link, got.FetchedLink, time.Now().AddDate(10, 0, 0))
	}
}

func (s *Server) servePlayable(w http.ResponseWriter, r *http.Request, u *store.Upload) {
	var stream io.ReadSeeker = bytes.NewReader(u.Data)
	if u.Storage == store.StorageS3 {
		if s.blobs == nil {
			writeError(w, newError(503, "", "object storage unavailable"))
			return
		}
		obj, err := s.blobs.Open(r.Context(), u.SHA256)
		if err != nil {
			writeError(w, newError(502, "", "could not open media"))
			return
		}
		defer obj.Close()
		stream = obj
	}
	h := w.Header()
	h.Set("ETag", `"`+u.SHA256+`"`)
	h.Set("Content-Type", u.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	if s.privateRequired(r.Context()) {
		h.Set("Cache-Control", "private, no-store")
	}
	http.ServeContent(w, r, u.Filename, time.Time{}, stream)
}

func (s *Server) finishMedia(ctx context.Context, u *store.Upload, userID int64) (*uploadOutput, error) {
	if err := s.checkMedia(ctx, u.ContentType, u.Size); err != nil {
		return nil, err
	}
	key := u.SHA256
	staging := key + ".part"
	size, err := s.blobs.Size(ctx, staging)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, newError(409, "upload_missing", "the file has not arrived")
	}
	if err != nil {
		return nil, storeError(ctx, err, "upload")
	}
	discard := func() {
		s.store.DropUpload(ctx, key)
		s.blobs.Delete(ctx, staging)
	}
	if size != u.Size {
		discard()
		return nil, newError(422, "upload_size", "unexpected file size")
	}
	obj, err := s.blobs.Open(ctx, staging)
	if err != nil {
		return nil, storeError(ctx, err, "upload")
	}
	defer obj.Close()
	stat, err := obj.Stat()
	if err != nil {
		return nil, storeError(ctx, err, "upload")
	}
	if stat.Size != size || stat.ETag == "" {
		return nil, newError(409, "upload_size", "upload changed")
	}
	data, err := io.ReadAll(io.LimitReader(obj, audioPrefix))
	if err != nil {
		return nil, storeError(ctx, err, "upload")
	}
	ext := extOf(u)
	if !mediaSignature(ext, data) {
		discard()
		return nil, newError(415, "unsupported_media_type", "invalid media container")
	}
	tail := readAudioTail(data, func(offset int64) []byte {
		if offset >= size {
			return nil
		}
		b, _ := io.ReadAll(io.NewSectionReader(obj, offset, audioPrefix))
		return b
	})
	if err = s.store.CompleteMedia(ctx, key, userID, func() error { return s.blobs.Promote(ctx, staging, key, stat.ETag) }); err != nil {
		return nil, storeError(ctx, err, "upload")
	}
	s.blobs.Delete(ctx, staging)
	s.saveAudioTags(ctx, u.ContentType, key, u.Filename, data, tail)
	return &uploadOutput{Body: s.uploadBody(key, ext, u.ContentType, u.Filename, false, size)}, nil
}
