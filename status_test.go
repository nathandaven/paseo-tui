package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

// tmuxModel is a session with two agents and a shell, in the tmux presentation.
func tmuxModel(w, h int) Model {
	m := normalModel()
	m.width, m.height = w, h
	m.loaded, m.connected = true, true
	m.state = &uiState{Collapsed: map[string]bool{}, HideSidebar: true, SidebarSet: true}

	title := "keys: put the normal view behind a prefix"
	ws := &Workspace{ID: "ws-1", ProjectDisplayName: "paseo-tui", Title: &title, WorkspaceDirectory: "/tmp/paseo-tui"}
	v := &wsView{ws: ws}
	v.agents = []Agent{
		{ID: "a-1", Name: "fix the tab bar", Status: "running", UpdatedAt: time.Now()},
		{ID: "a-2", Name: "session picker", Status: "idle", UpdatedAt: time.Now().Add(-time.Hour)},
	}
	m.wsViews["ws-1"] = v
	m.agents = v.agents
	m.selWS, m.selectedID = "ws-1", "a-1"

	t := &daemonTerm{info: TermInfo{ID: "t1", Name: "zsh", WorkspaceID: "ws-1", Cwd: "/tmp/paseo-tui"}, emu: vt.NewSafeEmulator(80, 24)}
	m.terms["t1"] = t
	m.termTabs["ws-1"] = []string{"t1"}
	m.layout() // as a resize would, so the viewport matches the window
	return m
}

// The tmux presentation has one chrome row, the tab bar, and no footer. The
// divider is the sidebar's top edge, so it only appears with the sidebar.
func TestStatusLineIsTheOnlyChrome(t *testing.T) {
	m := tmuxModel(120, 30)
	if got := m.headLines(); got != 1 {
		t.Fatalf("headLines=%d with the sidebar away, want the tab bar alone", got)
	}
	if got := m.bodyH(); got != m.height-1 {
		t.Fatalf("bodyH=%d, want the window minus the tab bar (%d)", got, m.height-1)
	}
	head := m.viewHeadRow(m.width, m.bodyH())
	if strings.Contains(head, "\n") {
		t.Fatalf("the status line wrapped: %q", head)
	}
	for _, want := range []string{"1:fix the tab bar", "2:session picker", "3:>_ zsh", "paseo-tui"} {
		if !strings.Contains(ansi.Strip(head), want) {
			t.Errorf("status line is missing %q: %q", want, ansi.Strip(head))
		}
	}
}

// Whatever the window, the status line fits on one row and never wraps.
func TestStatusLineFitsNarrowAndWide(t *testing.T) {
	for _, w := range []int{24, 40, 80, 200} {
		m := tmuxModel(w, 20)
		line := m.viewHeadRow(m.width, m.bodyH())
		if n := ansi.StringWidth(line); n > w {
			t.Errorf("width %d: status line is %d wide: %q", w, n, ansi.Strip(line))
		}
		if strings.Contains(line, "\n") {
			t.Errorf("width %d: status line wrapped", w)
		}
		if w >= 80 && !strings.Contains(ansi.Strip(line), "1:") {
			t.Errorf("width %d: no tabs in %q", w, ansi.Strip(line))
		}
	}
}

// The whole screen is the content plus that one row: no frame, no help footer.
func TestTmuxViewFillsTheWindow(t *testing.T) {
	for _, size := range [][2]int{{40, 12}, {80, 24}, {200, 60}} {
		w, h := size[0], size[1]
		m := tmuxModel(w, h)
		out := m.View()
		if n := len(strings.Split(out, "\n")); n != h {
			t.Fatalf("%dx%d: %d lines, want %d", w, h, n, h)
		}
		if n := strings.Count(out, "╭"); n != 0 {
			t.Errorf("%dx%d: %d frames on screen, want none: the input has rules", w, h, n)
		}
		if strings.Contains(out, "p find") {
			t.Errorf("%dx%d: the help footer is still drawn", w, h)
		}
	}
}

// The sidebar presentation has the same furniture: the tab row above it all and
// the keys under the message box, so opening the sidebar shifts nothing but the
// divider.
func TestExpandedViewKeepsTheFurniture(t *testing.T) {
	m := tmuxModel(120, 30)
	m.state.HideSidebar = false
	m.layout()
	out := m.View()
	if !strings.Contains(out, "fix the tab bar") {
		t.Error("the sidebar's rows are missing from the expanded view")
	}
	if strings.Contains(out, "Workspaces") {
		t.Error("the sidebar still has a title over its rows")
	}
	lines := strings.Split(ansi.Strip(out), "\n")
	if n := len(lines); n != m.height {
		t.Fatalf("%d lines, want %d", n, m.height)
	}
	if !strings.Contains(lines[0], "1:fix the tab bar") {
		t.Errorf("the tab row is not the first line: %q", lines[0])
	}
	// the bar starts at the window's left edge, above the sidebar, not to its right
	if m.sidebarW() == 0 || !strings.HasPrefix(lines[0], " 1:") {
		t.Errorf("the tabs are not above the sidebar: %q", lines[0])
	}
	// the keys under the message box are on screen in this presentation too, and
	// they say what the keyboard does there: pick a tab, or write
	if !strings.Contains(out, "i write · enter message") {
		t.Error("the keys under the message box are missing")
	}
}

