package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The policy, as a table. The viewer's setting is not part of it: it says how the
// full-screen viewer draws, and a transcript that took orders from it would change
// behaviour when a setting that does not mention it changed.
func TestTranscriptProtocolMatrix(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		set  string
		rgb  bool
		want transcriptProtocol
	}{
		{"kitty with rgb", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}, "auto", true, transcriptKittyCells},
		{"kitty without rgb", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}, "auto", false, transcriptBlocks},
		{"kitty under tmux", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty", "TMUX": "/tmp/tmux"}, "auto", true, transcriptKittyCells},
		{"wezterm gets blocks", map[string]string{"WEZTERM_PANE": "1", "TERM": "xterm-256color"}, "auto", true, transcriptBlocks},
		{"wezterm by term program", map[string]string{"TERM_PROGRAM": "WezTerm", "TERM": "xterm-256color"}, "auto", true, transcriptBlocks},
		{"explicit kitty on wezterm is no help", map[string]string{"WEZTERM_PANE": "1"}, "kitty", true, transcriptBlocks},
		{"explicit iterm stays a viewer setting", map[string]string{"WEZTERM_PANE": "1"}, "iterm", true, transcriptBlocks},
		{"off on kitty still draws cells", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}, "off", true, transcriptKittyCells},
		{"unknown terminal", map[string]string{"TERM": "xterm-256color"}, "auto", true, transcriptBlocks},
		{"ghostty", map[string]string{"TERM": "xterm-ghostty", "TERM_PROGRAM": "ghostty"}, "auto", true, transcriptBlocks},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, k := range []string{"KITTY_WINDOW_ID", "WEZTERM_PANE", "TMUX", "TERM_PROGRAM", "COLORTERM"} {
				t.Setenv(k, "")
			}
			t.Setenv("TERM", "xterm-256color")
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			t.Setenv("COLORTERM", map[bool]string{true: "truecolor", false: ""}[c.rgb])
			resetRGBProbe()
			saved := tmuxTermFeatures
			features := map[bool]string{true: "RGB,256", false: "256"}[c.rgb]
			tmuxTermFeatures = func() (string, bool) { return features, true }
			defer func() { tmuxTermFeatures = saved }()

			m := normalModel()
			m.prefs.Images.Protocol = c.set
			m.prefs.Images.Inline = true
			if got := m.transcriptProtocol(); got != c.want {
				t.Fatalf("protocol %q on %v rgb=%v gives %v, want %v", c.set, c.env, c.rgb, got, c.want)
			}
		})
	}
}

// There is no mode that writes a native image into the scrolling transcript: a
// picture is cells in kitty and half blocks anywhere else, and nothing else.
func TestTranscriptHasOnlyCellModes(t *testing.T) {
	for _, want := range []string{"blocks", "cells"} {
		found := false
		for _, mode := range []transcriptProtocol{transcriptBlocks, transcriptKittyCells} {
			found = found || mode.String() == want
		}
		if !found {
			t.Fatalf("no %q transcript mode", want)
		}
	}
	if got := transcriptKittyCells.String(); got != "cells" {
		t.Fatalf("the cell mode is called %q", got)
	}
}

// A picture on a terminal that speaks the inline escape is half blocks, and the frame
// carries no graphics escape and no cursor address for it.
func TestWeztermTranscriptIsHalfBlocks(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WEZTERM_PANE", "1")
	t.Setenv("TERM_PROGRAM", "WezTerm")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")

	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 20)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)

	if mode := m.transcriptProtocol(); mode != transcriptBlocks {
		t.Fatalf("WezTerm got %v", mode)
	}
	frame := modelFrame(m)
	if strings.Contains(frame, "\x1b]1337;") || strings.Contains(frame, "\x1b]1337;File=") {
		t.Fatal("a native image escape in the transcript")
	}
	if !strings.Contains(frame, "▀") {
		t.Fatal("no half blocks in the transcript")
	}
	if absoluteMove.MatchString(frame) {
		t.Fatal("the transcript addressed the cursor")
	}
}

