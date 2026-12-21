package main

// The daemon owns the pty, wherever the workspace lives, and streams the screen
// here, so one code path serves a local daemon and a host reached over ssh. Two
// things draw a terminal: the floating panes e, F and L, and terminal tabs (T),
// which sit in the tab bar beside the agents, as they do in the desktop app.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

// TermInfo is a terminal as the daemon lists it.
type TermInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Cwd         string `json:"cwd"`
	WorkspaceID string `json:"workspaceId"`
	Activity    string `json:"activity"`
}

// daemonTerm is one terminal's screen here plus what the tab bar shows.
type daemonTerm struct {
	info  TermInfo
	dir   string   // the workspace directory it was opened for, which the daemon may resolve
	popup paneKind // the pane it serves, or paneTab
	emu   *vt.SafeEmulator
	w, h  int
	dead  bool
	alt   atomic.Bool // a full-screen program is in charge
}

// termDataMsg carries a chunk of a terminal's output, decoded from the bridge.
type termDataMsg struct {
	id   string
	data []byte
}

// termExitMsg reports that a terminal is gone.
type termExitMsg struct{ id string }

// termsMsg is the daemon's terminal collection, which includes terminals the
// desktop opened.
type termsMsg struct{ terms []TermInfo }

type termCreatedMsg struct {
	term *daemonTerm
	err  error
}

// write feeds output into the emulator. The screen redraws on the next frame.
func (t *daemonTerm) write(data []byte) {
	t.noteAltScreen(data)
	if _, err := t.emu.Write(data); err != nil {
		t.dead = true
	}
}

// noteAltScreen follows the switch between the main and the alternate screen in
// the program's own output. Asking the emulator instead would need the lock it
// holds while it waits for these very answers to be read.
func (t *daemonTerm) noteAltScreen(data []byte) {
	for _, seq := range [][]byte{
		[]byte("\x1b[?1049h"), []byte("\x1b[?1047h"), []byte("\x1b[?47h"),
	} {
		if bytes.Contains(data, seq) {
			t.alt.Store(true)
		}
	}
	for _, seq := range [][]byte{
		[]byte("\x1b[?1049l"), []byte("\x1b[?1047l"), []byte("\x1b[?47l"),
	} {
		if bytes.Contains(data, seq) {
			t.alt.Store(false)
		}
	}
}

// resize tells the daemon the size its screen is drawn at.
func (m *Model) resizeTerm(t *daemonTerm, w, h int) {
	if t == nil || t.dead || t.emu == nil || (t.w == w && t.h == h) || w < 2 || h < 2 {
		return
	}
	t.w, t.h = w, h
	t.emu.Resize(w, h)
	m.notify("termResize", map[string]any{"termId": t.info.ID, "rows": h, "cols": w, "claim": m.shows(t)})
}

// shows reports whether this terminal is on screen, which is when the pty should
// follow the size we draw it at.
func (m Model) shows(t *daemonTerm) bool {
	if t.popup == paneTab {
		return t.info.ID == m.selTerm
	}
	return m.overlay == ovPane && m.paneShown == paneID{t.popup, t.dir}
}

// resizeTerms reflows every terminal to the size it currently occupies.
func (m *Model) resizeTerms() {
	w, h := m.paneBox()
	for _, t := range m.terms {
		if t.popup != paneTab {
			m.resizeTerm(t, w-2, h-3)
			continue
		}
		if t.info.ID == m.selTerm {
			tw, th := m.termTabSize()
			m.resizeTerm(t, tw, th)
		}
	}
}

// termTabSize is the room a terminal tab has for its screen: the main column
// under the header, without the box's border and its title row.
func (m Model) termTabSize() (int, int) {
	// a terminal tab is a pane: no frame in either presentation, so it takes the
	// whole main column under the tab row
	return max(2, m.mainW()), max(2, m.bodyH())
}

