package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// previewSince puts the preview up on a picture the store already holds.
func previewSince(t *testing.T, m Model, path string) Model {
	t.Helper()
	m.images.add(path, mustRead(t, path))
	m.preview = &imagePreview{paths: []string{path}, base: m.transcriptScreen(), offset: m.vp.YOffset}
	m.overlay = ovImage
	return m
}

// The popup is most of the window, centred, with the transcript still in view around it.
func TestPreviewIsAPopupOverTheTranscript(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m = previewSince(t, m, path)

	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) != 30 {
		t.Fatalf("%d lines, want the window's 30", len(lines))
	}
	for i, line := range lines {
		if got := ansi.StringWidth(line); got != 100 {
			t.Fatalf("line %d is %d columns wide, want 100: %q", i, got, line)
		}
	}

	box := m.previewBox()
	if box.W != 90 {
		t.Fatalf("the popup is %d columns wide, want 90 of 100", box.W)
	}
	if box.H != 27 {
		t.Fatalf("the popup is %d rows tall, want 27 of 30", box.H)
	}
	if box.X != 5 || box.Y != 1 {
		t.Fatalf("the popup starts at %d,%d, want it centred at 5,1", box.X, box.Y)
	}
	if got := ansi.Cut(lines[box.Y], box.X, box.X+box.W); !strings.HasPrefix(ansi.Strip(got), "┌") {
		t.Fatalf("no top border on row %d: %q", box.Y, ansi.Strip(got))
	}
	if got := ansi.Cut(lines[box.Y+box.H-1], box.X, box.X+box.W); !strings.HasPrefix(ansi.Strip(got), "└") {
		t.Fatalf("no bottom border on row %d: %q", box.Y+box.H-1, ansi.Strip(got))
	}
	title := ansi.Strip(ansi.Cut(lines[box.Y+1], box.X, box.X+box.W))
	if !strings.Contains(title, "shot.png") || !strings.Contains(title, "1/1") {
		t.Fatalf("title line is %q", title)
	}
	hint := ansi.Strip(ansi.Cut(lines[box.Y+box.H-2], box.X, box.X+box.W))
	if !strings.Contains(hint, "esc close") {
		t.Fatalf("the hint line is %q", hint)
	}
	if !strings.Contains(view, "▀") {
		t.Fatal("no picture")
	}
	// the transcript is still there around the popup
	outside := 0
	for i, line := range lines {
		if i >= box.Y && i < box.Y+box.H {
			continue
		}
		if strings.TrimSpace(ansi.Strip(line)) != "" {
			outside++
		}
	}
	if outside == 0 {
		t.Fatal("the popup took the whole screen")
	}
}

// A window too short for the box still gets exactly its own number of lines.
func TestPreviewFitsASmallWindow(t *testing.T) {
	for _, size := range [][2]int{{20, 1}, {20, 2}, {20, 3}, {6, 4}, {4, 8}} {
		m := transcriptModel(t, size[0], size[1])
		path := shot(t, 40, 40)
		m = previewSince(t, m, path)
		lines := strings.Split(m.View(), "\n")
		if len(lines) != size[1] {
			t.Fatalf("%dx%d drew %d lines", size[0], size[1], len(lines))
		}
	}
}

// The transcript under the popup is the frame the preview opened over, so what arrives
// while it is up does not move under the picture.
func TestPreviewKeepsTheTranscriptStill(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	first, second := shot(t, 40, 40), shot(t, 30, 30)
	m.images.add(first, mustRead(t, first))
	m.images.add(second, mustRead(t, second))
	imageTranscript(t, &m, first)
	m.openPreview()
	opened := m.View()

	m.timeline.Apply(json.RawMessage(`{"type":"assistant_message","messageId":"new","text":"something new arrives"}`))
	m.refreshViewport()
	if got := m.View(); got != opened {
		t.Fatal("the transcript moved under the preview")
	}
	// and the picture that arrived is not on the screen either
	if strings.Contains(opened, "something new arrives") {
		t.Fatal("the preview drew the live transcript")
	}
}

