package main

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// copyMode reads the transcript without touching it: scrolling up, or ctrl+a [,
// freezes what is on screen, so streaming updates can neither move the text under
// the cursor nor clear a selection. The live view keeps updating behind the
// snapshot, q and esc drop back to it where the reader was, a scroll down past the
// end is the live tail, and ctrl+c goes to the bottom, where the agent is writing.
type copyMode struct {
	lines   []string // the snapshot: rendered lines, ANSI and all
	rs      [][]rune // the same lines, stripped, for motions and extraction
	cols    [][]int  // display column each rune starts at
	img     [][]bool // the display columns held by placeholder cells
	widths  []int    // display width of each line
	cur     textPos
	anchor  textPos
	sel     bool   // a selection exists
	line    bool   // V: it covers whole lines
	pending rune   // the first half of gg, zz, zt or zb
	query   string // the search, as typed
	last    string // the search that found something, whose matches stay marked
	editing bool   // the query is being typed
	back    bool   // the search runs backwards (?  and N)
	off     int    // first snapshot line on screen
	h       int    // rows the transcript has
	// what the live transcript showed before entering, to go back to it
	savedOff    int
	savedFollow bool
}

// newCopyMode freezes the lines of a transcript for copy mode.
func newCopyMode(lines []string, h int) *copyMode {
	if len(lines) == 0 {
		lines = []string{""}
	}
	cm := &copyMode{lines: lines, h: max(1, h), savedFollow: true}
	cm.measure()
	return cm
}

// measure strips and indexes the snapshot once: motions, selections and yanks all
// work in display cells, so wide characters and colour never shift a column.
func (cm *copyMode) measure() {
	cm.rs = make([][]rune, len(cm.lines))
	cm.cols = make([][]int, len(cm.lines))
	cm.widths = make([]int, len(cm.lines))
	cm.img = make([][]bool, len(cm.lines))
	for i, line := range cm.lines {
		cm.img[i] = imageCells(line)
		rs := []rune(plainText(line))
		cols := make([]int, len(rs))
		w := 0
		for j, r := range rs {
			cols[j] = w
			w += max(1, runewidth.RuneWidth(r))
		}
		cm.rs[i], cm.cols[i], cm.widths[i] = rs, cols, w
	}
}

// text is the selection as it would be copied: display cells of the snapshot,
// stripped of colour, no trailing spaces.
func (cm *copyMode) text() string {
	if !cm.sel {
		return ""
	}
	a, b := cm.ordered()
	var out []string
	for i := a.line; i <= b.line && i < len(cm.lines); i++ {
		if cm.line || i != a.line && i != b.line {
			out = append(out, strings.TrimRight(string(cm.rs[i]), " "))
			continue
		}
		from, to := 0, cm.widths[i]
		if i == a.line {
			from = a.col
		}
		if i == b.line {
			to = min(cm.cellEnd(i, b.col), to)
		}
		out = append(out, strings.TrimRight(ansi.Cut(plainText(cm.lines[i]), from, to), " "))
	}
	return strings.Join(out, "\n")
}

// ordered gives the selection's start and end, whichever way it was made.
func (cm *copyMode) ordered() (textPos, textPos) {
	a, b := cm.anchor, cm.cur
	if cm.line {
		a.col, b.col = 0, cm.widths[b.line]
		if b.line < a.line {
			a, b = b, a
		}
		return a, b
	}
	if b.line < a.line || (b.line == a.line && b.col < a.col) {
		a, b = b, a
	}
	return a, b
}

// cellEnd is the display column just past the cell at col, so wide characters
// are copied whole.
func (cm *copyMode) cellEnd(line, col int) int {
	rs, cols := cm.rs[line], cm.cols[line]
	for j := len(rs) - 1; j >= 0; j-- {
		if cols[j] <= col {
			return cols[j] + max(1, runewidth.RuneWidth(rs[j]))
		}
	}
	return 0
}

