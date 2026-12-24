package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/vt"
)

// normalModel is the app as it sits after startup: no dialog, nothing typed.
func normalModel() Model {
	return Model{
		input:    newComposer(),
		render:   NewRenderer(false),
		timeline: &Timeline{},
		vp:       viewport.New(80, 20),
		lastTab:  map[string]string{},
		terms:    map[string]*daemonTerm{},
		termTabs: map[string][]string{},
		subTabs:  map[string][]tabItem{},
		panes:    map[paneID]*daemonTerm{},
		prefs:    defaultConfig(),
		session:  newImageSession(),
		state:    &uiState{Collapsed: map[string]bool{}},
		wsViews:  map[string]*wsView{},
		width:    120,
		height:   40,
	}
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func key(k tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: k} }

// A key on its own does nothing in the normal view; the prefix arms the next one.
func TestPrefixArmsAndDispatches(t *testing.T) {
	m := normalModel()
	mm, _ := m.handleKey(runes("?"))
	if got := mm.(Model); got.prefix || got.overlay != ovNone {
		t.Fatalf("unprefixed ? : prefix=%v overlay=%v, want inert", got.prefix, got.overlay)
	}

	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	if !m.prefix {
		t.Fatal("ctrl+a should arm the prefix")
	}
	if !strings.Contains(m.footerNotice(), "PREFIX") {
		t.Fatalf("the notice row does not show the prefix: %q", m.footerNotice())
	}

	mm, _ = m.handleKey(runes("?"))
	m = mm.(Model)
	if m.prefix {
		t.Fatal("the key after the prefix should disarm it")
	}
	if m.overlay != ovHelp {
		t.Fatalf("ctrl+a ? should open help, got overlay %v", m.overlay)
	}
}

// esc and ctrl+c take back an armed prefix instead of running an action.
func TestPrefixCancels(t *testing.T) {
	for _, k := range []tea.KeyMsg{key(tea.KeyEsc), key(tea.KeyCtrlC)} {
		m := normalModel()
		m.prefix = true
		mm, _ := m.handleKey(k)
		got := mm.(Model)
		if got.overlay != ovNone || got.prefix {
			t.Fatalf("%v while armed: prefix=%v overlay=%v, want both clear", k, got.prefix, got.overlay)
		}
	}
}

// A dialog takes the keys themselves; everywhere else the prefix is answered
// first, so a tab or session binding reaches a message box or a shell.
func TestKeysAreRawWhereTheyBelong(t *testing.T) {
	cases := []struct {
		name string
		m    Model
		raw  bool // the key goes to it instead of arming the prefix
	}{
		{"list", normalModel(), false},
		{"message box", func() Model { m := normalModel(); m.focus = focusInput; return m }(), false},
		{"terminal tab", func() Model {
			m := normalModel()
			t := &daemonTerm{info: TermInfo{ID: "t1"}, emu: vt.NewSafeEmulator(80, 24)}
			m.terms["t1"], m.selTerm = t, "t1"
			return m
		}(), false},
		{"dialog", func() Model { m := normalModel(); m.overlay = ovHelp; return m }(), true},
		{"pane", func() Model { m := normalModel(); m.overlay = ovPane; return m }(), false},
		{"palette", func() Model {
			m := normalModel()
			m.palette, m.overlay = NewSessionPalette(&m), ovPalette
			return m
		}(), true},
	}
	for _, c := range cases {
		mm, _ := c.m.handleKey(key(tea.KeyCtrlA))
		if got := mm.(Model).prefix; got == c.raw {
			t.Errorf("%s: prefix=%v after ctrl+a, want %v", c.name, got, !c.raw)
		}
	}
}

// In a terminal tab the prefix is answered before the program sees the key, and
// pressing it twice passes one on as typed, so readline keeps its ctrl+a.
func TestTerminalTabAnswersThePrefix(t *testing.T) {
	m := normalModel()
	m.selTerm = "t1"
	m.terms = map[string]*daemonTerm{"t1": {info: TermInfo{ID: "t1"}, emu: vt.NewSafeEmulator(80, 24)}}

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	if !m.prefix || m.selTerm != "t1" {
		t.Fatalf("prefix=%v selTerm=%q, want the prefix armed and the tab kept", m.prefix, m.selTerm)
	}
	mm, _ = m.handleKey(key(tea.KeyCtrlA)) // twice: the shell gets a literal ctrl+a
	m = mm.(Model)
	if m.prefix || m.selTerm != "t1" {
		t.Fatalf("prefix=%v selTerm=%q after the passthrough", m.prefix, m.selTerm)
	}
}