// The title says which picture of how many, and next and previous walk the list.
func TestPreviewStepsThroughThePictures(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	first, second := shot(t, 40, 40), shot(t, 30, 30)
	m.images.add(first, mustRead(t, first))
	m.images.add(second, mustRead(t, second))
	m.preview = &imagePreview{paths: []string{first, second}}
	m.overlay = ovImage

	if !strings.Contains(previewTitle(m), "1/2") {
		t.Fatalf("the first picture is not the first of two: %q", previewTitle(m))
	}
	for _, key := range []string{"n", "l", "j"} {
		m.previewKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		if !strings.Contains(previewTitle(m), "2/2") {
			t.Fatalf("%q did not step to the second picture", key)
		}
		m.previewKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	}
	for _, key := range []tea.KeyMsg{{Type: tea.KeyRight}, {Type: tea.KeyDown}} {
		m.previewKey(key)
		if !strings.Contains(previewTitle(m), "2/2") {
			t.Fatalf("%q did not step to the second picture", key.String())
		}
		m.previewKey(tea.KeyMsg{Type: tea.KeyLeft})
	}
	if !strings.Contains(previewTitle(m), "1/2") {
		t.Fatal("previous did not come back to the first")
	}
	if !strings.Contains(m.View(), "shot.png") {
		t.Fatal("the title lost the path")
	}
}

// Every way out closes it, and the transcript comes back.
func TestEveryPreviewClosePath(t *testing.T) {
	keys := []tea.KeyMsg{
		{Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune("q")},
		{Type: tea.KeyEnter}, {Type: tea.KeyRunes, Runes: []rune("i")},
		{Type: tea.KeyRunes, Runes: []rune("I")},
	}
	for _, k := range keys {
		m := transcriptModel(t, 100, 30)
		path := shot(t, 40, 40)
		m = previewSince(t, m, path)
		m.previewKey(k)
		if m.overlay == ovImage || m.preview != nil {
			t.Fatalf("%q did not close the preview", k.String())
		}
		if view := m.View(); strings.Contains(view, "esc close") {
			t.Fatalf("%q left the preview on the screen", k.String())
		}
	}
}

// A click beside the picture closes the preview, and a click on it does not.
func TestPreviewClosesOnAClickOutsideThePicture(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m = previewSince(t, m, path)

	inside := m.previewRect()
	if inside.W < 1 || inside.H < 1 {
		t.Fatalf("the picture has no rectangle: %+v", inside)
	}
	next, _ := m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
		X: inside.X + 1, Y: inside.Y + 1})
	if mm := next.(Model); mm.overlay != ovImage {
		t.Fatal("a click on the picture closed the preview")
	}

	next, _ = m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: 0, Y: 0})
	if mm := next.(Model); mm.overlay == ovImage {
		t.Fatal("a click on the border did not close the preview")
	}
}

// The transcript keeps its place: a preview opened while following the newest entry
// comes back to it, and one opened after scrolling up comes back to that line.
func TestPreviewRestoresScrollAndFollow(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	m.layout()
	imageTranscript(t, &m, path)

	if !m.vp.AtBottom() {
		t.Fatal("the transcript did not start at its newest line")
	}
	m.openPreview()
	if m.preview == nil || !m.preview.follow {
		t.Fatal("the preview forgot that the transcript was following")
	}
	m.closePreview()
	if !m.follow || !m.vp.AtBottom() {
		t.Fatal("closing the preview did not come back to the end")
	}

	m.vp.LineUp(10)
	m.follow = false
	was := m.vp.YOffset
	m.timeline.Apply(json.RawMessage(`{"type":"assistant_message","messageId":"later","text":"something new arrives"}`))
	m.openPreview() // the content grows while the preview is open
	for range 3 {
		m.timeline.Apply(json.RawMessage(`{"type":"assistant_message","messageId":"more","text":"and more"}`))
	}
	m.closePreview()
	if m.follow {
		t.Fatal("a preview opened above the end came back following")
	}
	if m.vp.YOffset != was {
		t.Fatalf("the transcript came back to line %d, want %d", m.vp.YOffset, was)
	}
}