// clamp keeps a position inside the snapshot and on a character boundary.
func (cm *copyMode) clamp(p textPos) textPos {
	p.line = min(max(p.line, 0), len(cm.lines)-1)
	w := cm.widths[p.line]
	if w == 0 {
		p.col = 0
		return p
	}
	p.col = min(max(p.col, 0), w-1)
	for p.col > 0 { // a wide character owns two columns: stay on its first
		if idx := runeAt(cm.cols[p.line], p.col); idx >= 0 && cm.cols[p.line][idx] == p.col {
			break
		}
		p.col--
	}
	return p
}

// runeAt is the index of the rune that covers a display column, or -1.
func runeAt(cols []int, col int) int {
	i := -1
	for j, c := range cols {
		if c > col {
			break
		}
		i = j
	}
	return i
}

// moveTo puts the cursor somewhere, extending the selection if there is one, and
// keeps it on screen.
func (cm *copyMode) moveTo(p textPos) {
	cm.cur = cm.clamp(p)
	cm.ensureVisible()
}

// ensureVisible scrolls the snapshot so the cursor row is on screen.
func (cm *copyMode) ensureVisible() {
	if cm.cur.line < cm.off {
		cm.off = cm.cur.line
	}
	if cm.cur.line >= cm.off+cm.h {
		cm.off = cm.cur.line - cm.h + 1
	}
	cm.off = min(max(cm.off, 0), max(0, len(cm.lines)-cm.h))
}

// moveLines steps the cursor up or down, keeping the column where it fits.
func (cm *copyMode) moveLines(n int) { cm.moveTo(textPos{line: cm.cur.line + n, col: cm.cur.col}) }

// moveCells steps the cursor left or right by one character, crossing a line end
// only when wrapping is asked for.
func (cm *copyMode) moveCells(n int, wrap bool) {
	line, col := cm.cur.line, cm.cur.col
	if n > 0 {
		if col < cm.widths[line]-1 {
			col = cm.cellEnd(line, col) // skip a wide character whole
		} else if wrap && line < len(cm.lines)-1 {
			line, col = line+1, 0
		}
	} else if col > 0 {
		idx := runeAt(cm.cols[line], col-1)
		col = max(0, cm.cols[line][idx])
	} else if wrap && line > 0 {
		line = line - 1
		col = max(0, cm.widths[line]-1)
	}
	cm.moveTo(textPos{line: line, col: col})
}

func (cm *copyMode) gotoLine(n int) {
	cm.moveTo(textPos{line: n, col: 0})
}

// firstNonBlank is vi's ^: the first character that is not a space.
func (cm *copyMode) firstNonBlank() {
	col := 0
	for j, r := range cm.rs[cm.cur.line] {
		if r != ' ' && r != '\t' {
			col = cm.cols[cm.cur.line][j]
			break
		}
	}
	cm.moveTo(textPos{line: cm.cur.line, col: col})
}

// lastCell is vi's $: the last character of the line, not one past it.
func (cm *copyMode) lastCell() {
	cm.moveTo(textPos{line: cm.cur.line, col: max(0, cm.widths[cm.cur.line]-1)})
}

// visibleLine puts the cursor on the first, middle or last row on screen (H, M, L).
func (cm *copyMode) visibleLine(row int) {
	cm.moveTo(textPos{line: cm.off + row, col: cm.cur.col})
}

// place scrolls the cursor line to the top, middle or bottom of the viewport
// without moving the cursor: zt, zz, zb.
func (cm *copyMode) place(where int) {
	cm.off = cm.cur.line - where
	cm.off = min(max(cm.off, 0), max(0, len(cm.lines)-cm.h))
}

// scrollBy moves the window over the snapshot and leaves the cursor on its line in
// the text, so the cursor block walks the screen while the text holds still under
// it. Scrolling up keeps it on the bottom row, where it already sits, and scrolling
// back down climbs it a row per line until the top row is where it stops. The
// snapshot moves, never the cursor: a motion is what moves it, and a stopped edge
// leaves both of them alone.
func (cm *copyMode) scrollBy(rows int) {
	cm.off = min(max(cm.off+rows, 0), max(0, len(cm.lines)-cm.h))
	cm.pinToWindow()
}

