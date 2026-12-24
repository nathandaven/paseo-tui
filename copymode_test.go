package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// inCopy puts a model in copy mode over a prepared snapshot, the way ctrl+a [
// does, so the motions can be tested without a transcript to render.
func inCopy(m Model, lines ...string) Model {
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("["))
	m = mm.(Model)
	m.cm = newCopyMode(lines, m.vp.Height)
	m.cm.off = 0
	m.cm.cur = textPos{}
	return m
}

// press sends one key through the model's key router.
func press(m Model, k tea.KeyMsg) (Model, tea.Cmd) {
	mm, cmd := m.handleKey(k)
	return mm.(Model), cmd
}

// pressAll sends several plain keys through the router.
func pressAll(m Model, keys ...string) Model {
	for _, k := range keys {
		msg := runes(k)
		switch k {
		case "ctrl+u":
			msg = key(tea.KeyCtrlU)
		case "ctrl+d":
			msg = key(tea.KeyCtrlD)
		case "ctrl+b":
			msg = key(tea.KeyCtrlB)
		case "ctrl+f":
			msg = key(tea.KeyCtrlF)
		case "pgup":
			msg = key(tea.KeyPgUp)
		case "pgdown":
			msg = key(tea.KeyPgDown)
		}
		m, _ = press(m, msg)
	}
	return m
}

// ctrl+a [ opens copy mode from the content, and from a dirty composer without
// touching what was typed, since a prefixed key never reaches the message box.
func TestCopyModeOpensFromContentAndDirtyComposer(t *testing.T) {
	for _, focus := range []struct {
		name string
		f    focus
	}{{"content", focusContent}, {"composer", focusInput}} {
		m := tmuxModel(120, 30)
		m.focus = focus.f
		m.input.SetValue("half written")
		m.input.Focus()

		mm, _ := m.handleKey(key(tea.KeyCtrlA))
		m = mm.(Model)
		got, _ := m.handleKey(runes("["))
		m = got.(Model)

		if m.cm == nil {
			t.Fatalf("%s: ctrl+a [ did not open copy mode", focus.name)
		}
		if m.input.Value() != "half written" {
			t.Fatalf("%s: the draft changed to %q", focus.name, m.input.Value())
		}
		if len(m.cm.lines) != len(m.vpLines) {
			t.Fatalf("%s: snapshot has %d lines, the transcript had %d", focus.name, len(m.cm.lines), len(m.vpLines))
		}
	}
}

// tab switching moved off the brackets, so ctrl+a [ is free for copy mode.
func TestCopyModeReplacedTheBracketTabBindings(t *testing.T) {
	m := tmuxModel(120, 30)
	before := m.currentKey()

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("["))
	m = mm.(Model)
	if m.cm == nil {
		t.Fatal("ctrl+a [ did not open copy mode")
	}
	if m.currentKey() != before {
		t.Fatalf("ctrl+a [ switched tab to %q", m.currentKey())
	}

	// tab and shift+tab still cycle, and ] does nothing
	m = inCopy(tmuxModel(120, 30), "one", "two")
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyTab))
	m = mm.(Model)
	if m.cm != nil {
		t.Fatal("a prefixed tab did not leave copy mode")
	}

	// ] is unbound now, so it does not change tab either
	m = inCopy(tmuxModel(120, 30), "one")
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("]"))
	m = mm.(Model)
	if m.cm != nil {
		t.Fatal("ctrl+a ] left copy mode, so it is bound to something")
	}

	m = tmuxModel(120, 30)
	first := m.currentKey()
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyTab))
	m = mm.(Model)
	if m.currentKey() == first {
		t.Fatal("ctrl+a tab no longer switches tabs")
	}
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyShiftTab))
	m = mm.(Model)
	if m.currentKey() != first {
		t.Fatalf("ctrl+a shift+tab landed on %q, want %q", m.currentKey(), first)
	}
}

// the snapshot is frozen: a live update may rerender the transcript, but the
// lines copy mode reads and the cursor on them stay put.
func TestCopyModeSnapshotSurvivesLiveUpdates(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha", "beta", "gamma")
	cm := m.cm
	cm.moveTo(textPos{line: 1, col: 2})

	m.timeline.push(&Entry{Kind: "user", Text: "a much longer prompt that reflows the transcript"})
	m.refreshViewport()

	if len(cm.lines) != 3 || cm.lines[1] != "beta" {
		t.Fatalf("the snapshot changed: %q", cm.lines)
	}
	if cm.cur != (textPos{line: 1, col: 2}) {
		t.Fatalf("the cursor moved to %+v", cm.cur)
	}
	if m.cm != cm {
		t.Fatal("the live refresh dropped copy mode")
	}
}

// motions stay inside the snapshot and keep the cursor on screen, however far it
// travels.
func TestCopyModeMutationsClampAndFollow(t *testing.T) {
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "0123456789"
	}
	m := inCopy(tmuxModel(100, 30), lines...)
	cm := m.cm

	m = pressAll(m, "h", "h") // already at the left edge
	if cm.cur.col != 0 {
		t.Fatalf("h wrapped to col %d", cm.cur.col)
	}
	m = pressAll(m, "$")
	if cm.cur.col != 9 {
		t.Fatalf("$ landed on col %d, want the last cell 9", cm.cur.col)
	}
	m = pressAll(m, "l", "l")
	if cm.cur.col != 9 {
		t.Fatalf("l ran past the line to col %d", cm.cur.col)
	}

	m = pressAll(m, "G")
	if cm.cur.line != 39 {
		t.Fatalf("G went to line %d, want 39", cm.cur.line)
	}
	if cm.off+cm.h <= 39 {
		t.Fatalf("the viewport did not follow the cursor: off=%d h=%d", cm.off, cm.h)
	}
	m = pressAll(m, "g", "g")
	if cm.cur.line != 0 || cm.off != 0 {
		t.Fatalf("gg left the cursor on %d with off=%d", cm.cur.line, cm.off)
	}
}