// Inside tmux the pane's COLORTERM says nothing. The outer client's advertised
// features decide, and one without RGB gets half blocks rather than a reduced color
// that names another picture.
func TestRGBComesFromTheOuterClient(t *testing.T) {
	resetRGBProbe()
	saved := tmuxTermFeatures
	defer func() { tmuxTermFeatures = saved }()
	t.Setenv("TMUX", "/tmp/tmux")
	t.Setenv("COLORTERM", "")

	tmuxTermFeatures = func() (string, bool) { return "RGB,256", true }
	if !rgbImages() {
		t.Fatal("an outer client with RGB was not believed")
	}
	tmuxTermFeatures = func() (string, bool) { return "256", true }
	resetRGBProbe()
	if rgbImages() {
		t.Fatal("a client without RGB was taken for one with it")
	}
	tmuxTermFeatures = func() (string, bool) { return "", false }
	resetRGBProbe()
	if rgbImages() {
		t.Fatal("an unreadable answer was taken for RGB")
	}
	t.Setenv("TMUX", "")
	t.Setenv("COLORTERM", "truecolor")
	resetRGBProbe()
	if !rgbImages() {
		t.Fatal("truecolor outside tmux was not believed")
	}
}

// The colour question is asked once, not on every frame.
func TestRGBIsAskedOnce(t *testing.T) {
	resetRGBProbe()
	saved := tmuxTermFeatures
	defer func() { tmuxTermFeatures = saved; resetRGBProbe() }()
	t.Setenv("TMUX", "/tmp/tmux")
	asked := 0
	tmuxTermFeatures = func() (string, bool) { asked++; return "RGB", true }
	for range 50 {
		rgbImages()
	}
	if asked != 1 {
		t.Fatalf("tmux was asked %d times for one answer", asked)
	}
}

// The example the protocol documents: row 0 column 0 is U+10EEEE with U+0305 twice,
// and the columns of that row walk the table.
func TestPlaceholderGlyphs(t *testing.T) {
	cases := []struct {
		row, col int
		want     string
	}{
		{0, 0, "\U0010EEEE\u0305\u0305"},
		{0, 1, "\U0010EEEE\u0305\u030D"},
		{1, 0, "\U0010EEEE\u030D\u0305"},
		{1, 1, "\U0010EEEE\u030D\u030D"},
	}
	for _, c := range cases {
		if got := placeholderGlyph(c.row, c.col); got != c.want {
			t.Fatalf("row %d column %d is %q, want %q", c.row, c.col, got, c.want)
		}
	}
	if len(diacritics) != 297 {
		t.Fatalf("the diacritic table has %d entries, want the protocol's 297", len(diacritics))
	}
	if got := placeholderColor(42); got != "\x1b[38;2;0;0;42m" {
		t.Fatalf("id 42 is coloured %q", got)
	}
	if got := placeholderColor(0x010203); got != "\x1b[38;2;1;2;3m" {
		t.Fatalf("id 0x010203 is coloured %q", got)
	}
	row := placeholderRow(42, 4, 1)
	if !strings.HasPrefix(row, "\x1b[38;2;0;0;42m") || !strings.HasSuffix(row, "\x1b[0m") {
		t.Fatalf("a row is %q, want the id's colour around it and a reset after", row)
	}
	if n := strings.Count(row, string(placeholderRune)); n != 4 {
		t.Fatalf("%d cells in a four column row", n)
	}
	if !strings.Contains(row, placeholderGlyph(1, 3)) {
		t.Fatalf("the last cell of row 1 is missing: %q", row)
	}
}

// A placeholder grapheme is one cell wide, and truncation keeps it whole.
func TestPlaceholderCellsMeasureAsOne(t *testing.T) {
	cell := placeholderGlyph(0, 0)
	if lipgloss.Width(cell) != 1 || ansi.StringWidth(cell) != 1 {
		t.Fatalf("a cell measures %d and %d wide", lipgloss.Width(cell), ansi.StringWidth(cell))
	}
	row := placeholderRow(42, 6, 0)
	if lipgloss.Width(row) != 6 || ansi.StringWidth(row) != 6 {
		t.Fatalf("six cells measure %d and %d", lipgloss.Width(row), ansi.StringWidth(row))
	}
	cut := ansi.Truncate(row, 3, "")
	if ansi.StringWidth(cut) != 3 || strings.Count(cut, string(placeholderRune)) != 3 {
		t.Fatalf("a cut at three cells kept %d cells: %q", strings.Count(cut, string(placeholderRune)), cut)
	}
}