// A terminal is a pane with no frame in either presentation: the sidebar does not
// put a border around it.
func TestTerminalIsUnframedWithTheSidebar(t *testing.T) {
	m := tmuxModel(120, 30)
	m.state.HideSidebar = false
	m.selTerm = "t1"
	m.layout()
	out := m.View()
	if strings.Contains(out, "╭") {
		t.Fatal("the terminal got a frame with the sidebar out")
	}
	if n := len(strings.Split(out, "\n")); n != m.height {
		t.Fatalf("%d lines, want %d", n, m.height)
	}
	if !strings.HasPrefix(ansi.Strip(out), " 1:") {
		t.Fatalf("the tab row does not start at the left edge: %q", ansi.Strip(out)[:40])
	}
}

// A terminal takes the whole window below the status line, unframed and at the
// size it says it is.
func TestTmuxTerminalFillsTheBody(t *testing.T) {
	m := tmuxModel(100, 30)
	m.selTerm = "t1"
	out := m.termTabView(m.terms["t1"], m.mainW(), m.bodyH())
	if strings.Contains(out, "╭") {
		t.Fatal("the terminal kept its frame in tmux mode")
	}
	if n := len(strings.Split(out, "\n")); n != m.bodyH() {
		t.Fatalf("%d lines, want the %d body rows", n, m.bodyH())
	}
	wantW, wantH := m.mainW(), m.bodyH()
	if gotW, gotH := m.termTabSize(); gotW != max(2, wantW) || gotH != max(2, wantH) {
		t.Fatalf("termTabSize=%dx%d, want %dx%d", gotW, gotH, wantW, wantH)
	}
	if ox, oy := m.termOrigin(); ox != 0 && m.sidebarW() == 0 || oy != m.headLines() {
		t.Fatalf("termOrigin=%d,%d, want the first row of the body", ox, oy)
	}
}

// The message input is two rules edge to edge, with no frame and no side borders.
func TestComposerIsTwoRules(t *testing.T) {
	m := tmuxModel(80, 24)
	w := m.mainW()
	box := m.composerBox("hello", w)
	lines := strings.Split(box, "\n")
	if len(lines) != 3 {
		t.Fatalf("%d lines for one line of input, want 3", len(lines))
	}
	rule := strings.Repeat("─", w)
	for _, i := range []int{0, 2} {
		if got := ansi.Strip(lines[i]); got != rule {
			t.Fatalf("line %d is not a rule: %q", i, got)
		}
	}
	if got := ansi.Strip(lines[1]); got != "hello" {
		t.Fatalf("the input line is %q, want the text alone", got)
	}
	for _, s := range []string{"╭", "╮", "╰", "╯", "│"} {
		if strings.Contains(box, s) {
			t.Fatalf("the input still draws %q", s)
		}
	}
}

// The detail line sits under the rules, not above them.
func TestComposerDetailIsBelowTheInput(t *testing.T) {
	m := tmuxModel(100, 24)
	m.focus, m.prefs.Tabs.Model = focusInput, true
	out := ansi.Strip(m.View())
	lines := strings.Split(out, "\n")
	rule, detail := -1, -1
	for i, l := range lines {
		if strings.HasPrefix(l, strings.Repeat("─", m.mainW())) && rule < 0 {
			rule = i
		}
		if strings.Contains(l, "enter send") {
			detail = i
		}
	}
	if rule < 0 || detail < 0 {
		t.Fatalf("rule at %d, detail at %d, want both", rule, detail)
	}
	if detail < rule {
		t.Fatalf("the detail line is at %d, above the rule at %d", detail, rule)
	}
	if m.modelBadge() != "" && !strings.Contains(lines[detail], ansi.Strip(m.modelBadge())) {
		t.Fatalf("the model badge is not on the detail line: %q", lines[detail])
	}
}

// No sample text in the input: an empty box is a rule, a cursor and a rule.
func TestComposerHasNoPlaceholder(t *testing.T) {
	m := tmuxModel(100, 24)
	if m.input.Placeholder != "" {
		t.Fatalf("placeholder=%q, want none", m.input.Placeholder)
	}
	box := ansi.Strip(m.composerBox(m.input.View(), m.mainW()))
	body := strings.Split(box, "\n")[1]
	if strings.IndexFunc(body, func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }) >= 0 {
		t.Fatalf("the empty input shows %q, want nothing but the cursor", body)
	}
}