// pinToWindow keeps the cursor on a row of the window, on the edge it has run into.
// A cursor somewhere else on screen does not move: only one the snapshot has left
// behind is brought back, which is what holds it against an edge.
func (cm *copyMode) pinToWindow() {
	line := min(max(cm.cur.line, cm.off), cm.off+cm.h-1)
	if line != cm.cur.line {
		cm.cur = cm.clamp(textPos{line: line, col: cm.cur.col})
	}
}

// wordMotion is w, b and e: to the next word start, the previous one, or the end
// of a word. Lines are walked on their own, so a motion stops at the first word of
// the next line instead of running into the middle of it. W, B and E treat
// punctuation as part of a word.
func (cm *copyMode) wordMotion(kind rune, big bool) {
	line := cm.cur.line
	idx := runeAt(cm.cols[line], cm.cur.col)
	idx = max(idx, 0)
	class := func(l, i int) int {
		if l < 0 || l >= len(cm.rs) || i < 0 || i >= len(cm.rs[l]) {
			return 0
		}
		return wordClass(cm.rs[l][i], big)
	}
	nextLine := func() bool {
		if line >= len(cm.rs)-1 {
			return false
		}
		line, idx = line+1, 0
		return true
	}
	prevLine := func() bool {
		if line == 0 {
			return false
		}
		line, idx = line-1, max(0, len(cm.rs[line-1])-1)
		return true
	}
	last := func(l int) int { return len(cm.rs[l]) - 1 }
	switch kind {
	case 'w', 'W':
		c := class(line, idx)
		for c != 0 && idx <= last(line) && class(line, idx) == c {
			idx++
		}
		for idx <= last(line) && class(line, idx) == 0 {
			idx++
		}
		if idx > last(line) {
			if nextLine() {
				idx = 0
			} else {
				idx = last(line)
			}
		}
	case 'b', 'B':
		if idx > 0 {
			idx--
		} else if !prevLine() {
			idx = 0
		}
		for idx > 0 && class(line, idx) == 0 {
			idx--
		}
		c := class(line, idx)
		for idx > 0 && c != 0 && class(line, idx-1) == c {
			idx--
		}
	case 'e', 'E':
		if idx < last(line) {
			idx++
		} else if nextLine() {
			idx = 0
		}
		for idx < last(line) && class(line, idx) == 0 {
			idx++
		}
		c := class(line, idx)
		for idx < last(line) && c != 0 && class(line, idx+1) == c {
			idx++
		}
	}
	cm.moveTo(textPos{line: line, col: cm.cols[line][min(idx, last(line))]})
}

// wordClass groups characters the way vi does for word motions: 0 space, 1 word,
// 2 punctuation (all one class for the capital motions).
func wordClass(r rune, big bool) int {
	switch {
	case r == ' ' || r == '\t':
		return 0
	case big:
		return 1
	case r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f:
		return 1
	}
	return 2
}

// visual starts, changes or drops a selection the way v and V do in tmux's vi
// mode: v is character-wise, V line-wise, and the same key again goes back to
// moving the cursor.
func (cm *copyMode) visual(lines bool) {
	switch {
	case !cm.sel:
		cm.sel, cm.line, cm.anchor = true, lines, cm.cur
	case cm.line == lines:
		cm.sel = false
	case lines: // v then V: the same span, whole lines
		cm.line = true
		cm.anchor.col = 0
	default: // in line mode V, v takes over character-wise from the cursor
		cm.line = false
		cm.anchor = cm.cur
	}
}