// A click on a thumbnail opens that picture, at its place in the list.
func TestClickOpensTheClickedPicture(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	first, second := shot(t, 40, 40), shot(t, 30, 30)
	m.images.add(first, mustRead(t, first))
	m.images.add(second, mustRead(t, second))
	m.timeline = &Timeline{}
	m.timeline.push(userEntry(first, second))
	m.refreshViewport()

	regions := m.render.Regions
	if len(regions) != 2 {
		t.Fatalf("%d regions for two pictures in one entry", len(regions))
	}
	if regions[0].Path != first || regions[1].Path != second {
		t.Fatalf("regions are %v and %v", regions[0].Path, regions[1].Path)
	}
	if regions[0].End > regions[1].Start && regions[0].Start != regions[1].Start {
		t.Fatalf("the two pictures overlap: %+v %+v", regions[0], regions[1])
	}

	ox, oy := m.vpOrigin()
	for i, r := range regions {
		x, y := ox+r.X+1, oy+r.Start-m.vp.YOffset+1
		path, ok := m.imageAt(x, y)
		if !ok || path != r.Path {
			t.Fatalf("picture %d was not under its own cells: %q %v at %d,%d", i, path, ok, x, y)
		}
	}

	next, _ := m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
		X: ox + regions[1].X + 1, Y: oy + regions[1].Start - m.vp.YOffset + 1})
	mm := next.(Model)
	if mm.overlay != ovImage || mm.preview == nil {
		t.Fatal("a click on a thumbnail did not open the preview")
	}
	if got := mm.preview.path(); got != second {
		t.Fatalf("the preview opened %q, want the picture that was clicked %q", got, second)
	}
}

// The hit test goes through the sidebar and the transcript's own origin, and follows
// the viewport's scroll position and edge.
func TestHitTestMapsTheViewport(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	m.layout()

	if m.sidebarW() == 0 {
		t.Fatal("the test needs a sidebar to map through")
	}
	r := m.render.Regions[len(m.render.Regions)-1]
	ox, oy := m.vpOrigin()

	// the sidebar is not the transcript
	if _, ok := m.imageAt(0, oy+r.Start-m.vp.YOffset); ok {
		t.Fatal("a cell in the sidebar answered for a picture")
	}
	// the header is not the transcript either
	if _, ok := m.imageAt(ox+r.X, 0); ok {
		t.Fatal("a cell above the transcript answered for a picture")
	}
	// and the cells that hold it do
	if got, ok := m.imageAt(ox+r.X, oy+r.Start-m.vp.YOffset); !ok || got != path {
		t.Fatalf("the picture's own cell answered %q %v", got, ok)
	}

	// scrolled so the picture starts above the viewport, the part still shown is
	// still a target, and the row a picture used to hold is not
	line := r.Start + 2
	m.vp.YOffset = line
	if got, ok := m.imageAt(ox+r.X, oy); !ok || got != path {
		t.Fatalf("the visible part of a scrolled picture answered %q %v", got, ok)
	}
	m.vp.YOffset = r.End + 5
	if _, ok := m.imageAt(ox+r.X, oy); ok {
		t.Fatal("a row the picture no longer covers answered for it")
	}
}

// A picture the viewport cuts keeps its rectangle: clicking the cells that are left
// opens it, and the part below the screen is not a target anywhere else.
func TestHitTestClipsAtTheViewport(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	m.layout()

	r := m.render.Regions[len(m.render.Regions)-1]
	ox, oy := m.vpOrigin()
	m.vp.YOffset = r.Start
	last := r.End - r.Start - 1

	if got, ok := m.imageAt(ox+r.X+1, oy+last); !ok || got != path {
		t.Fatalf("the last visible row of the picture answered %q %v", got, ok)
	}
	if _, ok := m.imageAt(ox+r.X+1, oy+last+1); ok {
		t.Fatal("the row under the picture answered for it")
	}
	if _, ok := m.imageAt(ox+r.X+r.W, oy+1); ok {
		t.Fatal("the column after the picture answered for it")
	}
}

// Hovering a picture shows a hint at most: it never opens the preview.
func TestHoverDoesNotOpenThePreview(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	m.layout()

	r := m.render.Regions[len(m.render.Regions)-1]
	ox, oy := m.vpOrigin()
	next, _ := m.update(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonNone,
		X: ox + r.X + 1, Y: oy + r.Start - m.vp.YOffset + 1})
	mm := next.(Model)
	if mm.overlay == ovImage || mm.preview != nil {
		t.Fatal("a hover opened the preview")
	}
	if mm.sel.dragging {
		t.Fatal("a hover started a drag")
	}
}