// openTerm creates a terminal in the workspace's directory and shows it. The
// daemon starts the program, so this works whether the daemon is on this machine
// or on another one.
func (m *Model) openTerm(workspaceID, cwd, name, command string, args []string, popup paneKind) tea.Cmd {
	fields := map[string]any{"workspaceId": workspaceID, "cwd": cwd, "name": name, "command": command}
	if len(args) > 0 {
		fields["args"] = args
	}
	if popup == paneTab {
		w, h := m.termTabSize()
		fields["rows"], fields["cols"] = h, w
	} else {
		w, h := m.paneBox()
		fields["rows"], fields["cols"] = h-3, w-2
	}
	br := m.br
	return func() tea.Msg {
		if br == nil {
			return termCreatedMsg{err: fmt.Errorf("not connected")}
		}
		data, err := br.Call("termCreate", fields, 30*time.Second)
		if err != nil {
			return termCreatedMsg{err: err}
		}
		var info TermInfo
		if err := json.Unmarshal(data, &info); err != nil {
			return termCreatedMsg{err: err}
		}
		if _, err := br.Call("termSubscribe", map[string]any{"termId": info.ID}, 15*time.Second); err != nil {
			return termCreatedMsg{err: err}
		}
		info.Name = name
		return termCreatedMsg{term: &daemonTerm{info: info, dir: cwd, popup: popup}}
	}
}

// adopt installs a freshly created terminal in the model.
func (m *Model) adopt(t *daemonTerm) tea.Cmd {
	if t.emu == nil {
		w, h := m.termTabSize()
		if t.popup != paneTab {
			bw, bh := m.paneBox()
			w, h = bw-2, bh-3
		}
		t.emu, t.w, t.h = vt.NewSafeEmulator(max(2, w), max(2, h)), w, h
	}
	m.terms[t.info.ID] = t
	m.termOwned[t.info.ID] = true
	t.w, t.h = 0, 0 // the create answer is not proof the program took the size
	go m.pumpReplies(t)
	if pending := m.termPend[t.info.ID]; len(pending) > 0 {
		t.write(pending)
		delete(m.termPend, t.info.ID)
	}
	if t.popup != paneTab {
		m.forgetTermTab(t.info.ID)
	}
	switch t.popup {
	case paneTab:
		m.termTabs[t.info.WorkspaceID] = append(m.termTabs[t.info.WorkspaceID], t.info.ID)
		m.openTermTab(t.info.ID)
	default:
		key := paneID{t.popup, t.dir}
		m.panes[key] = t
		m.overlay, m.paneShown = ovPane, key
		if m.focus == focusInput {
			m.focus = focusList
			m.input.Blur()
		}
	}
	m.resizeTerms()
	return nil
}

// forgetTermTab takes a terminal out of the tab bar. A pane's terminal is never
// a tab, though the collection can list it before the create answer arrives.
func (m *Model) forgetTermTab(id string) {
	for ws, ids := range m.termTabs {
		out := ids[:0]
		for _, tid := range ids {
			if tid != id {
				out = append(out, tid)
			}
		}
		m.termTabs[ws] = out
	}
}

// pumpReplies drains the emulator's answers to the program. An unread pipe blocks
// the emulator, and with it the UI, so every answer is read. Only a full-screen
// program gets one, because a shell and its prompt do not wait for an answer, and
// a late one lands in the input line as text such as 62;1;6;22c.
func (m *Model) pumpReplies(t *daemonTerm) {
	br := m.br
	if br == nil {
		return
	}
	buf := make([]byte, 512)
	for {
		n, err := t.emu.Read(buf)
		if n > 0 && t.alt.Load() {
			br.Notify("termInput", map[string]any{"termId": t.info.ID, "data": string(buf[:n])})
		}
		if err != nil {
			return
		}
	}
}

// closeTerm kills a terminal and forgets it.
func (m *Model) closeTerm(id string) tea.Cmd {
	t := m.terms[id]
	if t == nil {
		return nil
	}
	t.dead = true
	delete(m.terms, id)
	delete(m.termPend, id)
	delete(m.termOwned, id)
	for key, p := range m.panes {
		if p.info.ID == id {
			delete(m.panes, key)
			if m.paneShown == key {
				m.overlay = ovNone
			}
		}
	}
	m.forgetTermTab(id)
	kill := m.call("", "termKill", map[string]any{"termId": id})
	if m.selTerm == id {
		m.selTerm = ""
		if back := m.selectLastChat(); back != nil {
			return tea.Batch(kill, back)
		}
	}
	return kill
}

// termAt is the terminal a pane shows.
func (m Model) termAt(id paneID) *daemonTerm { return m.panes[id] }

// termInput sends typed text to a terminal.
func (m *Model) termInput(id, data string) {
	m.notify("termInput", map[string]any{"termId": id, "data": data})
}

// notify sends an op without waiting for its answer, which is what input,
// resize and mouse events need.
func (m *Model) notify(op string, fields map[string]any) {
	if m.br == nil {
		return
	}
	m.br.Notify(op, fields)
}