// search moves the cursor to the next match of the query, forwards or backwards,
// wrapping around the snapshot. Lines are compared without colour and by rune, so
// wide characters land on their own display column.
func (cm *copyMode) search(back, skipCurrent bool) bool {
	q := []rune(strings.ToLower(cm.query))
	if len(q) == 0 {
		return false
	}
	n := len(cm.lines)
	start := cm.cur.line
	col := runeAt(cm.cols[cm.cur.line], cm.cur.col)
	for step := 0; step < n; step++ {
		line := start + step
		if back {
			line = start - step
		}
		line = ((line % n) + n) % n
		rs := cm.rs[line]
		from, upto := 0, len(rs)
		if step == 0 { // the rest of the line the cursor is on comes first
			if back {
				upto = col
			} else {
				from = col
				if skipCurrent { // n must not stay on the match it is on
					from = col + 1
				}
			}
		}
		idx := -1
		if back {
			idx = runeLastIndex(rs, q, upto)
		} else {
			idx = runeIndex(rs, q, from)
		}
		if idx < 0 {
			continue
		}
		cm.last = cm.query // every match keeps a mark, not only the one the cursor lands on
		cm.moveTo(textPos{line: line, col: cm.cols[line][idx]})
		return true
	}
	return false
}

// runeIndex is the first rune index of q in rs at or after from, or -1.
func runeIndex(rs, q []rune, from int) int {
	for i := max(0, from); i+len(q) <= len(rs); i++ {
		if runeMatch(rs, q, i) {
			return i
		}
	}
	return -1
}

// runeLastIndex is the last rune index of q in rs before upto, or -1.
func runeLastIndex(rs, q []rune, upto int) int {
	for i := min(upto, len(rs)) - len(q); i >= 0; i-- {
		if runeMatch(rs, q, i) {
			return i
		}
	}
	return -1
}

// runeMatch compares case-insensitively at one offset.
func runeMatch(rs, q []rune, at int) bool {
	if at < 0 || at+len(q) > len(rs) {
		return false
	}
	for j, r := range q {
		if unicode.ToLower(rs[at+j]) != r {
			return false
		}
	}
	return true
}

// searchKey handles the query as it is typed, before the motions see the key.
func (m Model) searchKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	cm := m.cm
	switch k.String() {
	case "esc", "ctrl+c":
		cm.editing, cm.query = false, ""
	case "enter":
		cm.editing = false
		if !cm.search(cm.back, false) {
			m.setStatus("No match for "+cm.query, true)
		}
	case "backspace":
		if cm.query == "" {
			cm.editing = false
			return m, nil
		}
		r := []rune(cm.query)
		cm.query = string(r[:len(r)-1])
	case "space":
		cm.query += " "
	default:
		if k.Type == tea.KeyRunes && !k.Alt {
			cm.query += string(k.Runes)
		}
	}
	return m, nil
}

// startSearch opens the prompt line, forwards with / and backwards with ?.
func (cm *copyMode) startSearch(back bool) {
	cm.editing, cm.back, cm.query = true, back, ""
}

// view draws the snapshot with the cursor and the selection marked, and the mode
// on its bottom row: the transcript keeps its height, so the screen never grows.
func (cm *copyMode) view(width, height int) string {
	cm.h = max(1, height)
	cm.ensureVisible()
	rows := make([]string, 0, cm.h)
	for r := 0; r < cm.h; r++ {
		i := cm.off + r
		if i >= len(cm.lines) {
			rows = append(rows, "")
			continue
		}
		rows = append(rows, lipgloss.NewStyle().MaxWidth(width).Render(cm.paintLine(i, cm.lines[i])))
	}
	return strings.Join(rows, "\n")
}

const (
	selStyle  = "\x1b[7m"          // reverse: what the transcript's own selection uses
	findStyle = "\x1b[43m\x1b[30m" // yellow on black: a hit of the last search
	curStyle  = "\x1b[7m\x1b[1m"   // reverse and bold: the cell under the cursor
)

