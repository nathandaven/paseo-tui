package main

// A picture is sent to the terminal at the size it is shown, not the size it was
// saved. A 1600 by 900 screenshot fills a hundred cells; sending it whole means the
// terminal decodes a million pixels for every placement, and a transcript that
// scrolls re-places its pictures often. Downscaling once, and keeping the result,
// turns that decode into a few thousand pixels.

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
)

// cellPixels is how many pixels across one character cell is worth here. A cell is
// narrower than it is tall, and a picture placed in c columns is scaled to them, so
// eight per column is above what the terminal can draw on a retina screen.
const cellPixels = 8

// shownWidth is where a picture is cut down as soon as its bytes arrive: wider than
// any transcript block, so the width a picture is actually shown at is a cheap
// second step from here.
const shownWidth = 1400

// sized is the picture's bytes at the width of the cells it fills, made once per
// width and kept with everything else.
func (s *imageStore) sized(path string, cols int) ([]byte, int, int) {
	maxW := max(64, cols*cellPixels)
	key := fmt.Sprintf("%s:%d", path, maxW)
	if img, ok := s.sized_[key]; ok {
		return img.data, img.w, img.h
	}
	data := s.bytes[path]
	if len(data) == 0 {
		return nil, 0, 0
	}
	small, w, h := shrinkPNG(data, maxW)
	if len(s.sized_) >= 32 { // a transcript scrolled through is not worth the memory
		s.sized_ = map[string]sized{}
	}
	s.sized_[key] = sized{data: small, w: w, h: h}
	return small, w, h
}

type sized struct {
	data []byte
	w, h int
}

// shrinkPNG is the picture at most maxW pixels across, encoded again. A picture
// that is already narrow enough is passed through untouched.
func shrinkPNG(data []byte, maxW int) ([]byte, int, int) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data, 0, 0
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW || w < 1 || h < 1 {
		return data, w, h
	}
	nw := maxW
	nh := max(1, (h*maxW+w-1)/w)
	out := resizeBox(img, nw, nh)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return data, w, h
	}
	if buf.Len() >= len(data) { // no smaller, so no point
		return data, w, h
	}
	return buf.Bytes(), nw, nh
}

// resizeBox averages each pixel of the result from the block of the source it
// covers. It is the cheap answer, and for a screenshot shrunk this far the
// difference is invisible.
func resizeBox(src image.Image, w, h int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		for x := range w {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					bl += uint64(cb)
					a += uint64(ca)
					n++
				}
			}
			if n == 0 {
				continue
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i+0] = uint8(r / n >> 8)
			dst.Pix[i+1] = uint8(g / n >> 8)
			dst.Pix[i+2] = uint8(bl / n >> 8)
			dst.Pix[i+3] = uint8(a / n >> 8)
		}
	}
	return dst
}
