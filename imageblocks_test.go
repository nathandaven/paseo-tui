package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// a shot writes a w by h png with one colour per quadrant and returns its path.
func shot(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	colors := [4]color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	for y := range h {
		for x := range w {
			q := 0
			if x >= w/2 {
				q++
			}
			if y >= h/2 {
				q += 2
			}
			img.Set(x, y, colors[q])
		}
	}
	// the fixtures live where paseo keeps the pictures it took in, since that is what a
	// transcript names them by
	dir := filepath.Join(t.TempDir(), "paseo-attachments")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "shot.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

// A cell holds two pixels and is twice as tall as it is wide, so a square picture
// takes twice as many columns as lines.
func TestImageSizeKeepsTheShape(t *testing.T) {
	cases := []struct{ w, h, cols, maxRows, wantCols, wantRows int }{
		{w: 400, h: 400, cols: 80, maxRows: 16, wantCols: 32, wantRows: 16},
		{w: 800, h: 200, cols: 80, maxRows: 16, wantCols: 80, wantRows: 10},
		{w: 100, h: 100, cols: 80, maxRows: 16, wantCols: 32, wantRows: 16},
		{w: 40, h: 40, cols: 80, maxRows: 16, wantCols: 32, wantRows: 16}, // 16 lines is 32 pixels tall
	}
	for _, c := range cases {
		cols, rows := imageSize(c.w, c.h, c.cols, c.maxRows)
		if cols != c.wantCols || rows != c.wantRows {
			t.Errorf("%dx%d in %dx%d: got %dx%d, want %dx%d", c.w, c.h, c.cols, c.maxRows, cols, rows, c.wantCols, c.wantRows)
		}
	}
}

// The block is plain cells with a colour pair per run, so it redraws like text.
func TestImageLinesDrawThePicture(t *testing.T) {
	data, err := os.ReadFile(shot(t, 8, 8))
	if err != nil {
		t.Fatal(err)
	}
	lines := imageLines(data, 4, 8)
	if len(lines) != 2 {
		t.Fatalf("%d lines, want 2 (8 pixels wide, half a cell per pixel row)", len(lines))
	}
	for i, line := range lines {
		if got := strings.Count(line, "▀"); got != 4 {
			t.Errorf("line %d: %d cells, want 4: %q", i, got, line)
		}
		if !strings.HasPrefix(line, "\x1b[38;2;") || !strings.HasSuffix(line, "\x1b[0m") {
			t.Errorf("line %d: colours are not set and reset: %q", i, line)
		}
	}
	if lines[0] == lines[1] {
		t.Error("the top half is red and green, the bottom blue and white: the lines match")
	}
}

// An entry with the line paseo writes for a picture gets the picture under it, and
// the line itself is still there.
func TestTranscriptDrawsTheImageUnderItsPath(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	path := shot(t, 20, 20)
	r := NewRenderer(false)
	r.SetWidth(60)
	r.Cwd, r.Inline, r.ImgRows = filepath.Dir(path), true, 8
	r.Images = newImageStore()
	r.Images.add(path, mustRead(t, path))
	out := r.entry(&Entry{Kind: "assistant", Text: "Done. The screenshot is in `shot.png`.\n" + attachedLine(path)})
	if !strings.Contains(out, "screenshot is in") {
		t.Fatalf("the line went missing:\n%s", out)
	}
	if !strings.Contains(out, "▀") {
		t.Fatalf("no picture under the line:\n%s", out)
	}
}

// Without an image, and without a terminal that could show one, the entry is
// exactly what it was: the path only.
func TestImagesStayOutOfTheWay(t *testing.T) {
	path := shot(t, 20, 20)
	dir := filepath.Dir(path)

	r := NewRenderer(false)
	r.SetWidth(60)
	r.Cwd, r.Inline, r.ImgRows = dir, true, 8
	r.Images = newImageStore()
	r.Images.add(path, mustRead(t, path))
	t.Setenv("COLORTERM", "")
	if out := r.entry(&Entry{Kind: "assistant", Text: "in `shot.png`"}); strings.Contains(out, "▀") {
		t.Fatalf("a terminal without 24-bit colour got a block:\n%s", out)
	}

	t.Setenv("COLORTERM", "truecolor")
	r2 := NewRenderer(false)
	r2.SetWidth(60)
	r2.Cwd, r.Inline, r.ImgRows = dir, false, 8
	if out := r2.entry(&Entry{Kind: "assistant", Text: "in `shot.png`"}); strings.Contains(out, "▀") {
		t.Fatalf("the setting is off, and a block was drawn:\n%s", out)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The only line that names a picture is the one paseo writes for a picture it took in.
// A path in the prose, a markdown image and a url are text.
func TestOnlyTheHarnessLineIsAPicture(t *testing.T) {
	path := shot(t, 4, 4)
	dir := filepath.Dir(path)
	prose := "see `shot.png` and ![alt](/tmp/shot.png) and https://example.com/a.png"
	if got := attachedRefs(prose, dir); len(got) != 0 {
		t.Fatalf("refs=%v for text that names no picture the harness took in", got)
	}
	// the file it stored a picture as is the picture, however the line around it is drawn
	if got := attachedRefs("Image: Image → file://"+path, dir); len(got) != 1 || got[0] != path {
		t.Fatalf("refs=%v, want %q", got, path)
	}
	if got := attachedRefs("Image → "+path, dir); len(got) != 1 || got[0] != path {
		t.Fatalf("refs=%v, want %q", got, path)
	}
	// a file only the daemon has keeps its path: whether it exists is its business
	for _, line := range []string{
		"Image → file:///home/ubuntu/.paseo/paseo-attachments/a3f1.png",
		"Image: Image → file:///home/ubuntu/.paseo/paseo-attachments/a3f1.png",
	} {
		got := attachedRefs(line, "")
		if len(got) != 1 || got[0] != "/home/ubuntu/.paseo/paseo-attachments/a3f1.png" {
			t.Fatalf("refs=%v for %q, want the attachment path", got, line)
		}
	}
	if got := attachedRefs("nothing here", dir); len(got) != 0 {
		t.Fatalf("refs=%v for a text without pictures", got)
	}
}

// A picture that is not here yet has a place held for it, so the lines after it do
// not move when the bytes arrive.
func TestUnloadedImageKeepsItsPlace(t *testing.T) {
	path := shot(t, 40, 40)
	render := func(store *imageStore) string {
		r := NewRenderer(true)
		r.SetWidth(60)
		r.Images = store
		r.Inline, r.ImgRows, r.Cells = true, 6, true
		return r.entry(&Entry{Kind: "user", Text: "\n" + attachedLine(path)})
	}

	refused := newImageStore()
	giveUpOn(refused, path)
	none := strings.Count(render(refused), "\n") // the entry's own text, with no picture

	held := strings.Count(render(newImageStore()), "\n") - none
	if held != 7 {
		t.Fatalf("%d lines held for a picture that is not here, want the 6 the setting allows plus the blank above", held)
	}

	store := newImageStore()
	store.add(path, mustRead(t, path))
	if lines := strings.Count(render(store), "\n") - none; lines < 1 || lines > held {
		t.Fatalf("%d lines for the picture itself, after %d held for it", lines, held)
	}
}

// A message that names a picture twice, once in the prose and once on the line paseo
// writes for it, is one picture: the attachment line is the truer account, and a path
// with spaces in it is a path, not a file called PM.png.
func TestAPictureNamedTwiceIsOnePicture(t *testing.T) {
	dir := t.TempDir()
	saved := join(dir, "Bildschirmfoto 2026-12-24 um 1.50.01 PM.png")
	if err := os.WriteFile(saved, mustRead(t, shot(t, 40, 20)), 0o644); err != nil {
		t.Fatal(err)
	}
	attachments := join(dir, "paseo-attachments")
	if err := os.MkdirAll(attachments, 0o755); err != nil {
		t.Fatal(err)
	}
	attached := join(attachments, "hash.png")
	if err := os.WriteFile(attached, mustRead(t, shot(t, 30, 15)), 0o644); err != nil {
		t.Fatal(err)
	}
	text := saved + "\nImage: Image → file://" + attached
	if got := attachedRefs(saved, dir); len(got) != 0 {
		t.Fatalf("the prose named %v, want no picture at all", got)
	}
	got := attachedRefs(text, dir)
	if len(got) != 1 || got[0] != attached {
		t.Fatalf("the attachment line named %v, want %q", got, attached)
	}

	r := NewRenderer(true)
	r.SetWidth(60)
	r.Images = newImageStore()
	r.Images.add(attached, mustRead(t, attached))
	r.Inline, r.ImgRows, r.Cells = true, 6, true
	r.Cwd = dir
	entry := r.entry(&Entry{Kind: "user", Text: text})
	if got := markedPaths(entry); len(got) != 1 || got[0] != attached {
		t.Fatalf("marks name %v, want the one picture, %q", got, attached)
	}
}

// A picture no machine will give up gets none of the transcript's rows: a place held
// for one that never comes is a gap that never closes.
func TestARefusedPictureKeepsNoSpace(t *testing.T) {
	path := shot(t, 40, 40)
	r := NewRenderer(true)
	r.SetWidth(60)
	r.Images = newImageStore()
	r.Inline, r.ImgRows, r.Cells = true, 6, true
	giveUpOn(r.Images, path)
	refused := strings.Count(r.entry(&Entry{Kind: "user", Text: "\n" + attachedLine(path)}), "\n")
	r.Inline = false // the entry as it would be with no pictures at all
	plain := strings.Count(r.entry(&Entry{Kind: "user", Text: "\n" + attachedLine(path)}), "\n")
	if refused != plain {
		t.Fatalf("%d lines with the picture refused and %d without any at all", refused, plain)
	}
}

// The same screenshot on the agent's machine and on this one is two paths and one
// picture: only the bytes can say so.
func TestOnePictureUnderTwoPathsIsDrawnOnce(t *testing.T) {
	dir := t.TempDir()
	data := mustRead(t, shot(t, 40, 20))
	here, there := join(dir, "here.png"), join(dir, "there.png")
	for _, p := range []string{here, there} {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRenderer(true)
	r.SetWidth(60)
	r.Images = newImageStore()
	r.Images.add(here, data)
	r.Images.add(there, data)
	r.Inline, r.ImgRows, r.Cells = true, 6, true
	entry := r.entry(&Entry{Kind: "user", Text: "\n" + attachedLine(here), Images: []string{there}})
	if got := markedPaths(entry); len(got) != 1 {
		t.Fatalf("%d pictures for one picture named twice", len(got))
	}
}

// A picture read again later in the transcript is drawn again where it is named, as the
// web UI shows it: a reread is a second place in the transcript, not a repeat of the first.
func TestAPictureReadAgainIsDrawnAgain(t *testing.T) {
	path := shot(t, 40, 20)
	r := NewRenderer(true)
	r.SetWidth(60)
	r.Images = newImageStore()
	r.Images.add(path, mustRead(t, path))
	r.Inline, r.ImgRows, r.Cells = true, 6, true
	tl := &Timeline{Entries: []*Entry{
		{Kind: "user", Text: "\n" + attachedLine(path)},
		{Kind: "user", Text: "and again\n" + attachedLine(path)},
	}}
	r.Render(tl)
	if len(r.Regions) != 2 {
		t.Fatalf("%d places for a picture read twice, want one under each", len(r.Regions))
	}
	if r.Regions[0].Start >= r.Regions[1].Start {
		t.Fatalf("the second place is above the first: %+v", r.Regions)
	}
}

// giveUpOn is what the store has seen when both machines refused a picture for good.
func giveUpOn(s *imageStore, path string) {
	for range maxImageTries {
		s.refuse(path)
	}
}

// A refusal is not the end of it: a read that timed out on a busy bridge is asked for
// again, and one that has gone quiet is taken to have been lost.
func TestARefusedPictureIsAskedForAgain(t *testing.T) {
	store := newImageStore()
	path := shot(t, 4, 4)

	if !store.claim(path) {
		t.Fatal("a picture nobody has asked for was not claimed")
	}
	if store.claim(path) {
		t.Fatal("the same picture was asked for twice at once")
	}
	store.refuse(path)
	if store.claim(path) {
		t.Fatal("a picture was asked for again the moment it was refused")
	}
	store.refused[path] = time.Now().Add(-imageRetryWait - time.Second)
	if !store.claim(path) {
		t.Fatal("a refusal did not wear off")
	}

	// a read that never answered is not a read still on its way
	store.pending[path] = time.Now().Add(-imageReadWait - time.Second)
	if !store.claim(path) {
		t.Fatal("a lost read was left pending forever")
	}

	giveUpOn(store, path)
	if store.claim(path) {
		t.Fatal("a picture both machines refused three times was asked for again")
	}
	if store.arriving(path) {
		t.Fatal("a picture given up on still holds the transcript's rows")
	}
}

// No more than a few reads are open at once, and the rest wait their turn.
func TestReadsArePaced(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	var paths []string
	for range 10 {
		p := shot(t, 4, 4)
		paths = append(paths, p)
	}
	m.fetchImages(paths)
	if got := m.images.inFlight(); got != maxImageReads {
		t.Fatalf("%d reads open, want %d", got, maxImageReads)
	}
	if got := len(m.imgQueue); got != len(paths)-maxImageReads {
		t.Fatalf("%d pictures queued, want %d", got, len(paths)-maxImageReads)
	}
	// the next picture starts when one of them comes back
	store := m.images
	store.add(paths[0], mustRead(t, paths[0]))
	m2, cmd := m.Update(imageBytesMsg{path: paths[0], data: mustRead(t, paths[0])})
	if cmd == nil {
		t.Fatal("a picture arriving started nothing")
	}
	if got := m2.(Model).images.inFlight(); got != maxImageReads {
		t.Fatalf("%d reads open after one came back, want %d", got, maxImageReads)
	}
}

// The harness writes a line of its own for every picture it took in. That line is the
// picture, even when a tool also named the file it read: the file is a copy on the
// agent's machine, and the attachment is the one the daemon can still open.
func TestAToolPictureIsTheHarnessLine(t *testing.T) {
	dir := t.TempDir()
	dead := join(dir, "read-me.png") // named by the tool, gone from both machines
	attachments := join(dir, "paseo-attachments")
	if err := os.MkdirAll(attachments, 0o755); err != nil {
		t.Fatal(err)
	}
	attached := join(attachments, "a3f1.png")
	if err := os.WriteFile(attached, mustRead(t, shot(t, 30, 15)), 0o644); err != nil {
		t.Fatal(err)
	}
	fresh := func() *Renderer {
		r := NewRenderer(true)
		r.SetWidth(60)
		r.Images = newImageStore()
		r.Images.add(attached, mustRead(t, attached))
		r.Inline, r.ImgRows, r.Cells = true, 6, true
		r.Cwd = dir
		return r
	}

	for _, line := range []string{"Image: Image → file://" + attached, "Image → file://" + attached} {
		e := &Entry{Kind: "tool", Tool: &ToolEntry{Name: "read", Status: "completed",
			Detail: ToolDetail{Type: "read", FilePath: dead, Content: line}}}
		if got := fresh().entryImages(e); len(got) != 1 || got[0] != attached {
			t.Fatalf("the entry named %v for %q, want the attachment %q", got, line, attached)
		}
		if got := markedPaths(fresh().entry(e)); len(got) != 1 || got[0] != attached {
			t.Fatalf("the block named %v, want the attachment", got)
		}
	}

	// a tool that names a file of its own is a line of text, not a picture: a picture is
	// one paseo stored, and a gap held for anything else is a gap nothing fills
	e := &Entry{Kind: "tool", Tool: &ToolEntry{Name: "read", Detail: ToolDetail{Type: "read", FilePath: dead}}}
	if got := fresh().entryImages(e); len(got) != 0 {
		t.Fatalf("a read named a file that is not a picture: %v", got)
	}
}

// A tool that reads a picture names the file on the agent's machine, and paseo writes the
// line for the picture it kept as an entry of its own: the two are neighbours, and the
// store pairs them so the preview can say which file a picture came from.
func TestAPictureKnowsTheFileItWasReadFrom(t *testing.T) {
	dir := t.TempDir()
	attachments := join(dir, "paseo-attachments")
	if err := os.MkdirAll(attachments, 0o755); err != nil {
		t.Fatal(err)
	}
	attached := join(attachments, "a3f1.png")
	if err := os.WriteFile(attached, mustRead(t, shot(t, 20, 20)), 0o644); err != nil {
		t.Fatal(err)
	}
	source := join(join(dir, "gate-shots"), "after-1800.png")

	r := NewRenderer(true)
	r.SetWidth(60)
	r.Images = newImageStore()
	r.Images.add(attached, mustRead(t, attached))
	r.Cwd = dir
	tl := &Timeline{Entries: []*Entry{
		{Kind: "tool", Tool: &ToolEntry{Name: "read", Status: "completed",
			Detail: ToolDetail{Type: "read", FilePath: source}}},
		{Kind: "assistant", Text: "here it is\n" + attachedLine(attached)},
	}}
	r.Render(tl)
	if got := r.Images.originOf(attached); got != source {
		t.Fatalf("the picture came from %q, want %q", got, source)
	}

	// a second frame pairs it again, and a picture of a prompt keeps its own path
	r.Render(tl)
	if got := r.Images.originOf(attached); got != source {
		t.Fatalf("a second frame gave %q", got)
	}
	other := join(attachments, "b7c2.png")
	if err := os.WriteFile(other, mustRead(t, shot(t, 20, 20)), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Images.add(other, mustRead(t, other))
	r.Render(&Timeline{Entries: []*Entry{
		{Kind: "user", Text: "a prompt with a picture", Images: []string{other}},
	}})
	if got := r.Images.originOf(other); got != "" {
		t.Fatalf("a prompt's own picture took %q from the queue", got)
	}
}