// selections grow forwards and backwards, and character and line modes read the
// text they mean.
func TestCopyModeSelectionBothWays(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta", "gamma delta", "omega")
	cm := m.cm

	m = pressAll(m, "v", "l", "l", "l")
	if got := cm.text(); got != "alph" {
		t.Fatalf("forward selection %q, want %q", got, "alph")
	}
	if !cm.sel || cm.line {
		t.Fatalf("selection state sel=%v line=%v", cm.sel, cm.line)
	}

	m = pressAll(m, "h", "h") // backwards, over the cells already selected
	if got := cm.text(); got != "al" {
		t.Fatalf("backward selection %q, want %q", got, "al")
	}

	m = pressAll(m, "j") // crossing a line end
	if got := cm.text(); got != "alpha beta\nga" {
		t.Fatalf("cross-line selection %q", got)
	}

	m = pressAll(m, "v") // the same key again: back to moving
	if cm.sel {
		t.Fatal("v did not drop the selection")
	}
	if got := cm.text(); got != "" {
		t.Fatalf("a dropped selection still reads %q", got)
	}
}

// V selects whole lines, whichever way the cursor goes, and v switches back to
// character-wise from where the cursor is.
func TestCopyModeLinewiseSelection(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha", "beta", "gamma")
	cm := m.cm

	m = pressAll(m, "V")
	if !cm.sel || !cm.line {
		t.Fatalf("V left sel=%v line=%v", cm.sel, cm.line)
	}
	if got := cm.text(); got != "alpha" {
		t.Fatalf("V on one line read %q", got)
	}

	m = pressAll(m, "j")
	if got := cm.text(); got != "alpha\nbeta" {
		t.Fatalf("V plus j read %q", got)
	}

	m = pressAll(m, "G")
	if got := cm.text(); got != "alpha\nbeta\ngamma" {
		t.Fatalf("V to the end read %q", got)
	}

	m = pressAll(m, "k")
	if got := cm.text(); got != "alpha\nbeta" {
		t.Fatalf("V back up read %q", got)
	}

	m = pressAll(m, "v") // after V, v takes over character-wise
	if cm.line {
		t.Fatal("v did not leave line mode")
	}
	if cm.anchor != cm.cur {
		t.Fatalf("v anchored at %+v, cursor at %+v", cm.anchor, cm.cur)
	}
	m = pressAll(m, "l")
	if got := cm.text(); got != "be" {
		t.Fatalf("char selection after V read %q", got)
	}

	m = pressAll(m, "V") // v then V: the same span, whole lines
	if !cm.line {
		t.Fatal("V did not switch to line mode")
	}
	if got := cm.text(); got != "beta" {
		t.Fatalf("V after v read %q", got)
	}
}

// colours and wide characters do not shift columns: $ lands on the last cell and
// a selection copies whole characters.
func TestCopyModeWideCharactersAndColour(t *testing.T) {
	line := "\x1b[32mab\x1b[0m 世界 ok"
	m := inCopy(tmuxModel(100, 30), line)
	cm := m.cm

	if cm.widths[0] != 10 {
		t.Fatalf("display width %d, want 10", cm.widths[0])
	}
	m = pressAll(m, "$")
	if cm.cur.col != 9 {
		t.Fatalf("$ landed on col %d, want the last cell 9", cm.cur.col)
	}
	m = pressAll(m, "h", "h") // back over "k" and "o"
	if cm.cur.col != 7 {
		t.Fatalf("h landed on col %d, want 7", cm.cur.col)
	}
	m = pressAll(m, "h") // over a wide character: lands on its first cell
	if cm.cur.col != 5 {
		t.Fatalf("h landed on col %d, want 5 (the first cell of 界)", cm.cur.col)
	}

	m = pressAll(m, "0")
	m = pressAll(m, "v")
	for range 3 { // "ab " then the wide pair
		m = pressAll(m, "l")
	}
	if got := cm.text(); got != "ab 世" {
		t.Fatalf("wide selection %q, want %q", got, "ab 世")
	}
}

// 0, ^ and $ sit where vi puts them, on the display cells of the line.
func TestCopyModeLineStartMotions(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "   indented text  ")
	cm := m.cm
	m = pressAll(m, "$")
	if cm.cur.col != 17 {
		t.Fatalf("$ on col %d, want 17", cm.cur.col)
	}
	m = pressAll(m, "^")
	if cm.cur.col != 3 {
		t.Fatalf("^ on col %d, want the first non-blank 3", cm.cur.col)
	}
	m = pressAll(m, "0")
	if cm.cur.col != 0 {
		t.Fatalf("0 on col %d, want 0", cm.cur.col)
	}
}

