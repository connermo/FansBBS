package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

const audioPrefix = 2 << 20

var audioPath = regexp.MustCompile(`(?i)\.(mp3|m4a|ogg|wav|flac|aac|opus|dsf|dff)$`)

// Read a bounded prefix and at most one metadata range from the same URL.
// An unavailable tail must not discard tags already found in the header.
func (f *linkFetcher) audio(ctx context.Context, link string) (*fetched, error) {
	const limit = audioPrefix
	resp, err := f.get(ctx, link, map[string]string{"Range": "bytes=0-2097151"})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}
	return audioMetadata(data, readAudioTail(data, func(offset int64) []byte {
		r, err := f.get(ctx, link, map[string]string{"Range": fmt.Sprintf("bytes=%d-%d", offset, offset+audioPrefix-1)})
		if err != nil {
			return nil
		}
		defer r.Body.Close()
		if r.StatusCode != 206 || !strings.HasPrefix(r.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)) {
			return nil
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, audioPrefix))
		return b
	}))
}

func audioMetadata(data, tail []byte) (*fetched, error) {
	data = data[:min(len(data), audioPrefix)]
	var tags audioTags
	switch {
	case mediaSignature("dsf", data):
		tags.dsf(data)
		if bytes.HasPrefix(tail, []byte("ID3")) {
			tags.id3(tail)
		}
	case mediaSignature("dff", data):
		tags.dff(data[16:], 0)
		tags.dff(tail, 0)
	case bytes.HasPrefix(data, []byte("ID3")):
		tags.id3(data)
		if len(data) >= 10 && 10+syncSize(data[6:10]) < len(data) {
			tags.mpeg(data[10+syncSize(data[6:10]):])
		}
	case len(data) >= 4 && data[0] == 0xff:
		tags.mpeg(data)
	case bytes.HasPrefix(data, []byte("fLaC")):
		tags.flac(data[4:])
	case bytes.HasPrefix(data, []byte("OggS")):
		tags.ogg(data)
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		tags.mp4(data, 0)
		tags.mp4(tail, 0)
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		tags.wav(data[12:], false)
	}
	got := &fetched{refresh: 24 * time.Hour}
	got.Kind = "audio"
	got.Title = tags.title
	tags.set("artist", tags.artist)
	tags.set("album", tags.album)
	got.Details = tags.extra
	if len(tags.cover) > 0 {
		got.Image, got.ImageType, _ = linkThumbnail(tags.cover)
	}
	if tags.title == "" && len(tags.extra) == 0 && len(got.Image) == 0 {
		return nil, errors.New("no audio tags")
	}
	return got, nil
}

type audioTags struct {
	title, artist, album string
	cover                []byte
	extra                map[string]any
}

func (t *audioTags) text(key string, value []byte) {
	if len(value) > 4096 {
		return
	}
	s := clip(strings.ToValidUTF8(string(bytes.SplitN(value, []byte{0}, 2)[0]), ""), 160)
	if s = strings.TrimSpace(s); s == "" {
		return
	}
	switch key {
	case "TITLE", "TIT2", "\xa9nam", "INAM":
		t.title = s
	case "ARTIST", "TPE1", "\xa9ART", "IART":
		t.artist = s
	case "ALBUM", "TALB", "\xa9alb", "IPRD":
		t.album = s
	default:
		if field := audioFields[key]; field != "" {
			t.set(field, s)
		}
	}
}

func syncSize(b []byte) int {
	return int(b[0])<<21 | int(b[1])<<14 | int(b[2])<<7 | int(b[3])
}