// A click that is not on a picture selects text, as it always did.
func TestClickElsewhereSelectsText(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	m.layout()

	ox, oy := m.vpOrigin()
	row := -1
	for i := range m.vp.Height {
		if _, ok := m.imageAt(ox+2, oy+i); !ok {
			row = oy + i // the first row of the viewport that holds text
			break
		}
	}
	if row < 0 {
		t.Fatal("no text in the viewport")
	}
	next, _ := m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
		X: ox + 2, Y: row})
	mm := next.(Model)
	if mm.overlay == ovImage {
		t.Fatal("a click on text opened the preview")
	}
	if !mm.sel.active || !mm.sel.dragging {
		t.Fatal("a click on text did not start a selection")
	}
}

// A half-block thumbnail is a hit region too, so the click works on a terminal that
// never sees a native image.
func TestHalfBlocksHaveHitRegions(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("WEZTERM_PANE", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	m.layout()

	r := m.render.Regions[len(m.render.Regions)-1]
	if r.Path != path || r.W < 2 || r.End == r.Start {
		t.Fatalf("the block has no rectangle: %+v", r)
	}
	if r.W > m.vp.Width {
		t.Fatalf("the rectangle is %d columns wide in a %d column viewport", r.W, m.vp.Width)
	}
	if got, ok := m.imageAt(m.vpOrigin()); ok && got != "" {
		t.Fatal("the first cell of the viewport answered for a picture")
	}
	ox, oy := m.vpOrigin()
	if got, ok := m.imageAt(ox+r.X, oy+r.Start-m.vp.YOffset); !ok || got != path {
		t.Fatalf("the block's own cell answered %q %v", got, ok)
	}
}

// ---------- the terminal's own graphics ----------

// kittyPreviewModel is a model whose terminal speaks the kitty graphics protocol.
func kittyPreviewModel(t *testing.T, width, height int) Model {
	t.Helper()
	m := transcriptModel(t, width, height)
	t.Setenv("KITTY_WINDOW_ID", "1")
	t.Setenv("TERM", "xterm-kitty")
	resetRGBProbe()
	m.prefs.Images.Protocol = "auto"
	return m
}

// The picture is placed from its own line: the escape is spliced where the picture
// starts, the cursor is already there, and nothing addresses the screen.
func TestNativePreviewPlacesFromItsOwnLine(t *testing.T) {
	m := kittyPreviewModel(t, 100, 30)
	path := shot(t, 60, 40)
	m = previewSince(t, m, path)

	view := m.View()
	at := strings.Index(view, "\x1b_Ga=T")
	if at < 0 {
		t.Fatal("no placement in the preview")
	}
	rect := m.previewRect()
	if rect.W < 2 || rect.H < 2 {
		t.Fatalf("the picture has no rectangle: %+v", rect)
	}
	if got := strings.Count(view[:at], "\n"); got != rect.Y {
		t.Fatalf("the escape is on screen row %d, want the picture's row %d", got, rect.Y)
	}
	line := strings.Split(view, "\n")[rect.Y]
	before := line[:strings.Index(line, "\x1b_Ga=T")]
	if got := ansi.StringWidth(before); got != rect.X {
		t.Fatalf("the escape is at column %d, want the picture's %d", got, rect.X)
	}
	if strings.Contains(view, "\x1b[2J") || absoluteMove.MatchString(view) {
		t.Fatal("the preview addressed the screen")
	}
	if line := strings.Split(view, "\n")[rect.Y]; ansi.Truncate(line, 100, "") != line {
		t.Fatal("the renderer would cut the picture out of its line")
	}
	start := strings.LastIndex(view[:at], "\x1b_G")
	esc := view[start:]
	esc = esc[:strings.Index(esc[strings.Index(esc, "a=T"):], "\x1b\\")+strings.Index(esc, "a=T")]
	for _, want := range []string{"C=1", "c=" + strconv.Itoa(rect.W), "r=" + strconv.Itoa(rect.H), "q=2"} {
		if !strings.Contains(esc, want) {
			t.Fatalf("the placement is missing %q: %.120q", want, esc)
		}
	}
	// the delete comes first, so the id never finds the picture that was there
	if del := strings.Index(esc, "a=d,d=I"); del < 0 || del > strings.Index(esc, "a=T") {
		t.Fatalf("no deletion before the placement: %.120q", esc)
	}

	// every line is the window's width, so the renderer adds no erase after the line
	// the picture starts on
	for i, l := range strings.Split(view, "\n") {
		if got := ansi.StringWidth(l); got != 100 {
			t.Fatalf("line %d is %d columns wide", i, got)
		}
	}
	// and the rows the picture owns are blank, inside the border
	box := m.previewBox()
	for row := rect.Y + 1; row < rect.Y+rect.H; row++ {
		inner := ansi.Cut(strings.Split(view, "\n")[row], box.X, box.X+box.W)
		if stripped := ansi.Strip(inner); strings.Trim(stripped, "│ ") != "" {
			t.Fatalf("row %d holds %q, not the picture's", row, stripped)
		}
	}
}

// A terminal that speaks the protocol is asked once per picture, not once per frame.
func TestNativePreviewSendsOnce(t *testing.T) {
	m := kittyPreviewModel(t, 100, 30)
	path := shot(t, 60, 40)
	m = previewSince(t, m, path)

	first := m.View()
	if !strings.Contains(first, "a=T") {
		t.Fatal("no picture in the preview")
	}
	if second := m.View(); second != first {
		t.Fatal("an unchanged preview was built twice with different bytes")
	}
}

// Half blocks on a terminal that cannot draw the picture, and the protocol setting is
// the only thing consulted besides the environment.
func TestPreviewProtocolMatrix(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		set  string
		want protocol
	}{
		{"kitty", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}, "auto", protoKitty},
		{"kitty by term", map[string]string{"TERM": "xterm-kitty"}, "auto", protoKitty},
		{"ghostty", map[string]string{"TERM": "xterm-ghostty", "TERM_PROGRAM": "ghostty"}, "auto", protoKitty},
		{"wezterm places after the frame", map[string]string{"WEZTERM_PANE": "1", "TERM": "xterm-256color"}, "auto", protoKittyTail},
		{"wezterm by term program", map[string]string{"TERM_PROGRAM": "WezTerm"}, "auto", protoKittyTail},
		{"iterm is refused", map[string]string{"TERM_PROGRAM": "iTerm.app"}, "iterm", protoNone},
		{"unknown terminal", map[string]string{"TERM": "xterm-256color"}, "auto", protoNone},
		{"half blocks asked for", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}, "iterm", protoNone},
		{"forced kitty on wezterm", map[string]string{"WEZTERM_PANE": "1"}, "kitty", protoKittyTail},
		{"off on kitty", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-kitty"}, "off", protoNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, k := range []string{"KITTY_WINDOW_ID", "WEZTERM_PANE", "TMUX", "TERM_PROGRAM"} {
				t.Setenv(k, "")
			}
			t.Setenv("TERM", "xterm-256color")
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			m := normalModel()
			m.prefs.Images.Protocol = c.set
			if got := m.imageProtocol(); got != c.want {
				t.Fatalf("protocol %q on %v gives %v, want %v", c.set, c.env, got, c.want)
			}
		})
	}
}