// w, b and e cross line boundaries, and W, B and E treat punctuation as part of a
// word.
func TestCopyModeWordMotions(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "foo.bar baz", "qux quux")
	cm := m.cm

	m = pressAll(m, "w") // punctuation counts as its own word
	if cm.cur != (textPos{line: 0, col: 3}) {
		t.Fatalf("w landed on %+v, want the dot", cm.cur)
	}
	m = pressAll(m, "w")
	if cm.cur != (textPos{line: 0, col: 4}) {
		t.Fatalf("w landed on %+v, want bar", cm.cur)
	}
	m = pressAll(m, "w", "w") // over "baz", onto the next line
	if cm.cur != (textPos{line: 1, col: 0}) {
		t.Fatalf("w across lines landed on %+v", cm.cur)
	}

	m = pressAll(m, "b")
	if cm.cur != (textPos{line: 0, col: 8}) {
		t.Fatalf("b landed on %+v, want the start of baz", cm.cur)
	}

	m = pressAll(m, "e")
	if cm.cur != (textPos{line: 0, col: 10}) {
		t.Fatalf("e landed on %+v, want the last cell of baz", cm.cur)
	}
	m = pressAll(m, "e")
	if cm.cur != (textPos{line: 1, col: 2}) {
		t.Fatalf("e across lines landed on %+v, want the end of qux", cm.cur)
	}

	m = pressAll(m, "g", "g", "0")
	m = pressAll(m, "W")
	if cm.cur != (textPos{line: 0, col: 8}) {
		t.Fatalf("W landed on %+v, want baz", cm.cur)
	}
	m = pressAll(m, "B")
	if cm.cur != (textPos{line: 0, col: 0}) {
		t.Fatalf("B landed on %+v, want foo.bar", cm.cur)
	}
	m = pressAll(m, "E")
	if cm.cur != (textPos{line: 0, col: 6}) {
		t.Fatalf("E landed on %+v, want the end of foo.bar", cm.cur)
	}
}

// page motions scroll the window by half a screen or a whole one, and the cursor
// keeps its line in the text: a page that goes down over it pushes it up to the top
// row, and the page back leaves it on the line it was pushed to. H/M/L and zz move
// the cursor or the window themselves, and still do exactly that.
func TestCopyModePageAndScreenMotions(t *testing.T) {
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = "line"
	}
	m := inCopy(tmuxModel(100, 30), lines...)
	cm := m.cm
	h := cm.h

	m = pressAll(m, "ctrl+d")
	if cm.off != h/2 || cm.cur.line-cm.off != 0 {
		t.Fatalf("ctrl+d left offset %d and cursor %d, want the cursor on the top row", cm.off, cm.cur.line)
	}
	m = pressAll(m, "ctrl+u")
	if cm.off != 0 || cm.cur.line != h/2 {
		t.Fatalf("ctrl+u left cursor %d offset %d, want %d and 0", cm.cur.line, cm.off, h/2)
	}

	m = pressAll(m, "ctrl+f")
	if cm.off == 0 || cm.cur.line-cm.off != 0 {
		t.Fatalf("ctrl+f left cursor %d offset %d", cm.cur.line, cm.off)
	}
	m = pressAll(m, "ctrl+b")
	if cm.off != 0 || cm.cur.line != h-1 {
		t.Fatalf("ctrl+b left cursor %d offset %d", cm.cur.line, cm.off)
	}

	m = inCopy(tmuxModel(100, 30), lines...)
	cm = m.cm
	m = pressAll(m, "pgdown")
	if cm.off != cm.h-1 || cm.cur.line-cm.off != 0 {
		t.Fatalf("pgdown left cursor %d offset %d", cm.cur.line, cm.off)
	}
	m = pressAll(m, "pgup")
	if cm.off != 0 || cm.cur.line != cm.h-1 {
		t.Fatalf("pgup left cursor %d offset %d", cm.cur.line, cm.off)
	}

	m = pressAll(m, "G")
	m = pressAll(m, "H")
	if cm.cur.line != cm.off {
		t.Fatalf("H went to %d, top row is %d", cm.cur.line, cm.off)
	}
	m = pressAll(m, "M")
	if cm.cur.line != cm.off+cm.h/2 {
		t.Fatalf("M went to %d, middle is %d", cm.cur.line, cm.off+cm.h/2)
	}
	m = pressAll(m, "L")
	if cm.cur.line != cm.off+cm.h-1 {
		t.Fatalf("L went to %d, bottom row is %d", cm.cur.line, cm.off+cm.h-1)
	}

	// zz, zt and zb move the window, not the cursor
	m = inCopy(tmuxModel(100, 30), lines...)
	cm = m.cm
	cm.cur = cm.clamp(textPos{line: 50}) // mid-buffer: there is room to center
	m = pressAll(m, "z", "z")
	if row := cm.cur.line - cm.off; row != cm.h/2 {
		t.Fatalf("zz left the cursor on row %d of %d", row, cm.h)
	}
	m = pressAll(m, "z", "t")
	if row := cm.cur.line - cm.off; row != 0 {
		t.Fatalf("zt left the cursor on row %d", row)
	}
	m = pressAll(m, "z", "b")
	if row := cm.cur.line - cm.off; row != cm.h-1 {
		t.Fatalf("zb left the cursor on row %d", row)
	}
}

// y copies the selection and leaves copy mode. The clipboard command is not run
// here, only the text it would be handed is checked.
func TestCopyModeYankExits(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta", "gamma")
	m = pressAll(m, "v", "l", "l", "l")
	text := m.cm.text()

	m, cmd := press(m, runes("y"))
	if m.cm != nil {
		t.Fatal("y left copy mode open")
	}
	if cmd == nil {
		t.Fatal("y did not ask for a clipboard write")
	}
	if text != "alph" {
		t.Fatalf("y would have copied %q", text)
	}
}