// handleTermMsg folds the bridge's terminal messages into the model.
func (m *Model) handleTermMsg(msg BridgeMsg) tea.Cmd {
	switch msg.Type {
	case "term":
		data, err := base64.StdEncoding.DecodeString(msg.Chunk)
		if err != nil {
			return nil
		}
		t := m.terms[msg.TermID]
		if t == nil {
			// the replay arrives before the create is answered: keep it for adopt
			m.termPend[msg.TermID] = append(m.termPend[msg.TermID], data...)
			if len(m.termPend[msg.TermID]) > 1<<20 {
				m.termPend[msg.TermID] = m.termPend[msg.TermID][len(m.termPend[msg.TermID])-1<<19:]
			}
			return nil
		}
		t.write(data)
		return nil
	case "term_exit":
		if t := m.terms[msg.TermID]; t != nil && t.popup != paneTab {
			t.dead = true
			delete(m.terms, msg.TermID)
			for key, p := range m.panes {
				if p == t {
					delete(m.panes, key)
					if m.overlay == ovPane && m.paneShown == key {
						m.overlay = ovNone
					}
					m.setStatus(t.info.Name+" closed", false)
				}
			}
			return nil
		}
		m.closeTerm(msg.TermID)
		return nil
	case "terminals":
		return m.syncTerms(msg.Terminals)
	}
	return nil
}

// syncTerms reconciles the daemon's terminal list with the tabs: terminals from
// elsewhere become tabs, ones that are gone drop out, and the popups keep their
// own pane.
func (m *Model) syncTerms(list []TermInfo) tea.Cmd {
	seen := map[string]bool{}
	for _, info := range list {
		seen[info.ID] = true
		if t := m.terms[info.ID]; t != nil {
			t.info = info
			continue
		}
		if info.WorkspaceID == "" || m.termOwned[info.ID] {
			continue
		}
		t := &daemonTerm{info: info, popup: paneTab}
		m.terms[info.ID] = t
		m.termTabs[info.WorkspaceID] = append(m.termTabs[info.WorkspaceID], info.ID)
	}
	for id, t := range m.terms {
		if seen[id] || t.popup != paneTab {
			continue
		}
		delete(m.terms, id)
		m.forgetTermTab(id)
		if m.selTerm == id {
			m.selTerm = ""
			m.selectLastChat()
		}
	}
	return nil
}

// ensureTerm gives a terminal its screen here. Terminals the collection listed
// have none yet: this TUI has never looked at them, so it subscribes now.
func (m *Model) ensureTerm(t *daemonTerm) tea.Cmd {
	if t == nil || t.dead || t.emu != nil {
		return nil
	}
	w, h := m.termTabSize()
	t.emu, t.w, t.h = vt.NewSafeEmulator(max(2, w), max(2, h)), 0, 0
	go m.pumpReplies(t)
	m.resizeTerms()
	br, id := m.br, t.info.ID
	return func() tea.Msg {
		if br == nil {
			return nil
		}
		_, err := br.Call("termSubscribe", map[string]any{"termId": id}, 15*time.Second)
		return actionDoneMsg{err: err}
	}
}

// openTermTab focuses a terminal tab in the workspace that owns it.
func (m *Model) openTermTab(id string) {
	t := m.terms[id]
	if t == nil {
		return
	}
	if t.info.WorkspaceID != "" && t.info.WorkspaceID != m.selWS {
		m.selWS = t.info.WorkspaceID
		m.rebuildRows()
	}
	if cur := m.currentKey(); cur != "" {
		m.lastTab[m.selWS] = cur
	}
	m.selTerm, m.selSub = id, nil
	if m.focus == focusInput {
		m.focus = focusList
		m.input.Blur()
	}
	t.w, t.h = 0, 0 // claim the size even when it matches the one it was created at
	m.resizeTerms()
}

// selectLastChat returns to the agent tab the terminal was opened from.
func (m *Model) selectLastChat() tea.Cmd {
	if key := m.lastTab[m.selWS]; key != "" && !strings.HasPrefix(key, "term:") {
		return m.selectTab(key)
	}
	return nil
}

// newTermTab opens a shell as a tab in the selected workspace.
func (m *Model) newTermTab() tea.Cmd {
	if m.selWS == "" {
		m.setStatus("Open a workspace first", true)
		return nil
	}
	return m.openTerm(m.selWS, m.workspaceDir(), m.nextTermName(), "", nil, paneTab)
}

// nextTermName numbers new shells after the ones the workspace already has, so
// terminals made by earlier runs keep their names.
func (m Model) nextTermName() string {
	used := map[string]bool{}
	for _, id := range m.termTabs[m.selWS] {
		used[m.termName(id)] = true
	}
	for n := 1; ; n++ {
		if name := fmt.Sprintf("terminal %d", n); !used[name] {
			return name
		}
	}
}