// ID3v2.3 and v2.4. Skip encrypted, compressed and unsynchronised frames.
func (t *audioTags) id3(b []byte) {
	if len(b) < 10 || (b[3] != 3 && b[3] != 4) || b[5]&0xc0 != 0 {
		return
	}
	version := b[3]
	b = b[10:min(len(b), 10+syncSize(b[6:10]))]
	for len(b) >= 10 {
		key := string(b[:4])
		n := int(binary.BigEndian.Uint32(b[4:]))
		if version == 4 {
			n = syncSize(b[4:8])
		}
		if n < 1 || n > len(b)-10 {
			return
		}
		flags := b[9]
		enc, data := b[10], b[11:10+n]
		b = b[10+n:]
		if flags != 0 {
			continue
		}
		switch key {
		default:
			if key != "TIT2" && key != "TALB" && key != "TPE1" && audioFields[key] == "" {
				continue
			}
			if len(data) > 4096 {
				continue
			}
			switch enc {
			case 0:
				data, _ = charmap.ISO8859_1.NewDecoder().Bytes(data)
			case 1:
				data, _ = unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(data)
			case 2:
				data, _ = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder().Bytes(data)
			case 3:
			default:
				continue
			}
			t.text(key, data)
		case "APIC":
			_, rest, ok := bytes.Cut(data, []byte{0})
			if !ok || len(rest) < 2 || (rest[0] != 3 && t.cover != nil) {
				continue
			}
			desc := rest[1:]
			if enc == 1 || enc == 2 {
				for len(desc) >= 2 && (desc[0] != 0 || desc[1] != 0) {
					desc = desc[2:]
				}
				if len(desc) >= 2 {
					t.cover = desc[2:]
				}
			} else if _, img, ok := bytes.Cut(desc, []byte{0}); ok {
				t.cover = img
			}
		}
	}
}

// Read a length-prefixed field without allocating from an untrusted size.
func field(b []byte, order binary.ByteOrder) ([]byte, []byte) {
	if len(b) < 4 {
		return nil, nil
	}
	n := int(order.Uint32(b))
	if n < 0 || n > len(b)-4 {
		return nil, nil
	}
	return b[4 : 4+n], b[4+n:]
}

func (t *audioTags) picture(b []byte) {
	if len(b) < 4 || (binary.BigEndian.Uint32(b) != 3 && t.cover != nil) {
		return
	}
	_, b = field(b[4:], binary.BigEndian) // MIME
	_, b = field(b, binary.BigEndian)     // description
	if len(b) >= 16 {
		t.cover, _ = field(b[16:], binary.BigEndian)
	}
}

func (t *audioTags) comments(b []byte) {
	_, b = field(b, binary.LittleEndian) // vendor
	if len(b) < 4 {
		return
	}
	count := binary.LittleEndian.Uint32(b)
	b = b[4:]
	for ; count > 0 && len(b) >= 4; count-- {
		var item []byte
		item, b = field(b, binary.LittleEndian)
		k, v, ok := bytes.Cut(item, []byte("="))
		if !ok || len(k) > 32 {
			continue
		}
		key := strings.ToUpper(string(k))
		if key == "METADATA_BLOCK_PICTURE" {
			if img, err := base64.StdEncoding.DecodeString(string(v)); err == nil {
				t.picture(img)
			}
		} else {
			t.text(key, v)
		}
	}
}

func (t *audioTags) flac(b []byte) {
	for len(b) >= 4 {
		header := b[0]
		n := int(binary.BigEndian.Uint32(b) & 0xffffff)
		if n > len(b)-4 {
			return
		}
		switch header & 127 {
		case 0:
			if n == 34 {
				v := binary.BigEndian.Uint64(b[14:])
				t.technical(int(v>>44), int(v>>41&7)+1, int(v>>36&31)+1, v&0xfffffffff)
			}
		case 4:
			t.comments(b[4 : 4+n])
		case 6:
			t.picture(b[4 : 4+n])
		}
		if header&128 != 0 {
			return
		}
		b = b[4+n:]
	}
}