// enter copies and stays, then clears the selection, so a second Enter can never
// copy the same text again.
func TestCopyModeEnterCopiesStaysAndClears(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta")
	m = pressAll(m, "v", "l", "l")
	first := m.cm.text()

	m, cmd := press(m, key(tea.KeyEnter))
	if m.cm == nil {
		t.Fatal("Enter left copy mode")
	}
	if cmd == nil {
		t.Fatal("Enter did not ask for a clipboard write")
	}
	if m.cm.sel {
		t.Fatal("Enter kept the selection")
	}
	if first != "alp" {
		t.Fatalf("Enter would have copied %q", first)
	}

	m, cmd = press(m, key(tea.KeyEnter))
	if cmd != nil {
		t.Fatal("a second Enter copied text with nothing selected")
	}
	if m.cm == nil {
		t.Fatal("Enter with no selection closed copy mode")
	}
	if !m.isErr || !strings.Contains(m.status, "Nothing selected") {
		t.Fatalf("status %q (error %v), want it to say nothing is selected", m.status, m.isErr)
	}
}

// y without a selection copies nothing and says so.
func TestCopyModeYankWithoutSelection(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta")
	m, cmd := press(m, runes("y"))
	if cmd != nil {
		t.Fatal("y copied with nothing selected")
	}
	if m.cm == nil {
		t.Fatal("y with no selection closed copy mode")
	}
	if !strings.Contains(m.status, "Nothing selected") {
		t.Fatalf("status %q", m.status)
	}
}

// Y yanks the line under the cursor and leaves. yy is not a binding, so pressing
// y twice copies nothing.
func TestCopyModeYankLineAndYyDoesNothing(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta", "gamma delta")
	m = pressAll(m, "j", "$")

	m, cmd := press(m, runes("Y"))
	if cmd == nil {
		t.Fatal("Y did not ask for a clipboard write")
	}
	if m.cm != nil {
		t.Fatal("Y left copy mode open")
	}

	// on a wide-character line the whole line is copied, trailing spaces dropped
	m = inCopy(tmuxModel(100, 30), "世界 ok   ")
	m = pressAll(m, "v") // one wide character, copied whole
	text := m.cm.text()
	if text != "世" {
		t.Fatalf("wide selection %q", text)
	}

	// yy: two y presses with no selection, which never yank a line
	m = inCopy(tmuxModel(100, 30), "alpha beta")
	m, cmd = press(m, runes("y"))
	m, cmd = press(m, runes("y"))
	if cmd != nil {
		t.Fatal("yy copied something")
	}
	if m.cm == nil {
		t.Fatal("yy closed copy mode")
	}
}

// Y after V copies the selection, not the cursor's line.
func TestCopyModeYAfterLinewiseSelection(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha", "beta", "gamma")
	m = pressAll(m, "V", "j")
	text := m.cm.text()
	if text != "alpha\nbeta" {
		t.Fatalf("selection %q", text)
	}
	m, cmd := press(m, runes("Y"))
	if cmd == nil || m.cm != nil {
		t.Fatalf("Y on a selection: cmd=%v, still in copy mode=%v", cmd != nil, m.cm != nil)
	}
}

// q and esc drop the snapshot and put the live transcript back where it was, with
// the composer's draft and focus untouched.
func TestCopyModeQuitRestoresTheLiveView(t *testing.T) {
	// following the bottom: back to the bottom
	m := tmuxModel(100, 30)
	m = inCopy(m, "one", "two")
	m.follow = false // copy mode scrolled around, the live view still followed
	m, cmd := press(m, runes("q"))
	if m.cm != nil || cmd != nil {
		t.Fatal("q did not just close copy mode")
	}
	if !m.follow || !m.vp.AtBottom() {
		t.Fatalf("q left follow=%v atBottom=%v, want the live bottom", m.follow, m.vp.AtBottom())
	}

	// scrolled back: the same offset comes back
	m = tmuxModel(100, 30)
	for i := 0; i < 60; i++ {
		m.timeline.push(&Entry{Kind: "user", Text: "line " + itoa(i)})
	}
	m.refreshViewport()
	m.vp.GotoTop()
	m.follow = false
	off := m.vp.YOffset
	m.input.SetValue("still typing")
	m.input.Focus()
	m.focus = focusInput

	m = inCopy(m, "one", "two")
	m.cm.savedOff, m.cm.savedFollow = off, false
	m = pressAll(m, "G")
	m, _ = press(m, key(tea.KeyEsc))
	if m.cm != nil {
		t.Fatal("esc did not close copy mode")
	}
	if m.vp.YOffset != off {
		t.Fatalf("esc restored offset %d, want %d", m.vp.YOffset, off)
	}
	if m.follow {
		t.Fatal("esc started following when the reader had scrolled back")
	}
	if m.focus != focusInput || m.input.Value() != "still typing" {
		t.Fatalf("focus=%v draft=%q, want the composer untouched", m.focus, m.input.Value())
	}
}

// a resize never rerenders the snapshot: the rows change, the text does not.
func TestCopyModeResizeKeepsTheSnapshot(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta", "gamma", "delta")
	m.cm.moveTo(textPos{line: 2, col: 1})
	before := append([]string(nil), m.cm.lines...)

	m.width, m.height = 60, 20
	m.layout()

	if strings.Join(m.cm.lines, "\n") != strings.Join(before, "\n") {
		t.Fatalf("the snapshot rerendered: %q", m.cm.lines)
	}
	if m.cm.h != m.vp.Height {
		t.Fatalf("copy mode height %d, viewport %d", m.cm.h, m.vp.Height)
	}
	if m.cm.cur != (textPos{line: 2, col: 1}) {
		t.Fatalf("the cursor moved to %+v on resize", m.cm.cur)
	}
	if m.cm.off+m.cm.h <= 2 {
		t.Fatalf("the cursor fell off screen: off=%d h=%d", m.cm.off, m.cm.h)
	}

	// the snapshot's lines are longer than the new window: they are cut, not rewritten
	if !strings.Contains(ansi.Strip(m.cm.view(m.vp.Width, m.vp.Height)), "alpha beta") {
		t.Fatal("the first line disappeared after the resize")
	}
}

