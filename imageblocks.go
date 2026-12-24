package main

// Images in the transcript, drawn as half blocks: each cell carries two pixels,
// the top one in its foreground and the bottom one in its background, so a
// picture lands under the line that names it without a terminal protocol. The
// block is made of cells like any other line, so redrawing, resizing, copy mode
// and a tmux pane need no special care, and a terminal that cannot show the
// colours still has the line above it.
//
// A terminal that can tie an image to cells gets placeholder cells instead: the
// picture belongs to the cells that show it, so the terminal scrolls and clips it.
// Either way the picture is text, and the rectangle it fills is recorded as it is
// drawn, which is what a click on a thumbnail is tested against.

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif" // a gif's first frame
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// maxImageBytes keeps a stray huge file off the render path.
const maxImageBytes = 12 << 20

// drawableExts is what the standard library decodes here.
var drawableExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

// attachedImage is a picture paseo took in, by the only thing that tells one from the
// rest of a transcript: the file it stored it as, in its own attachment directory. The
// line it writes for one can say "Image →" or "Image: Image →", and the arrow may be
// drawn by whatever renders it, so the path is what is looked for rather than the line.
var attachedImage = regexp.MustCompile(`(?:file://)?/(?:[^\s"'(<>]*/)?paseo-attachments/[^\s"')<>]+`)

// paseoAttachments is the directory paseo stores the pictures it took in, which is what
// tells one from the rest of a transcript.
const paseoAttachments = "paseo-attachments/"