func (t *audioTags) ogg(b []byte) {
	var packet []byte
	for len(b) >= 27 && string(b[:4]) == "OggS" {
		n := int(b[26])
		if len(b) < 27+n {
			return
		}
		sizes := b[27 : 27+n]
		b = b[27+n:]
		for _, size := range sizes {
			if len(b) < int(size) {
				return
			}
			packet = append(packet, b[:size]...)
			b = b[size:]
			if size == 255 {
				continue
			}
			if bytes.HasPrefix(packet, []byte("OpusHead")) && len(packet) >= 10 {
				t.technical(48000, int(packet[9]), 0, 0)
			}
			if bytes.HasPrefix(packet, []byte("\x01vorbis")) && len(packet) >= 16 {
				t.technical(int(binary.LittleEndian.Uint32(packet[12:])), int(packet[11]), 0, 0)
			}
			if bytes.HasPrefix(packet, []byte("OpusTags")) {
				t.comments(packet[8:])
				return
			}
			if bytes.HasPrefix(packet, []byte("\x03vorbis")) {
				t.comments(packet[7:])
				return
			}
			packet = packet[:0]
		}
	}
}

func (t *audioTags) mp4(b []byte, depth int) {
	if depth > 5 {
		return
	}
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 {
			return
		}
		key := string(b[4:8])
		data := b[8:min(n, len(b))]
		switch key {
		case "moov", "udta", "ilst":
			t.mp4(data, depth+1)
		case "mvhd":
			if len(data) >= 20 && data[0] == 0 {
				t.duration(uint64(binary.BigEndian.Uint32(data[16:])), binary.BigEndian.Uint32(data[12:]))
			} else if len(data) >= 32 && data[0] == 1 {
				t.duration(binary.BigEndian.Uint64(data[24:]), binary.BigEndian.Uint32(data[20:]))
			}
		case "meta":
			if len(data) >= 4 {
				t.mp4(data[4:], depth+1)
			}
		case "\xa9nam", "\xa9ART", "\xa9alb", "covr", "aART", "\xa9wrt", "\xa9day", "\xa9gen", "cprt", "trkn", "disk", "tmpo":
			if len(data) >= 16 && string(data[4:8]) == "data" {
				size := int(binary.BigEndian.Uint32(data))
				if size >= 16 && size <= len(data) {
					if key == "covr" {
						t.cover = data[16:size]
					} else {
						v := data[16:size]
						switch key {
						case "trkn", "disk":
							if len(v) >= 6 {
								t.set(audioFields[key], fmt.Sprintf("%d/%d", binary.BigEndian.Uint16(v[2:]), binary.BigEndian.Uint16(v[4:])))
							}
						case "tmpo":
							if len(v) >= 2 {
								t.set("bpm", binary.BigEndian.Uint16(v))
							}
						default:
							t.text(key, v)
						}
					}
				}
			}
		}
		if n >= len(b) {
			return
		}
		b = b[n:]
	}
}

func (t *audioTags) wav(b []byte, info bool) {
	var bytesPerSecond uint32
	for len(b) >= 8 {
		key := string(b[:4])
		if !info && key == "data" {
			t.duration(uint64(binary.LittleEndian.Uint32(b[4:])), bytesPerSecond)
		}
		data, rest := field(b[4:], binary.LittleEndian)
		if rest == nil {
			return
		}
		if info {
			t.text(key, data)
		} else if key == "fmt " && len(data) >= 16 {
			bytesPerSecond = binary.LittleEndian.Uint32(data[8:])
			t.technical(int(binary.LittleEndian.Uint32(data[4:])), int(binary.LittleEndian.Uint16(data[2:])), int(binary.LittleEndian.Uint16(data[14:])), 0)
		} else if key == "LIST" && len(data) >= 4 && string(data[:4]) == "INFO" {
			t.wav(data[4:], true)
		} else if (key == "id3 " || key == "ID3 ") && bytes.HasPrefix(data, []byte("ID3")) {
			t.id3(data)
		}
		if len(data)%2 != 0 && len(rest) > 0 {
			rest = rest[1:]
		}
		b = rest
	}
}