// view stays exactly as tall as the terminal in copy mode, narrow or wide.
func TestViewHeightInCopyMode(t *testing.T) {
	lines := make([]string, 80)
	for i := range lines {
		lines[i] = "line " + itoa(i)
	}
	for _, size := range []struct{ w, h int }{{60, 20}, {200, 60}, {80, 24}} {
		m := tmuxModel(size.w, size.h)
		mm, _ := m.handleKey(key(tea.KeyCtrlA))
		m = mm.(Model)
		mm, _ = m.handleKey(runes("["))
		m = mm.(Model)
		m.cm = newCopyMode(lines, m.vp.Height)
		m.cm.cur = textPos{line: 40}

		got := strings.Count(m.View(), "\n") + 1
		if got != size.h {
			t.Fatalf("%dx%d: View is %d rows", size.w, size.h, got)
		}
		if !strings.Contains(ansi.Strip(m.View()), "[copy]") {
			t.Fatalf("%dx%d: no copy mode bar", size.w, size.h)
		}
	}
}

// the copy bar follows the selection mode, and the cursor and selection are drawn
// into the transcript.
func TestCopyModeMarkerAndHint(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta", "gamma delta")
	m = pressAll(m, "v", "l", "l")
	view := m.View()
	if !strings.Contains(view, "\x1b[7m") {
		t.Fatal("the selection is not highlighted")
	}
	if !strings.Contains(ansi.Strip(view), "[copy v]") {
		t.Fatalf("no character-mode marker: %q", ansi.Strip(view))
	}
	first := strings.Split(ansi.Strip(view), "\n")[0]
	if !strings.Contains(first, "[copy v] 1/2") || !strings.Contains(first, "3 chars") {
		t.Fatalf("the indicator is not on the status line: %q", first)
	}
	if lipgloss.Width(first) > m.width {
		t.Fatalf("the status line with the indicator is %d cells", lipgloss.Width(first))
	}
	m = pressAll(m, "V")
	if !strings.Contains(ansi.Strip(m.View()), "[copy V]") {
		t.Fatalf("no line-mode marker: %q", ansi.Strip(m.View()))
	}
}

// A tab switch drops the snapshot, since the frozen transcript belongs to the tab
// that was open.
func TestCopyModeEndsOnATabSwitch(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "alpha")
	m.selectItem(tabItem{agentID: "a-2"})
	if m.cm != nil {
		t.Fatal("switching tab kept the old snapshot")
	}
}

// ctrl+a [ starts on the last line with text, the way tmux starts on the prompt
// rather than in the empty space under it.
func TestCopyModeStartsOnThePromptLine(t *testing.T) {
	cm := newCopyMode([]string{"alpha beta", "gamma delta", "", "", "", ""}, 6)
	cm.off = 0
	cm.startCursor()
	if cm.cur.line != 1 {
		t.Fatalf("cursor started on line %d, want the last line with text (1)", cm.cur.line)
	}
	if snippet := ansi.Strip(cm.lines[cm.cur.line]); !strings.HasPrefix(snippet, "gamma") {
		t.Fatalf("cursor started on %q", snippet)
	}

	// indented text puts the cursor on its first character
	cm = newCopyMode([]string{"alpha", "    indented"}, 4)
	cm.startCursor()
	if cm.cur != (textPos{line: 1, col: 4}) {
		t.Fatalf("cursor at %+v, want the first non-blank of the last line", cm.cur)
	}

	// a transcript longer than the screen starts on its last visible line
	lines := make([]string, 30)
	for i := range lines {
		lines[i] = "line " + itoa(i)
	}
	cm = newCopyMode(lines, 10)
	cm.off = 12
	cm.startCursor()
	if cm.cur.line != 21 {
		t.Fatalf("cursor started on line %d, want the last visible one (21)", cm.cur.line)
	}
}

// the indicator gives way gracefully: at a narrow width it keeps the mode and
// the position, and never grows past the room it is given.
func TestCopyModeIndicatorFitsAnyWidth(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha beta")
	m = pressAll(m, "v", "l")
	for _, w := range []int{12, 20, 40, 120} {
		got := m.cm.indicator(w)
		if lipgloss.Width(got) > w {
			t.Fatalf("width %d: hint is %d cells: %q", w, lipgloss.Width(got), got)
		}
		if w >= 40 && !strings.Contains(got, "chars") {
			t.Fatalf("width %d: hint lost the count: %q", w, got)
		}
	}
}