// paintLine draws a line with everything copy mode marks on it: the hits of the
// last search, the selection and the cursor cell. One pass decides the style of
// each display cell, because painting them one after another in escape codes
// leaks one style into the next mark.
func (cm *copyMode) paintLine(i int, line string) string {
	w := max(cm.widths[i], 1)
	cells := make([]string, w)
	put := func(from, to int, style string) {
		for c := max(0, from); c < min(to, w); c++ {
			if c < len(cm.img[i]) && cm.img[i][c] {
				continue // a placeholder cell keeps its colour, and its picture
			}
			cells[c] = style
		}
	}
	if cm.last != "" {
		for _, h := range cm.hits(i) {
			style := findStyle
			if cm.cur.line == i && cm.cur.col >= h.from && cm.cur.col < h.to {
				style = selStyle // the hit the cursor sits on
			}
			put(h.from, h.to, style)
		}
	}
	if cm.sel {
		a, b := cm.ordered()
		if i >= a.line && i <= b.line {
			from, to := 0, w
			if !cm.line {
				if i == a.line {
					from = min(a.col, w)
				}
				if i == b.line {
					to = min(cm.cellEnd(i, b.col), w)
				}
			}
			if from < to && strings.TrimSpace(ansi.Strip(ansi.Cut(line, from, to))) != "" {
				put(from, to, selStyle)
			}
		}
	}
	if i == cm.cur.line {
		put(cm.cur.col, max(cm.cellEnd(i, cm.cur.col), cm.cur.col+1), curStyle)
	}

	rs, cols := cm.rs[i], cm.cols[i]
	var out strings.Builder
	at := 0
	for j := 0; j < len(rs); {
		c := cols[j]
		style := ""
		if c < w {
			style = cells[c]
		}
		end, k := c+max(1, runewidth.RuneWidth(rs[j])), j+1
		for ; k < len(rs); k++ {
			c2 := cols[k]
			next := ""
			if c2 < w {
				next = cells[c2]
			}
			if next != style {
				break
			}
			end = c2 + max(1, runewidth.RuneWidth(rs[k]))
		}
		seg := ansi.Cut(line, at, end)
		if style == "" {
			out.WriteString(seg)
		} else {
			out.WriteString("\x1b[0m" + style + ansi.Strip(seg) + "\x1b[0m")
		}
		at, j = end, k
	}
	out.WriteString(ansi.TruncateLeft(line, at, ""))
	// a blank line has no cell to mark, so the cursor gets one of its own: without it
	// the block goes out on every blank row between the turns, which is where the
	// bottom row sits while the transcript is read back
	if i == cm.cur.line && cm.widths[i] == 0 {
		out.WriteString("\x1b[0m" + curStyle + " " + "\x1b[0m")
	}
	return keepPicture(out.String(), line)
}

// keepPicture puts the picture's mark back where it pointed. Painting rebuilds a line
// from the stripped text, and cutting by display column can drop a zero-width escape,
// which shows a picture in the transcript and nothing in copy mode. Whichever segment
// kept the mark is trying to place that picture anyway, so it is spliced at the column
// the mark had and nowhere else.
func keepPicture(painted, line string) string {
	loc := imageMarkPattern.FindStringIndex(line)
	if loc == nil {
		return painted
	}
	mark := line[loc[0]:loc[1]]
	col := ansi.StringWidth(plainText(line[:loc[0]]))
	// a segment boundary may have kept the mark already, at the column the text put it.
	// One mark places a picture, two place two.
	painted = imageMarkPattern.ReplaceAllString(painted, "")
	return ansi.Truncate(painted, col, "") + mark + ansi.TruncateLeft(painted, col, "")
}

// hits finds every occurrence of the last search on a line, in display columns.
func (cm *copyMode) hits(i int) []struct{ from, to int } {
	q := []rune(strings.ToLower(cm.last))
	rs, cols := cm.rs[i], cm.cols[i]
	var found []struct{ from, to int }
	for k := 0; k+len(q) <= len(rs); k++ {
		if !strings.EqualFold(string(rs[k:k+len(q)]), cm.last) {
			continue
		}
		last := k + len(q) - 1
		found = append(found, struct{ from, to int }{
			from: cols[k],
			to:   cols[last] + max(1, runewidth.RuneWidth(rs[last])),
		})
		k += len(q) - 1
	}
	return found
}