// termName is what the tab bar calls a terminal.
func (m Model) termName(id string) string {
	if t := m.terms[id]; t != nil && t.info.Name != "" {
		return t.info.Name
	}
	return "terminal"
}

// termTabView draws a terminal in the main column, under the workspace header.
// In the tmux presentation it fills the window below the status line, without a
// frame: the status line already names the shell and its directory.
func (m Model) termTabView(t *daemonTerm, w, h int) string {
	// a shell is a pane, not a box: no frame, and none of the message box's
	// chrome, so it matches the tmux presentation with the sidebar either way
	lines := t.screenLines(t.w, t.h)
	return lipgloss.NewStyle().Width(w).Height(h).MaxHeight(h).Render(strings.Join(lines, "\n"))
}

// scrollLines is everything a shell has printed that copy mode can reach: the
// scrollback, oldest first, over the screen it is showing. Colours are dropped on
// the scrollback, which the emulator keeps as cells rather than as bytes.
func (t *daemonTerm) scrollLines() []string {
	if t.emu == nil {
		return []string{""}
	}
	lines := []string{}
	if sb := t.emu.Scrollback(); sb != nil {
		w := t.emu.Width()
		for y := 0; y < sb.Len(); y++ {
			var b strings.Builder
			for x := 0; x < w; x++ {
				c := sb.CellAt(x, y)
				if c == nil || c.Content == "" {
					b.WriteString(" ")
					continue
				}
				b.WriteString(c.Content)
				if c.Width > 1 { // the next columns of a wide cell are empty
					x += c.Width - 1
				}
			}
			lines = append(lines, strings.TrimRight(b.String(), " "))
		}
	}
	return append(lines, strings.Split(t.emu.Render(), "\n")...)
}

// screenLines renders the emulator, clipped to its size and padded to fill it.
func (t *daemonTerm) screenLines(w, h int) []string {
	if t.emu == nil {
		return nil
	}
	lines := strings.Split(t.emu.Render(), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	if !t.emu.CursorHidden() {
		c := t.emu.CursorPosition()
		if c.Y >= 0 && c.Y < len(lines) && c.X >= 0 && c.X < w {
			line := lines[c.Y]
			under := ansi.Strip(ansi.Cut(line, c.X, c.X+1))
			if under == "" {
				under = " "
			}
			lines[c.Y] = ansi.Cut(line, 0, c.X) + "\x1b[0;7m" + under + "\x1b[0m" + ansi.Cut(line, c.X+1, w)
		}
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "") + "\x1b[0m" + strings.Repeat(" ", max(0, w-ansi.StringWidth(l)))
	}
	return lines
}

// termMouse forwards a click into a terminal, at the cell the terminal draws it.
func (m *Model) termMouse(t *daemonTerm, ox, oy int, msg tea.MouseMsg) {
	if t == nil || t.dead {
		return
	}
	x, y := msg.X-ox, msg.Y-oy
	if x < 0 || y < 0 || x >= t.w || y >= t.h {
		return
	}
	btn := map[tea.MouseButton]int{
		tea.MouseButtonLeft: 0, tea.MouseButtonMiddle: 1, tea.MouseButtonRight: 2,
		tea.MouseButtonWheelUp: 64, tea.MouseButtonWheelDown: 65,
	}[msg.Button]
	if tea.MouseEvent(msg).IsWheel() {
		m.notify("termMouse", map[string]any{"termId": t.info.ID, "row": y, "col": x, "button": btn, "action": "down"})
		return
	}
	action := map[tea.MouseAction]string{tea.MouseActionPress: "down", tea.MouseActionRelease: "up", tea.MouseActionMotion: "move"}[msg.Action]
	m.notify("termMouse", map[string]any{"termId": t.info.ID, "row": y, "col": x, "button": btn, "action": action})
}

// sendKey hands one key press to a terminal's program.
func (m *Model) sendKey(t *daemonTerm, k tea.KeyMsg) {
	if k.Paste {
		m.termInput(t.info.ID, string(k.Runes))
		return
	}
	seq, code, ok := paneKeySeq(k)
	if !ok {
		var mod uv.KeyMod
		if k.Alt {
			mod = uv.ModAlt
		}
		t.emu.SendKey(uv.KeyPressEvent{Code: code, Mod: mod})
		return
	}
	if seq != "" {
		m.termInput(t.info.ID, seq)
	}
}