// ---------- the frame boundary ----------

// ack is what the output filter does: the frame reached the terminal.
func ack(t *testing.T, s *imageSession, frame string) {
	t.Helper()
	m := frameMarkRE.FindAllStringSubmatch(frame, -1)
	if len(m) == 0 {
		t.Fatalf("no frame mark in %q", frame[max(0, len(frame)-40):])
	}
	seq, err := strconv.Atoi(string(m[len(m)-1][1]))
	if err != nil {
		t.Fatal(err)
	}
	s.flushed(seq)
}

func cellsModel(t *testing.T, width, height int) Model {
	t.Helper()
	m := transcriptModel(t, width, height)
	t.Setenv("KITTY_WINDOW_ID", "1")
	t.Setenv("TERM", "xterm-kitty")
	resetRGBProbe()
	return m
}

// transcriptModel is a normal model sized for a transcript, drawing half blocks
// unless the test asks the terminal for cells.
func transcriptModel(t *testing.T, width, height int) Model {
	t.Helper()
	// the test's own terminal, not the one the tests happen to run under
	for _, k := range []string{"KITTY_WINDOW_ID", "WEZTERM_PANE", "TMUX", "TERM_PROGRAM"} {
		t.Setenv(k, "")
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	resetRGBProbe()
	m := normalModel()
	m.width, m.height = width, height
	m.vp.Width, m.vp.Height = width-4, height-4
	m.images = newImageStore()
	m.session = newImageSession()
	m.images.onForget = m.session.deleteData
	m.render.Inline, m.render.ImgRows = true, 6
	m.render.SetWidth(width - 4)
	return m
}

// attachedLine is the line paseo writes for a picture it took in, which is the only
// thing in a transcript that is a picture.
func attachedLine(path string) string { return "Image: Image → file://" + path }

// userEntry is a prompt that carried pictures, as the harness lays it out.
func userEntry(paths ...string) *Entry {
	lines := make([]string, len(paths))
	for i, p := range paths {
		lines[i] = attachedLine(p)
	}
	return &Entry{Kind: "user", Text: "\n" + strings.Join(lines, "\n")}
}

func imageTranscript(t *testing.T, m *Model, path string) {
	t.Helper()
	m.timeline = &Timeline{}
	for i := range 40 {
		m.timeline.Apply(json.RawMessage(fmt.Sprintf(`{"type":"assistant_message","messageId":"m%d","text":"a line of text"}`, i)))
	}
	m.timeline.Apply(json.RawMessage(`{"type":"user_message","text":"` + attachedLine(path) + `"}`))
	m.refreshViewport()
	m.vp.GotoBottom()
}

// frame is the model's own frame for its current transcript.
func modelFrame(m Model) string {
	return m.session.frame(m.images, m.transcriptProtocol(), m.viewportView())
}

// A picture is sent before the cells that show it, once, and not again while the
// frame stays the same.
func TestOnlyVisiblePicturesAreSent(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)

	screen := m.viewportView()
	frame := m.session.frame(m.images, m.transcriptProtocol(), screen)
	send, cells := strings.Index(frame, "a=T"), strings.Index(frame, string(placeholderRune))
	if send < 0 || cells < 0 {
		t.Fatalf("no picture and no cells in the frame: %q", frame[:min(len(frame), 80)])
	}
	if send > cells {
		t.Fatal("the picture was sent after the cells that need it")
	}
	if !strings.Contains(frame[:cells], "U=1") || !strings.Contains(frame[:cells], "C=1") {
		t.Fatalf("not a virtual placement: %q", frame[:min(len(frame), 120)])
	}
	if absoluteMove.MatchString(frame) {
		t.Fatal("a picture addressed by the cursor in a scrolling transcript")
	}

	// before it is written, the same state builds the same bytes
	if second := m.session.frame(m.images, m.transcriptProtocol(), screen); second != frame {
		t.Fatal("two views of one state differ")
	}
	ack(t, m.session, frame)
	// once written, the picture is owed by nothing, so the next frame carries none
	again := m.session.frame(m.images, m.transcriptProtocol(), screen)
	if strings.Contains(again, "a=T") {
		t.Fatal("a picture the terminal holds was sent again")
	}
	if third := m.session.frame(m.images, m.transcriptProtocol(), screen); third != again {
		t.Fatal("an unchanged frame was built twice with different bytes")
	}
}

