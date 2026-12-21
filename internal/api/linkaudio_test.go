package api

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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

func TestDSFRangeTags(t *testing.T) {
	data := make([]byte, audioPrefix+16384)
	copy(data, "DSD ")
	le := binary.LittleEndian
	le.PutUint64(data[4:], 28)
	le.PutUint64(data[20:], uint64(len(data)))
	copy(data[28:], "fmt ")
	le.PutUint32(data[52:], 2)
	le.PutUint32(data[56:], 2822400)
	le.PutUint64(data[64:], 5644800)
	copy(data[80:], "data")
	body := []byte("TCOM\x00\x00\x00\x04\x00\x00\x03AdaTCON\x00\x00\x00\x05\x00\x00\x03Jazz")
	data = append(data, []byte("ID3\x03\x00\x00\x00\x00\x00")...)
	data = append(data, byte(len(body)))
	data = append(data, body...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "" {
			t.Error("expected a range")
		}
		http.ServeContent(w, r, "song.dsf", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	got, err := newLinkFetcher(true, "").Fetch(t.Context(), server.URL+"/song.dsf")
	if err != nil || got.Details["composer"] != "Ada" || got.Details["genre"] != "Jazz" || got.Details["duration"] != float64(2) || got.Details["sample_rate"] != 2822400 {
		t.Fatalf("DSF %v %v", got, err)
	}
	le.PutUint64(data[20:], ^uint64(0))
	if readAudioTail(data, nil) != nil {
		t.Fatal("accepted overflowing metadata offset")
	}
}

func TestDFFTags(t *testing.T) {
	chunk := func(key string, v []byte) []byte {
		b := binary.BigEndian.AppendUint64([]byte(key), uint64(len(v)))
		b = append(b, v...)
		if len(v)%2 != 0 {
			b = append(b, 0)
		}
		return b
	}
	b := append([]byte("DSD "), chunk("DSD ", []byte{1, 2, 3})...)
	b = append(b, chunk("DIIN", chunk("DIAR", []byte("\x00\x00\x00\x03Ada")))...)
	b = chunk("FRM8", b)
	got, err := audioMetadata(b, readAudioTail(b, nil))
	if err != nil || got.Details["artist"] != "Ada" {
		t.Fatalf("DFF %v %v", got, err)
	}
	for i := range b {
		audioMetadata(b[:i], readAudioTail(b[:i], nil))
	}
}