// A tab binding works from inside a terminal: ctrl+a 2 is the second tab, not
// two keystrokes for the shell.
func TestTabBindingFromATerminal(t *testing.T) {
	m := normalModel()
	other := &daemonTerm{info: TermInfo{ID: "t2"}, emu: vt.NewSafeEmulator(80, 24)}
	m.terms = map[string]*daemonTerm{
		"t1": {info: TermInfo{ID: "t1"}, emu: vt.NewSafeEmulator(80, 24)},
		"t2": other,
	}
	m.termTabs["ws-1"] = []string{"t1", "t2"}
	m.selWS = "ws-1"
	m.wsViews["ws-1"] = &wsView{ws: &Workspace{ID: "ws-1"}}
	m.selTerm = "t1"

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("2"))
	m = mm.(Model)
	if m.selTerm != "t2" || m.prefix {
		t.Fatalf("ctrl+a 2 in a terminal: selTerm=%q prefix=%v, want the second tab", m.selTerm, m.prefix)
	}
}

// ctrl+c takes the draft before it asks about quitting: a half-written message is
// cleared first, and the second ctrl+c is the one that asks.
func TestCtrlCClearsTheDraftFirst(t *testing.T) {
	m := composerModel(draft)
	mm, _ := m.handleKey(key(tea.KeyCtrlC))
	m = mm.(Model)
	if m.overlay == ovConfirm {
		t.Fatal("ctrl+c asked to quit with a draft in the box")
	}
	if got := m.input.Value(); got != "" {
		t.Fatalf("the draft is still in the box: %q", got)
	}
	if got := m.drafts[m.currentKey()]; got != "" {
		t.Fatalf("the draft is still parked on the tab: %q", got)
	}
	mm, _ = m.handleKey(key(tea.KeyCtrlC))
	if mm.(Model).overlay != ovConfirm {
		t.Fatal("the second ctrl+c did not ask to quit")
	}
}

// ctrl+c quits even unarmed, so the app is never a keystroke away from nothing.
func TestCtrlCQuitsUnarmed(t *testing.T) {
	m := normalModel()
	mm, _ := m.handleKey(key(tea.KeyCtrlC))
	if mm.(Model).overlay != ovConfirm {
		t.Fatal("ctrl+c should ask before quitting")
	}
}

func sessionModel() Model {
	m := normalModel()
	ws := func(id, title string, when time.Time) *wsView {
		w := &wsView{ws: &Workspace{ID: id, Title: &title, ProjectDisplayName: title}}
		w.activity = when
		m.wsViews[id] = w
		return w
	}
	now := time.Now()
	cur := ws("ws-1", "paseo-tui", now)
	cur.agents = []Agent{{ID: "a-1", Name: "fix the tab bar", Status: "running"}}
	ws("ws-2", "glowstone", now.Add(-time.Hour))
	m.selWS = "ws-1"
	return m
}

// ctrl+a s opens a picker that lists workspaces, then the folders a session can
// start in.
func TestSessionPalette(t *testing.T) {
	m := sessionModel()
	p := NewSessionPalette(&m)
	p.SetSize(m.width, m.height)
	if !p.sessions {
		t.Fatal("the session picker should say it is one")
	}
	for _, r := range p.rows {
		if r.action != nil {
			t.Fatalf("session picker lists an action: %q", r.action.title)
		}
		if r.agent != nil {
			t.Fatalf("session picker lists an agent: %q", r.agent.title)
		}
	}
	if len(p.rows) != 3 { // header + the two workspaces, the current one included
		t.Fatalf("%d rows, want header + 2 sessions", len(p.rows))
	}
	if p.input.Placeholder == "" || !strings.Contains(p.box(m), "2 sessions") {
		t.Fatalf("session wording missing: placeholder %q", p.input.Placeholder)
	}
	// the open workspace is marked, so the picker says where you already are
	if !strings.Contains(p.box(m), "current") {
		t.Fatal("the current session is not marked")
	}
}

// Typing narrows the sessions the same way the command center does.
func TestSessionPaletteFilters(t *testing.T) {
	m := sessionModel()
	p := NewSessionPalette(&m)
	p.input.SetValue("glow")
	p.filter()
	if len(p.rows) != 2 { // header + one match
		t.Fatalf("%d rows for %q, want header + 1 session", len(p.rows), "glow")
	}
	if got := p.rows[1].ws.title; got != "glowstone" {
		t.Fatalf("matched %q, want glowstone", got)
	}
	p.input.SetValue("zzz")
	p.filter()
	if len(p.rows) != 0 {
		t.Fatalf("%d rows for a query that matches nothing, want none", len(p.rows))
	}
	if !strings.Contains(p.box(m), "no matches") {
		t.Fatal("an empty session picker does not say it found nothing")
	}
}