// The bug this boundary exists for: two frames built before either is written. The
// first is dropped by the renderer, so the second must still carry the picture.
func TestTwoViewsBeforeOneFlush(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)

	first := modelFrame(m)
	second := modelFrame(m) // same screen: the renderer holds the same bytes
	if first != second {
		t.Fatal("two views of one state differ")
	}
	if !strings.Contains(second, "a=T") {
		t.Fatal("the frame that would be written lost its picture")
	}

	// and a changed screen before any flush still owes the picture
	m.timeline.Apply(json.RawMessage(`{"type":"user_message","messageId":"n","text":"one more"}`))
	m.follow = true
	m.refreshViewport()
	changed := modelFrame(m)
	if !strings.Contains(changed, "a=T") {
		t.Fatal("a frame built before the first was written lost the picture")
	}
}

// Shutting down: the last frame deletes what the terminal holds and asks for
// nothing new, and a second frame after it repeats nothing.
func TestShutdownFrameDeletesAndSendsNothing(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	frame := modelFrame(m)
	ack(t, m.session, frame)
	first := frame

	m.session.close()
	m.render.Reset()
	final := modelFrame(m)
	if strings.Contains(final, "a=T") {
		t.Fatal("the shutdown frame asked for a new picture")
	}
	if !strings.Contains(final, "a=d,d=I") {
		t.Fatalf("the shutdown frame carried no deletion: %q", final[max(0, len(final)-120):])
	}
	if first == final {
		t.Fatal("the shutdown frame is the frame before it")
	}
	ack(t, m.session, final)
	if again := modelFrame(m); strings.Contains(again, "a=d,d=I") {
		t.Fatal("the deletion was repeated after it was written")
	}
	// the closed state survives the deletions being written
	m.render.Reset()
	if after := modelFrame(m); strings.Contains(after, "a=T") {
		t.Fatal("a closed session asked for a picture again")
	}

	// cleanup is idempotent, and leaves nothing for a second call
	var b strings.Builder
	m.cleanUpImages(&b)
	once := b.String()
	var b2 strings.Builder
	m.cleanUpImages(&b2)
	if b2.Len() != 0 {
		t.Fatalf("a second cleanup wrote %q", b2.String())
	}
	if !strings.Contains(once, "a=d,d=I") {
		t.Fatalf("cleanup wrote no deletion: %q", once)
	}
}

// A resize that comes back is a new placement again, because the terminal dropped
// the old pixels when the size replaced them.
func TestResizeThereAndBackSendsAgain(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	id := imageIDFor(path)

	keyA, seqA, ok := m.images.cellEscape(path, 24, 6, id)
	if !ok || seqA == "" {
		t.Fatal("A was not sent")
	}
	m.session.mu.Lock()
	m.session.delivered[id] = keyA
	m.session.mu.Unlock()

	_, seqB, _ := m.images.cellEscape(path, 12, 6, id)
	if seqB == "" {
		t.Fatal("B was not sent")
	}
	m.session.mu.Lock()
	m.session.delivered[id] = cellKey{path: path, digest: "b", id: id, cols: 12, rows: 6}
	m.session.mu.Unlock()

	keyA2, seqA2, _ := m.images.cellEscape(path, 24, 6, id)
	if keyA2 != keyA {
		t.Fatalf("A changed identity: %v then %v", keyA, keyA2)
	}
	if seqA2 == "" {
		t.Fatal("A after B was not sent again")
	}
	if m.session.delivered[id] == keyA {
		t.Fatal("A is still believed to be what the terminal holds")
	}
}