// WezTerm keeps a picture in the cells it covers, so it is placed after the frame has
// been written: the picture's rows hold nothing but spaces, and the placement is the
// last thing in the frame.
func TestWeztermPreviewPlacesAfterTheFrame(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	t.Setenv("WEZTERM_PANE", "1")
	t.Setenv("TERM_PROGRAM", "WezTerm")
	path := shot(t, 60, 40)
	m = previewSince(t, m, path)

	view := m.View()
	at := strings.Index(view, "\x1b_Ga=T")
	if at < 0 {
		t.Fatal("no placement in the preview")
	}
	if strings.Contains(view, "\x1b]1337;") {
		t.Fatal("the iTerm2 escape, which this terminal cannot take back")
	}
	rect := m.previewRect()
	if got := strings.Count(view[:at], "\n"); got != len(strings.Split(view, "\n"))-1 {
		t.Fatalf("the placement is on row %d, not after the frame's last", got)
	}
	// the move to the picture's corner is relative: no row of the screen is named
	if absoluteMove.MatchString(view) {
		t.Fatal("the preview addressed a row of the screen")
	}
	if up := ansi.CursorUp(m.height - 1 - rect.Y); !strings.Contains(view, up) {
		t.Fatalf("no move up %d rows to the picture's corner", m.height-1-rect.Y)
	}
	if fwd := ansi.CursorForward(rect.X); !strings.Contains(view, fwd) {
		t.Fatalf("no move forward %d columns to the picture's corner", rect.X)
	}
	// the picture's own rows are blank, so nothing was written into them after it
	box := m.previewBox()
	for row := rect.Y; row < rect.Y+rect.H; row++ {
		inner := ansi.Cut(strings.Split(view, "\n")[row], box.X, box.X+box.W)
		if stripped := ansi.Strip(inner); strings.Trim(stripped, "│ ") != "" {
			t.Fatalf("row %d holds %q, not the picture's", row, stripped)
		}
	}
	if !strings.Contains(view[at:], "C=1") {
		t.Fatal("the cursor would move and lose the corner")
	}
	// the renderer cuts a line wider than the window, and a full-width line is exactly
	// what this one is: the placement has to survive that cut
	line := view[strings.LastIndex(view[:at], "\n")+1:]
	if got := ansi.Truncate(line, 100, ""); got != line {
		t.Fatal("the renderer would cut the placement off its line")
	}
	// and it is still drawn once, not once per frame
	if second := m.View(); second != view {
		t.Fatal("an unchanged preview was built twice with different bytes")
	}
}