// Enter on a session goes through the workspace selection path.
func TestSessionPaletteSelection(t *testing.T) {
	m := sessionModel()
	p := NewSessionPalette(&m)
	p.input.SetValue("glow")
	p.filter()
	done, pick, _ := p.Update(key(tea.KeyEnter))
	if !done || pick == nil || pick.wsID != "ws-2" {
		t.Fatalf("enter: done=%v pick=%+v, want ws-2", done, pick)
	}
}

// ctrl+a s opens the session picker, and stop moved to ctrl+a X out of its way.
func TestSessionKeyAndStopKey(t *testing.T) {
	m := sessionModel()
	m.agents = []Agent{{ID: "a-1", Name: "fix the tab bar", Status: "running"}}
	m.selectedID = "a-1"

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("s"))
	m = mm.(Model)
	if m.overlay != ovPalette || m.palette == nil || !m.palette.sessions {
		t.Fatalf("ctrl+a s: overlay=%v, want the session picker", m.overlay)
	}
	mm, _ = m.handleKey(key(tea.KeyEsc)) // close it again
	m = mm.(Model)

	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("X"))
	if got := mm.(Model); got.overlay != ovConfirm || got.conf == nil || !strings.Contains(got.conf.text, "Stop") {
		t.Fatalf("ctrl+a X on a running agent: overlay=%v, want the stop question", got.overlay)
	}
	// x still denies what the agent waits on, and does nothing otherwise
	mm, _ = m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("x"))
	m = mm.(Model)
	if m.overlay != ovNone || m.prefix {
		t.Fatalf("ctrl+a x with nothing waiting: overlay=%v prefix=%v", m.overlay, m.prefix)
	}
	// unprefixed, neither key does anything
	for _, r := range []string{"X", "x"} {
		mm, _ = m.handleKey(runes(r))
		if got := mm.(Model); got.overlay != ovNone {
			t.Fatalf("unprefixed %s opened %v", r, got.overlay)
		}
	}
}

// A state that never recorded a sidebar choice starts full-screen; one that did
// keeps what the user picked.
func TestSidebarStartsHidden(t *testing.T) {
	isolatedHome(t)

	if s := loadState("host"); !s.HideSidebar {
		t.Fatal("a new state should hide the sidebar")
	}

	s := loadState("host")
	s.HideSidebar = false
	s.SidebarSet, s.SidebarDefault = true, true
	saveState("host", s)
	if got := loadState("host"); got.HideSidebar {
		t.Fatal("a saved choice to show the sidebar was not kept")
	}
	if got := loadState("other"); !got.HideSidebar {
		t.Fatal("another host should still start hidden")
	}
}

// The toggle records that the choice was made, so the next start keeps it.
func TestSidebarToggleIsRemembered(t *testing.T) {
	isolatedHome(t)

	m := normalModel()
	m.state.HideSidebar = true
	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, _ = m.handleKey(runes("b"))
	m = mm.(Model)
	if m.state.HideSidebar || !m.state.SidebarSet {
		t.Fatalf("toggle: hidden=%v set=%v, want shown and remembered", m.state.HideSidebar, m.state.SidebarSet)
	}
	if got := loadState(m.hostKey); got.HideSidebar {
		t.Fatal("the toggle was not saved")
	}
}

// An unarmed esc clears a text selection. While the prefix is armed it only puts
// the prefix away, so a selection survives a mistyped ctrl+a.
func TestEscClearsSelectionOnlyWhenUnarmed(t *testing.T) {
	m := normalModel()
	m.sel = selection{active: true}

	mm, _ := m.handleKey(key(tea.KeyEsc))
	if got := mm.(Model); got.sel.active {
		t.Fatal("unarmed esc did not clear the selection")
	}

	m = normalModel()
	m.sel = selection{active: true}
	m.prefix = true
	mm, _ = m.handleKey(key(tea.KeyEsc))
	got := mm.(Model)
	if got.prefix || !got.sel.active {
		t.Fatalf("armed esc: prefix=%v selection=%v, want the prefix gone and the selection kept", got.prefix, got.sel.active)
	}
}

// The footer line can be turned off; the armed prefix still shows, on the bottom row.
func TestPrefixShowsWithoutTheFooter(t *testing.T) {
	m := normalModel()
	m.prefs.General.KeyboardHints = false
	m.prefix = true
	if !strings.Contains(m.footerNotice(), "PREFIX") {
		t.Fatalf("footerNotice without hints: %q", m.footerNotice())
	}
	if !strings.Contains(m.View(), "PREFIX") {
		t.Fatal("the armed prefix is not drawn anywhere")
	}
}

