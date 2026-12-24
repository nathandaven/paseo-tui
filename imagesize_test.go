package main

import (
	"bytes"
	"image"
	"image/png"
	"math/rand"
	"testing"
)

// photoish is a wide picture of noise, which png cannot compress away: a real
// screenshot behaves the same way for this purpose.
func photoish(t *testing.T, w, h int) []byte {
	t.Helper()
	rng := rand.New(rand.NewSource(1))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(rng.Intn(256))
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A picture is sent at the width of the cells it fills, which is what keeps a
// scroll from decoding a million pixels per picture.
func TestPicturesAreSentAtTheCellWidth(t *testing.T) {
	data := photoish(t, 1600, 900)
	small, w, h := shrinkPNG(data, 98*cellPixels)
	if len(small) >= len(data) {
		t.Fatalf("%d bytes, no smaller than the %d it came from", len(small), len(data))
	}
	if w != 98*cellPixels || h < 1 {
		t.Fatalf("%dx%d, want %d across", w, h, 98*cellPixels)
	}
	if h*16 != w*9/1 { // the shape is kept, to within a pixel
		if got, want := float64(w)/float64(h), 16.0/9.0; got < want-0.1 || got > want+0.1 {
			t.Fatalf("shape %v, want %v", got, want)
		}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(small))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != w || cfg.Height != h {
		t.Fatalf("decodes as %dx%d, said %dx%d", cfg.Width, cfg.Height, w, h)
	}
}

// Something already narrow enough is passed through, not re-encoded.
func TestNarrowPicturesAreLeftAlone(t *testing.T) {
	data := photoish(t, 40, 40)
	small, w, h := shrinkPNG(data, 98*cellPixels)
	if &small[0] != &data[0] || w != 40 || h != 40 {
		t.Fatalf("a 40 pixel picture was re-encoded")
	}
}
