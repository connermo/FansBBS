package api

import (
	"bytes"
	"encoding/binary"
)

var audioFields = map[string]string{
	"TPE2": "album_artist", "ALBUMARTIST": "album_artist", "ALBUM ARTIST": "album_artist", "aART": "album_artist",
	"TCOM": "composer", "COMPOSER": "composer", "\xa9wrt": "composer", "IMUS": "composer",
	"TEXT": "lyricist", "LYRICIST": "lyricist", "TPE3": "conductor", "CONDUCTOR": "conductor",
	"TPE4": "remixer", "REMIXER": "remixer", "PERFORMER": "performer", "ARRANGER": "arranger",
	"TYER": "date", "TDRC": "date", "DATE": "date", "YEAR": "date", "\xa9day": "date", "ICRD": "date",
	"TCON": "genre", "GENRE": "genre", "\xa9gen": "genre", "IGNR": "genre",
	"TRCK": "track", "TRACKNUMBER": "track", "trkn": "track", "ITRK": "track",
	"TPOS": "disc", "DISCNUMBER": "disc", "disk": "disc",
	"TBPM": "bpm", "BPM": "bpm", "TKEY": "key", "INITIALKEY": "key",
	"TPUB": "label", "LABEL": "label", "PUBLISHER": "label", "TSRC": "isrc", "ISRC": "isrc",
	"TCOP": "copyright", "COPYRIGHT": "copyright", "ICOP": "copyright", "cprt": "copyright",
	"TLAN": "language", "LANGUAGE": "language", "TMOO": "mood", "MOOD": "mood",
	"TIT3": "subtitle", "SUBTITLE": "subtitle", "CATALOGNUMBER": "catalog_number",
}

func (t *audioTags) set(k string, v any) {
	if v == "" {
		return
	}
	if t.extra == nil {
		t.extra = make(map[string]any)
	}
	t.extra[k] = v
}

func (t *audioTags) technical(rate, channels, bits int, samples uint64) {
	if rate > 0 && rate <= 100000000 {
		t.set("sample_rate", rate)
		if samples > 0 && samples/uint64(rate) < 86400 {
			t.set("duration", float64(samples)/float64(rate))
		}
	}
	if channels > 0 && channels <= 64 {
		t.set("channels", channels)
	}
	if bits > 0 && bits <= 64 {
		t.set("bits_per_sample", bits)
	}
}

// Follow at most one offset from a container header. Never scan media payloads
// for magic strings or allocate using a length supplied by the file.
func readAudioTail(data []byte, readAt func(int64) []byte) []byte {
	b := data[:min(len(data), audioPrefix)]
	var off uint64
	switch {
	case mediaSignature("dsf", b):
		off = binary.LittleEndian.Uint64(b[20:])
	case mediaSignature("dff", b):
		for pos := 16; pos+12 <= len(b); {
			n := binary.BigEndian.Uint64(b[pos+4:])
			if n > 1<<40 {
				break
			}
			if string(b[pos:pos+4]) == "DSD " || string(b[pos:pos+4]) == "DST " {
				off = uint64(pos+12) + n + n%2
				break
			}
			if n >= uint64(len(b)-pos-12) {
				break
			}
			pos += 12 + int(n+n%2)
		}
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		for pos := 0; pos+8 <= len(b); {
			n := int(binary.BigEndian.Uint32(b[pos:]))
			if n < 8 {
				break
			}
			if string(b[pos+4:pos+8]) == "mdat" && n > len(b)-pos {
				off = uint64(pos + n)
				break
			}
			if n >= len(b)-pos {
				break
			}
			pos += n
		}
	}
	if off == 0 || off > 1<<40 {
		return nil
	}
	if off < uint64(len(data)) && (readAt == nil || len(data) < audioPrefix || uint64(len(data))-off >= audioPrefix) {
		return data[off:min(uint64(len(data)), off+audioPrefix)]
	}
	if readAt != nil {
		return readAt(int64(off))
	}
	return nil
}

func (t *audioTags) dsf(b []byte) {
	le := binary.LittleEndian
	t.technical(int(le.Uint32(b[56:])), int(le.Uint32(b[52:])), 1, le.Uint64(b[64:]))
}

func (t *audioTags) dff(b []byte, depth int) {
	be := binary.BigEndian
	for len(b) >= 12 {
		key := string(b[:4])
		n := be.Uint64(b[4:])
		b = b[12:]
		if key == "DSD " {
			rate, _ := t.extra["sample_rate"].(int)
			channels, _ := t.extra["channels"].(int)
			if channels > 0 && n < 1<<40 {
				t.technical(rate, channels, 1, n*8/uint64(channels))
			}
			return
		}
		if key == "DST " {
			return
		}
		if n > uint64(len(b)) {
			return
		}
		v := b[:n]
		switch key {
		case "PROP":
			if depth == 0 && bytes.HasPrefix(v, []byte("SND ")) {
				t.dff(v[4:], 1)
			}
		case "DIIN":
			if depth == 0 {
				t.dff(v, 1)
			}
		case "DITI", "DIAR":
			text, _ := field(v, be)
			if key == "DITI" {
				t.text("TITLE", text)
			} else {
				t.text("ARTIST", text)
			}
		case "ID3 ":
			if bytes.HasPrefix(v, []byte("ID3")) {
				t.id3(v)
			}
		case "FS  ":
			if len(v) >= 4 {
				t.technical(int(be.Uint32(v)), 0, 1, 0)
			}
		case "CHNL":
			if len(v) >= 2 {
				t.technical(0, int(be.Uint16(v)), 1, 0)
			}
		}
		b = b[min(uint64(len(b)), n+n%2):]
	}
}

func (t *audioTags) duration(samples uint64, rate uint32) {
	if samples > 0 && rate > 0 && samples/uint64(rate) < 86400 {
		t.set("duration", float64(samples)/float64(rate))
	}
}

// Read only a frame at a known boundary, not sync-like bytes in artwork.
func (t *audioTags) mpeg(b []byte) {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return
	}
	if b[1]&0xf6 == 0xf0 { // ADTS
		rates := [...]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}
		code := (b[2] >> 2) & 15
		if int(code) < len(rates) {
			channels := [...]int{0, 1, 2, 3, 4, 5, 6, 8}
			t.technical(rates[code], channels[(b[2]&1)<<2|b[3]>>6], 0, 0)
		}
		return
	}
	version := b[1] >> 3 & 3
	freq := b[2] >> 2 & 3
	if b[1]&6 != 2 || version == 1 || freq == 3 || b[2]>>4 == 15 {
		return
	}
	rate := [...]int{44100, 48000, 32000}[freq] / [...]int{4, 1, 2, 1}[version]
	channels := 2
	if b[3]>>6 == 3 {
		channels = 1
	}
	t.technical(rate, channels, 0, 0)
}