// The session picker offers folders to start a session in, under the sessions,
// and choosing one hands its path back.
func TestSessionPaletteOffersFolders(t *testing.T) {
	recent := time.Now().Add(-2 * time.Hour)
	m := tmuxModel(120, 40)
	m.sessionDirs = []paletteDir{
		{path: "/Users/x/Developer/github.com/nathandaven/paseo-tui", title: "paseo-tui", sub: "~dev/github.com/nathandaven", when: recent},
		{path: "/Users/x/Developer/github.com/other/glowstone", title: "glowstone", sub: "~dev/github.com/other", when: recent.Add(-time.Hour)},
	}
	p := NewSessionPalette(&m)
	var headers []string
	folders := map[string]bool{}
	for _, r := range p.rows {
		if r.header != "" {
			headers = append(headers, r.header)
		}
		if r.dir != nil {
			folders[r.dir.title] = true
		}
	}
	if len(headers) != 2 || headers[1] != "Start in a folder" {
		t.Fatalf("headers=%v, want sessions then folders", headers)
	}
	if len(folders) != 2 || !folders["glowstone"] {
		t.Fatalf("folders=%v, want both checkouts", folders)
	}
	// the last row is the oldest folder, and choosing it hands back its path
	p.sel = len(p.rows) - 1
	done, pick, _ := p.Update(key(tea.KeyEnter))
	if !done || pick == nil || pick.dir != "/Users/x/Developer/github.com/other/glowstone" {
		t.Fatalf("pick=%+v, want glowstone's path", pick)
	}

	// typing narrows both sections at once
	p = NewSessionPalette(&m)
	p.input.SetValue("glow")
	p.filter()
	dirs := 0
	for _, r := range p.rows {
		if r.dir != nil {
			dirs++
		}
	}
	if dirs != 1 {
		t.Fatalf("%d folders match \"glow\", want 1", dirs)
	}
}

// The folders a session can start in come from the daemon's machine, one listing
// per level, in the shape the daemon resolves: never a path on this machine.
func TestDaemonDirs(t *testing.T) {
	tree := map[string][]dirEntry{
		"Developer": {
			{name: "github.com", path: "Developer/github.com"},
			{name: ".cache", path: "Developer/.cache"},
		},
		"Developer/github.com": {
			{name: "nathandaven", path: "Developer/github.com/nathandaven"},
		},
		"Developer/github.com/nathandaven": {
			{name: "paseo-tui", path: "Developer/github.com/nathandaven/paseo-tui", modifiedAt: "2026-12-20T10:00:00Z"},
			{name: "glowstone", path: "Developer/github.com/nathandaven/glowstone", modifiedAt: "2026-12-21T10:00:00Z"},
			{name: ".hidden", path: "Developer/github.com/nathandaven/.hidden"},
		},
	}
	list := func(path string) ([]dirEntry, error) { return tree[path], nil }

	dirs, err := daemonDirs(list, sessionDirLevels)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 2 {
		t.Fatalf("dirs=%+v, want the two checkouts", dirs)
	}
	if dirs[0].title != "glowstone" || dirs[0].sub != "~dev/github.com/nathandaven" {
		t.Fatalf("first=%+v, want the most recent checkout first, named by ~dev", dirs[0])
	}
	if !dirs[0].when.After(dirs[1].when) {
		t.Fatal("the newest checkout is not first")
	}
	if dirs[1].path != "~/Developer/github.com/nathandaven/paseo-tui" {
		t.Fatalf("second=%+v, want a path the daemon can open", dirs[1])
	}
}

// A folder reached twice, as a symlink and its target, is one folder: only the one
// with the real name is offered.
func TestDaemonDirsDropsASymlinkedTwin(t *testing.T) {
	git, ssh := "Developer/git.daven.cc/nathan", "Developer/ssh.git.daven.cc/nathan"
	repos := func(owner string) []dirEntry {
		return []dirEntry{
			{name: "comedian", path: owner + "/comedian", modifiedAt: "2026-12-19T10:00:00Z"},
			{name: "frog", path: owner + "/frog", modifiedAt: "2026-12-18T10:00:00Z"},
		}
	}
	tree := map[string][]dirEntry{
		"Developer": {
			{name: "git.daven.cc", path: "Developer/git.daven.cc"},
			{name: "ssh.git.daven.cc", path: "Developer/ssh.git.daven.cc"},
		},
		"Developer/git.daven.cc": {
			{name: "nathan", path: "Developer/git.daven.cc/nathan"},
		},
		"Developer/ssh.git.daven.cc": {
			{name: "nathan", path: "Developer/ssh.git.daven.cc/nathan"},
		},
		git: repos(git),
		ssh: repos(ssh),
	}
	list := func(path string) ([]dirEntry, error) { return tree[path], nil }

	dirs, err := daemonDirs(list, sessionDirLevels)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 2 {
		t.Fatalf("dirs=%+v, want the two checkouts once each", dirs)
	}
	for _, d := range dirs {
		if !strings.HasPrefix(d.path, "~/Developer/ssh.git.daven.cc/") {
			t.Fatalf("path=%q, want the real folder, not the symlink", d.path)
		}
	}
}