// prompt is the search line as it is typed, on the status line's left, the way
// tmux shows its copy-mode prompt.
func (cm *copyMode) prompt() (string, bool) {
	if !cm.editing {
		return "", false
	}
	lead := "/"
	if cm.back {
		lead = "?"
	}
	return lead + cm.query, true
}

// indicator is the copy mode readout tmux puts at the right of the status line:
// the mode, the cursor's position and what is selected.
func (cm *copyMode) indicator(room int) string {
	mode := "copy"
	if cm.sel {
		mode = "copy V"
		if !cm.line {
			mode = "copy v"
		}
	}
	text := "[" + mode + "] " + cm.location()
	if cm.sel {
		if cm.line {
			a, b := cm.ordered()
			text += " · lines " + itoa(a.line+1) + "-" + itoa(b.line+1)
		} else {
			text += " · " + itoa(len([]rune(cm.text()))) + " chars"
		}
	}
	if lipgloss.Width(text) > room {
		return ansi.Truncate(text, max(0, room), "")
	}
	return text
}

// location is the cursor's place in the snapshot, the way tmux shows it.
func (cm *copyMode) location() string {
	return itoa(cm.cur.line+1) + "/" + itoa(len(cm.lines))
}

// itoa writes a small count without pulling fmt into the render path.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// openCopyMode freezes the transcript for copy mode. A shell tab or a floating
// pane has no snapshot of its own, so it says so instead of opening one.
func (m Model) openCopyMode() (tea.Model, tea.Cmd) {
	if m.overlay == ovPane {
		m.setStatus("Close the pane first: copy mode reads the agent's transcript behind it", true)
		return m, nil
	}
	if m.overlay != ovNone {
		return m, nil
	}
	if m.selTerm != "" {
		t := m.terms[m.selTerm]
		if t == nil || t.emu == nil {
			m.setStatus("Nothing to copy yet: the shell has not drawn anything", true)
			return m, nil
		}
		if m.cm != nil {
			return m, nil
		}
		// a shell freezes its scrollback over its screen, the way tmux's copy mode
		// reads back past the top of the window
		lines := t.scrollLines()
		cm := newCopyMode(lines, m.copyHeight())
		cm.off = max(0, len(lines)-cm.h)
		cm.startCursor()
		cm.ensureVisible()
		m.cm = cm
		return m, nil
	}
	a := m.current()
	if a == nil {
		m.setStatus("Nothing to copy: no agent transcript is open", true)
		return m, nil
	}
	if m.cm != nil {
		return m, nil
	}
	m.refreshViewport() // snapshot what is on screen right now
	cm := newCopyMode(m.vpLines, m.copyHeight())
	cm.savedOff, cm.savedFollow = m.vp.YOffset, m.follow || m.vp.AtBottom()
	cm.off = m.vp.YOffset
	cm.startCursor()
	cm.ensureVisible()
	m.cm = cm
	return m, nil
}

// copyHeight is the rows copy mode may use: the whole body over a shell, whose
// pane runs under the message box, and the transcript's own viewport over an
// agent, so the composer keeps its rows.
func (m Model) copyHeight() int {
	if m.selTerm != "" {
		return max(1, m.bodyH())
	}
	return max(1, m.vp.Height)
}

// startCursor puts the cursor where tmux starts copy mode: on the last line with
// text on screen, at its first character, not in the empty space under it.
func (cm *copyMode) startCursor() {
	line := min(len(cm.lines)-1, cm.off+cm.h-1)
	for line > cm.off && strings.TrimSpace(string(cm.rs[line])) == "" {
		line--
	}
	col := 0
	for j, r := range cm.rs[line] {
		if r != ' ' && r != '\t' {
			col = cm.cols[line][j]
			break
		}
	}
	cm.cur = cm.clamp(textPos{line: line, col: col})
}

