package thumb

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

// halves is a w by h image, red on the left and blue on the right.
func halves(w, h int, alpha uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{R: 255, A: alpha}
			if x >= w/2 {
				c = color.NRGBA{B: 255, A: alpha}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withOrientation puts an EXIF segment saying o right after the start.
func withOrientation(data []byte, o byte) []byte {
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, o, 0, 0, 0, 0, 0, 0, 0, 0}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := append([]byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}, payload...)
	return append(append([]byte{0xFF, 0xD8}, segment...), data[2:]...)
}

func decode(t *testing.T, data []byte) image.Image {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestMake(t *testing.T) {
	photo := encodeJPEG(t, halves(800, 400, 255))
	out, kind, err := Make(photo, 200)
	if err != nil || kind != "image/jpeg" {
		t.Fatalf("Make = %v, %q", err, kind)
	}
	if b := decode(t, out).Bounds(); b.Dx() != 200 || b.Dy() != 100 {
		t.Errorf("copy is %v, want 200x100", b.Size())
	}

	// Small enough, it is shown as it is.
	if out, _, _ := Make(photo, 800); out != nil {
		t.Error("an image no larger than asked for was copied")
	}

	// See-through stays so, as PNG.
	var clear bytes.Buffer
	png.Encode(&clear, halves(800, 400, 128))
	out, kind, _ = Make(clear.Bytes(), 200)
	if kind != "image/png" {
		t.Errorf("see-through copy is %q", kind)
	} else if _, _, _, a := decode(t, out).At(10, 10).RGBA(); a == 0xffff {
		t.Error("the copy lost its transparency")
	}

	// A GIF may move, and is left alone; so is what is not an image.
	var moving bytes.Buffer
	gif.Encode(&moving, halves(800, 400, 255), nil)
	if out, _, _ := Make(moving.Bytes(), 200); out != nil {
		t.Error("a GIF was copied")
	}
	if out, _, err := Make([]byte("not an image"), 200); out != nil || err != nil {
		t.Errorf("Make(text) = %v, %v", out, err)
	}
}

// A photo taken on its side is copied upright, as a browser shows it.
func TestMakeOrientation(t *testing.T) {
	photo := encodeJPEG(t, halves(800, 400, 255))
	for _, c := range []struct {
		o          byte
		w, h       int
		redX, redY int // where the red half now is
	}{
		{1, 200, 100, 20, 50},
		{3, 200, 100, 180, 50},
		{6, 100, 200, 50, 20},
		{8, 100, 200, 50, 180},
	} {
		out, _, err := Make(withOrientation(photo, c.o), 200)
		if err != nil || out == nil {
			t.Fatalf("orientation %d: %v, %v", c.o, out, err)
		}
		img := decode(t, out)
		if b := img.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("orientation %d: copy is %v, want %dx%d", c.o, b.Size(), c.w, c.h)
			continue
		}
		if r, _, b, _ := img.At(c.redX, c.redY).RGBA(); r < 0xc000 || b > 0x4000 {
			t.Errorf("orientation %d: (%d, %d) is not red", c.o, c.redX, c.redY)
		}
	}
	if o := exifOrientation(withOrientation(photo, 6)); o != 6 {
		t.Errorf("exifOrientation = %d, want 6", o)
	}
	if o := exifOrientation(photo); o != 1 {
		t.Errorf("exifOrientation without EXIF = %d", o)
	}
}

func TestSquare(t *testing.T) {
	for _, size := range []image.Point{{2000, 300}, {300, 2000}, {20, 10}} {
		src := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
		// A red center square surrounded by blue must survive centered cropping.
		for y := 0; y < size.Y; y++ {
			for x := 0; x < size.X; x++ {
				src.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
		side := min(size.X, size.Y)
		x0, y0 := (size.X-side)/2, (size.Y-side)/2
		for y := y0; y < y0+side; y++ {
			for x := x0; x < x0+side; x++ {
				src.Set(x, y, color.RGBA{R: 255, A: 255})
			}
		}
		var input bytes.Buffer
		if err := png.Encode(&input, src); err != nil {
			t.Fatal(err)
		}
		out, kind, err := Square(input.Bytes(), 120)
		if err != nil || kind != "image/jpeg" {
			t.Fatalf("square: %s %v", kind, err)
		}
		img := decode(t, out)
		if img.Bounds().Dx() != min(side, 120) || img.Bounds().Dy() != min(side, 120) {
			t.Fatal(img.Bounds())
		}
		r, _, b, _ := img.At(0, 0).RGBA()
		if r < 0xc000 || b > 0x4000 {
			t.Fatal("not a centered crop")
		}
	}
	var animation bytes.Buffer
	frame := image.NewPaletted(image.Rect(0, 0, 200, 100), color.Palette{color.White, color.Black})
	if err := gif.EncodeAll(&animation, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	out, kind, err := Square(animation.Bytes(), 120)
	if err != nil || kind != "image/jpeg" || decode(t, out).Bounds().Dx() != 100 {
		t.Fatalf("static GIF thumbnail: %s %v", kind, err)
	}
	if out, _, _ := Square([]byte("invalid"), 120); out != nil {
		t.Fatal("invalid image accepted")
	}
}