// With no sidebar to walk, the arrows move the content instead of the tree.
func TestArrowsScrollTheContentInTmuxMode(t *testing.T) {
	m := tmuxModel(100, 20)
	m.cursor = 0
	mm, _ := m.handleAction(key(tea.KeyDown))
	if got := mm.(Model); got.cursor != m.cursor {
		t.Fatal("down moved the sidebar cursor in tmux mode")
	}
	// the same key walks the tree when the sidebar is out
	m.state.HideSidebar = false
	other := &wsView{ws: &Workspace{ID: "ws-9", ProjectDisplayName: "paseo-tui"}}
	m.wsViews["ws-9"] = other
	m.rebuildRows()
	m.cursor = 0
	mm, _ = m.handleAction(key(tea.KeyDown))
	if got := mm.(Model); got.cursor == 0 {
		t.Fatalf("down should still walk the sidebar when it is shown (rows: %d)", len(m.rows))
	}
}

// ctrl+a ctrl+o moves the keyboard between the list and the message box.
func TestFocusSwap(t *testing.T) {
	m := tmuxModel(100, 20)
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyCtrlO))
	m = mm.(Model)
	if m.focus != focusInput {
		t.Fatalf("focus=%v, want the message box", m.focus)
	}
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyCtrlO))
	m = mm.(Model)
	if m.focus != focusList {
		t.Fatalf("focus=%v, want the list", m.focus)
	}
}

// A shell keeps esc: it is not a way out of the tab any more.
func TestEscBelongsToTheTerminal(t *testing.T) {
	m := tmuxModel(100, 20)
	m.selTerm = "t1"
	mm, _ := m.handleKey(key(tea.KeyEsc))
	got := mm.(Model)
	if got.selTerm != "t1" {
		t.Fatal("esc left the terminal tab")
	}
	for _, k := range []tea.KeyMsg{key(tea.KeyCtrlW), key(tea.KeyCtrlBackslash)} {
		mm, _ = got.handleKey(k)
		got = mm.(Model)
		if got.selTerm != "t1" || got.terms["t1"] == nil {
			t.Fatalf("%v closed or left the tab", k)
		}
	}
}

// A pick from the session picker lands in the workspace's content.
func TestSessionPickLandsInTheContent(t *testing.T) {
	m := tmuxModel(100, 20)
	other := &wsView{ws: &Workspace{ID: "ws-2", ProjectDisplayName: "glowstone"}}
	other.agents = []Agent{{ID: "b-1", Name: "remote shell"}}
	m.wsViews["ws-2"] = other
	m.agents = append(m.agents, other.agents...)

	p := NewSessionPalette(&m)
	p.SetSize(m.width, m.height)
	p.input.SetValue("glowstone")
	p.filter()
	done, pick, _ := p.Update(key(tea.KeyEnter))
	if !done || pick == nil {
		t.Fatalf("enter on a session: done=%v pick=%+v", done, pick)
	}
	m.revealWorkspace(other)
	m.selectWorkspace(pick.wsID, pick.agentID)
	if m.selWS != "ws-2" || m.selectedID != "b-1" || m.selTerm != "" {
		t.Fatalf("selWS=%q selectedID=%q selTerm=%q, want the new session's tab", m.selWS, m.selectedID, m.selTerm)
	}
}

// The prefix reaches the tabs from the message box as well, without giving up
// the keys the box is typing.
func TestTabBindingFromTheComposer(t *testing.T) {
	m := tmuxModel(100, 20)
	m.focus = focusInput
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	if !m.prefix {
		t.Fatal("ctrl+a was swallowed by the message box")
	}
	mm, _ = m.handleKey(runes("2"))
	if got := mm.(Model); got.selectedID != "a-2" {
		t.Fatalf("ctrl+a 2 from the message box: selectedID=%q, want a-2", got.selectedID)
	}
}

// composerModel is the message box with a draft in it, as when you type.
func composerModel(draft string) Model {
	m := tmuxModel(120, 30)
	m.hist = &promptHistory{}
	m.focus = focusInput
	m.input.Focus()
	m.input.SetValue(draft)
	return m
}

const draft = "half a thought"

// A prefixed key is a binding even in the message box: it never edits the draft
// and never sends it (a plain enter still does both).
func TestPrefixedActionsBypassTheComposer(t *testing.T) {
	cases := []struct {
		key  string
		name string
		want func(m Model) bool
	}{
		{"s", "session picker", func(m Model) bool { return m.overlay == ovPalette && m.palette != nil && m.palette.sessions }},
		{"p", "command center", func(m Model) bool { return m.overlay == ovPalette && m.palette != nil && !m.palette.sessions }},
		{"?", "help", func(m Model) bool { return m.overlay == ovHelp }},
		{"b", "sidebar toggle", func(m Model) bool { return !m.state.HideSidebar }},
		{"w", "close tab", func(m Model) bool { return true }},
		{"enter", "enter", func(m Model) bool { return m.status != "Sending…" }},
	}
	for _, c := range cases {
		m := composerModel(draft)
		mm, _ := m.handleKey(key(tea.KeyCtrlA))
		m = mm.(Model)
		mm, _ = m.handleKey(runes(c.key))
		got := mm.(Model)
		if !c.want(got) {
			t.Errorf("ctrl+a %s did not run %s (overlay=%v)", c.key, c.name, got.overlay)
		}
		if got.input.Value() != draft {
			t.Errorf("ctrl+a %s changed the draft to %q", c.key, got.input.Value())
		}
		if got.prefix {
			t.Errorf("ctrl+a %s left the prefix armed", c.key)
		}
	}
}