// closeCopyModeAtBottom drops the snapshot and returns to the live tail, the one
// place that keeps growing: ctrl+c is the way out of reading back.
func (m Model) closeCopyModeAtBottom() Model {
	m = m.closeCopyMode()
	m.follow = true
	m.refreshViewport()
	m.vp.GotoBottom()
	return m
}

// closeCopyMode drops the snapshot and puts the live transcript back where the
// reader left it: at the bottom while following, else at the same offset.
func (m Model) closeCopyMode() Model {
	cm := m.cm
	if cm == nil {
		return m
	}
	m.cm = nil
	m.follow = cm.savedFollow
	m.refreshViewport()
	if !cm.savedFollow {
		m.vp.SetYOffset(min(cm.savedOff, max(0, len(m.vpLines)-m.vp.Height)))
	}
	return m
}

// copyModeKey runs a key inside copy mode. The prefix still works: it leaves the
// snapshot and runs the binding, so ctrl+a x and friends behave as usual.
func (m Model) copyModeKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	cm := m.cm
	ks := k.String()
	switch {
	case m.prefix:
		m.prefix = false
		switch ks {
		case "esc":
			return m.closeCopyMode(), nil
		case "ctrl+c":
			return m.closeCopyModeAtBottom(), nil
		case keyPrefix:
			m = m.closeCopyMode()
			return m.literalPrefix(k)
		case "[":
			return m.closeCopyMode(), nil
		}
		m = m.closeCopyMode()
		return m.handleActionKey(k)
	case ks == keyPrefix:
		m.prefix = true
		return m, nil
	}

	if cm.editing { // the query is being typed
		return m.searchKey(k)
	}
	if ks == "/" || ks == "?" {
		cm.startSearch(ks == "?")
		return m, nil
	}
	switch ks {
	case "n", "N":
		if cm.query == "" {
			return m, nil
		}
		back := cm.back
		if ks == "N" {
			back = !back
		}
		if !cm.search(back, true) {
			m.setStatus("No match for "+cm.query, true)
		}
		return m, nil
	}

	if cm.pending != 0 { // the second half of gg, zz, zt or zb
		pending := cm.pending
		cm.pending = 0
		switch {
		case pending == 'g' && ks == "g":
			cm.gotoLine(0)
		case pending == 'z' && ks == "z":
			cm.place(cm.h / 2)
		case pending == 'z' && ks == "t":
			cm.place(0)
		case pending == 'z' && ks == "b":
			cm.place(cm.h - 1)
		}
		return m, nil
	}

	switch ks {
	case "q", "esc":
		return m.closeCopyMode(), nil
	case "ctrl+c": // out and down: the live tail, where the transcript keeps growing
		return m.closeCopyModeAtBottom(), nil
	case "h", "left":
		cm.moveCells(-1, false)
	case "l", "right":
		cm.moveCells(1, false)
	case "j", "down":
		if cm.cur.line >= len(cm.lines)-1 { // the last line: the live tail is below it
			return m.closeCopyMode(), nil
		}
		cm.moveLines(1)
	case "k", "up":
		cm.moveLines(-1)
	case "w":
		cm.wordMotion('w', false)
	case "W":
		cm.wordMotion('w', true)
	case "b":
		cm.wordMotion('b', false)
	case "B":
		cm.wordMotion('b', true)
	case "e":
		cm.wordMotion('e', false)
	case "E":
		cm.wordMotion('e', true)
	case "0", "home":
		cm.moveTo(textPos{line: cm.cur.line, col: 0})
	case "^":
		cm.firstNonBlank()
	case "$", "end":
		cm.lastCell()
	case "g":
		cm.pending = 'g'
	case "G":
		cm.gotoLine(len(cm.lines) - 1)
	case "H":
		cm.visibleLine(0)
	case "M":
		cm.visibleLine(cm.h / 2)
	case "L":
		cm.visibleLine(cm.h - 1)
	case "z":
		cm.pending = 'z'
	case "ctrl+u":
		cm.scrollBy(-cm.h / 2)
	case "ctrl+d":
		cm.scrollBy(cm.h / 2)
	case "ctrl+b", "pgup":
		cm.scrollBy(-cm.h + 1)
	case "ctrl+f", "pgdown":
		cm.scrollBy(cm.h - 1)
	case "v", " ":
		cm.visual(false)
	case "V":
		cm.visual(true)
	case "Y": // with a selection this copies it, without one the cursor's line
		text := strings.TrimRight(string(cm.rs[cm.cur.line]), " ")
		if cm.sel {
			text = cm.text()
		}
		if strings.TrimSpace(text) == "" {
			m.setStatus("That line is empty: nothing to copy", true)
			return m, nil
		}
		return m.closeCopyMode(), copyToClipboard(text)
	case "y":
		if !cm.sel {
			m.setStatus("Nothing selected: v starts a character selection, V whole lines", true)
			return m, nil
		}
		text := cm.text()
		if strings.TrimSpace(text) == "" {
			m.setStatus("Nothing selected: that range is only spaces", true)
			return m, nil
		}
		return m.closeCopyMode(), copyToClipboard(text)
	case "enter":
		if !cm.sel {
			m.setStatus("Nothing selected: v starts a character selection, V whole lines", true)
			return m, nil
		}
		text := cm.text()
		cm.sel, cm.pending = false, 0 // the next copy must not reuse this text
		if strings.TrimSpace(text) == "" {
			m.setStatus("Nothing selected: that range is only spaces", true)
			return m, nil
		}
		return m, copyToClipboard(text)
	}
	return m, nil
}