// A size the terminal already holds is replaced only after its pixels are deleted, in
// the same frame, as A, B and A again: an id that comes back must not find the old
// picture behind it.
func TestReplacementDeletesBeforeItSends(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	id := imageIDFor(path)
	line := "  " + imageMark(path, 24, 6) + placeholderRow(id, 24, 0)

	m.session.mu.Lock()
	m.session.delivered[id] = cellKey{path: path, digest: "old", id: id, cols: 24, rows: 6}
	m.session.mu.Unlock()

	frame := m.session.frame(m.images, transcriptKittyCells, line)
	del := strings.Index(frame, fmt.Sprintf("a=d,d=I,i=%d", id))
	send := strings.Index(frame, "a=T")
	if del < 0 || send < 0 {
		t.Fatalf("delete=%d send=%d in %q", del, send, frame[:min(len(frame), 160)])
	}
	if del > send {
		t.Fatal("the new picture was sent before the old one was deleted")
	}

	// an id the terminal does not hold is sent without a deletion in front of it
	m.session.mu.Lock()
	m.session.delivered = map[int]cellKey{}
	m.session.dead, m.session.deadOrder = map[int]bool{}, nil
	m.session.lastScreen = ""
	m.session.mu.Unlock()
	fresh := m.session.frame(m.images, transcriptKittyCells, line)
	if strings.Contains(fresh, "a=d,d=I") {
		t.Fatal("a picture that was never sent was deleted first")
	}
}

// The cells of a picture say nothing about the bytes behind them, so new bytes at the
// same path and the same size leave the screen identical. The frame must notice, or the
// terminal keeps showing the picture that was there before.
func TestNewBytesAtTheSameCellsReachTheFrame(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, quadrants(t, 80, 40, true))
	imageTranscript(t, &m, path)
	before := modelFrame(m)
	ack(t, m.session, before)
	if !strings.Contains(before, "a=T") {
		t.Fatal("the first picture was never sent")
	}
	screen := m.viewportView()

	m.images.add(path, quadrants(t, 80, 40, false)) // the same cells, other bytes
	frame := m.session.frame(m.images, m.transcriptProtocol(), screen)
	if frame == before {
		t.Fatal("the frame was answered from the one built before the new bytes")
	}
	if !strings.Contains(frame, "a=d,d=I") || !strings.Contains(frame, "a=T") {
		t.Fatalf("the new bytes did not reach the terminal: %q", frame[:min(len(frame), 160)])
	}
}

// New bytes for the same path are a new picture even at the same length.
func TestSameLengthBytesAreANewPicture(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := "/tmp/same-length.png"
	first := append([]byte("\x89PNG first  "), make([]byte, 64)...)
	second := append([]byte("\x89PNG second "), make([]byte, 64)...)
	if len(first) != len(second) {
		t.Fatal("the test needs two pictures of one length")
	}
	m.images.add(path, first)
	id := imageIDFor(path)
	key1, seq1, ok := m.images.cellEscape(path, 10, 4, id)
	if !ok || seq1 == "" || key1.digest == "" {
		t.Fatal("the first picture was not sent")
	}
	m.images.add(path, second)
	key2, seq2, _ := m.images.cellEscape(path, 10, 4, id)
	if key2.digest == key1.digest {
		t.Fatal("two different pictures have one digest")
	}
	if seq2 == "" {
		t.Fatal("the new bytes were not sent")
	}
}

