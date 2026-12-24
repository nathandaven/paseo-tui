package main

// The picture preview (I, or a click on a thumbnail): one picture in a popup over the
// transcript, the shape lazygit puts a panel in. While it is open the transcript is a
// still of the frame it opened over, so nothing underneath can leave a mark on the
// picture, and closing it is a repaint of the same screen rather than a native image
// taken back out of a frame that kept changing under it.

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// imageID is the one picture the preview owns. A step to the next one deletes it and
// places the new picture under the same id, so nothing is left behind.
const imageID = 731

type imagePreview struct {
	paths  []string // in the order the transcript shows them, oldest first
	idx    int
	base   string // the transcript screen as it stood when the preview opened
	follow bool   // the transcript was following its newest entry when this opened
	offset int    // the scroll position it had, to come back to
}

// openPreview shows the newest picture the open transcript names.
func (m *Model) openPreview() (tea.Model, tea.Cmd) {
	paths := m.picturePaths()
	if len(paths) == 0 {
		m.setStatus("No picture in this transcript", true)
		return m, nil
	}
	return m, m.openPreviewAt(paths[len(paths)-1])
}

// openPreviewAt opens the preview on one picture, at the place it holds in the
// transcript's pictures, so next and previous walk the list from the one clicked.
func (m *Model) openPreviewAt(path string) tea.Cmd {
	paths := m.picturePaths()
	idx := -1
	for i, p := range paths {
		if p == path {
			idx = i
			break
		}
	}
	if idx < 0 { // a picture the list of the newest few left out
		paths = append([]string{path}, paths...)
		idx = 0
	}
	if m.session != nil {
		// the transcript's pictures are not on the screen the preview draws, and the
		// frame that carries this one takes them out of the terminal with it
		m.session.dropAll()
	}
	m.preview = &imagePreview{
		paths: paths, idx: idx,
		base:   m.previewStill(), // the still the popup floats over
		follow: m.follow || m.vp.AtBottom(),
		offset: m.vp.YOffset,
	}
	m.overlay = ovImage
	// the bytes may still be on the daemon's machine, and the first frame wants them
	// on a screen with nothing else on it
	return tea.Batch(m.fetchImages(paths[idx:idx+1]), m.clearForPicture())
}

// clearForPicture erases the screen and makes the renderer write every line of what
// follows, which is how a native placement is opened, replaced, resized and closed.
func (m *Model) clearForPicture() tea.Cmd {
	if m.imageProtocol() == protoNone {
		return nil
	}
	if m.session != nil {
		m.session.dropAll() // the transcript's cells are gone with the frame that carried them
	}
	return tea.ClearScreen
}

// previewStill is the transcript screen the popup floats over, drawn in half blocks like
// the frame that carries it: a placeholder cell behind the popup would name a picture the
// preview has just taken out of the terminal.
func (m *Model) previewStill() string {
	cells := m.render.Cells
	m.render.Cells = false
	m.render.Reset()
	out := m.transcriptScreen()
	m.render.Cells = cells
	m.render.Reset()
	return out
}