// Copy mode reads a shell too: its scrollback over its screen, frozen where the
// shell is, with the whole body to itself since the pane has no composer.
func TestCopyModeReadsAShellsScrollback(t *testing.T) {
	m := tmuxModel(100, 30)
	m.selectItem(tabItem{termID: "t1"})
	if m.selTerm == "" {
		t.Fatal("the shell tab did not open")
	}
	for i := 0; i < 40; i++ { // enough to push the first lines out of the window
		m.terms["t1"].write([]byte("line " + itoa(i) + "\r\n"))
	}

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("["))
	m = mm.(Model)
	if m.cm == nil {
		t.Fatalf("copy mode did not open on a shell tab: %q", m.status)
	}
	joined := strings.Join(m.cm.lines, "\n")
	if !strings.Contains(joined, "line 0") {
		t.Fatal("the scrollback is missing from the snapshot")
	}
	if !strings.Contains(joined, "line 39") {
		t.Fatal("the screen is missing from the snapshot")
	}
	if m.cm.h != m.bodyH() {
		t.Fatalf("copy mode took %d rows, want the body's %d", m.cm.h, m.bodyH())
	}
	if m.cm.cur.line < m.cm.off || m.cm.cur.line >= m.cm.off+m.cm.h {
		t.Fatalf("the cursor starts off screen: %+v", m.cm.cur)
	}
	if !strings.Contains(ansi.Strip(m.View()), "[copy]") {
		t.Fatal("the mode is not on the status line")
	}
}

// prefix esc leaves a shell for the tree, opening the sidebar when it is away: a
// shell keeps every plain key, so esc on its own cannot be the way out.
func TestPrefixEscFromAShellReachesTheSidebar(t *testing.T) {
	m := tmuxModel(100, 30)
	m.selectItem(tabItem{termID: "t1"})
	m.state.HideSidebar = true
	m.focus = focusContent

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyEsc))
	m = mm.(Model)
	if m.focus != focusList {
		t.Fatalf("focus=%v after prefix esc, want the tree", m.focus)
	}
	if m.state.HideSidebar {
		t.Fatal("the sidebar stayed hidden, so there was nothing to land on")
	}
	if m.selTerm == "" {
		t.Fatal("the shell tab was closed instead")
	}
}

// a prefixed key inside copy mode leaves the snapshot and runs the binding, as it
// does in tmux.
func TestCopyModePrefixLeavesTheMode(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "alpha")
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	if !m.prefix {
		t.Fatal("ctrl+a did not arm the prefix inside copy mode")
	}
	mm, _ = m.handleKey(runes("?"))
	m = mm.(Model)
	if m.cm != nil {
		t.Fatal("a prefixed action kept copy mode open")
	}
	if m.overlay != ovHelp {
		t.Fatalf("overlay=%v, want the help the key asked for", m.overlay)
	}
}

// the wheel scrolls the snapshot instead of the live transcript.
func TestCopyModeWheelScrollsTheSnapshot(t *testing.T) {
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = "line"
	}
	m := inCopy(tmuxModel(100, 30), lines...)
	m.cm.off, m.cm.cur = 0, textPos{}
	before := m.vp.YOffset
	mm, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	m = mm.(Model)
	if m.cm.off == 0 && m.cm.cur.line == 0 {
		t.Fatalf("the wheel did not scroll the snapshot: off=%d cursor=%d", m.cm.off, m.cm.cur.line)
	}
	if m.vp.YOffset != before {
		t.Fatal("the wheel scrolled the live transcript behind copy mode")
	}
}

// / searches forward and ? backward, n and N step through the matches, and the
// query is typed on the chrome row's left the way tmux shows its prompt.
func TestCopyModeSearch(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "alpha beta", "gamma delta", "beta again", "omega")
	cm := m.cm

	m = pressAll(m, "/")
	if q, on := cm.prompt(); !on || q != "/" {
		t.Fatalf("prompt=%q on=%v, want an empty forward search", q, on)
	}
	m = pressAll(m, "b", "e", "t", "a")
	if q, _ := cm.prompt(); q != "/beta" {
		t.Fatalf("prompt=%q, want /beta", q)
	}
	if !strings.Contains(ansi.Strip(m.View()), "/beta") {
		t.Fatalf("the prompt is not on screen: %q", ansi.Strip(m.View()))
	}

	m = pressAll(m, "enter")
	if cm.cur != (textPos{line: 0, col: 6}) {
		t.Fatalf("search landed on %+v, want the first beta", cm.cur)
	}
	m = pressAll(m, "n")
	if cm.cur.line != 2 {
		t.Fatalf("n landed on line %d, want the next match", cm.cur.line)
	}
	m = pressAll(m, "n") // wraps back to the first match
	if cm.cur.line != 0 {
		t.Fatalf("n did not wrap, landed on line %d", cm.cur.line)
	}
	m = pressAll(m, "N") // N goes the other way
	if cm.cur.line != 2 {
		t.Fatalf("N landed on line %d, want the match above", cm.cur.line)
	}

	m = pressAll(m, "G") // backwards search from the end
	m = pressAll(m, "?")
	m = pressAll(m, "g", "a", "m", "m", "a", "enter")
	if cm.cur != (textPos{line: 1, col: 0}) {
		t.Fatalf("? landed on %+v, want gamma", cm.cur)
	}
}

// A search that finds nothing says so and leaves the cursor where it was, and esc
// while typing leaves no query behind.
func TestCopyModeSearchEdges(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "alpha", "beta", "gamma")
	cm := m.cm
	before := cm.cur

	m = pressAll(m, "/", "z", "z", "z", "enter")
	if cm.cur != before {
		t.Fatalf("a failed search moved the cursor to %+v", cm.cur)
	}
	if !m.isErr || !strings.Contains(m.status, "No match") {
		t.Fatalf("status %q (error %v), want it to say the search found nothing", m.status, m.isErr)
	}

	m = pressAll(m, "/", "a", "l")
	if _, on := cm.prompt(); !on {
		t.Fatal("esc did not close the prompt")
	}
	m = pressAll(m, "esc")
	if _, on := cm.prompt(); on {
		t.Fatal("esc left the prompt open")
	}
	if cm.query != "" {
		t.Fatalf("esc left the query %q behind", cm.query)
	}
	if m.cm == nil {
		t.Fatal("esc closed copy mode instead of the prompt")
	}
}