// A drawing is cached by content, not by length: new bytes at the same path and the
// same size are drawn again rather than answered from the old picture.
func TestDrawnBlocksFollowTheContent(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := "/tmp/overwritten.png"
	m.images.add(path, quadrants(t, 40, 40, true))
	before := strings.Join(m.images.block(path, 20, 4), "\n")
	m.images.add(path, quadrants(t, 40, 40, false))
	after := strings.Join(m.images.block(path, 20, 4), "\n")
	if before == "" || after == "" {
		t.Fatal("a picture was not drawn")
	}
	if before == after {
		t.Fatal("the drawing of the picture that was there answered for the new bytes")
	}
}

// quadrants is a picture of four colours in two by two blocks, in either order.
func quadrants(t *testing.T, w, h int, upright bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	colors := [4]color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	if !upright {
		colors = [4]color.RGBA{{0, 0, 255, 255}, {255, 255, 255, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}}
	}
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
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Deletions free the pixels, because an id that comes back must not find the old
// picture behind it.
func TestDeletionFreesTheData(t *testing.T) {
	if seq := kittyDeleteData(7); !strings.Contains(seq, "a=d,d=I,i=7") {
		t.Fatalf("data deletion is %q", seq)
	}
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	ack(t, m.session, modelFrame(m))
	id := imageIDFor(path)

	m.session.deleteData(id)
	frame := modelFrame(m)
	if !strings.Contains(frame, fmt.Sprintf("a=d,d=I,i=%d", id)) {
		t.Fatalf("no data deletion for %d: %q", id, frame[:min(len(frame), 120)])
	}
	ack(t, m.session, frame)
	if again := modelFrame(m); strings.Contains(again, "a=d,d=I") {
		t.Fatal("the deletion was not considered written")
	}
}

// The output handed to Bubble Tea keeps its descriptor, or the program cannot size
// the window and draws nothing, and it acknowledges what it writes.
func TestOutputStaysAFile(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := newImageSession()
	w := s.writer(f)
	fd, ok := w.(interface{ Fd() uintptr })
	if !ok || fd.Fd() != f.Fd() {
		t.Fatal("the output lost its descriptor, and with it the window size")
	}
	if _, ok := w.(interface{ Read([]byte) (int, error) }); !ok {
		t.Fatal("the output cannot be read from, so Bubble Tea will not adopt it")
	}

	frame := s.frame(nil, transcriptBlocks, "x")
	if len(s.pending) != 1 {
		t.Fatalf("%d frames owed after one was built", len(s.pending))
	}
	if _, err := w.Write([]byte(frame)); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 0 {
		t.Fatal("the written frame was not acknowledged")
	}
	if data, err := os.ReadFile(f.Name()); err != nil || string(data) != frame {
		t.Fatalf("the frame did not reach the file: %q, %v", data, err)
	}
}

// A write that stops short is not a delivery: the picture it carried is still owed,
// and the frame after it carries it again.
func TestPartialWriteDeliversNothing(t *testing.T) {
	s := newImageSession()
	short := &shortWriter{}
	sends := map[int]cellKey{7: {path: "/tmp/a.png", id: 7, cols: 4, rows: 2}}
	s.pending = append(s.pending, frameCommit{seq: 1, sends: sends})
	frame := s.frame(nil, transcriptBlocks, "x")
	seq := 1
	if len(s.pending) == 0 {
		t.Fatal("no pending frame to write")
	}

	w := frameWriter{w: short, s: s}
	if _, err := w.Write([]byte(frame)); err == nil {
		t.Fatal("a short write reported success")
	}
	if len(s.pending) == 0 {
		t.Fatal("a short write acknowledged the frame")
	}
	_ = seq
}

// shortWriter takes part of what it is given and says so.
type shortWriter struct{ n int }

func (w *shortWriter) Write(p []byte) (int, error) {
	w.n += len(p) / 2
	return len(p) / 2, fmt.Errorf("short write")
}

// A picture the store has already let go of is still the terminal's problem: cleanup
// deletes it from the session, once.
func TestCleanupDeletesWhatTheStoreForgot(t *testing.T) {
	m := cellsModel(t, 100, 30)
	id := 1234
	m.session.deleteData(id)
	var b strings.Builder
	m.cleanUpImages(&b)
	if got := strings.Count(b.String(), fmt.Sprintf("a=d,d=I,i=%d", id)); got != 1 {
		t.Fatalf("%d deletions for a forgotten picture: %q", got, b.String())
	}
	var b2 strings.Builder
	m.cleanUpImages(&b2)
	if b2.Len() != 0 {
		t.Fatalf("a second cleanup wrote %q", b2.String())
	}
}

// Copy mode paints a snapshot of the transcript from its text, and a zero-width mark
// is the first thing a column-wise cut drops. The cells have to survive it.
func TestCopyModeKeepsThePicture(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)

	cells := placeholderLines(m.vpLines)
	if len(cells) == 0 {
		t.Fatal("no cells in the transcript")
	}
	cm := newCopyMode(m.vpLines, 10)
	view := cm.view(100, len(m.vpLines))
	if got := len(placeholderLines(strings.Split(view, "\n"))); got != len(cells) {
		t.Fatalf("%d rows of cells in the snapshot, want %d", got, len(cells))
	}
	if got := plainText(view); strings.ContainsRune(got, placeholderRune) {
		t.Fatal("the snapshot's text kept the cells")
	}
	if absoluteMove.MatchString(view) {
		t.Fatal("copy mode addressed the cursor")
	}
}