// picturePaths lists the pictures in the open transcript in the order it shows them,
// oldest first, so next walks down the transcript the way reading does. A long session
// keeps its last twenty-four, which is as far back as a preview steps.
func (m *Model) picturePaths() []string {
	if a := m.current(); a != nil {
		m.render.Cwd = a.Cwd
	}
	var out []string
	seen := map[string]bool{}
	for i := range m.timeline.Entries {
		for _, p := range m.render.entryImages(m.timeline.Entries[i]) {
			if seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) > 24 {
		out = out[len(out)-24:]
	}
	return out
}

func (p *imagePreview) path() string { return p.paths[p.idx] }

// closePreview leaves the preview and puts the transcript back where it was. The
// frame that follows redraws every row of the screen, so nothing of the preview
// stays behind it.
func (m *Model) closePreview() tea.Cmd {
	p := m.preview
	m.overlay, m.preview = ovNone, nil
	if p == nil {
		return nil
	}
	native := m.imageProtocol() != protoNone
	if native && m.session != nil {
		m.session.deleteData(imageID) // the frame that follows carries it out
	}
	m.refreshViewport()
	if p.follow {
		m.follow = true
		m.vp.GotoBottom()
	} else {
		m.follow = false
		m.vp.SetYOffset(p.offset)
	}
	if native {
		return tea.ClearScreen
	}
	return nil
}

// previewStep moves through the pictures, asking for the one that is not here yet.
func (m *Model) previewStep(d int) tea.Cmd {
	p := m.preview
	p.idx = (p.idx + d + len(p.paths)) % len(p.paths)
	// the new picture is placed on a screen with no part of the old one left on it
	return tea.Batch(m.fetchImages([]string{p.path()}), m.clearForPicture())
}

func (m *Model) previewKey(k tea.KeyMsg) tea.Cmd {
	switch k.String() {
	case "esc", "q", "enter", "i", "I":
		return m.closePreview()
	case "n", "right", "down", "j", "l", " ":
		return m.previewStep(1)
	case "p", "left", "up", "k", "h":
		return m.previewStep(-1)
	}
	return nil
}

// transcriptProtocol is how the transcript draws a picture. Cells that own the picture
// are the good answer and the rare one: it needs a terminal that knows the placeholder
// character and draws it as text, so only one that says it is kitty is asked, and
// never on tmux's behalf.
//
// [images] protocol is not consulted. It is a viewer setting, and a transcript that
// changed with it would be a setting doing something it does not say.
type transcriptProtocol int

const (
	transcriptBlocks     transcriptProtocol = iota // half blocks: cells, like the text around them
	transcriptKittyCells                           // placeholder cells the terminal draws the picture under
)

func (p transcriptProtocol) String() string {
	return [...]string{"blocks", "cells"}[p]
}

// kittyPlaceholders is whether the terminal is kitty, the one that can tie a picture
// to cells. Ghostty and WezTerm answer the kitty graphics protocol but not its
// placeholders, so both are refused before the environment is asked: an unknown
// terminal never gets them.
//
// Version 0.28 is the first with placeholders, and there is no reliable way to ask
// for a version through tmux, so an identified kitty is taken at its word.
func kittyPlaceholders() bool {
	if wezterm() || ghostty() {
		return false
	}
	return os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(os.Getenv("TERM"), "kitty")
}

// ghostty identifies the terminal whose pictures are its own, not cells.
func ghostty() bool {
	return os.Getenv("TERM_PROGRAM") == "ghostty" || strings.Contains(os.Getenv("TERM"), "ghostty")
}

// transcriptProtocol picks the mode this terminal gets. There are two, and neither
// puts a native image in the scrolling transcript: kitty draws the picture under the
// cells it owns, and every other terminal gets half blocks that scroll as text.
//
// A terminal that speaks the iTerm2 inline escape used to get one written into the
// transcript. It has no way to take a picture back, so a repaint that skipped a line
// left the picture over whatever had moved there. docs/images.md says what that
// looked like.
func (m Model) transcriptProtocol() transcriptProtocol {
	if !m.prefs.Images.Inline || m.prefs.Images.Rows < 1 {
		return transcriptBlocks
	}
	if kittyPlaceholders() && rgbImages() {
		return transcriptKittyCells
	}
	return transcriptBlocks
}

// rgbImages is whether intact 24-bit foreground colours reach the terminal, which the
// placeholder cells need: they carry the image id in the foreground colour, and a
// terminal that reduces it draws another picture or none.
//
// Inside tmux the pane's own COLORTERM says nothing, so the outer client is asked what
// features it advertised. When that cannot be read, the answer is no.
//
// The answer is asked once. It is read on the render path, where asking tmux costs a
// process, and a terminal does not gain 24-bit colour while the program runs.
func rgbImages() bool {
	rgbCache.mu.Lock()
	defer rgbCache.mu.Unlock()
	if !rgbCache.known {
		rgbCache.value = probeRGB()
		rgbCache.known = true
	}
	return rgbCache.value
}

var rgbCache struct {
	mu    sync.Mutex
	known bool
	value bool
}

// resetRGBProbe forgets the cached answer, for a test that changes the environment it
// was asked in.
func resetRGBProbe() {
	rgbCache.mu.Lock()
	rgbCache.known = false
	rgbCache.mu.Unlock()
}

func probeRGB() bool {
	if os.Getenv("TMUX") != "" {
		if features, ok := tmuxTermFeatures(); ok {
			return strings.Contains(strings.ToUpper(features), "RGB")
		}
		return false
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	return strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit")
}

// tmuxTermFeatures asks tmux what the client at the other end can show. A variable so
// a test can answer without a server. The timeout is there because a wedged server
// must cost half blocks, not the window.
var tmuxTermFeatures = func() (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tmux", "display-message", "-p", "#{client_termfeatures}").Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// passthrough wraps an escape for tmux, which hands it to the terminal under it
// when `set -g allow-passthrough on` is set.
func passthrough(seq string) string {
	if os.Getenv("TMUX") == "" {
		return seq
	}
	return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
}

// kittyChunks splits the base64 in pieces, as the protocol asks.
func kittyChunks(payload, head string) string {
	var b strings.Builder
	for i := 0; ; i += 4096 {
		end := min(i+4096, len(payload))
		more := end < len(payload)
		ctrl := head
		switch {
		case i == 0 && more:
			ctrl = head + ",m=1"
		case i == 0:
		case more:
			ctrl = "m=1,q=2"
		default:
			ctrl = "m=0,q=2"
		}
		b.WriteString("\x1b_G" + ctrl + ";" + payload[i:end] + "\x1b\\")
		if !more {
			break
		}
	}
	return passthrough(b.String())
}

// kittyDeleteData takes the pixels as well, which is what a picture nobody will show
// again needs: an id that comes back must not find the old picture behind it.
func kittyDeleteData(id int) string {
	return passthrough(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id))
}

// wezterm asks whether the terminal is WezTerm, which several of its extensions
// depend on.
func wezterm() bool {
	return os.Getenv("WEZTERM_PANE") != "" || os.Getenv("TERM_PROGRAM") == "WezTerm"
}

// ---------- the terminal's own graphics ----------

// protocol is what the preview can draw with. It is a viewer setting and only ever a
// viewer setting: the transcript is cells, because a native placement lives in a layer
// of its own that a scrolling, redrawing frame cannot be trusted to keep in step. The
// preview can be trusted, because it is static. Nothing is drawn over the picture while
// it is up, and every way out deletes it by id and repaints the screen.
type protocol int

const (
	protoNone      protocol = iota
	protoKitty              // the escape goes in the picture's own line, where the cursor already is
	protoKittyTail          // the escape goes after the frame, at a corner the frame reserved
)

func (p protocol) String() string {
	return [...]string{"blocks", "kitty", "kitty-at-end"}[p]
}

// imageProtocol is what the preview draws with: asked for by the settings, or read from
// what the terminal announces. tmux passes those variables through, so the answer is the
// outer terminal's.
//
// The iTerm2 inline escape is refused, WezTerm and rio with it. A terminal that speaks it
// attaches the picture to the cells it covers (`cell.attrs_mut().set_image(img)` in
// WezTerm's term/src/terminalstate/image.rs), which is what left copies of the picture
// over the transcript before, and is why the kitty escape is used everywhere instead.
func (m Model) imageProtocol() protocol {
	switch m.prefs.Images.Protocol {
	case "iterm", "off":
		return protoNone
	case "kitty":
		return kittyProtocol() // which of the two placements is the terminal's business
	}
	return kittyProtocol()
}

// kittyProtocol picks the kitty escape for this terminal: kitty and Ghostty keep a
// placement in a layer of its own, so it can be written in the picture's own line and
// the rows under it written as usual. WezTerm keeps the picture in the cells it covers,
// so any write to those cells erases it: there the frame is written first and the
// picture placed after it, from a corner the frame reserved and the cursor addresses.
func kittyProtocol() protocol {
	if wezterm() {
		return protoKittyTail
	}
	if kittyGraphics() {
		return protoKitty
	}
	return protoNone
}

// kittyGraphics is whether the terminal speaks the kitty graphics protocol, which is the
// one that can delete a picture by id. Ghostty answers it as well, so it is asked with
// kitty.
func kittyGraphics() bool {
	return os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(os.Getenv("TERM"), "kitty") || ghostty()
}

// kittyPlace transmits a png and places it at the cursor, scaled into the cells the
// preview made for it. C=1 keeps the cursor where it is, so the rest of the line and
// the rows under it are written as usual and the picture stays under them.
func kittyPlace(data []byte, w, h, cols, rows, id int) string {
	head := fmt.Sprintf("a=T,f=100,i=%d,q=2,C=1,s=%d,v=%d,c=%d,r=%d", id, w, h, cols, rows)
	return kittyChunks(base64.StdEncoding.EncodeToString(data), head)
}

// ---------- the frame ----------

// previewView is the whole screen while the preview is open: the transcript as it stood
// when the popup opened, and the popup over it, the picture centred inside a border with
// what the keys do under it. The transcript underneath is a still, so a thumbnail cannot
// scroll out from under the picture and leave a mark on it.
func (m Model) previewView() string {
	if m.height < 2 || m.width < 3 { // a window too small for a box gets one rule
		return sBorder.Render(strings.Repeat("─", max(1, m.width)))
	}
	box := m.previewBox()
	innerW, innerH := max(0, box.W-2), max(0, box.H-2)
	p := m.preview
	lines := make([]string, 0, innerH)
	if innerH > 0 {
		// the file the picture was read from on the agent's machine, when the transcript
		// says which it was, and the copy paseo kept of it: one is what a reader
		// recognises, the other is what is on this disk
		label := copyLabel(p.path())
		if source := m.images.originOf(p.path()); source != "" {
			label = source + " → " + label
		}
		tail := fmt.Sprintf(" · %d/%d · %s", p.idx+1, len(p.paths), sizeLabel(len(m.images.bytes[p.path()])))
		title := " " + tailPath(label, max(8, innerW-ansi.StringWidth(tail))) + tail
		lines = append(lines, sAccent.Render(truncate(title, innerW)))
	}
	data := m.images.bytes[p.path()]
	body := m.previewBody(data, innerW, max(0, innerH-2))
	lines = append(lines, body...)
	if innerH > len(lines) {
		lines = append(lines, sMuted.Render(truncate(previewHint(len(p.paths) > 1), innerW)))
	}
	for len(lines) < innerH { // a window too short for the hints keeps the picture
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	var b strings.Builder
	b.WriteString(sBorder.Render("┌" + strings.Repeat("─", innerW) + "┐"))
	for _, line := range lines {
		line = ansi.Truncate(line, innerW, "")
		b.WriteString("\n" + sBorder.Render("│") + line + strings.Repeat(" ", max(0, innerW-ansi.StringWidth(line))) + sBorder.Render("│"))
	}
	b.WriteString("\n" + sBorder.Render("└"+strings.Repeat("─", innerW)+"┘"))
	return floatOver(m.previewBase(), b.String(), box.X, box.Y) + m.previewTail()
}

// previewShare is how much of the window the popup takes, nine tenths of each way. A
// share rather than a column count, so it is the same shape on a wide terminal as on a
// narrow one: a fixed number of columns is a popup at eighty and a band at two hundred.
const previewShare = 90 // per cent

// previewBox is where the popup sits: ninety per cent of the window, centred, with the
// transcript still showing at the edges.
func (m Model) previewBox() imageRect {
	w := max(3, min(m.width, m.width*previewShare/100))
	h := max(3, min(m.height, m.height*previewShare/100))
	return imageRect{X: (m.width - w) / 2, Y: (m.height - h) / 2, W: w, H: h}
}

// previewBase is the still the popup floats over, as many rows as the window has now:
// a window that grew under an open preview gets the blank rows it has no still for.
func (m Model) previewBase() string {
	lines := strings.Split(m.preview.base, "\n")
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for len(lines) < m.height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// previewTail places the picture after the frame has been written, which is the only
// order that works on a terminal that keeps a picture in the cells under it: by the time
// this runs every cell of the modal has been written, so nothing writes over the picture
// until the preview changes. The cursor is on the frame's last row, and the move back up
// to the picture's corner is relative, so no row of the screen is named.
func (m Model) previewTail() string {
	if m.imageProtocol() != protoKittyTail || m.preview == nil {
		return ""
	}
	data := m.images.bytes[m.preview.path()]
	r := m.previewRect()
	if len(data) == 0 || r.W < 1 || r.H < 1 {
		return ""
	}
	seq := m.images.nativeEscape(m.preview.path(), r.W, r.H)
	if seq == "" {
		return ""
	}
	up := max(0, m.height-1-r.Y)
	out := "\r"
	if up > 0 {
		out += ansi.CursorUp(up)
	}
	if r.X > 0 {
		out += ansi.CursorForward(r.X)
	}
	return out + seq
}

// previewHint is the line under the picture.
func previewHint(many bool) string {
	if many {
		return " h/l or arrows: previous and next · esc close"
	}
	return " esc close"
}

// sizeLabel is how big a picture is, in the units a file manager would use.
func sizeLabel(n int) string {
	switch {
	case n == 0:
		return "loading"
	case n < 1024:
		return strconv.Itoa(n) + " B"
	case n < 1<<20:
		return strconv.Itoa((n+512)/1024) + " KB"
	}
	return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
}

// previewBody is the picture's rows, as many as fit. A terminal that can draw the
// picture itself gets the escape on the first of those rows, at the column the picture
// starts at, with the rows under it left blank for it. Otherwise the picture is half
// blocks, centred in w columns.
func (m Model) previewBody(data []byte, w, rows int) []string {
	out := make([]string, rows)
	if rows <= 0 {
		return out
	}
	if len(data) == 0 {
		out[rows/2] = centred(sMuted.Render("loading…"), w)
		return out
	}
	switch m.imageProtocol() {
	case protoKitty:
		return m.previewNative(data, w, rows)
	case protoKittyTail:
		return m.previewReserved(data, w, rows)
	}
	block := blocksFromBytes(data, w, rows)
	if len(block) == 0 {
		out[rows/2] = centred(sRed.Render("cannot read this picture"), w)
		return out
	}
	top := max(0, (rows-len(block))/2)
	for i, line := range block {
		if top+i >= rows {
			break
		}
		out[top+i] = centred(line, w)
	}
	return out
}

// previewReserved leaves the rows the picture will take blank, for a placement that is
// made after the frame is written.
func (m Model) previewReserved(data []byte, w, rows int) []string {
	out := make([]string, rows)
	pw, ph := imagePixels(data)
	if cols, lines := imageSize(pw, ph, w, rows); cols < 1 || lines < 1 {
		out[rows/2] = centred(sRed.Render("cannot read this picture"), w)
	}
	return out
}

// previewNative reserves the picture's rows and puts the escape on the first of them,
// at the column it starts at: the cursor is already there, having written the spaces
// before it, so the placement needs no address of its own.
func (m Model) previewNative(data []byte, w, rows int) []string {
	out := make([]string, rows)
	path := m.preview.path()
	pw, ph := imagePixels(data)
	cols, lines := imageSize(pw, ph, w, rows)
	if cols < 1 || lines < 1 {
		out[rows/2] = centred(sRed.Render("cannot read this picture"), w)
		return out
	}
	seq := m.images.nativeEscape(path, cols, lines)
	if seq == "" {
		out[rows/2] = centred(sRed.Render("cannot read this picture"), w)
		return out
	}
	left, top := max(0, (w-cols)/2), max(0, (rows-lines)/2)
	out[top] = strings.Repeat(" ", left) + seq
	return out
}

// centred puts a line in the middle of w columns.
func centred(line string, w int) string {
	if pad := (w - ansi.StringWidth(line)) / 2; pad > 0 {
		return strings.Repeat(" ", pad) + line
	}
	return line
}

// previewRect is where the picture sits on the screen, which is what tells a click on
// the preview from a click beside it.
func (m Model) previewRect() imageRect {
	if m.preview == nil {
		return imageRect{}
	}
	box := m.previewBox()
	innerW, innerH := max(0, box.W-2), max(0, box.H-2)
	rows := max(0, innerH-2)
	w, h := imagePixels(m.images.bytes[m.preview.path()])
	cols, lines := imageSize(w, h, innerW, rows)
	return imageRect{
		X: box.X + 1 + max(0, (innerW-cols)/2),
		Y: box.Y + 2 + max(0, (rows-lines)/2),
		W: cols, H: lines,
	}
}

// imageAt is the picture under a screen cell, or false when the cell holds text.
// The regions were recorded while the content was rendered, so a thumbnail is found
// through the sidebar, the transcript's origin and its scroll position rather than by
// reading escapes back off the screen.
func (m *Model) imageAt(x, y int) (string, bool) {
	ox, oy := m.vpOrigin()
	if x < ox || x >= ox+m.vp.Width || y < oy || y >= oy+m.vp.Height {
		return "", false
	}
	line, col := m.vp.YOffset+y-oy, x-ox
	for i := len(m.render.Regions) - 1; i >= 0; i-- { // the topmost one wins
		r := m.render.Regions[i]
		if line >= r.Start && line < r.End && col >= r.X && col < r.X+r.W {
			return r.Path, true
		}
	}
	return "", false
}

// imageRect is a rectangle of terminal cells.
type imageRect struct{ X, Y, W, H int }

func (r imageRect) holds(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// imagePixels is the picture's size, without decoding all of it.
func imagePixels(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// copyLabel names the copy paseo kept of a picture. It is a hash, and a hash is read by
// its start, so a long one is cut to twelve characters and keeps its extension.
func copyLabel(path string) string {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if len(stem) > 16 {
		stem = stem[:12] + "…"
	}
	return stem + ext
}

// tailPath is a path cut from the left to w columns, since the end of a path is the part
// that tells one picture from another.
func tailPath(p string, w int) string {
	if ansi.StringWidth(p) <= w {
		return p
	}
	return "…" + ansi.TruncateLeft(p, ansi.StringWidth(p)-max(1, w-1), "")
}
