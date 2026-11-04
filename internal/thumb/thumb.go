// Package thumb makes the smaller copies of uploaded images that pages
// show in place of the original.
package thumb

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"

	_ "golang.org/x/image/webp"
	_ "image/gif" // decoded to be told apart, never made smaller

	"golang.org/x/image/draw"
)

// Larger than this many pixels, an image is not decoded at all.
const maxPixels = 60_000_000

// Make returns a copy of an image no larger than maxSide on either side,
// upright, as JPEG, or PNG where it is see-through. It returns nil when the
// original is to be shown as it is: small enough already, a GIF that may
// move, too large to decode, or not an image it reads.
func Make(data []byte, maxSide int) (out []byte, contentType string, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format == "gif" || cfg.Width*cfg.Height > maxPixels || cfg.Width == 0 || cfg.Height == 0 {
		return nil, "", nil
	}
	orientation := 1
	if format == "jpeg" {
		orientation = exifOrientation(data)
	}
	if max(cfg.Width, cfg.Height) <= maxSide {
		return nil, "", nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", nil
	}
	w, h := cfg.Width, cfg.Height
	scale := float64(maxSide) / float64(max(w, h))
	tw, th := max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5))
	small := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.BiLinear.Scale(small, small.Bounds(), src, src.Bounds(), draw.Src, nil)
	upright := orient(small, orientation)

	var buf bytes.Buffer
	if upright.Opaque() {
		err, contentType = jpeg.Encode(&buf, upright, &jpeg.Options{Quality: 82}), "image/jpeg"
	} else {
		err, contentType = png.Encode(&buf, upright), "image/png"
	}
	if err != nil {
		return nil, "", err
	}
	// A copy no smaller than the original is no use.
	if buf.Len() >= len(data) && orientation == 1 {
		return nil, "", nil
	}
	return buf.Bytes(), contentType, nil
}

// orient turns an image the way EXIF orientation o says it is to be seen.
func orient(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ow, oh := w, h
	if o >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := range oh {
		for x := range ow {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], img.Pix[img.PixOffset(sx, sy):][:4])
		}
	}
	return out
}

// exifOrientation reads the orientation a JPEG's EXIF data gives, 1 when
// there is none.
func exifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for at := 2; at+4 <= len(data); {
		if data[at] != 0xFF {
			return 1
		}
		marker := data[at+1]
		// Start of scan: the image data follows, and no more headers.
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		length := int(binary.BigEndian.Uint16(data[at+2:]))
		if length < 2 || at+2+length > len(data) {
			return 1
		}
		segment := data[at+4 : at+2+length]
		if marker == 0xE1 && len(segment) > 6 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		at += 2 + length
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	ifd := int(order.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	entries := int(order.Uint16(t[ifd:]))
	for i := range entries {
		e := ifd + 2 + i*12
		if e+12 > len(t) {
			return 1
		}
		if order.Uint16(t[e:]) == 0x0112 {
			if o := int(order.Uint16(t[e+8:])); o >= 1 && o <= 8 {
				return o
			}
			return 1
		}
	}
	return 1
}

// Square makes a static, centered list thumbnail, including the first frame
// of GIFs. Unlike Make it never asks the caller to serve the original.
func Square(data []byte, side int) ([]byte, string, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels || side <= 0 {
		return nil, "", nil
	}
	src, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", nil
	}
	bounds := src.Bounds()
	size := min(bounds.Dx(), bounds.Dy())
	x, y := bounds.Min.X+(bounds.Dx()-size)/2, bounds.Min.Y+(bounds.Dy()-size)/2
	side = min(side, size)
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.BiLinear.Scale(small, small.Bounds(), src, image.Rect(x, y, x+size, y+size), draw.Src, nil)
	if format == "jpeg" {
		small = orient(small, exifOrientation(data))
	}
	var buf bytes.Buffer
	if small.Opaque() {
		err = jpeg.Encode(&buf, small, &jpeg.Options{Quality: 82})
		return buf.Bytes(), "image/jpeg", err
	}
	err = png.Encode(&buf, small)
	return buf.Bytes(), "image/png", err
}