// Opening, stepping, resizing and closing a native picture all erase the screen first,
// so the next frame is written in full and no part of the old one is left.
func TestNativePreviewClearsOnEveryTransition(t *testing.T) {
	isClear := func(t *testing.T, cmd tea.Cmd) {
		t.Helper()
		if cmd == nil {
			t.Fatal("no command, so nothing clears the screen")
		}
		if msg := cmd(); msg != tea.ClearScreen() {
			t.Fatalf("the transition sent %T, not a clear", msg)
		}
	}
	m := kittyPreviewModel(t, 100, 30)
	first, second := shot(t, 60, 40), shot(t, 40, 40)
	m.images.add(first, mustRead(t, first))
	m.images.add(second, mustRead(t, second))
	m.timeline = &Timeline{}
	m.timeline.push(userEntry(first, second))
	m.layout()

	ox, oy := m.vpOrigin()
	row := -1
	for i := range m.vp.Height {
		if p, ok := m.imageAt(ox+2, oy+i); ok && p == second {
			row = i + oy
			break
		}
	}
	if row < 0 {
		t.Fatal("no thumbnail to click")
	}
	next, open := m.update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: ox + 2, Y: row})
	isClear(t, open)
	open2 := next.(Model)
	if open2.overlay != ovImage {
		t.Fatal("the click did not open the preview")
	}

	isClear(t, open2.previewStep(1))

	next, resize := open2.update(tea.WindowSizeMsg{Width: 90, Height: 24})
	if resize == nil {
		t.Fatal("no clear on a resize")
	}
	if lines := strings.Split(next.(Model).View(), "\n"); len(lines) != 24 {
		t.Fatalf("%d lines after the resize, want 24", len(lines))
	}
	isClear(t, open2.closePreview())
}

// Closing a native preview deletes the picture by id, and the frame that follows
// carries the deletion out.
func TestNativePreviewDeletesOnClose(t *testing.T) {
	m := kittyPreviewModel(t, 100, 30)
	path := shot(t, 60, 40)
	m = previewSince(t, m, path)
	if !strings.Contains(m.View(), "\x1b_Ga=T") {
		t.Fatal("no picture in the preview")
	}
	m.closePreview()

	frame := m.View()
	if !strings.Contains(frame, fmt.Sprintf("a=d,d=I,i=%d", imageID)) {
		t.Fatal("the picture the preview placed was not deleted")
	}
	if strings.Contains(frame, "a=T") {
		t.Fatal("the transcript asked for a picture after the preview closed")
	}
}

// A half-block preview has nothing to delete, so it asks for no clear either.
func TestHalfBlockPreviewClearsNothing(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 60, 40)
	m.images.add(path, mustRead(t, path))
	m.preview = &imagePreview{paths: []string{path}}
	m.overlay = ovImage
	if cmd := m.clearForPicture(); cmd != nil {
		t.Fatal("a screen was cleared for half blocks")
	}
	if cmd := m.closePreview(); cmd != nil {
		t.Fatal("closing half blocks cleared the screen")
	}
}