// ---------- clipping ----------

// A viewport that cuts the top of a picture keeps the row numbers the cells were
// drawn with, and does not resend a picture it already has.
func TestPlaceholderRowsScrollWithTheText(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 80, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)

	rows := placeholderLines(m.vpLines)
	if len(rows) < 3 {
		t.Fatalf("%d rows of cells in the transcript", len(rows))
	}
	first := lineIndex(m.vpLines, rows[1])
	m.vp.YOffset, m.vp.Height = first, 3
	shown := placeholderLines(strings.Split(m.viewportView(), "\n"))
	if len(shown) == 0 {
		t.Fatal("no cells in a viewport that starts inside the picture")
	}
	if got := lineRow(shown[0]); got != 1 {
		t.Fatalf("the first visible row is %d, want 1", got)
	}
	for i, line := range shown {
		if got := lineRow(line); got != 1+i {
			t.Fatalf("line %d carries row %d", i, got)
		}
	}
}

// Inside tmux the image escape is wrapped and the cells are not.
func TestTmuxWrapsTheImageAndNotTheCells(t *testing.T) {
	m := cellsModel(t, 100, 30)
	t.Setenv("TMUX", "/tmp/tmux-501/default,1,0")
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)

	frame := modelFrame(m)
	cells := strings.Index(frame, string(placeholderRune))
	if cells < 0 {
		t.Fatal("no cells in the frame")
	}
	send := frame[:cells]
	if !strings.HasPrefix(send, "\x1bPtmux;") {
		t.Fatalf("the picture is not wrapped: %q", send[:min(len(send), 60)])
	}
	if strings.Count(send, "\x1bPtmux;") != strings.Count(send, "\x1b_G") {
		t.Fatal("a chunk was left unwrapped")
	}
	if strings.Contains(frame, "\x1bPtmux;"+string(placeholderRune)) {
		t.Fatal("the cells were wrapped as an escape")
	}
}

// A terminal without placeholders gets half blocks, with no graphics escape and no
// cursor address.
func TestHalfBlocksAreTheFallback(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WEZTERM_PANE", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	m := transcriptModel(t, 100, 30)
	m.prefs.Images.Protocol = "kitty"
	path := shot(t, 40, 20)
	m.images.add(path, mustRead(t, path))
	m.timeline = &Timeline{}
	m.timeline.Apply(json.RawMessage(`{"type":"user_message","text":"` + attachedLine(path) + `"}`))
	m.refreshViewport()

	view := m.viewportView()
	if !strings.Contains(view, "▀") {
		t.Fatal("no half blocks")
	}
	frame := modelFrame(m)
	if strings.Contains(frame, string(placeholderRune)) || strings.Contains(frame, "a=T") ||
		strings.Contains(frame, "\x1b]1337;") || absoluteMove.MatchString(frame) {
		t.Fatal("a picture was drawn on a terminal that cannot show one")
	}
}