// Enter on its own still sends: the fix must not take that away.
func TestPlainEnterStillSends(t *testing.T) {
	m := composerModel(draft)
	m.br = nil
	mm, _ := m.handleKey(key(tea.KeyEnter))
	if got := mm.(Model); got.status != "Sending…" {
		t.Fatalf("plain enter: status=%q, want a send", got.status)
	}
}

// A second ctrl+a in the message box is readline's beginning of line.
func TestDoublePrefixInTheComposerGoesToLineStart(t *testing.T) {
	m := composerModel("hello")
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	if m.prefix {
		t.Fatal("the second ctrl+a left the prefix armed")
	}
	mm, _ = m.handleKey(runes("X"))
	if got := mm.(Model).input.Value(); got != "Xhello" {
		t.Fatalf("value=%q, want the X inserted at the start of the line", got)
	}
}

// Plain arrows scroll the content in tmux mode: the first one up freezes the
// transcript, so what is read back cannot move under the reader. They never walk a
// tree you cannot see.
func TestArrowsArePlainOnTheContent(t *testing.T) {
	for _, hide := range []bool{true, false} {
		m := longTranscript(100, 20)
		m.state.HideSidebar = hide
		m.focus = focusContent
		mm, _ := m.handleKey(key(tea.KeyUp))
		got := mm.(Model)
		if got.cm == nil {
			t.Fatalf("hideSidebar=%v: up did not freeze the transcript", hide)
		}
		if want := got.cm.savedOff - m.prefs.Transcript.KeyLines; got.cm.off != want {
			t.Fatalf("hideSidebar=%v: the snapshot scrolled to %d, want %d", hide, got.cm.off, want)
		}
		if got.vp.YOffset != got.cm.savedOff {
			t.Fatalf("hideSidebar=%v: the live view scrolled to %d behind the snapshot", hide, got.vp.YOffset)
		}
	}
}

// longTranscript fills the transcript with more lines than the window holds, so a
// scroll has somewhere to go.
func longTranscript(w, h int) Model {
	m := tmuxModel(w, h)
	for i := 0; i < 60; i++ {
		m.timeline.push(&Entry{Kind: "user", Text: "line " + itoa(i)})
	}
	m.refreshViewport()
	m.follow = true
	m.vp.GotoBottom()
	return m
}

// The status line never spills over, whatever the tabs and the window.
func TestStatusLineNeverOverflows(t *testing.T) {
	m := tmuxModel(200, 20)
	v := m.wsViews["ws-1"]
	for i := range 12 {
		v.agents = append(v.agents, Agent{ID: fmt.Sprintf("a-x%d", i), Name: "a rather long tab label"})
	}
	m.agents = v.agents
	for _, w := range []int{20, 33, 47, 60, 80, 100, 160} {
		for _, sel := range []string{"a-1", v.agents[len(v.agents)-1].ID} {
			m.width, m.selectedID = w, sel
			line := m.viewHeadRow(m.width, m.bodyH())
			if n := ansi.StringWidth(line); n > m.mainW() {
				t.Errorf("width %d, tab %s: status line is %d wide: %q", w, sel, n, ansi.Strip(line))
			}
		}
	}
}