// n without a search, and case, and wide characters: the search reads the
// stripped text in display cells.
func TestCopyModeSearchWideAndCase(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "x", "\x1b[32m世界 wide\x1b[0m", "last")
	cm := m.cm
	m = pressAll(m, "/", "W", "I", "D", "E", "enter")
	if cm.cur.line != 1 {
		t.Fatalf("case-insensitive search landed on line %d", cm.cur.line)
	}
	// 世 界 are two cells each, so "wide" starts at display column 5
	if cm.cur.col != 5 {
		t.Fatalf("search landed on column %d, want 5", cm.cur.col)
	}

	m = inCopy(tmuxModel(120, 30), "alpha")
	cm = m.cm
	before := cm.cur
	m = pressAll(m, "n")
	if cm.cur != before || m.cm == nil {
		t.Fatal("n without a search did something")
	}
}

// Every match of the last search keeps a mark, so the whole search shows at once
// the way tmux leaves it, with the current hit in the selection's reverse.
func TestCopySearchMarksEveryMatch(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "beta one beta", "nope", "beta two")
	m = pressAll(m, "/", "b", "e", "t", "a", "enter")

	rows := strings.Split(m.cm.view(120, 4), "\n")
	if got := strings.Count(rows[0], findStyle); got != 1 {
		t.Fatalf("line 0 marks %d hits, want one plain hit beside the cursor: %q", got, rows[0])
	}
	if !strings.Contains(rows[0], selStyle+"eta") || !strings.Contains(rows[0], curStyle) {
		t.Fatalf("the current hit is not in the selection's reverse under the cursor: %q", rows[0])
	}
	if got := strings.Count(rows[2], findStyle); got != 1 {
		t.Fatalf("line 2 marks %d hits, want one: %q", got, rows[2])
	}
	if strings.Contains(rows[1], findStyle) || strings.Contains(rows[1], selStyle) {
		t.Fatalf("a line without a hit is marked: %q", rows[1])
	}
}

// A blank line has no cell of its own, and the cursor still gets one: without it the
// block went out on every blank row between the turns, which is where the bottom row
// sits while the transcript is read back, so it blinked as the snapshot scrolled.
func TestTheCursorKeepsACellOnABlankLine(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "alpha", "", "beta")
	m.cm.moveTo(textPos{line: 1, col: 0})

	rows := strings.Split(m.cm.view(120, 4), "\n")
	if !strings.Contains(rows[1], curStyle+" "+"\x1b[0m") {
		t.Fatalf("the cursor is not marked on the blank line: %q", rows[1])
	}
	if strings.Contains(rows[0], curStyle) || strings.Contains(rows[2], curStyle) {
		t.Fatalf("the cursor is marked on another line too: %q %q", rows[0], rows[2])
	}
}

// A query that finds nothing marks nothing.
func TestCopySearchWithoutAHitMarksNothing(t *testing.T) {
	m := inCopy(tmuxModel(120, 30), "alpha", "beta")
	m = pressAll(m, "/", "z", "z", "enter")
	if strings.Contains(m.cm.view(120, 3), findStyle) {
		t.Fatal("a search without a hit left marks behind")
	}
}

// Scrolling up is copy mode: the wheel freezes the transcript where it is, and
// the live view keeps following behind the snapshot.
func TestWheelUpFreezesTheTranscript(t *testing.T) {
	m := longTranscript(100, 20)
	before := m.vp.YOffset
	if m.cm != nil {
		t.Fatal("the transcript started out frozen")
	}
	mm, _ := m.Update(wheelMsg(tea.MouseButtonWheelUp))
	m = mm.(Model)

	if m.cm == nil {
		t.Fatal("the wheel up did not freeze the transcript")
	}
	if m.cm.savedOff != before || !m.cm.savedFollow {
		t.Fatalf("the snapshot remembers off=%d follow=%v, want %d and true", m.cm.savedOff, m.cm.savedFollow, before)
	}
	if m.vp.YOffset != before {
		t.Fatalf("the live view moved to %d behind the snapshot", m.vp.YOffset)
	}
	// the snapshot scrolls at once, and the cursor it leaves behind is pinned to the
	// bottom row: from here it holds its line in the text while the text moves
	lines := max(1, m.prefs.Transcript.WheelLines)
	if want := before - lines; m.cm.off != want {
		t.Fatalf("the snapshot is at %d after one notch, want %d", m.cm.off, want)
	}
	if got := m.cm.cur.line - m.cm.off; got != m.cm.h-1 {
		t.Fatalf("the cursor sits on row %d, want the bottom row %d", got, m.cm.h-1)
	}
}