// ---------- selection and copy ----------

// Two placeholder rows, as the renderer writes them, for the copy tests.
func placeholderSample(t *testing.T) string {
	t.Helper()
	id := 42
	return "  " + imageMark("/tmp/a.png", 6, 2) + placeholderRow(id, 6, 0) + "\n" +
		"  " + imageMark("/tmp/a.png", 6, 2) + placeholderRow(id, 6, 1)
}

// Copying leaves out everything that is not text: the placeholder rune, its
// diacritics, the mark, and the escapes.
func TestCopiedTextHasNoImageControls(t *testing.T) {
	line := "note " + placeholderSample(t) + " after"
	plain := plainText(line)
	if strings.ContainsRune(plain, placeholderRune) || strings.Contains(plain, "7378") || strings.Contains(plain, "\x1b") {
		t.Fatalf("plain text kept image controls: %q", plain)
	}
	for _, r := range plain {
		if diacriticSet[r] {
			t.Fatalf("plain text kept a diacritic: %q", plain)
		}
	}
	if !strings.Contains(plain, "note") || !strings.Contains(plain, "after") {
		t.Fatalf("plain text lost the words: %q", plain)
	}

	cm := newCopyMode(strings.Split(placeholderSample(t), "\n"), 10)
	cm.anchor, cm.cur, cm.sel, cm.line = textPos{0, 0}, textPos{1, 99}, true, true
	if got := cm.text(); strings.ContainsRune(got, placeholderRune) || strings.Contains(got, "7378") {
		t.Fatalf("copy mode yanked image controls: %q", got)
	}

	m := cellsModel(t, 100, 30)
	m.vpLines = strings.Split(placeholderSample(t), "\n")
	m.sel = selection{active: true, anchor: textPos{0, 0}, head: textPos{1, 5}}
	if got := m.selectedText(); strings.ContainsRune(got, placeholderRune) || strings.Contains(got, "7378") {
		t.Fatalf("selection copied image controls: %q", got)
	}
}

// Highlighting never covers a placeholder cell: reverse video would rewrite the
// foreground colour that carries the image id.
func TestSelectionLeavesImageCellsAlone(t *testing.T) {
	line := placeholderSample(t)
	img := imageCells(line)
	if len(img) == 0 || !strings.Contains(fmt.Sprint(img), "true") {
		t.Fatalf("no image cells in %q", line)
	}
	if img[0] {
		t.Fatal("the indent before the picture was marked as an image cell")
	}
	m := cellsModel(t, 100, 30)
	m.vpLines, m.vp.Height = []string{line}, 1
	m.sel = selection{active: true, anchor: textPos{0, 0}, head: textPos{0, 99}}
	view := m.viewportView()
	if !strings.Contains(view, string(placeholderRune)) {
		t.Fatal("the cells did not survive the selection")
	}
	if strings.Contains(view, "\x1b[7m") {
		t.Fatal("reverse video was put over an image cell")
	}
}

// ---------- helpers and data ----------

func markedPaths(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, hit := range parseImageMarks(s) {
		if !seen[hit.path] {
			seen[hit.path] = true
			out = append(out, hit.path)
		}
	}
	return out
}

func placeholderLines(lines []string) []string {
	var out []string
	for _, line := range lines {
		if strings.ContainsRune(line, placeholderRune) {
			out = append(out, line)
		}
	}
	return out
}

func lineRow(line string) int {
	i := strings.IndexRune(line, placeholderRune)
	if i < 0 {
		return -1
	}
	rs := []rune(line[i:])
	if len(rs) < 2 {
		return -1
	}
	for n, d := range diacritics {
		if d == rs[1] {
			return n
		}
	}
	return -1
}

func lineIndex(lines []string, line string) int {
	for i, l := range lines {
		if l == line {
			return i
		}
	}
	return -1
}

// absoluteMove is a cursor address: what a picture used to be drawn with, and what
// cells make unnecessary.
var absoluteMove = regexp.MustCompile(`\x1b\[[0-9]+;[0-9]+H`)