// previewTitle is the popup's title line, without escapes.
func previewTitle(m Model) string {
	box := m.previewBox()
	lines := strings.Split(m.View(), "\n")
	if box.Y+1 >= len(lines) {
		return ""
	}
	return ansi.Strip(ansi.Cut(lines[box.Y+1], box.X, box.X+box.W))
}

// The transcript behind the popup is drawn in half blocks even on the terminal whose
// transcript is placeholder cells: those cells named pictures the preview has just
// taken out of the terminal.
func TestPreviewStillIsCellsOfText(t *testing.T) {
	m := cellsModel(t, 100, 30)
	path := shot(t, 40, 40)
	m.images.add(path, mustRead(t, path))
	imageTranscript(t, &m, path)
	if m.transcriptProtocol() != transcriptKittyCells {
		t.Fatalf("a kitty transcript is drawn as %v", m.transcriptProtocol())
	}
	m.openPreview()
	if base := m.preview.base; strings.Contains(base, "\x1b_G") || strings.Contains(base, "\x1b]1337;") {
		t.Fatal("the still behind the popup names a picture of its own")
	}
	if m.preview.base == "" {
		t.Fatal("no still was kept")
	}
}

// The pictures come in the order the transcript shows them, so next walks down it, and
// opening the preview starts at the newest.
func TestPicturesFollowTheTranscript(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	first, second, third := shot(t, 40, 40), shot(t, 30, 30), shot(t, 20, 20)
	m.timeline = &Timeline{}
	for _, p := range []string{first, second, third} {
		m.images.add(p, mustRead(t, p))
		m.timeline.push(userEntry(p))
	}
	m.refreshViewport()

	got := m.picturePaths()
	if len(got) != 3 || got[0] != first || got[1] != second || got[2] != third {
		t.Fatalf("the pictures are %v, want them in transcript order", got)
	}
	m.openPreview()
	if m.preview.path() != third {
		t.Fatalf("the preview opened %q, want the newest %q", m.preview.path(), third)
	}
	if !strings.Contains(previewTitle(m), "3/3") {
		t.Fatalf("the newest is not the third of three: %q", previewTitle(m))
	}
	m.previewKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if m.preview.path() != second {
		t.Fatalf("previous gave %q, want the one above it %q", m.preview.path(), second)
	}
	m.previewKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	m.previewKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	if m.preview.path() != third { // round to the end again
		t.Fatalf("stepping past the first gave %q, want the last %q", m.preview.path(), third)
	}
}

// The header names both: the file the picture was read from, which is the path a reader
// recognises, and the copy paseo kept of it. A long path is cut from the left, since the
// end is the part that tells two apart.
func TestPreviewHeaderNamesTheSourceFile(t *testing.T) {
	m := transcriptModel(t, 100, 30)
	path := shot(t, 40, 40)
	m = previewSince(t, m, path)
	if got := previewTitle(m); !strings.Contains(got, "shot.png") {
		t.Fatalf("the header is %q, want the stored file in it", got)
	}

	source := "/tmp/gate-shots/after-1800.png"
	m.images.noteOrigin(path, source)
	title := previewTitle(m)
	if !strings.Contains(title, "gate-shots/after-1800.png") {
		t.Fatalf("the header is %q, want the file it was read from", title)
	}
	if !strings.Contains(title, "→") || !strings.Contains(title, "shot.png") {
		t.Fatalf("the header is %q, want the pair with an arrow", title)
	}
	// a hashed copy is named by its start, not by sixty-four characters of it
	if got := copyLabel("/x/paseo-attachments/6631bcf9a73b8f976223186d22207b3807f12cd1c7f72055781ad5f439a3bd45.png"); got != "6631bcf9a73b….png" {
		t.Fatalf("copyLabel gave %q", got)
	}

	// a path longer than the room it has keeps its end
	if got := tailPath("/a/very/long/path/that/goes/on/and/on/shot.png", 20); ansi.StringWidth(got) > 20 ||
		!strings.HasSuffix(got, "shot.png") || !strings.HasPrefix(got, "…") {
		t.Fatalf("tailPath gave %q", got)
	}
}