// "+ new" is not drawn on the status line, so clicking where it would be must
// not open the new-agent form.
func TestStatusLineHasNoNewTabHotspot(t *testing.T) {
	m := tmuxModel(120, 30)
	_, spans := m.tabLayout(m.wsViews["ws-1"], m.mainW())
	if len(spans) == 0 {
		t.Fatal("no tabs on the status line")
	}
	after := spans[len(spans)-1].end + 2
	clicked, cmd := m.clickTab(tea.MouseMsg{X: after, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !clicked {
		t.Fatal("the status line has no clickable tabs")
	}
	if cmd != nil {
		t.Fatal("a click past the last tab opened something")
	}
}

// ctrl+a x closes what is on screen, the way tmux kills the pane.
func TestPrefixXClosesThePane(t *testing.T) {
	m := tmuxModel(120, 30)
	pane := &daemonTerm{info: TermInfo{ID: "p1", Name: "lazygit", WorkspaceID: "ws-1"}, dir: "/tmp/x", emu: vt.NewSafeEmulator(40, 20)}
	m.terms["p1"] = pane
	m.panes[paneID{paneGit, "/tmp/x"}] = pane
	m.overlay, m.paneShown = ovPane, paneID{paneGit, "/tmp/x"}

	// the pane's program keeps plain keys
	if mm, _ := m.handleKey(runes("*")); mm.(Model).overlay != ovPane {
		t.Fatal("a pane lost a plain key")
	}
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	if !m.prefix {
		t.Fatal("ctrl+a did not arm inside a pane")
	}
	mm, _ = m.handleKey(runes("x"))
	m = mm.(Model)
	if m.overlay == ovPane || m.panes[paneID{paneGit, "/tmp/x"}] != nil {
		t.Fatal("ctrl+a x left the pane open")
	}
}

// A dialog takes the keyboard, and an armed prefix does not survive into one.
func TestDialogExpiresAnArmedPrefix(t *testing.T) {
	m := normalModel()
	m.prefix = true
	m.overlay = ovHelp
	mm, _ := m.handleKey(runes("j"))
	if got := mm.(Model); got.prefix {
		t.Fatal("the prefix was still armed after a dialog got the key")
	}
}

// The keyboard goes round the three things a key can act on, and a shell, which
// takes them itself, is not one of them.
func TestFocusSwapCycles(t *testing.T) {
	m := tmuxModel(120, 30)
	m.state.HideSidebar = false // the sidebar presentation, with its tree
	m.focus = focusList
	if got := m.swapFocus1(); got != focusContent {
		t.Fatalf("from the tree: focus=%v, want the content", got)
	}
	m.focus = focusContent
	if got := m.swapFocus1(); got != focusInput {
		t.Fatalf("from the content: focus=%v, want the message box", got)
	}
	m.focus = focusInput
	if got := m.swapFocus1(); got != focusList {
		t.Fatalf("from the box: focus=%v, want the tree", got)
	}

	// the tmux presentation has no tree, so it swaps the content and the box
	tm := tmuxModel(100, 20)
	if got := tm.swapFocus1(); got != focusInput {
		t.Fatalf("tmux, from the content: focus=%v, want the message box", got)
	}
	tm.focus = focusInput
	if got := tm.swapFocus1(); got != focusList {
		t.Fatalf("tmux, from the box: focus=%v, want the content", got)
	}

	// a shell owns every key, so the swap leaves the keyboard alone
	am := tmuxModel(120, 30)
	am.focus = focusList
	am.selTerm = "gone" // a terminal that is not in m.terms yet
	if got := am.swapFocus1(); got != focusList {
		t.Fatalf("with a shell focused: focus=%v, want it left alone", got)
	}
}

// swapFocus1 runs the swap and reports the focus it leaves behind.
func (m Model) swapFocus1() focus {
	mm, _ := m.swapFocus()
	return mm.(Model).focus
}

// Switching to a shell blurs the message box, because the shell keeps the keys;
// switching to an agent tab leaves it focused, because the box is shared.
func TestSwitchingTabsKeepsFocusHonest(t *testing.T) {
	m := composerModel(draft)
	term := &daemonTerm{info: TermInfo{ID: "t1", WorkspaceID: "ws-1"}, dir: "/tmp/x", emu: vt.NewSafeEmulator(40, 10)}
	m.terms["t1"] = term
	m.termTabs["ws-1"] = []string{"t1"}

	m.selectItem(tabItem{termID: "t1"})
	if m.focus == focusInput {
		t.Fatal("a shell left the message box focused but invisible")
	}
	m.selectItem(tabItem{agentID: m.wsViews["ws-1"].agents[0].ID})
	if m.focus != focusInput {
		t.Fatal("an agent tab did not take the keyboard, the way a shell would")
	}
}

// The line above the message box is one row: the hints give way, they never wrap.
func TestComposerStatusLineStaysOneRow(t *testing.T) {
	m := composerModel(draft)
	m.prefs.Tabs.Model = true
	a := *m.current()
	m.pills = testPills(a.ID)
	for _, w := range []int{24, 31, 40, 52, 62, 80, 120, 200} {
		line := m.composerStatus(a, w)
		if n := ansi.StringWidth(line); n > w {
			t.Errorf("width %d: status line is %d wide: %q", w, n, ansi.Strip(line))
		}
		if strings.Contains(ansi.Strip(line), "\n") {
			t.Errorf("width %d: status line wrapped: %q", w, ansi.Strip(line))
		}
	}
}

// The arrows and vi keys are plain, but they must not fold a tree that is not on
// screen: with the sidebar away they may scroll the content and nothing else.
func TestPlainNavigationCannotReachAHiddenTree(t *testing.T) {
	m := tmuxModel(120, 30)
	m.rebuildRows()
	if len(m.rows) < 2 {
		t.Fatalf("rows=%d, want a tree to try to fold", len(m.rows))
	}
	m.cursor = 1
	cursor, collapsed := m.cursor, fmt.Sprint(m.state.Collapsed)
	for _, k := range []tea.KeyMsg{key(tea.KeyLeft), key(tea.KeyRight), runes("h"), runes("l")} {
		mm, _ := m.handleKey(k)
		got := mm.(Model)
		if got.cursor != cursor {
			t.Errorf("%v moved the cursor from %d to %d", k, cursor, got.cursor)
		}
		if fmt.Sprint(got.state.Collapsed) != collapsed {
			t.Errorf("%v folded a project that is not on screen: %v", k, got.state.Collapsed)
		}
	}
}

// x closes what it can end safely: a pane, a shell, a subagent tab. A root agent
// tab is left alone, because closing it would archive a working agent by accident.
func TestPrefixXLeavesARootAgentTabAlone(t *testing.T) {
	m := tmuxModel(120, 30)
	m.selTerm = ""
	m.selectedID = "a-1"
	before := len(m.agents)
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, cmd := m.handleKey(runes("x"))
	if got := mm.(Model); got.selectedID != "a-1" || len(got.agents) != before {
		t.Fatalf("ctrl+a x closed a root agent tab: selected=%q agents=%d", got.selectedID, len(got.agents))
	}
	if cmd != nil {
		t.Fatal("ctrl+a x ran something for a root agent tab")
	}
}

// Switching from the box to a root agent tab keeps the box focused: the draft is
// shared across an agent's tabs, so it survives the switch.
func TestSwitchingToARootAgentKeepsTheBoxFocused(t *testing.T) {
	m := composerModel(draft)
	m.selectItem(tabItem{agentID: "a-2"})
	if m.focus != focusInput {
		t.Fatal("a root agent tab took the keyboard out of the box")
	}
	if got := m.input.Value(); got != "" {
		t.Fatalf("value=%q, want the other tab's empty draft", got)
	}
	m.selectItem(tabItem{agentID: "a-1"})
	if got := m.input.Value(); got != draft {
		t.Fatalf("value=%q, want the draft typed for this tab back", got)
	}
	if len(m.drafts) > 1 {
		t.Fatalf("drafts=%v, want only the parked one", m.drafts)
	}
}

// ctrl+a x on an agent tab asks first: a yes archives the agent, and with it the
// workspace when it was the last thing in it.
func TestPrefixXClosesAnAgentTab(t *testing.T) {
	m := tmuxModel(120, 30)
	m.selectedID = "a-1"
	m.selTerm, m.selSub = "", nil
	// one tab left, as at the end of a session: no shells, no subagents
	m.wsViews["ws-1"].agents = m.wsViews["ws-1"].agents[:1]
	m.terms, m.termTabs, m.subTabs = map[string]*daemonTerm{}, map[string][]string{}, map[string][]tabItem{}

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, cmd := m.handleKey(runes("x"))
	m = mm.(Model)
	if m.overlay != ovConfirm || m.conf == nil {
		t.Fatalf("overlay=%v, want a question before closing the session", m.overlay)
	}
	if !strings.Contains(m.conf.text, "last tab") || m.conf.yes == nil {
		t.Fatalf("text=%q, want it to say the workspace goes too", m.conf.text)
	}
	if cmd != nil {
		t.Fatal("ctrl+a x did something before the answer")
	}

	// with another agent tab around, x archives only the agent it is on
	two := tmuxModel(120, 30)
	two.selectedID = "a-1"
	two.wsViews["ws-1"].agents = append(two.wsViews["ws-1"].agents, Agent{ID: "a-2", Name: "second"})
	two.terms, two.termTabs, two.subTabs = map[string]*daemonTerm{}, map[string][]string{}, map[string][]tabItem{}
	mm, _ = two.handleKey(key(tea.KeyCtrlA))
	two = mm.(Model)
	mm, _ = two.handleKey(runes("x"))
	got := mm.(Model)
	if got.overlay != ovConfirm || got.conf == nil {
		t.Fatalf("overlay=%v, want a question before archiving the agent", got.overlay)
	}
	if !strings.Contains(got.conf.text, "workspace stays") || strings.Contains(got.conf.text, "last tab") {
		t.Fatalf("text=%q, want it to keep the workspace", got.conf.text)
	}
}

// A reconnect is picked up without a restart: the connection state drives what the
// app thinks it has, and a fresh connection asks for the open agent again.
func TestConnectionStateFollowsTheBridge(t *testing.T) {
	m := tmuxModel(120, 30)
	m.connected, m.loaded = true, true

	mm, _ := m.Update(bridgeBatchMsg{br: m.br, msgs: []BridgeMsg{{Type: "conn", State: "disconnected"}}})
	m = mm.(Model)
	if m.connected {
		t.Fatal("a disconnected transport still counts as connected")
	}
	if !strings.Contains(m.footerNotice(), "disconnected") {
		t.Fatalf("footerNotice=%q, want the state", m.footerNotice())
	}

	mm, cmd := m.Update(bridgeBatchMsg{br: m.br, msgs: []BridgeMsg{{Type: "conn", State: "connected"}}})
	m = mm.(Model)
	if !m.connected || m.down {
		t.Fatalf("connected=%v down=%v, want a live connection", m.connected, m.down)
	}
	if cmd == nil {
		t.Fatal("a reconnect did not ask for the open agent's stream again")
	}
}

// Picking a tab keeps the keyboard where it was when the sidebar is on screen:
// the tree stays usable, so selecting tabs does not drop the reader into the box.
func TestSelectingATabKeepsFocusWithTheSidebar(t *testing.T) {
	m := tmuxModel(120, 30)
	m.state.HideSidebar = false
	m.focus = focusList
	m.layout()

	m.selectItem(tabItem{agentID: "a-2"})
	if m.selectedID != "a-2" {
		t.Fatalf("selected %q, want the tab that was picked", m.selectedID)
	}
	if m.focus == focusInput {
		t.Fatal("picking a tab dropped the keyboard into the message box")
	}

	// with the sidebar away the agent tab holds the keyboard, as a shell does
	away := tmuxModel(120, 30)
	away.selectItem(tabItem{agentID: "a-2"})
	if away.focus != focusInput {
		t.Fatalf("focus=%v with the sidebar away, want the message box", away.focus)
	}
}

// With the sidebar away, swapping tabs puts the keyboard on the tab that opened:
// the message box for an agent, the pane itself for a shell.
func TestFocusFollowsTheTabWhenTheSidebarIsAway(t *testing.T) {
	m := tmuxModel(120, 30)
	m.focus = focusList

	m.selectItem(tabItem{agentID: "a-2"})
	if m.focus != focusInput {
		t.Fatalf("agent tab: focus=%v, want the message box", m.focus)
	}
	if !m.input.Focused() {
		t.Fatal("agent tab: the message box does not have the cursor")
	}

	m.selectItem(tabItem{termID: "t1"})
	if m.focus != focusContent {
		t.Fatalf("shell tab: focus=%v, want the content", m.focus)
	}
	if m.input.Focused() {
		t.Fatal("shell tab: the message box kept the cursor")
	}

	// back to an agent, and then a session swap, which selects a tab too
	m.selectItem(tabItem{agentID: "a-1"})
	if m.focus != focusInput {
		t.Fatalf("agent tab again: focus=%v", m.focus)
	}
	other := &wsView{ws: &Workspace{ID: "ws-2", Title: ptr("second session")}}
	other.agents = []Agent{{ID: "b-1", Name: "other agent"}}
	m.wsViews["ws-2"] = other
	m.agents = append(m.agents, other.agents...)
	m.selectWorkspace("ws-2", "")
	if m.focus != focusInput || m.selectedID != "b-1" {
		t.Fatalf("session swap: focus=%v tab=%q, want the box on b-1", m.focus, m.selectedID)
	}
}

// A session with a shell tab open keeps the keyboard on the shell.
func TestFocusOnAShellAfterSwappingSessions(t *testing.T) {
	m := tmuxModel(120, 30)
	m.focus = focusInput
	m.selectItem(tabItem{termID: "t1"})
	m.lastTab["ws-1"] = tabItem{termID: "t1"}.key()

	other := &wsView{ws: &Workspace{ID: "ws-2", Title: ptr("second session")}}
	m.wsViews["ws-2"] = other
	m.selectWorkspace("ws-1", "")
	if m.focus != focusContent || m.selTerm != "t1" {
		t.Fatalf("focus=%v selTerm=%q, want the shell to keep every key", m.focus, m.selTerm)
	}
}

// The tab bar has a divider row under it, with each pane's label inline in the
// line and the pane without the keyboard dimmed, as tmux draws its pane borders.
func TestTheTabBarHasADividerRowUnderIt(t *testing.T) {
	m := tmuxModel(120, 30)
	m.state.HideSidebar = false
	m.focus = focusList // the tree has the keyboard
	m.layout()
	rows := strings.Split(m.View(), "\n")

	if !strings.HasPrefix(ansi.Strip(rows[0]), " 1:") {
		t.Fatalf("the tabs moved off the top row: %q", ansi.Strip(rows[0]))
	}
	if m.headLines() != 2 {
		t.Fatalf("headLines=%d with the sidebar on screen, want the bar and its divider", m.headLines())
	}
	rule, plain := rows[1], ansi.Strip(rows[1])
	if lipgloss.Width(rule) != m.width {
		t.Fatalf("the divider row is %d wide, want %d", lipgloss.Width(rule), m.width)
	}
	// the tee stands where the sidebar's line does, so the two read as one line
	line := indexRune([]rune(ansi.Strip(rows[2])), '│')
	if line < 0 {
		t.Fatalf("the sidebar has no line to line up with: %q", ansi.Strip(rows[2]))
	}
	if tee := indexRune([]rune(plain), '┬'); tee != line {
		t.Fatalf("the tee sits at column %d and the sidebar's line at %d: %q", tee, line, plain)
	}
	if !strings.Contains(rule, sBold.Render("workspaces")) {
		t.Fatalf("the sidebar label is not the one in use: %q", rule)
	}
	if !strings.Contains(rule, sFaint.Render("fix the tab bar")) {
		t.Fatalf("the content's label is not dimmed while the tree has the keys: %q", rule)
	}

	m.focus = focusInput // the message box takes them back
	m.layout()
	rule, plain = strings.Split(m.View(), "\n")[1], ansi.Strip(strings.Split(m.View(), "\n")[1])
	if !strings.Contains(rule, sFaint.Render("workspaces")) {
		t.Fatalf("the sidebar label did not dim: %q", rule)
	}
	if !strings.Contains(rule, sBold.Render("fix the tab bar")) {
		t.Fatalf("the content's label did not light up: %q", rule)
	}

	m.state.HideSidebar = true
	m.layout()
	if m.headLines() != 1 {
		t.Fatalf("headLines=%d with the sidebar away, want no divider row", m.headLines())
	}
	rows = strings.Split(ansi.Strip(m.View()), "\n")
	if strings.Contains(rows[1], "─") || strings.Contains(rows[1], "workspaces") {
		t.Fatalf("the divider row stayed with the sidebar away: %q", rows[1])
	}
	if strings.Contains(strings.Split(m.View(), "\n")[0], "workspaces") {
		t.Fatal("the label stayed in the tab bar with the sidebar away")
	}
}

// indexRune is the display column of the first r in rs, or -1.
func indexRune(rs []rune, r rune) int {
	for i, c := range rs {
		if c == r {
			return i
		}
	}
	return -1
}

// A transient message sits in the top right corner, where tmux shows a
// display-message, and never on the bottom row.
func TestStatusMessagesSitInTheTopRightCorner(t *testing.T) {
	m := tmuxModel(120, 30)
	m.setStatus("Copied 72 characters", false)
	m.layout()
	rows := strings.Split(ansi.Strip(m.View()), "\n")

	if !strings.Contains(rows[0], "Copied 72 characters") {
		t.Fatalf("the message is not in the corner: %q", rows[0])
	}
	if !strings.HasSuffix(strings.TrimRight(rows[0], " "), "Copied 72 characters") {
		t.Fatalf("the message is not at the right end of the row: %q", rows[0])
	}
	if strings.Contains(rows[len(rows)-1], "Copied") {
		t.Fatalf("the message is still on the bottom row: %q", rows[len(rows)-1])
	}

	m.setStatus("No match for wibble", true) // an error reads from the same corner
	m.layout()
	if got := strings.Split(m.View(), "\n")[0]; !strings.Contains(ansi.Strip(got), "No match for wibble") {
		t.Fatalf("the error did not reach the corner: %q", ansi.Strip(got))
	}
	if !strings.Contains(strings.Split(m.View(), "\n")[0], sRed.Render("No match")) {
		t.Fatal("the error lost its colour in the corner")
	}
}

// testPills are a plugin's bubbles for one agent, the shape the bridge sends.
func testPills(agentID string) []Pill {
	return []Pill{
		{AgentID: agentID, ID: "mistral-usage/mistral-vibe", Label: "$234.05/$300", Title: "Mistral vibe budget · $65.95 left"},
		{AgentID: agentID, ID: "mistral-usage/mistral-api", Label: "$6.50/$30", Title: "Mistral api budget · $23.50 left"},
	}
}

// A plugin's bubbles belong under the message box on the left, where the app draws
// its composer track: the model and the keys keep the right end.
func TestPluginPillsSitOnTheLeft(t *testing.T) {
	m := composerModel(draft)
	m.prefs.Tabs.Model = true
	a := *m.current()
	m.pills = append(testPills(a.ID), Pill{AgentID: "a-2", ID: "other/thing", Label: "not mine"})

	line := ansi.Strip(m.composerStatus(a, 120))
	for _, want := range []string{"$234.05/$300", "$6.50/$30"} {
		at := strings.Index(line, want)
		if at < 0 {
			t.Fatalf("the row does not show %q: %q", want, line)
		}
		if at > 40 {
			t.Fatalf("%q sits at column %d, not on the left: %q", want, at, line)
		}
	}
	if strings.Contains(line, "not mine") {
		t.Fatalf("another agent's pill was drawn: %q", line)
	}
	if got, want := strings.TrimRight(line, " "), "enter send · esc done"; !strings.HasSuffix(got, want) {
		t.Fatalf("the keys gave up the right end: %q", got)
	}
	if strings.Index(line, "$234.05/$300") > strings.Index(line, "enter send") {
		t.Fatalf("the pills are on the right of the row: %q", line)
	}
	if !strings.Contains(line, "$234.05/$300 · $6.50/$30") {
		t.Fatalf("the pills are not one line of plain text: %q", line)
	}
	if !strings.Contains(m.composerStatus(a, 120), sMuted.Render("$6.50/$30")) {
		t.Fatal("a pill is not drawn in the quiet grey the rest of the row uses")
	}
}