// attachedRefs is the pictures paseo wrote a line of their own for, which is the truer
// account of what a message carried than the paths its prose happens to name.
func attachedRefs(text, cwd string) []string {
	var out []string
	seen := map[string]bool{}
	for _, ref := range attachedImage.FindAllString(text, -1) {
		p := resolveImage(ref, cwd)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// resolveImage is the file behind a reference, or "" when it is not a local
// image the transcript could draw.
func resolveImage(ref, cwd string) string {
	ref = strings.TrimSpace(ref)
	if p, ok := strings.CutPrefix(ref, "file://"); ok {
		ref = p // a picture the daemon stored: the path on its machine
	}
	if ref == "" || strings.Contains(ref, "://") || strings.HasPrefix(ref, "data:") {
		return ""
	}
	if p, ok := strings.CutPrefix(ref, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		ref = filepath.Join(home, p)
	}
	if !filepath.IsAbs(ref) {
		if cwd == "" {
			return ""
		}
		ref = filepath.Join(cwd, ref)
	}
	if !drawableExts[strings.ToLower(filepath.Ext(ref))] {
		return ""
	}
	return ref
}

// ---------- drawing ----------

// pixel is one terminal pixel, laid over the page.
type pixel [3]uint8

// imageLines draws the picture in at most maxRows lines of at most cols columns,
// keeping its shape: a cell is twice as tall as it is wide.
func imageLines(data []byte, cols, maxRows int) []string {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	cols, rows := imageSize(b.Dx(), b.Dy(), cols, maxRows)
	if cols < 1 || rows < 1 {
		return nil
	}
	grid := shrink(img, cols, rows*2)
	lines := make([]string, 0, rows)
	for y := range rows {
		var line strings.Builder
		var last [2]pixel
		run := 0
		flush := func() {
			if run == 0 {
				return
			}
			line.WriteString(fgColor(last[0]) + bgColor(last[1]))
			for range run {
				line.WriteRune('▀')
			}
			run = 0
		}
		for x := range cols {
			c := grid[y*cols+x]
			if c != last {
				flush()
				last = c
			}
			run++
		}
		flush()
		line.WriteString("\x1b[0m")
		lines = append(lines, line.String())
	}
	return lines
}

// blocksFromBytes draws a picture straight from its bytes, for the viewer.
func blocksFromBytes(data []byte, cols, maxRows int) []string { return imageLines(data, cols, maxRows) }

// imageSize is how many columns and lines a picture takes: as wide as it may be,
// or as tall as it may be, in the picture's own proportions.
func imageSize(w, h, cols, maxRows int) (int, int) {
	if w <= 0 || h <= 0 || cols < 1 || maxRows < 1 {
		return 0, 0
	}
	cols = max(1, min(cols, w))
	rows := (cols*h+w-1)/w + 1
	rows /= 2 // two pixel rows to a line
	if rows > maxRows {
		return max(1, min(w, (maxRows*2*w+h-1)/h)), maxRows
	}
	return cols, max(1, rows)
}

// shrink averages the picture down to a cols by rows grid of pixels, top pixel of
// a cell first.
func shrink(img image.Image, cols, rows int) [][2]pixel {
	b := img.Bounds()
	bg := pageRGB()
	grid := make([][2]pixel, (rows/2)*cols)
	for y := 0; y+1 < rows; y += 2 {
		for x := 0; x < cols; x++ {
			grid[(y/2)*cols+x] = [2]pixel{
				averagePixel(img, b, x, y, cols, rows, bg),
				averagePixel(img, b, x, y+1, cols, rows, bg),
			}
		}
	}
	return grid
}

// averagePixel is one target pixel: the source pixels it covers, averaged, with
// whatever is transparent showing the page through.
func averagePixel(img image.Image, b image.Rectangle, x, y, cols, rows int, bg pixel) pixel {
	x0, x1 := b.Min.X+(x*b.Dx())/cols, b.Min.X+((x+1)*b.Dx())/cols
	y0, y1 := b.Min.Y+(y*b.Dy())/rows, b.Min.Y+((y+1)*b.Dy())/rows
	x1, y1 = max(x0+1, x1), max(y0+1, y1)
	var sum [3]float64
	weight := 0.0
	for sy := y0; sy < y1; sy++ {
		for sx := x0; sx < x1; sx++ {
			r, g, bl, a := img.At(sx, sy).RGBA()
			w := float64(a) / 0xffff
			sum[0] += float64(r) / 0xffff * w
			sum[1] += float64(g) / 0xffff * w
			sum[2] += float64(bl) / 0xffff * w
			weight += w
		}
	}
	cover := weight / float64((x1-x0)*(y1-y0)) // how much of the pixel the picture fills
	out := pixel{}
	for i := range out {
		lit := 0.0
		if weight > 0 {
			lit = sum[i] / weight // the average colour, before the page shows through
		}
		out[i] = clamp8((lit*cover + float64(bg[i])/0xff*(1-cover)) * 0xff)
	}
	return out
}

func clamp8(v float64) uint8 { return uint8(min(max(v+0.5, 0), 0xff)) }

func fgColor(p pixel) string {
	return "\x1b[38;2;" + strconv.Itoa(int(p[0])) + ";" + strconv.Itoa(int(p[1])) + ";" + strconv.Itoa(int(p[2])) + "m"
}

func bgColor(p pixel) string {
	return "\x1b[48;2;" + strconv.Itoa(int(p[0])) + ";" + strconv.Itoa(int(p[1])) + ";" + strconv.Itoa(int(p[2])) + "m"
}

// pageRGB is the theme's background, which a transparent pixel shows.
func pageRGB() pixel {
	s := strings.TrimPrefix(string(cPage), "#")
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return pixel{}
	}
	return pixel{uint8(n >> 16), uint8(n >> 8), uint8(n)}
}

// ---------- the block, in the transcript ----------

// imageRegion is a thumbnail's rectangle in the rendered content: the lines it
// takes from the top of the content, and the columns it fills from the left. A
// click is tested against it, so a picture is found by the rectangle that was drawn
// for it and not by whatever the terminal happens to be showing there.
type imageRegion struct {
	Path       string
	Start, End int // content lines, End exclusive
	X, W       int // columns
}

// blocks is the pictures an entry points at, each under the line that names it,
// indented to sit with the text. It is empty when the setting is off or the
// terminal cannot show 24-bit colour, which leaves the entry as it always was.
//
// base is the line of the entry's own text the pictures start after, so the regions
// it records can be named in the entry's lines; Render moves them to the content's.
func (r *Renderer) blocks(e *Entry, base int) string {
	if !r.Inline || r.ImgRows < 1 || r.Images == nil {
		return ""
	}
	if !r.Cells && !colorImage() {
		return "" // nothing to draw with, and nothing that can own a picture
	}
	var b strings.Builder
	line := base // the entry line the next thing written lands on
	cols := max(4, r.width-5)
	for _, path := range r.entryImages(e) {
		c, rows := r.Images.shape(path, cols, r.ImgRows)
		if rows < 1 {
			// a picture on its way gets a place to land in, so the lines below it do
			// not jump when it arrives; one that was refused gets nothing, since
			// there is nothing coming to fill it
			if r.Images.arriving(path) {
				gap := min(r.ImgRows, 8)
				b.WriteString(strings.Repeat("\n", gap+1))
				line += gap + 1
			}
			continue
		}
		b.WriteString("\n")
		line++
		start := line
		if r.Cells {
			c, rows = placeholderSize(c, rows)
			id := imageIDFor(path)
			for row := range rows {
				// the mark names the picture and its size for the frame to hand over. It
				// is on every row, so a picture the viewport shows only the bottom of is
				// still sent, and the row's own diacritics say which part it is.
				b.WriteString("  " + imageMark(path, c, rows) + placeholderRow(id, c, row) + "\n")
				line++
			}
		} else {
			for _, drawn := range r.Images.block(path, cols, r.ImgRows) {
				b.WriteString("  " + drawn + "\n")
				line++
			}
		}
		r.Regions = append(r.Regions, imageRegion{Path: path, Start: start, End: line, X: 2, W: c})
	}
	return b.String()
}

// imageMark is a place for a picture, invisible to the terminal: an OSC sequence
// nothing understands, carrying the size in cells and the path.
func imageMark(path string, cols, rows int) string {
	return "\x1b]7378;" + strconv.Itoa(cols) + ";" + strconv.Itoa(rows) + ";" +
		base64.RawURLEncoding.EncodeToString([]byte(path)) + "\x07"
}

// parseImageMarks reads the marks a rendered line carries. A picture is placed where
// its mark ended up on the screen, which is the one coordinate a redrawing
// transcript can give it.
func parseImageMarks(line string) []imageMarkHit {
	var out []imageMarkHit
	rest, seen := line, 0 // how much of the line has been read, for the column
	for {
		i := strings.Index(rest, "\x1b]7378;")
		if i < 0 {
			return out
		}
		seen += i + len("\x1b]7378;")
		rest = rest[i+len("\x1b]7378;"):]
		end := strings.IndexByte(rest, 0x07)
		if end < 0 {
			return out
		}
		fields := strings.SplitN(rest[:end], ";", 3)
		seen += end + 1
		rest = rest[end+1:]
		if len(fields) != 3 {
			continue
		}
		cols, err1 := strconv.Atoi(fields[0])
		rows, err2 := strconv.Atoi(fields[1])
		path, err3 := base64.RawURLEncoding.DecodeString(fields[2])
		if err1 != nil || err2 != nil || err3 != nil || cols < 1 || rows < 1 {
			continue
		}
		out = append(out, imageMarkHit{
			path: string(path),
			cols: cols, rows: rows,
			col: lipgloss.Width(line[:seen]) + 1, // where the mark sits, in the line it is on
		})
	}
}

type imageMarkHit struct {
	path       string
	cols, rows int
	col        int // the column the mark starts at, 1-based
}

// entryImages is the local pictures an entry names: what it says, what a tool
// touched, and the images a user message carried.
// entryImages lists the pictures an entry carries: the ones the platform says a prompt
// carried, or the lines paseo writes for the pictures it took in. Nothing else in a
// transcript is a picture. A path a command printed, a file a tool read and a markdown
// image are text, and drawing them puts a gap in the transcript for something that was
// never going to fill it.
func (r *Renderer) entryImages(e *Entry) []string {
	text := e.Text
	if e.Kind == "tool" && e.Tool != nil {
		text = toolText(e.Tool.Detail)
	}
	// what the agent platform says the message carried comes first: the paths it
	// mentions are prose, and prose can name the same picture twice or name the copy
	// on the machine the agent runs on
	refs := append([]string{}, e.Images...)
	if len(refs) == 0 {
		refs = attachedRefs(text, r.Cwd)
	}
	seen := map[string]bool{}
	var out []string
	for _, ref := range refs {
		p := resolveImage(ref, r.Cwd)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if r.Images != nil && sameAsAny(r.Images, out, p) {
			imageLogf("one picture, named twice: %s as well as %s", terse(p), terse(out[0]))
			continue
		}
		out = append(out, p)
	}
	if len(out) > 3 { // a list of files is not a gallery
		out = out[:3]
	}
	if len(out) == 0 && strings.Contains(text, "paseo-attachments") {
		// a transcript that names its pictures but gives none up: the line is here, so
		// what it points at is what to look at
		imageLogf("no picture in %q", truncate(firstLine(text), 120))
	}
	return out
}

// toolText is everything a tool entry says, which is where the line paseo writes for a
// picture turns up. Only the start of a long read is looked at, which is where that line
// is written. A file a tool read is included too: nothing is a picture unless it sits in
// paseo's attachment directory, so there is nothing here to be misled by.
func toolText(d ToolDetail) string {
	text := strings.Join([]string{d.Text, d.Content, d.Label, d.URL, d.FilePath}, "\n")
	if len(text) > 64<<10 {
		text = text[:64<<10]
	}
	return text
}

// trackOrigins pairs a picture with the file it was read from. paseo keeps what a tool
// read as an attachment of its own and writes the line for it as an entry of its own, so
// the tool's path and the attachment are neighbours in the transcript rather than one
// entry: the path a tool named waits here until the line that shows the picture arrives.
// A picture of a prompt has its own path and takes nothing from that queue.
func (r *Renderer) trackOrigins(e *Entry) {
	if r.Images == nil {
		return
	}
	if e.Kind == "tool" && e.Tool != nil {
		src := resolveImage(e.Tool.Detail.FilePath, r.Cwd)
		if src != "" && !strings.Contains(src, paseoAttachments) && drawableExts[strings.ToLower(filepath.Ext(src))] {
			r.sources = append(r.sources, src)
			if len(r.sources) > 8 { // a run of reads, not a session's worth
				r.sources = r.sources[1:]
			}
		}
	}
	if len(e.Images) > 0 { // a prompt's own pictures: the platform named them
		return
	}
	for _, p := range r.entryImages(e) {
		if !strings.Contains(p, paseoAttachments) || r.Images.originOf(p) != "" || len(r.sources) == 0 {
			continue
		}
		r.Images.noteOrigin(p, r.sources[0])
		r.sources = r.sources[1:]
	}
}

// blocksEvery is whether an entry has pictures, which is what decides if it can be
// kept from one frame to the next.
func (r *Renderer) blocksEvery(e *Entry) bool {
	return r.Inline && r.Images != nil && len(r.entryImages(e)) > 0
}

// sameAsAny is whether a picture repeats one already in the list, which paths alone
// cannot answer: the same screenshot on the agent's machine and on this one is two
// paths and one picture.
func sameAsAny(s *imageStore, kept []string, path string) bool {
	for _, k := range kept {
		if s.sameBytes(k, path) {
			return true
		}
	}
	return false
}

// shape is the cells a picture takes, the same answer imageLines works to.
func (s *imageStore) shape(path string, cols, maxRows int) (int, int) {
	data := s.bytes[path]
	if len(data) == 0 {
		return 0, 0
	}
	w, h := imagePixels(data)
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	c, rows := imageSize(w, h, cols, maxRows)
	return c, rows
}

// colorImage asks whether the terminal has the colours the blocks are made of.
func colorImage() bool {
	if _, off := os.LookupEnv("NO_COLOR"); off {
		return false
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	return strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit")
}
