package api

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAudioPreview(t *testing.T) {
	cover := testPNG(t, 10, 10)
	frame := func(key string, data []byte) []byte {
		h := binary.BigEndian.AppendUint32([]byte(key), uint32(len(data)))
		return append(append(h, 0, 0), data...)
	}
	body := bytes.Join([][]byte{
		frame("TIT2", []byte("\x03夏日来信")),
		frame("TPE1", []byte("\x01\xff\xfeA\x00")),
		frame("TALB", []byte("\x03Album")),
		frame("APIC", append([]byte("\x00image/png\x00\x03\x00"), cover...)),
	}, nil)
	tag := append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, byte(len(body) >> 7), byte(len(body) & 127)}, body...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=0-2097151" {
			t.Error("missing range")
		}
		w.WriteHeader(http.StatusPartialContent)
		if r.URL.Path == "/bad.mp3" {
			w.Write(tag[:16])
			return
		}
		w.Write(tag)
	}))
	defer server.Close()
	f := newLinkFetcher(true, "")
	got, err := f.Fetch(t.Context(), server.URL+"/song.MP3?x=1")
	if err != nil || got.Kind != "audio" || got.Title != "夏日来信" || got.Details["artist"] != "A" || got.Details["album"] != "Album" || !bytes.Equal(got.Image, cover) {
		t.Fatalf("audio: %v %v", got, err)
	}
	if _, err := f.Fetch(t.Context(), server.URL+"/bad.mp3"); err == nil {
		t.Fatal("accepted truncated ID3")
	}
	for i := range tag {
		var tags audioTags
		tags.id3(tag[:i])
	}
}

func TestAudioContainers(t *testing.T) {
	var tags audioTags
	comments := []byte("\x00\x00\x00\x00\x01\x00\x00\x00\x07\x00\x00\x00title=A")
	tags.flac(append([]byte{132, 0, 0, byte(len(comments))}, comments...))
	if tags.title != "A" {
		t.Fatal("flac title")
	}
	tags = audioTags{}
	page := append([]byte("OggS"), make([]byte, 22)...)
	page = append(page, 1, byte(8+len(comments)))
	tags.ogg(append(append(page, "OpusTags"...), comments...))
	if tags.title != "A" {
		t.Fatal("opus title")
	}
	tags.wav([]byte("LIST\x0e\x00\x00\x00INFOIART\x02\x00\x00\x00Hi"), false)
	if tags.artist != "Hi" {
		t.Fatal("wave artist")
	}
	tags.mp4([]byte("\x00\x00\x00\x1a\xa9alb\x00\x00\x00\x12data\x00\x00\x00\x01\x00\x00\x00\x00LP"), 0)
	if tags.album != "LP" {
		t.Fatal("mp4 album")
	}
}