// Scrolling back down walks the cursor up the screen while the text holds still
// under it, and the top row is where it stops. The way up is the other way round,
// and from the tail it pins at once, since the cursor is already on the bottom row.
func TestScrollingBackDownWalksTheCursorUp(t *testing.T) {
	m := longTranscript(100, 20)
	for range 3 {
		mm, _ := m.Update(wheelMsg(tea.MouseButtonWheelUp))
		m = mm.(Model)
	}
	bottom := m.cm.h - 1
	if got := m.cm.cur.line - m.cm.off; got != bottom {
		t.Fatalf("the cursor sits on row %d, want the bottom row %d", got, bottom)
	}
	line := m.cm.cur.line

	mm, _ := m.Update(wheelMsg(tea.MouseButtonWheelDown))
	m = mm.(Model)
	if m.cm == nil {
		t.Fatal("the wheel down left copy mode while the snapshot still had rows below")
	}
	if m.cm.cur.line != line {
		t.Fatalf("the cursor moved in the text, from line %d to %d", line, m.cm.cur.line)
	}
	if got := m.cm.cur.line - m.cm.off; got >= bottom {
		t.Fatalf("the cursor stayed on row %d instead of walking up the screen", got)
	}

	// and it holds its place in the text, so the way back up is the way it came
	line = m.cm.cur.line
	mm, _ = m.Update(wheelMsg(tea.MouseButtonWheelUp))
	m = mm.(Model)
	if m.cm.cur.line != line {
		t.Fatalf("the wheel up moved the cursor in the text, from line %d to %d", line, m.cm.cur.line)
	}
}

// A cursor that has reached the top row stays there: the snapshot keeps scrolling
// under it, so the row is the last thing that moves.
func TestTheCursorSticksAtTheTopRowGoingDown(t *testing.T) {
	m := longTranscript(100, 20)
	mm, _ := m.Update(wheelMsg(tea.MouseButtonWheelUp))
	m = mm.(Model)
	cm := m.cm
	cm.scrollBy(-200) // reading from the start of the transcript: there is room below

	var row int
	for steps := 0; steps < cm.h+2; steps++ {
		row = cm.cur.line - cm.off
		if row == 0 {
			break
		}
		cm.scrollBy(1)
	}
	if row != 0 {
		t.Fatalf("scrolling down stopped on row %d, want the top row", row)
	}
	cm.scrollBy(1) // the row is the thing that holds: the line rides the window
	if got := cm.cur.line - cm.off; got != 0 {
		t.Fatalf("the cursor left the top row for row %d", got)
	}
}

// The wheel down at the end of the snapshot is the live tail again, with nothing
// frozen in front of it.
func TestWheelDownAtTheEndLeavesCopyMode(t *testing.T) {
	m := longTranscript(100, 20)
	mm, _ := m.Update(wheelMsg(tea.MouseButtonWheelUp))
	m = mm.(Model)
	m.cm.cur = m.cm.clamp(textPos{line: len(m.cm.lines) - 1})
	m.cm.ensureVisible()

	mm, _ = m.Update(wheelMsg(tea.MouseButtonWheelDown))
	m = mm.(Model)
	if m.cm != nil {
		t.Fatal("the wheel down left the snapshot in front of the live tail")
	}
	if !m.follow || !m.vp.AtBottom() {
		t.Fatalf("follow=%v atBottom=%v, want the live tail", m.follow, m.vp.AtBottom())
	}
}

// ctrl+c leaves copy mode and goes to the bottom, wherever the reader had scrolled
// to and whatever the live view was doing.
func TestCtrlCLeavesCopyModeAtTheBottom(t *testing.T) {
	m := longTranscript(100, 20)
	mm, _ := m.handleKey(key(tea.KeyUp))
	m = mm.(Model)
	if m.cm == nil {
		t.Fatal("up did not freeze the transcript")
	}
	m.cm.savedOff, m.cm.savedFollow = 0, false // as if it had been opened while scrolled back
	m.follow = false
	m = pressAll(m, "g", "g") // and read from the start

	mm, _ = m.handleKey(key(tea.KeyCtrlC))
	m = mm.(Model)

	if m.cm != nil {
		t.Fatal("ctrl+c did not leave copy mode")
	}
	if !m.follow || !m.vp.AtBottom() {
		t.Fatalf("follow=%v offset=%d, want the live bottom", m.follow, m.vp.YOffset)
	}
}

// A transcript with nothing above it does not freeze: there is nothing to read
// back to, and taking the keyboard would only cost the reader their draft.
func TestScrollingAShortTranscriptStaysLive(t *testing.T) {
	m := tmuxModel(100, 20)
	m.timeline.push(&Entry{Kind: "user", Text: "one line"})
	m.refreshViewport()
	mm, _ := m.handleKey(key(tea.KeyUp))
	if got := mm.(Model); got.cm != nil {
		t.Fatal("a transcript that fits in the window was frozen")
	}
}

// wheelMsg is a wheel notch over the transcript, the row the pointer sits on.
func wheelMsg(button tea.MouseButton) tea.MouseMsg {
	return tea.MouseMsg{X: 20, Y: 6, Button: button, Action: tea.MouseActionPress}
}

// A downward step with nothing below it leaves copy mode: reading back is a frozen
// transcript, and past its end is the live tail again. The step onto the last line
// still moves the cursor, so its text can be selected.
func TestScrollingDownPastTheSnapshotLeaves(t *testing.T) {
	m := inCopy(tmuxModel(100, 30), "one", "two", "three")
	m.cm.moveTo(textPos{line: 1})

	mm, _ := m.handleKey(runes("j")) // onto the last line
	m = mm.(Model)
	if m.cm == nil || m.cm.cur.line != 2 {
		t.Fatal("j did not step onto the last line")
	}
	mm, _ = m.handleKey(runes("j")) // and past it
	m = mm.(Model)
	if m.cm != nil {
		t.Fatal("j below the last line left the snapshot in front of the live tail")
	}
	if !m.follow || !m.vp.AtBottom() {
		t.Fatalf("follow=%v atBottom=%v, want the live tail", m.follow, m.vp.AtBottom())
	}
}