// copyModeMouse scrolls the snapshot with the wheel and drags a selection on it.
// A notch down from the end of the snapshot is the live tail again.
func (m Model) copyModeMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	cm := m.cm
	if cm == nil {
		return m, nil
	}
	switch {
	case msg.Button == tea.MouseButtonWheelUp:
		cm.scrollBy(-max(1, m.prefs.Transcript.WheelLines))
	case msg.Button == tea.MouseButtonWheelDown:
		if cm.off >= max(0, len(cm.lines)-cm.h) { // the snapshot has nothing below
			return m.closeCopyMode(), nil
		}
		cm.scrollBy(max(1, m.prefs.Transcript.WheelLines))
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
		cm.moveTo(m.copyPosAt(msg.X, msg.Y))
		cm.sel, cm.line, cm.anchor = true, false, cm.cur
	case msg.Action == tea.MouseActionMotion && cm.sel:
		if msg.Y < m.headLines() {
			cm.off = max(0, cm.off-1)
		} else if msg.Y >= m.headLines()+cm.h {
			cm.off = min(cm.off+1, max(0, len(cm.lines)-cm.h))
		}
		cm.cur = cm.clamp(m.copyPosAt(msg.X, msg.Y))
	case msg.Action == tea.MouseActionRelease && cm.sel:
		text := cm.text()
		if strings.TrimSpace(text) == "" {
			cm.sel = false
			return m, nil
		}
		return m.closeCopyMode(), copyToClipboard(text)
	}
	return m, nil
}

// resize keeps the snapshot as it was and moves the window over it: the text never
// rerenders under the cursor, the rows just change.
func (cm *copyMode) resize(h int) {
	cm.h = max(1, h)
	cm.cur = cm.clamp(cm.cur)
	cm.ensureVisible()
}

// copyPosAt maps a screen cell onto the snapshot.
func (m Model) copyPosAt(x, y int) textPos {
	ox, oy := m.vpOrigin()
	row := min(max(y-oy, 0), m.cm.h-1)
	return textPos{line: m.cm.off + row, col: max(0, x-ox)}
}
