package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const historyTail = 400

type focus int

const (
	focusList focus = iota
	focusInput
	focusContent // the content itself: its keys scroll, they don't walk the tree
)

type overlay int

const (
	ovNone overlay = iota
	ovHelp
	ovConfirm
	ovNew
	ovPalette
	ovSubs
	ovSettings
	ovMenu
	ovProject
	ovRename
	ovPane
	ovQuestion
	ovHistory
	ovUsage
	ovPrefs
	ovImage
)

// ---------- messages ----------

type bridgeBatchMsg struct {
	br   *Bridge
	msgs []BridgeMsg
}
type bridgeClosedMsg struct{ br *Bridge }
type bridgeRestartMsg struct{}
type actionDoneMsg struct {
	what    string
	err     error
	agentID string // set when an action produced an agent to select
}
type providersMsg struct {
	provs []Provider
	err   error
}

// ---------- model ----------

type BridgeConfig struct {
	Node, Script string
	Args         []string
	Env          []string // e.g. ELECTRON_RUN_AS_NODE when using Paseo's runtime
	HostLabel    string
}

// turnProgress is live progress of the watched agent, fed by stream events.
type turnProgress struct {
	started time.Time
	usage   *Usage
}

type Model struct {
	cfg BridgeConfig
	br  *Bridge

	updateAvail string // a newer release, from the background update check
	updateHint  string // how to install it for this kind of install

	width, height int
	focus         focus
	overlay       overlay
	prefix        bool // ctrl+a was pressed, so the next key names an action

	// connection
	local     bool
	connected bool
	down      bool
	downCode  string
	downMsg   string
	connState string

	agents     []Agent
	perms      map[string][]PermissionReq
	selectedID string
	streamID   string
	showAll    bool
	pendingID  string      // an agent just created: open it once the daemon lists it
	images     *imageStore // pictures in the transcript, and their bytes
	wantImages []string    // the paths the last frame asked for
	imgQueue   []string    // pictures waiting for a free read
	preview    *imagePreview
	session    *imageSession // what the terminal holds, and what a frame still owes it
	loaded     bool

	timeline *Timeline
	render   *Renderer
	vp       viewport.Model
	follow   bool
	progress map[string]*turnProgress

	input   textarea.Model
	spin    spinner.Model
	status  string
	statusT time.Time
	isErr   bool

	conf *confirmation // the open ovConfirm question

	form      *NewAgentForm
	providers []Provider
	palette   *Palette

	// sidebar: projects -> workspaces; agents are tabs of a workspace
	workspaces    []Workspace
	emptyProjects []EmptyProject
	wsKnown       bool // daemon streams workspaces
	wsViews       map[string]*wsView
	projects      []*projView
	pinned        []*wsView
	selWS         string
	title         string            // last terminal title sent
	lastTab       map[string]string // workspace -> last focused agent tab
	drafts        map[string]string // tab -> the text typed for it, not yet sent
	sessionDirs   []paletteDir      // folders a session can start in, as the daemon listed them
	sessionDirsAt time.Time         // when that list was read
	dirScanning   bool              // a folder scan is in flight
	cursor        int
	rows          []row
	state         *uiState
	hostKey       string

	attachments []string // image files to send with the next message

	// subagents
	subs    map[string]map[string]*ProviderSub // parent agent -> provider subagents
	subTabs map[string][]tabItem               // workspace -> opened subagent tabs
	selSub  *subRef                            // focused provider-subagent tab (selectedID is its parent)
	subList *SubList

	sel        selection
	sideScroll int // extra sidebar scroll from the mouse wheel
	lastWheel  time.Time
	wheelSpeed int
	helpScroll int // first body line of the help (?) when it's taller than the window
	composerH  int // current height of the message box

	settings       *Settings
	menu           *ActionMenu
	projForm       *ProjectForm
	renaming       *renameForm
	panes          map[paneID]*daemonTerm // floating panes (e, F, L) per workspace directory, also while hidden
	terms          map[string]*daemonTerm // every terminal the TUI knows, popups and tabs
	termTabs       map[string][]string    // workspace id -> terminal tabs, in opening order
	selTerm        string                 // the terminal tab in the main column, if one is
	termPend       map[string][]byte      // output that arrived before its terminal was created
	termOwned      map[string]bool        // terminals this TUI made: panes and its own tabs
	question       *questionForm          // the open answer form of an agent's question
	askPlans       map[string]*askPlan    // agent -> an Oh My Pi question being answered round by round
	ompChecked     map[string]ompChecked  // agent -> options its Oh My Pi multiple choice has checked so far
	history        *historyList           // History (H): all agents, archived ones included
	usage          *usagePanel            // Plan usage (U), kept between openings
	paneShown      paneID                 // which one ovPane shows
	pendingNewForm *NewAgentForm          // New workspace form waiting for "+ Add project…" to finish
	detailsScroll  int                    // scroll offset of the details panel
	drag           dragTarget
	modelCache     map[string][]ModelInfo // provider -> models
	vpLines        []string               // rendered transcript lines, for mouse selection
	pills          []Pill                 // plugin bubbles under the message box, per agent
	cm             *copyMode              // ctrl+a [: a frozen snapshot of the transcript
	hist           *promptHistory
	prefs          *Config     // settings (config.toml), changed in the settings panel (c) or the file
	dark           bool        // the variant on screen
	tinter         string      // the mode tinter applied last, dark or light
	themeFlip      *bool       // a variant picked with ctrl+t, until tinter or the settings say otherwise
	confStamp      fileStamp   // config.toml as last read or written, to notice edits
	prefsPanel     *prefsPanel // the settings panel (c)
	startupDone    bool        // the start-up choice (open the command center) was made
	// slash commands in the composer
	slash          *slashMenu
	slashDismissed string                    // the slash list closed with esc, until its "/" goes away
	commands       map[string][]slashCommand // agent -> its commands and skills
	cmdLoading     map[string]bool
	cmdErr         map[string]string
}

// newComposer is the message input: one line that grows, no prompt and no sample
// text, so an empty box is a bare cursor between its two rules.
func newComposer() textarea.Model {
	ta := textarea.New()
	ta.ShowLineNumbers, ta.Prompt, ta.Placeholder = false, "", ""
	ta.SetHeight(1)
	ta.MaxHeight = composerMaxLines
	ta.CharLimit = 0
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.FocusedStyle.Prompt = sAccent
	ta.BlurredStyle.Prompt = sMuted
	ta.KeyMap.InsertNewline.SetKeys("alt+enter", "ctrl+j")
	ta.Blur()
	return ta
}

func NewModel(cfg BridgeConfig) Model {
	moveOldFiles()
	prefs, err := loadConfig(configPath())
	prefsErr := ""
	if err != nil {
		prefsErr = "Settings: " + err.Error()
	} else if _, statErr := os.Stat(configPath()); errors.Is(statErr, fs.ErrNotExist) {
		_ = saveConfig(configPath(), prefs) // a file to find and edit, with every setting described
	}
	tinter := tinterMode()
	dark := themeDark(prefs, tinter)
	applyTheme(dark)

	ta := newComposer()
	ta.Focus() // the default focus is the message box, so it has to be listening

	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = sYellow

	images := newImageStore()
	session := newImageSession()
	images.onForget = session.deleteData
	render := NewRenderer(dark)
	render.Images = images
	render.ShowThk, render.Verbose, render.Hints = prefs.Transcript.Thinking, prefs.Transcript.Verbose, prefs.General.KeyboardHints
	render.Inline, render.ImgRows = prefs.Images.Inline, prefs.Images.Rows
	return Model{
		cfg:        cfg,
		hostKey:    cfg.HostLabel,
		state:      loadState(cfg.HostLabel),
		perms:      map[string][]PermissionReq{},
		progress:   map[string]*turnProgress{},
		lastTab:    map[string]string{},
		subs:       map[string]map[string]*ProviderSub{},
		subTabs:    map[string][]tabItem{},
		hist:       loadHistory(),
		drafts:     map[string]string{},
		modelCache: map[string][]ModelInfo{},
		panes:      map[paneID]*daemonTerm{},
		terms:      map[string]*daemonTerm{},
		termTabs:   map[string][]string{},
		termPend:   map[string][]byte{},
		termOwned:  map[string]bool{},
		commands:   map[string][]slashCommand{},
		cmdLoading: map[string]bool{},
		cmdErr:     map[string]string{},
		askPlans:   map[string]*askPlan{},
		ompChecked: map[string]ompChecked{},
		wsViews:    map[string]*wsView{},
		timeline:   NewTimeline(),
		images:     images,
		session:    session,
		render:     render,
		vp:         viewport.New(80, 20),
		input:      ta,
		spin:       sp,
		follow:     true,
		prefs:      prefs,
		dark:       dark,
		tinter:     tinter,
		confStamp:  stampOf(configPath()),
		status:     prefsErr,
		statusT:    time.Now(),
		isErr:      prefsErr != "",
	}
}

func (m Model) Init() tea.Cmd {
	imageLogf("start term=%s prog=%s tmux=%v transcript=%v inline=%v rows=%d",
		os.Getenv("TERM"), os.Getenv("TERM_PROGRAM"), os.Getenv("TMUX") != "",
		m.transcriptProtocol(), m.prefs.Images.Inline, m.prefs.Images.Rows)
	// Init has a value receiver, so the bridge is started from Update where state sticks.
	start := func() tea.Msg { return bridgeRestartMsg{} }
	cmds := []tea.Cmd{start, m.spin.Tick, configTick()}
	if m.prefs.Behavior.TerminalTitle {
		cmds = append(cmds, tea.SetWindowTitle("paseo"))
	}
	if m.prefs.Behavior.UpdateCheck {
		cmds = append(cmds, checkForUpdateCmd())
	}
	return tea.Batch(cmds...)
}

// ---------- bridge plumbing ----------

func (m *Model) startBridge() tea.Cmd {
	br, err := StartBridge(m.cfg.Node, m.cfg.Script, m.cfg.Args, m.cfg.Env)
	if err != nil {
		m.down, m.downMsg = true, "cannot start bridge: "+err.Error()
		m.loaded = true
		return nil
	}
	m.br = br
	m.streamID = "" // the new bridge isn't watching anything yet
	return waitBridge(br)
}

func waitBridge(br *Bridge) tea.Cmd {
	return func() tea.Msg {
		first, ok := <-br.Events
		if !ok {
			return bridgeClosedMsg{br}
		}
		batch := []BridgeMsg{first}
		for len(batch) < 256 {
			select {
			case m, ok := <-br.Events:
				if !ok {
					return bridgeBatchMsg{br, batch}
				}
				batch = append(batch, m)
			default:
				return bridgeBatchMsg{br, batch}
			}
		}
		return bridgeBatchMsg{br, batch}
	}
}

// call runs a bridge request off the UI thread and reports it as an actionDoneMsg.
func (m *Model) call(what, op string, fields map[string]any) tea.Cmd {
	br := m.br
	if br == nil {
		return func() tea.Msg { return actionDoneMsg{what: what, err: fmt.Errorf("not connected")} }
	}
	return func() tea.Msg {
		_, err := br.Call(op, fields, 60*time.Second)
		return actionDoneMsg{what: what, err: err}
	}
}

func (m *Model) handleBridge(b BridgeMsg) tea.Cmd {
	switch b.Type {
	case "hello":
		m.local = strings.HasPrefix(b.Host, "home ")
	case "connected":
		dead := m.down || !m.connected
		m.connected, m.down, m.downMsg, m.connState = true, false, "", "connected"
		if dead && m.loaded {
			return m.resync() // the bridge dialled again: ask for the agent's stream
		}
	case "down":
		m.connected, m.down, m.downCode, m.downMsg, m.loaded = false, true, b.Code, b.Message, true
	case "conn":
		m.connState = b.State
		switch b.State {
		case "connected":
			m.connected, m.down, m.downMsg = true, false, ""
		case "connecting", "idle":
			// the bridge is dialling again; the last data stays on screen
		default: // disconnected, disposed
			m.connected = false
		}
	case "warn":
		m.setStatus(b.Message, true)
	case "fatal":
		m.down, m.downMsg, m.loaded = true, b.Message, true
	case "exit":
		m.connected = false
		m.setStatus(b.Message+" — restarting…", true)
	case "term", "term_exit", "terminals":
		return m.handleTermMsg(b)
	case "agents":
		m.loaded = true
		hadPerm := m.permHeight()
		m.agents = m.agents[:0]
		m.perms = map[string][]PermissionReq{}
		for _, s := range b.Agents {
			a := s.toAgent()
			m.agents = append(m.agents, a)
			if len(s.PendingPermissions) > 0 {
				m.perms[a.ID] = s.PendingPermissions
			}
			// keep progress in sync with the daemon's notion of the active turn
			if s.ActiveTurn != nil && s.ActiveTurn.StartedAt != nil {
				p := m.prog(a.ID)
				p.started = *s.ActiveTurn.StartedAt
			} else if p, ok := m.progress[a.ID]; ok && s.Status != "running" {
				p.started = time.Time{}
			}
		}
		if f := m.question; f != nil { // answered or withdrawn elsewhere: close the form
			still := false
			for _, p := range m.perms[f.agentID] {
				still = still || p.ID == f.requestID
			}
			if !still {
				m.question = nil
				if m.overlay == ovQuestion {
					m.overlay = ovNone
				}
			}
		}
		return tea.Batch(m.reconcile(hadPerm), m.driveAsks())
	case "pills": // a plugin's composer bubbles, as its client code registered them
		m.pills = b.Pills
	case "workspaces":
		hadPerm := m.permHeight()
		m.wsKnown = true
		m.workspaces = b.Workspaces
		m.emptyProjects = b.EmptyProjects
		cmd := m.reconcile(hadPerm)
		if !m.startupDone { // the start-up choice: the command center or the New workspace form
			m.startupDone = true
			if m.overlay == ovNone {
				var mm tea.Model
				var c tea.Cmd
				switch m.prefs.Startup.Open {
				case "command-center":
					mm, c = m.openPalette()
				case "new":
					mm, c = m.openNewFormMode(false, "")
				}
				if mm != nil {
					*m = mm.(Model)
					cmd = tea.Batch(cmd, c)
				}
			}
		}
		return cmd
	case "history":
		if b.AgentID != m.streamID {
			return nil
		}
		m.timeline = NewTimeline()
		m.render.Reset()
		for _, it := range b.Items {
			m.timeline.Apply(it)
		}
		m.refreshViewport()
		return m.imagesNow()
	case "event":
		if b.AgentID != m.streamID {
			return nil
		}
		m.applyEvent(b)
		return m.imagesNow()
	case "subagent_update":
		m.applySubUpdate(b.Payload)
	case "project_update":
		// projects without workspaces only arrive here after the initial snapshot
		var p struct {
			Kind      string       `json:"kind"`
			Project   EmptyProject `json:"project"`
			ProjectID string       `json:"projectId"`
		}
		if json.Unmarshal(b.Payload, &p) == nil {
			keep := m.emptyProjects[:0]
			for _, e := range m.emptyProjects {
				if e.ProjectID != p.Project.ProjectID && e.ProjectID != p.ProjectID {
					keep = append(keep, e)
				}
			}
			m.emptyProjects = keep
			if p.Kind == "upsert" {
				m.emptyProjects = append(m.emptyProjects, p.Project)
			}
			return m.reconcile(m.permHeight())
		}
	}
	return nil
}

type streamEvent struct {
	Type   string          `json:"type"`
	Item   json.RawMessage `json:"item"`
	Usage  *Usage          `json:"usage"`
	Error  string          `json:"error"`
	Reason string          `json:"reason"`
}

func (m *Model) prog(id string) *turnProgress {
	p := m.progress[id]
	if p == nil {
		p = &turnProgress{}
		m.progress[id] = p
	}
	return p
}

func (m *Model) applyEvent(b BridgeMsg) {
	var ev streamEvent
	if json.Unmarshal(b.Event, &ev) != nil {
		return
	}
	p := m.prog(b.AgentID)
	switch ev.Type {
	case "timeline":
		m.timeline.Apply(ev.Item)
	case "turn_started":
		if t, err := time.Parse(time.RFC3339, b.Timestamp); err == nil {
			p.started = t
		} else {
			p.started = time.Now()
		}
		p.usage = nil
	case "usage_updated":
		p.usage = ev.Usage
	case "turn_completed":
		if ev.Usage != nil {
			p.usage = ev.Usage
		}
		p.started = time.Time{}
	case "turn_failed":
		p.started = time.Time{}
		m.timeline.push(&Entry{Kind: "error", Text: "Turn failed: " + ev.Error})
	case "turn_canceled":
		p.started = time.Time{}
		m.timeline.push(&Entry{Kind: "notice", Text: "interrupted", Level: "warning"})
	default:
		return
	}
	m.refreshViewport()
}

// markSeen clears the "finished, unseen" flag of the agent on screen, like the desktop app.
func (m *Model) markSeen() tea.Cmd {
	a := m.current()
	if a == nil || !a.Snap.RequiresAttention || a.Status == "running" || m.br == nil || !m.connected {
		return nil
	}
	a.Snap.RequiresAttention = false // optimistic; the daemon confirms via agent_update
	br, id := m.br, a.ID
	return func() tea.Msg {
		_, _ = br.Call("seen", map[string]any{"agentId": id}, 10*time.Second)
		return nil
	}
}

// watch points the transcript at the selected agent.
func (m *Model) watch() tea.Cmd {
	if a := m.agentByID(m.selectedID); a != nil {
	}
	m.timeline = NewTimeline()
	m.render.Reset()
	m.follow = true
	m.detailsScroll = 0
	m.streamID = m.currentKey()
	m.refreshViewport()
	m.layout()
	if m.br == nil || !m.connected {
		return nil
	}
	br, id := m.br, m.selectedID
	if id == "" {
		return func() tea.Msg { _, _ = br.Call("unwatch", nil, 10*time.Second); return nil }
	}
	if ref := m.selSub; ref != nil {
		// provider subagents have no live agent stream of their own: fetch, then follow updates
		unwatch := func() tea.Msg { _, _ = br.Call("unwatch", nil, 10*time.Second); return nil }
		return tea.Batch(unwatch, m.fetchSubTimeline(*ref))
	}
	seen := m.markSeen()
	var models tea.Cmd // labels for the model badge in the tab bar
	if a := m.agentByID(id); a != nil {
		models = m.loadModels(a.Snap.Provider)
	}
	return tea.Batch(seen, models, m.fetchSubagents(id), func() tea.Msg {
		if _, err := br.Call("watch", map[string]any{"agentId": id, "tail": historyTail}, 30*time.Second); err != nil {
			return actionDoneMsg{what: "Load transcript", err: err}
		}
		return nil
	})
}

func (m *Model) current() *Agent { return m.agentByID(m.selectedID) }

func (m *Model) attach(paths ...string) {
	m.attachments = append(m.attachments, paths...)
	m.setStatus(fmt.Sprintf("Attached %d image(s)", len(paths)), false)
	m.layout()
}

func (m *Model) setStatus(s string, isErr bool) {
	m.status, m.isErr, m.statusT = s, isErr, time.Now()
}

// onContent reports whether the content has the keyboard: always in the tmux
// presentation, which has no tree on screen, or when it was focused on purpose.
func (m Model) onContent() bool { return m.tmux() || m.focus == focusContent }

// tmux is the tmux-like presentation: the sidebar is put away, so a single
// status line on top and the content below it are all there is.
func (m Model) tmux() bool { return m.state != nil && m.state.HideSidebar }

// termOrigin is the screen cell where a terminal tab draws its first cell:
// inside the frame in the sidebar presentation, right below the status line in
// the tmux one.
func (m Model) termOrigin() (int, int) {
	if m.tmux() {
		return m.sidebarW(), m.headLines()
	}
	return m.sidebarW() + 1, m.headLines() + 1
}

func (m *Model) sidebarW() int {
	if m.state.HideSidebar {
		return 0
	}
	return m.sideWidth() + 1
}

// reconcile re-derives the sidebar after new data and keeps the selection valid.
func (m *Model) reconcile(hadPerm int) tea.Cmd {
	m.rebuildRows()
	var cmd tea.Cmd
	// a created agent is listed a snapshot later, and it comes with a workspace
	// of its own: open it there, wherever the selection was left
	if id := m.pendingID; id != "" {
		switch v := m.wsOfAgent(id); {
		case v != nil:
			m.pendingID = ""
			m.revealWorkspace(v)
			cmd = m.selectWorkspace(v.ws.ID, id)
		case m.agentByID(id) != nil: // listed, but as no tab of its workspace
			m.pendingID = ""
		}
	}
	if cmd == nil {
		if m.wsViews[m.selWS] == nil {
			// the selected workspace is gone (or nothing selected yet): follow the cursor
			if v := m.wsOfAgent(m.selectedID); v != nil {
				cmd = m.selectWorkspace(v.ws.ID, m.selectedID)
			} else if r := m.cursorRow(); r != nil && r.kind == rowWorkspace {
				cmd = m.selectWorkspace(r.key, "")
			} else if m.selWS != "" {
				m.selWS = ""
				cmd = m.selectTab("")
			}
		} else if m.selectedID == "" || !m.hasTab(m.currentKey()) {
			m.selSub = nil
			cmd = m.selectWorkspace(m.selWS, "")
		}
	}
	if hadPerm != m.permHeight() {
		m.layout()
	}
	if cmd == nil && m.currentKey() != m.streamID {
		cmd = m.watch()
	}
	return tea.Batch(cmd, m.markSeen())
}

func hasAgent(v *wsView, id string) bool {
	for _, a := range v.agents {
		if a.ID == id {
			return true
		}
	}
	return false
}

// selectWorkspace opens a workspace and one of its tabs: the requested one,
// else the last one focused there, else the most recently active.
func (m *Model) selectWorkspace(wsID, agentID string) tea.Cmd {
	m.cm = nil // another workspace renders another transcript: the snapshot is stale
	v := m.wsViews[wsID]
	if v == nil {
		return nil
	}
	m.selWS = wsID
	if agentID == "" {
		if last := m.lastTab[wsID]; last != "" {
			for _, t := range m.tabsOf(wsID) {
				if t.key() == last {
					return m.selectItem(t)
				}
			}
		}
	}
	pick := ""
	if agentID != "" && hasAgent(v, agentID) {
		pick = agentID
	} else if agentID != "" {
		for _, t := range m.tabsOf(wsID) {
			if t.key() == agentID {
				return m.selectItem(t)
			}
		}
	}
	if pick == "" {
		var best *Agent
		for i := range v.agents {
			if best == nil || v.agents[i].UpdatedAt.After(best.UpdatedAt) {
				best = &v.agents[i]
			}
		}
		if best != nil {
			pick = best.ID
		}
	}
	return m.selectTab(pick)
}

// currentKey identifies the focused tab (agent id, or "sub:parent/sub").
func (m *Model) currentKey() string {
	if m.selTerm != "" {
		return tabItem{termID: m.selTerm}.key()
	}
	if m.selSub != nil {
		return tabItem{sub: m.selSub}.key()
	}
	return m.selectedID
}

// switchDraft parks the text typed for the tab you leave and brings back what you
// typed for the one you open: a draft belongs to the tab that would send it.
func (m *Model) switchDraft(from, to string) {
	if m.drafts == nil {
		m.drafts = map[string]string{}
	}
	if from != "" && from != to {
		if v := m.input.Value(); v != "" {
			m.drafts[from] = v
		} else {
			delete(m.drafts, from)
		}
	}
	text := m.drafts[to]
	if text == m.input.Value() {
		return
	}
	m.input.SetHeight(composerMaxLines)
	m.input.SetValue(text)
	m.input.CursorEnd()
	m.fitInput()
}

func (m *Model) selectTab(agentID string) tea.Cmd {
	return m.selectItem(tabItem{agentID: agentID})
}

func (m *Model) selectItem(t tabItem) tea.Cmd {
	m.cm = nil                  // the frozen transcript belongs to the tab that was open
	if t.key() != m.pendingID { // the user picked a tab of their own: no more waiting
		m.pendingID = ""
	}
	from := m.currentKey()
	if t.termID != "" {
		m.switchDraft(from, t.key())
		m.openTermTab(t.termID)
		m.focusCurrent()
		return m.ensureTerm(m.terms[t.termID])
	}
	m.selTerm = ""
	if t.key() != "" && m.selWS != "" {
		m.lastTab[m.selWS] = t.key()
	}
	if t.key() == m.currentKey() && t.key() == m.streamID {
		return nil
	}
	if t.sub != nil {
		m.selSub, m.selectedID = t.sub, t.sub.ParentID
	} else {
		m.selSub, m.selectedID = nil, t.agentID
	}
	m.switchDraft(from, t.key())
	m.focusCurrent()
	return m.watch()
}

// focusCurrent gives the keyboard to whichever tab is open, so swapping tabs
// never leaves it behind. With the sidebar away that is the tab itself: the
// message box for an agent, the pane for a shell. With the tree on screen the
// list keeps the keyboard, so the next pick is another tab.
func (m *Model) focusCurrent() {
	if !m.tmux() {
		if m.focus == focusInput && (m.selTerm != "" || m.selSub != nil) {
			m.focus = focusList // the box has nowhere to type here
			m.input.Blur()
		}
		return
	}
	switch {
	case m.selTerm != "", m.selSub != nil:
		m.focus = focusContent // the pane takes every plain key
		m.input.Blur()
	default:
		if m.current() == nil {
			m.focus = focusContent
			m.input.Blur()
			return
		}
		m.focus = focusInput // an agent tab holds the keyboard, as a shell does
		m.input.Focus()
	}
}

func (m *Model) tabsOf(wsID string) []tabItem {
	saved := m.selWS
	m.selWS = wsID
	defer func() { m.selWS = saved }()
	return m.tabs()
}

// tabs are the selected workspace's agents, then any subagent tabs opened there.
func (m *Model) tabs() []tabItem {
	var out []tabItem
	if v := m.wsViews[m.selWS]; v != nil {
		for _, a := range v.agents {
			out = append(out, tabItem{agentID: a.ID})
		}
	}
	for _, t := range m.subTabs[m.selWS] {
		if t.sub != nil || m.agentByID(t.agentID) != nil {
			out = append(out, t)
		}
	}
	for _, id := range m.termTabs[m.selWS] {
		if m.terms[id] != nil {
			out = append(out, tabItem{termID: id})
		}
	}
	return out
}

func (m *Model) hasTab(key string) bool {
	for _, t := range m.tabs() {
		if t.key() == key {
			return true
		}
	}
	return false
}

func (m *Model) cycleTab(dir int) tea.Cmd {
	tabs := m.tabs()
	if len(tabs) < 2 {
		return nil
	}
	i := 0
	for j, t := range tabs {
		if t.key() == m.currentKey() {
			i = j
		}
	}
	return m.selectItem(tabs[(i+dir+len(tabs))%len(tabs)])
}

// openSubTab opens a subagent as a tab in the current workspace (or focuses it).
func (m *Model) openSubTab(t tabItem) tea.Cmd {
	if !m.hasTab(t.key()) {
		m.subTabs[m.selWS] = append(m.subTabs[m.selWS], t)
	}
	return m.selectItem(t)
}

// closeSubTab closes the focused subagent tab and returns to its parent.
func (m *Model) closeSubTab() tea.Cmd {
	cur := m.currentKey()
	list := m.subTabs[m.selWS]
	for i, t := range list {
		if t.key() == cur {
			m.subTabs[m.selWS] = append(list[:i:i], list[i+1:]...)
			parent := m.selectedID
			if t.sub == nil {
				if a := m.agentByID(t.agentID); a != nil {
					parent = childOf(*a)
				}
			}
			return m.selectWorkspace(m.selWS, parent)
		}
	}
	return nil
}

// treeOrder is every workspace in sidebar order, folded projects included,
// so { and } can walk the tree even when the sidebar isn't visible.
func (m *Model) treeOrder() []*wsView {
	var out []*wsView
	if m.state.GroupByStatus {
		for _, r := range m.rows {
			if r.kind == rowWorkspace {
				out = append(out, r.ws)
			}
		}
		// folded status groups: append their workspaces in group order too
		seen := map[string]bool{}
		for _, v := range out {
			seen[v.ws.ID] = true
		}
		for _, b := range statusOrder {
			for _, v := range m.wsViews {
				if v.bucket == b && !seen[v.ws.ID] {
					out = append(out, v)
				}
			}
		}
		return out
	}
	out = append(out, m.pinned...)
	for _, p := range m.projects {
		out = append(out, p.workspaces...)
	}
	return out
}

// stepTree opens the previous/next workspace in tree order, wrapping around.
func (m *Model) stepTree(dir int) tea.Cmd {
	order := m.treeOrder()
	if len(order) == 0 {
		return nil
	}
	i := -1
	for j, v := range order {
		if v.ws.ID == m.selWS {
			i = j
		}
	}
	next := 0
	if i >= 0 {
		next = (i + dir + len(order)) % len(order)
	} else if dir < 0 {
		next = len(order) - 1
	}
	v := order[next]
	m.revealWorkspace(v)
	m.sideScroll = 0
	m.setStatus(fmt.Sprintf("%s › %s  ·  %d/%d", v.ws.ProjectName(), v.title(), next+1, len(order)), false)
	return m.selectWorkspace(v.ws.ID, "")
}

// moveCursor moves through sidebar rows and opens workspaces it lands on.
func (m *Model) moveCursor(to int) tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}
	m.sideScroll = 0 // keyboard navigation brings the cursor back into view
	m.cursor = max(0, min(len(m.rows)-1, to))
	if r := m.cursorRow(); r != nil && r.kind == rowWorkspace && r.key != m.selWS {
		return m.selectWorkspace(r.key, "")
	}
	return nil
}

// step moves the cursor to the next selectable row (skipping section labels).
// swapFocus moves the keyboard on: the tree, the content, the message box, and
// round again. The tmux presentation has no tree, so it swaps content and box. A
// shell takes every plain key, so there is nothing to swap while one is focused.
// toSidebar hands the keyboard to the tree, opening the sidebar when it is away.
// A shell tab keeps every plain key, so the prefix is how you leave it without
// stopping the program.
func (m *Model) toSidebar() (tea.Model, tea.Cmd) {
	if m.state != nil && m.state.HideSidebar {
		m.state.HideSidebar = false
		m.state.SidebarSet, m.state.SidebarDefault = true, true
		saveState(m.hostKey, m.state)
		m.layout()
	}
	m.focus = focusList
	m.input.Blur()
	return *m, nil
}

func (m Model) swapFocus() (tea.Model, tea.Cmd) {
	if m.selTerm != "" {
		return m, nil
	}
	switch {
	case m.focus == focusInput: // back to the content
		m.focus = focusList
		m.input.Blur()
	case m.onContent(): // to the message box
		if a := m.current(); a != nil && m.selSub == nil {
			m.focus = focusInput
			return m, m.input.Focus()
		}
	default: // the tree hands over to the content
		m.focus = focusContent
	}
	return m, nil
}

func (m *Model) step(dir int) tea.Cmd {
	for i := m.cursor + dir; i >= 0 && i < len(m.rows); i += dir {
		if m.rows[i].selectable() {
			return m.moveCursor(i)
		}
	}
	return nil
}

// selectAgent opens an agent from anywhere (palette, new agent): its workspace,
// expanded in the sidebar, with the agent's tab focused.
func (m *Model) selectAgent(id string) tea.Cmd {
	v := m.wsOfAgent(id)
	if v == nil {
		m.selectedID = id // not listed yet; reconcile picks it up when it arrives
		return nil
	}
	m.revealWorkspace(v)
	return m.selectWorkspace(v.ws.ID, id)
}

func (m *Model) revealWorkspace(v *wsView) {
	if k := m.projectKeyOf(v); m.state.Collapsed[k] {
		m.setCollapsed(k, false)
	}
	if i := m.rowOfWorkspace(v.ws.ID); i >= 0 {
		m.cursor = i
	}
}

func (m *Model) setCollapsed(project string, v bool) {
	if v {
		m.state.Collapsed[project] = true
	} else {
		delete(m.state.Collapsed, project)
	}
	saveState(m.hostKey, m.state)
	m.rebuildRows()
}

func (m *Model) layout() {
	rightW := m.mainW()
	m.input.SetWidth(rightW - 1) // the rules run edge to edge; the text keeps the cursor's cell
	vpH := m.bodyH() - 1 /*status*/ - 2 /*box rules*/ - m.input.Height() - m.permHeight() - m.attachHeight()
	m.vp.Width = rightW - 1
	m.vp.Height = max(3, vpH)
	m.render.SetWidth(rightW - 2)
	m.refreshViewport()
	if m.cm != nil { // a resize must not rerender the frozen transcript under the cursor
		m.cm.resize(m.copyHeight())
	}
	m.resizeTerms()
	if m.palette != nil {
		m.palette.SetSize(m.width, m.height)
	}
}

const composerMaxLines = 8

// fitInput grows or shrinks the message box to its content, wrapped as the textarea wraps it.
func (m *Model) fitInput() {
	h := min(textareaRows(m.input.Value(), m.input.Width()), composerMaxLines)
	changed := h != m.composerH
	m.composerH = h
	m.input.SetHeight(h)
	if changed {
		m.layout()
	}
}

func (m *Model) permHeight() int {
	if a := m.current(); a != nil && len(m.perms[a.ID]) > 0 {
		return lipgloss.Height(m.permBox(*a, m.mainW()))
	}
	return 0
}

// permBox is the box above the message field for the agent's first pending
// request: a tool permission, or a question with its options listed.
func (m Model) permBox(a Agent, w int) string {
	perms := m.perms[a.ID]
	p := perms[0]
	more := ""
	if len(perms) > 1 {
		more = sMuted.Render(fmt.Sprintf("  (+%d more)", len(perms)-1))
	}
	inner := max(20, w-5)
	var lines []string
	if plan := m.askPlans[a.ID]; plan != nil && !plan.finished {
		lines = append(lines, sYellow.Bold(true).Render("? Question")+sMuted.Render("  sending your answer…"))
	} else if _, qs, ok := m.pendingQuestion(a.ID); ok {
		q := qs[0]
		head := sYellow.Bold(true).Render("? Question") + more
		if len(qs) > 1 {
			head += sMuted.Render(fmt.Sprintf("  1 of %d", len(qs)))
		}
		lines = append(lines, head)
		text := strings.Split(lipgloss.NewStyle().Width(inner).Render(sBold.Render(strings.TrimSpace(q.Question))), "\n")
		if len(text) > 4 {
			text = append(text[:3], sMuted.Render("… (enter shows all of it)"))
		}
		lines = append(lines, text...)
		shown := len(q.Options)
		if shown > 10 {
			shown = 7
		}
		mark := "○ "
		if q.MultiSelect {
			mark = "☐ "
		}
		for i, o := range q.Options {
			if i == shown {
				lines = append(lines, sMuted.Render(fmt.Sprintf("   … %d more (enter lists them all)", len(q.Options)-shown)))
				break
			}
			for j, l := range wrapLines(o.Label, inner-4) { // long labels wrap under themselves
				if j == 0 {
					lines = append(lines, "  "+sMuted.Render(mark)+l)
				} else {
					lines = append(lines, "    "+l)
				}
			}
		}
		if q.showsText() && len(q.Options) > 0 {
			lines = append(lines, "  "+sMuted.Render(mark+"Other: your own answer"))
		}
		keys := sGreen.Render(keyPrefix+" enter answer") + sMuted.Render(" · ") + sRed.Render(keyPrefix+" x dismiss")
		if len(qs) > 1 {
			keys += sMuted.Render(fmt.Sprintf("   ·   all %d questions in one form", len(qs)))
		}
		lines = append(lines, keys)
	} else {
		lines = append(lines, sRed.Bold(true).Render("⚠ Permission: ")+sBold.Render(p.Name)+more,
			truncate(firstLine(permissionSummary(p)), w-24)+"   "+sGreen.Render(keyPrefix+" enter review")+sMuted.Render(" · ")+sRed.Render(keyPrefix+" x deny"))
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cRed).Width(w - 3).Render(strings.Join(lines, "\n"))
}

func (m *Model) refreshViewport() {
	atBottom := m.follow || m.vp.AtBottom()
	if a := m.current(); a != nil { // relative image paths belong to the agent's directory
		m.render.Cwd = a.Cwd
	}
	m.render.Images = m.images // one store, however the model was built
	if cells := m.transcriptProtocol() == transcriptKittyCells; cells != m.render.Cells {
		m.render.Cells = cells
		m.render.Reset() // half blocks or placeholder cells, a different drawing
		if m.session != nil {
			m.session.dropAll() // the terminal's copy of the other mode's pictures
		}
	}
	content := m.render.Render(m.timeline)
	if strings.TrimSpace(content) == "" && m.current() != nil {
		content = sMuted.Render("\n  No activity yet.")
	}
	m.vp.SetContent(content)
	m.vpLines = strings.Split(content, "\n")
	m.wantImages = append(m.wantImages, m.visibleImagePaths()...)
	if !m.sel.dragging {
		m.sel = selection{}
	}
	if atBottom {
		m.vp.GotoBottom()
	}
}

// ---------- update ----------

// Update handles a message, then keeps the terminal title on the selected workspace and tab.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	if nm.vp.YOffset != m.vp.YOffset { // pictures coming into view, whatever moved
		nm.wantImages = append(nm.wantImages, nm.visibleImagePaths()...)
	}
	if paths := nm.wantImages; len(paths) > 0 {
		nm.wantImages = nil
		cmd = tea.Batch(cmd, nm.fetchImages(paths))
	}
	want := ""
	if nm.prefs.Behavior.TerminalTitle {
		want = nm.windowTitle()
	}
	if want != nm.title {
		nm.title = want
		cmd = tea.Batch(cmd, tea.SetWindowTitle(want))
	}
	return nm, cmd
}

// windowTitle is "workspace · tab — project", or "paseo-tui" with nothing selected.
func (m *Model) windowTitle() string {
	v := m.wsViews[m.selWS]
	if v == nil {
		return "paseo-tui"
	}
	t := titleSafe(v.ws.DisplayName(), 40)
	if a := m.current(); a != nil {
		if l := titleSafe(agentLabel(*a), 30); l != "" && l != t {
			t += " · " + l
		}
	}
	return t + " — " + titleSafe(v.ws.ProjectName(), 30)
}

// titleSafe drops control characters, so a name can't end the title escape sequence and
// inject its own, and cuts it to max characters.
func titleSafe(s string, max int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			continue
		}
		if n == max {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case configTickMsg:
		m.checkConfigFile()
		m.checkThemeMode()
		return m, configTick()

	case themeCycledMsg:
		if msg.err != nil {
			m.setStatus("tinter cycle: "+firstLine(msg.err.Error()), true)
			return m, nil
		}
		m.checkThemeMode()
		return m, nil

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		if m.form != nil {
			m.form.SetSize(m.width, m.height)
		}
		if m.overlay == ovImage && m.preview != nil {
			return m, m.clearForPicture() // the picture was placed in the cells of the old size
		}
		return m, nil

	case spinner.TickMsg:
		var c tea.Cmd
		m.spin, c = m.spin.Update(msg)
		return m, c

	case bridgeBatchMsg:
		if msg.br != m.br {
			return m, nil
		}
		var cmds []tea.Cmd
		for _, b := range msg.msgs {
			cmds = append(cmds, m.handleBridge(b))
		}
		cmds = append(cmds, waitBridge(m.br))
		return m, tea.Batch(cmds...)

	case bridgeClosedMsg:
		if msg.br != m.br {
			return m, nil
		}
		m.br, m.connected = nil, false
		return m, tea.Tick(2*time.Second, func(time.Time) tea.Msg { return bridgeRestartMsg{} })

	case updateAvailableMsg:
		m.updateAvail, m.updateHint = msg.version, updateHint()
		return m, nil

	case bridgeRestartMsg:
		if m.br == nil {
			return m, m.startBridge()
		}
		return m, nil

	case actionDoneMsg:
		if msg.err != nil {
			m.setStatus(msg.what+" failed: "+msg.err.Error(), true)
		} else if msg.what != "" {
			m.setStatus(msg.what, false)
		}
		if msg.agentID != "" {
			return m, m.selectAgent(msg.agentID)
		}
		return m, nil

	case providersMsg:
		if msg.err == nil {
			m.providers = msg.provs
			if m.form != nil {
				m.form.SetProviders(msg.provs)
				// the provider may only be known now: fetch its models
				return m, m.loadModels(m.form.provider)
			}
		} else if m.form != nil {
			m.form.err = "providers: " + msg.err.Error()
		}
		return m, nil

	case historyMsg:
		if h := m.history; h != nil && msg.gen == h.gen {
			h.loading, h.err = false, ""
			if msg.err != nil {
				h.err = msg.err.Error()
			}
			h.entries = msg.entries
			h.sel = min(h.sel, max(0, len(h.entries)-1))
		}
		return m, nil

	case usageMsg:
		m.gotUsage(msg)
		return m, nil

	case historySearchMsg:
		if h := m.history; h != nil && msg.gen == h.gen {
			h.loading = true
			return m, m.loadHistory(msg.gen, strings.TrimSpace(h.search.Value()))
		}
		return m, nil

	case reviveDoneMsg:
		if msg.err != nil {
			m.setStatus("Restore failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.setStatus("Restored "+truncate(msg.name, 40), false)
		return m, m.selectAgent(msg.agentID)

	case commandsMsg:
		delete(m.cmdLoading, msg.agentID)
		if msg.err != nil {
			m.cmdErr[msg.agentID] = msg.err.Error()
		} else {
			m.commands[msg.agentID] = msg.cmds
			delete(m.cmdErr, msg.agentID)
		}
		var cmd tea.Cmd
		if m.slash != nil {
			cmd = m.refreshSlash()
		}
		return m, cmd

	case subagentListMsg:
		if msg.err == nil {
			list := map[string]*ProviderSub{}
			for i := range msg.subs {
				list[msg.subs[i].ID] = &msg.subs[i]
			}
			m.subs[msg.parentID] = list
		}
		m.layout()
		return m, nil

	case subTimelineMsg:
		if r := m.selSub; r == nil || *r != msg.ref {
			return m, nil
		}
		if msg.err != nil {
			m.setStatus("Subagent transcript: "+msg.err.Error(), true)
		}
		m.timeline = NewTimeline()
		m.render.Reset()
		for _, it := range msg.rows {
			m.timeline.Apply(it)
		}
		m.refreshViewport()
		return m, nil

	case newAgentDoneMsg:
		bg := false
		if f := m.form; f != nil {
			f.busy, bg = false, f.background
			if msg.err != nil {
				f.err = msg.err.Error()
				return m, nil
			}
		}
		if msg.err != nil {
			m.setStatus("Start agent failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.overlay, m.form = ovNone, nil
		if msg.agentID == "" {
			m.setStatus("Agent started", false)
			return m, nil
		}
		if bg { // ctrl+s: it runs without taking the keys from the open agent
			m.setStatus("Agent started in the background", false)
			return m, nil
		}
		if m.wsOfAgent(msg.agentID) != nil {
			return m, m.selectAgent(msg.agentID)
		}
		m.setStatus("Opening the new agent…", false)
		m.pendingID = msg.agentID // not listed yet: reconcile opens it when it is
		return m, nil

	case termCreatedMsg:
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
			return m, nil
		}
		return m, m.adopt(msg.term)

	case forkContextMsg:
		if f := m.form; f != nil && f.fork == msg.src {
			if msg.err != nil {
				f.fork.err = msg.err.Error()
			} else {
				f.fork.context, f.fork.items = msg.context, msg.items
				if f.err == "Still loading the chat history…" {
					f.err = ""
				}
			}
		}
		return m, nil

	case branchesMsg:
		if m.form != nil && msg.err == nil {
			m.form.branches[msg.root] = msg.branches
		}
		return m, nil

	case modelsMsg:
		if msg.err == nil {
			m.modelCache[msg.provider] = msg.models
			if m.form != nil {
				m.form.models[msg.provider] = msg.models
			}
		}
		if st := m.settings; st != nil && st.provider == msg.provider {
			st.loading, st.models = false, msg.models
			if msg.err != nil {
				st.err = "models: " + msg.err.Error()
			}
		}
		return m, nil

	case projectAddedMsg:
		if f := m.projForm; f != nil {
			f.busy = false
			if msg.err != nil {
				f.err = msg.err.Error()
				m.setStatus("Add project failed", true)
				return m, nil
			}
		}
		if msg.err != nil {
			m.setStatus("Add project failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.overlay, m.projForm = ovNone, nil
		name := orDefault(msg.project.ProjectDisplayName, path.Base(msg.project.ProjectRootPath))
		m.setStatus("Added project "+name, false)
		// like the desktop: continue straight into a new workspace in that project
		p := projOpt{id: msg.project.ProjectID, name: name, root: msg.project.ProjectRootPath,
			git: msg.project.ProjectKind == "git" || msg.project.ProjectKind == ""}
		if f := m.pendingNewForm; f != nil {
			m.pendingNewForm = nil
			f.projects = append(f.projects, p)
			f.projIdx, f.picking = len(f.projects)-1, false
			f.fixIso()
			m.form, m.overlay = f, ovNew
			return m, m.loadBranches(p.root)
		}
		mm, cmd := m.openNewFormMode(false, "")
		m = mm.(Model)
		m.form.projects = append(m.form.projects, p)
		m.form.projIdx = len(m.form.projects) - 1
		m.form.fixIso()
		return m, tea.Batch(cmd, m.loadBranches(p.root))

	case sessionDirsMsg:
		m.dirScanning, m.sessionDirs = false, msg.dirs
		if msg.err == nil {
			m.sessionDirsAt = time.Now()
		}
		if m.palette != nil && m.palette.sessions {
			m.palette.dirs = msg.dirs
			m.palette.scanning = m.dirScanning
			m.palette.filter()
		}
		if msg.err != nil {
			m.setStatus("Folders: "+msg.err.Error(), true)
		}
		return m, nil

	case imageBytesMsg:
		if msg.err != nil {
			m.images.refuse(msg.path)
			m.render.Reset() // the place held for it can go
			m.refreshViewport()
			return m, m.imagesNow()
		}
		m.images.add(msg.path, msg.data)
		m.render.Reset() // the entry was drawn without its picture
		m.refreshViewport()
		return m, m.imagesNow() // and one more read takes the slot this one left

	case clipboardImageMsg:
		if m.form != nil && !msg.none {
			m.form.pasting = false
		}
		switch {
		case msg.err != nil:
			m.setStatus("Paste image: "+msg.err.Error(), true)
		case msg.none:
			// no image on the clipboard: behave like a normal text paste
			var c tea.Cmd
			if m.overlay == ovNew && m.form != nil {
				_, _, _, c = m.form.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
			} else if m.focus == focusInput {
				m.input.SetHeight(composerMaxLines)
				m.input, c = m.input.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
				m.fitInput()
			}
			return m, c
		case m.overlay == ovNew && m.form != nil:
			m.form.attachments = append(m.form.attachments, msg.path)
		default:
			m.attach(msg.path)
		}
		return m, nil

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress {
			m.prefix = false // a click is a way out of an armed prefix too
		}
		if m.overlay == ovPane {
			m.paneMouse(msg)
			return m, nil
		}
		if m.cm != nil { // copy mode owns the mouse over its snapshot
			return m.copyModeMouse(msg)
		}
		if m.overlay == ovNone && m.selTerm != "" {
			if t := m.terms[m.selTerm]; t != nil {
				ox, oy := m.termOrigin()
				x, y := msg.X-ox, msg.Y-oy
				if x >= 0 && x < m.mainW() && y >= 0 {
					m.termMouse(t, ox, oy, msg)
					return m, nil
				}
			}
		}
		if m.overlay == ovImage { // the preview is the whole screen, and its picture is its own
			if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft &&
				!m.previewRect().holds(msg.X, msg.Y) {
				return m, m.closePreview()
			}
			return m, nil
		}
		if m.overlay == ovHelp && tea.MouseEvent(msg).IsWheel() {
			m.helpScroll += map[bool]int{true: -3, false: 3}[msg.Button == tea.MouseButtonWheelUp]
			m.helpScroll = min(max(0, m.helpScroll), m.helpMaxScroll())
			return m, nil
		}
		// a click dismisses floating panels (help, command center, subagent list)
		if (m.overlay == ovHelp || m.overlay == ovPalette || m.overlay == ovSubs || m.overlay == ovSettings || m.overlay == ovMenu) &&
			msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			m.overlay, m.palette, m.subList, m.settings, m.menu = ovNone, nil, nil, nil, nil
			return m, nil
		}
		if m.overlay == ovNone {
			if m.dragDivider(msg) {
				return m, nil
			}
			if handled, c := m.clickSidebar(msg); handled {
				return m, c
			}
			if m.detailsW() > 0 && msg.X >= m.sidebarW()+m.mainW() {
				switch msg.Button {
				case tea.MouseButtonWheelUp:
					m.scrollDetails(-3)
				case tea.MouseButtonWheelDown:
					m.scrollDetails(3)
				}
				return m, nil // clicks in the panel don't fall through to the transcript
			}
			if handled, c := m.clickTab(msg); handled {
				return m, c
			}
			if handled, c := m.clickMain(msg); handled {
				return m, c
			}
			if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
				if path, ok := m.imageAt(msg.X, msg.Y); ok {
					return m, m.openPreviewAt(path) // a thumbnail is a button, not text
				}
			}
			if handled, c := m.handleMouse(msg); handled {
				return m, c
			}
			if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
				return m.wheel(msg.Button == tea.MouseButtonWheelUp)
			}
			return m, nil
		}
		return m, nil

	case openNewMsg:
		return m.openNewForm()

	case promptEditedMsg:
		return m.withEditedPrompt(msg)

	case copiedMsg:
		if msg.err != nil {
			m.setStatus("Copy failed: "+msg.err.Error(), true)
		} else {
			m.setStatus(fmt.Sprintf("Copied %d characters", msg.n), false)
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// keyPrefix arms the next key for a binding, like tmux: in the normal view a key
// does nothing on its own, so typing is never mistaken for a command. Whatever
// holds the keyboard outright takes plain keys instead.
const keyPrefix = "ctrl+a"

func (m Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.cm != nil { // copy mode owns every plain key; the prefix still reaches the bindings
		return m.copyModeKey(k)
	}
	if m.overlay == ovPane {
		// a pane's program gets every key but the prefix, so ctrl+a x can close it
		switch key := k.String(); {
		case m.prefix:
			m.prefix = false
			switch key {
			case "esc":
				m.paneKey(k) // a pane's program gets its esc back
			case "ctrl+c":
				return m, nil
			case keyPrefix:
				return m.literalPrefix(k)
			}
			return m.handleActionKey(k)
		case key == keyPrefix:
			m.prefix = true
			return m, nil
		}
		m.paneKey(k)
		return m, nil
	}
	if m.overlay != ovNone { // a dialog owns its keys
		m.prefix = false // and nothing inherits an armed prefix
		return m.handleAction(k)
	}
	switch key := k.String(); {
	case m.prefix:
		m.prefix = false
		switch key {
		case "esc": // the way out of a shell, which has no esc of its own to give
			return m.toSidebar()
		case "ctrl+c":
			return m, nil
		case keyPrefix: // twice: whatever has the keyboard gets a literal one
			return m.literalPrefix(k)
		}
		return m.handleActionKey(k)
	case key == keyPrefix:
		m.prefix = true
		return m, nil
	}
	if m.focus == focusInput { // the message box types
		return m.handleAction(k)
	}
	if t := m.terms[m.selTerm]; m.selTerm != "" && t != nil {
		// every plain key is the program's, esc included: a shell uses it to end
		// a search or a completer, and vim to leave insert mode
		m.sendKey(t, k)
		return m, nil
	}
	// Moving around is not an action: the arrows and the vi keys reach the
	// transcript or the tree without the prefix. Everything else waits for it.
	switch k.String() {
	case "up", "down", "left", "right", "j", "k", "h", "l", "home", "end", "pgup", "pgdown":
		return m.handleAction(k)
	case "ctrl+c":
		return m.handleAction(k)
	case "esc":
		if m.sel.active {
			m.sel = selection{}
		}
	}
	return m, nil
}

// composerKey is the message box at the keyboard: typing, history, sending.
// A prefixed key never comes here, so ctrl+a never edits or sends a draft.
func (m Model) composerKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.slash != nil {
		if used, cmd := m.slashKey(k); used {
			return m, cmd
		}
	}
	if k.String() == "enter" && len(m.attachments) == 0 {
		if c := clientCommand(m.input.Value()); c != nil { // /clear, /exit: never sent to the agent
			return m, m.runClientCommand(*c)
		}
	}
	if k.Paste {
		if paths := imagePathsIn(string(k.Runes)); len(paths) > 0 {
			m.attach(paths...)
			return m, nil
		}
	}
	switch k.String() {
	case "ctrl+v":
		return m, readClipboardImage
	case "up":
		if m.input.Line() == 0 {
			var prompts []string
			for _, e := range m.timeline.Entries {
				if e.Kind == "user" {
					prompts = append(prompts, e.Text)
				}
			}
			if text, ok := m.hist.older(m.input.Value(), prompts); ok {
				m.input.SetHeight(composerMaxLines)
				m.input.SetValue(text)
				m.fitInput()
				m.input.CursorStart()
				for m.input.Line() > 0 {
					m.input.CursorUp()
				}
			}
			return m, nil
		}
	case "down":
		if m.input.Line() >= m.input.LineCount()-1 {
			if text, ok := m.hist.newer(); ok {
				m.input.SetHeight(composerMaxLines)
				m.input.SetValue(text)
				m.fitInput()
			}
			return m, nil
		}
	case "backspace":
		if m.input.Value() == "" && len(m.attachments) > 0 {
			m.attachments = m.attachments[:len(m.attachments)-1]
			m.layout()
			return m, nil
		}
	case "tab":
		return m, m.cycleTab(1)
	case "shift+tab":
		return m, m.cycleTab(-1)
	case "esc":
		m.focus, m.slash = focusList, nil
		m.input.Blur()
		m.hist.reset()
		return m, nil
	case "enter":
		text := strings.TrimSpace(m.input.Value())
		a := m.current()
		if (text == "" && len(m.attachments) == 0) || a == nil {
			return m, nil
		}
		fields := map[string]any{"agentId": a.ID, "text": text}
		if len(m.attachments) > 0 {
			fields["images"] = m.attachments
			m.attachments = nil
			m.layout()
		}
		m.hist.add(text)
		if m.drafts != nil {
			delete(m.drafts, m.currentKey())
		}
		m.input.Reset()
		m.fitInput()
		m.follow = true
		m.setStatus("Sending…", false)
		return m, m.call("Sent", "send", fields)
	case "pgup", "pgdown", "ctrl+u", "ctrl+d":
		return m.scroll(k.String())
	case "ctrl+p":
		return m.openPalette()
	}
	var c tea.Cmd
	if !m.input.Focused() { // typing must never fall into a box that is not listening
		m.input.Focus()
	}
	m.input.SetHeight(composerMaxLines) // edit at full height so the box never scrolls when it fits
	m.input, c = m.input.Update(k)
	m.fitInput()
	cmd := m.refreshSlash()
	return m, tea.Batch(c, cmd)
}

// literalPrefix is what a second ctrl+a does: the key readline and vim expect,
// handed to whatever has the keyboard.
func (m Model) literalPrefix(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.overlay == ovPane {
		m.paneKey(k)
		return m, nil
	}
	if t := m.terms[m.selTerm]; t != nil {
		m.sendKey(t, k)
		return m, nil
	}
	if m.focus == focusInput {
		m.input.CursorStart() // readline's beginning of line
	}
	return m, nil
}

func (m Model) handleAction(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.dispatch(k, true)
}

// handleActionKey runs a key as a binding: the message box never sees it.
func (m Model) handleActionKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.dispatch(k, false)
}

func (m Model) dispatch(k tea.KeyMsg, text bool) (tea.Model, tea.Cmd) {
	if k.String() == "ctrl+c" {
		if m.overlay == ovConfirm && m.conf.quit { // a second ctrl+c confirms
			m.shutdown()
			return m, tea.Quit
		}
		// the draft is the cheapest thing ctrl+c can take, and taking it comes before
		// asking about the session: a half-written message is never one keystroke from
		// quitting, which is how the other agents behave
		if m.overlay == ovNone && m.clearDraft() {
			return m, nil
		}
		return m.quit("ctrl+c")
	}

	switch m.overlay {
	case ovHelp:
		m.helpKey(k)
		return m, nil
	case ovConfirm:
		c := m.conf
		key := k.String()
		if key == c.again { // the key that asked confirms (q q, s s)
			key = "y"
		}
		switch key {
		case "y", "Y", "enter":
			m.overlay, m.conf = ovNone, nil
			if c.yes != nil {
				return m, c.yes()
			}
		case "n", "N":
			m.overlay, m.conf = ovNone, nil
			if c.no != nil {
				return m, c.no()
			}
		case "esc", "q":
			m.overlay, m.conf = ovNone, nil
		}
		return m, nil
	case ovSettings:
		return m, m.settingsKey(k)
	case ovMenu:
		return m, m.menuKey(k)
	case ovProject:
		return m, m.projectFormKey(k)
	case ovRename:
		return m, m.renameKey(k)
	case ovQuestion:
		return m, m.questionKey(k)
	case ovHistory:
		return m, m.historyKey(k)
	case ovUsage:
		return m, m.usageKey(k)
	case ovPrefs:
		return m, m.prefsKey(k)
	case ovImage:
		return m, m.previewKey(k)
	case ovSubs:
		done, pick := m.subList.Update(k)
		if done {
			m.overlay, m.subList = ovNone, nil
			if pick != nil {
				return m, m.openSubTab(*pick)
			}
		}
		return m, nil
	case ovPalette:
		done, pick, c := m.palette.Update(k)
		if done {
			m.overlay = ovNone
			m.palette = nil
			if pick != nil {
				if pick.action != "" {
					// actions are the same as their keyboard shortcut
					return m.handleAction(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(pick.action)})
				}
				if pick.dir != "" {
					return m.startSessionIn(pick.dir)
				}
				if v := m.wsViews[pick.wsID]; v != nil {
					m.revealWorkspace(v)
					return m, m.selectWorkspace(pick.wsID, pick.agentID)
				}
			}
		}
		return m, c
	case ovNew:
		f := m.form
		prevRoot, prevProv := "", f.provider
		if p := f.project(); p != nil {
			prevRoot = p.root
		}
		done, submit, action, c := f.Update(k)
		if action == "add-project" {
			m.overlay = ovNone
			mm, cmd := m.openProjectForm()
			mm2 := mm.(Model)
			mm2.pendingNewForm = f // come back to this form once the project exists
			return mm2, cmd
		}
		m.rememberNewChoices(f)
		var loads []tea.Cmd
		if p := f.project(); p != nil && p.root != prevRoot {
			loads = append(loads, m.loadBranches(p.root))
		}
		if f.provider != prevProv {
			loads = append(loads, m.loadModels(f.provider))
		}
		if done && !submit {
			m.overlay, m.form = ovNone, nil
			return m, nil
		}
		if submit {
			return m, m.submitNewForm()
		}
		return m, tea.Batch(append(loads, c)...)
	}

	// ctrl+n / ctrl+w open a new agent tab / close a subagent tab, from anywhere in
	// the main view (they need the prefix like every other action there);
	// alt+↑/↓ (alt+k/j) scroll the details panel
	switch ks := k.String(); ks {
	case "ctrl+o":
		return m.swapFocus()
	case "alt+up", "alt+k":
		if m.detailsW() > 0 {
			m.scrollDetails(-3)
			return m, nil
		}
	case "alt+down", "alt+j":
		if m.detailsW() > 0 {
			m.scrollDetails(3)
			return m, nil
		}
	case "ctrl+n":
		return m.openNewForm()
	case "ctrl+w":
		if it, ok := m.currentTab(); ok {
			return m, m.closeTab(it)
		}
	}
	// alt+1..9 jump to a session, prefix+1..9 to a tab: the outer keys are for
	// whole sessions, the prefixed ones for what is inside one
	if ks := k.String(); len(ks) == 5 && strings.HasPrefix(ks, "alt+") && ks[4] >= '1' && ks[4] <= '9' {
		if order := m.treeOrder(); int(ks[4]-'1') < len(order) {
			v := order[ks[4]-'1']
			m.revealWorkspace(v)
			return m, m.selectWorkspace(v.ws.ID, "")
		}
		return m, nil
	}

	// ctrl+g hands the prompt to $EDITOR from either the content or the box, so a
	// long message is written where it is comfortable
	if k.String() == "ctrl+g" {
		return m.editPrompt()
	}

	if text && m.focus == focusInput {
		return m.composerKey(k)
	}

	// 1..9 reach the tabs from the prefix or from the list. A message box keeps its
	// digits, since a number is a number.
	if ks := k.String(); len(ks) == 1 && ks[0] >= '1' && ks[0] <= '9' {
		if tabs := m.tabs(); int(ks[0]-'1') < len(tabs) {
			return m, m.selectItem(tabs[ks[0]-'1'])
		}
		return m, nil
	}

	a := m.current()
	switch k.String() {
	case "q":
		return m.quit("q")
	case "?":
		m.overlay, m.helpScroll = ovHelp, 0
	case "p", "ctrl+p", ":":
		return m.openPalette()
	case "/":
		// write a slash command to the agent; without one, the command center
		if a == nil || m.selSub != nil {
			return m.openPalette()
		}
		v := m.input.Value()
		if v != "" && !strings.HasSuffix(v, " ") && !strings.HasSuffix(v, "\n") {
			v += " "
		}
		m.input.SetHeight(composerMaxLines)
		m.input.SetValue(v + "/")
		m.fitInput()
		m.focus = focusInput
		cmd := tea.Batch(m.input.Focus(), m.refreshSlash())
		return m, cmd
	case "j", "down":
		if m.onContent() { // no tree to walk: the arrows move the content
			return m.scroll("J")
		}
		return m, m.step(1)
	case "k", "up":
		if m.onContent() {
			return m.scroll("K")
		}
		return m, m.step(-1)
	case "home":
		if m.onContent() {
			return m.scroll("g")
		}
		return m, m.moveCursor(0)
	case "end":
		if m.onContent() {
			return m.scroll("G")
		}
		return m, m.moveCursor(len(m.rows) - 1)
	case "tab":
		return m, m.cycleTab(1)
	case "shift+tab":
		return m, m.cycleTab(-1)
	case "[":
		return m.openCopyMode()
	case "}":
		return m, m.stepTree(1)
	case "{":
		return m, m.stepTree(-1)
	case "h", "left":
		if m.onContent() { // there is no tree on screen to fold
			return m, nil
		}
		if r := m.cursorRow(); r != nil {
			key := r.key
			if r.kind == rowWorkspace {
				key = m.projectKeyOf(r.ws)
			}
			if r.kind == rowWorkspace || r.kind == rowProject {
				m.setCollapsed(key, true)
				for i, rr := range m.rows {
					if rr.kind == rowProject && rr.key == key {
						m.cursor = i
					}
				}
			}
		}
	case "right": // l is lazygit, so unfolding is the arrow
		if m.onContent() {
			return m, nil
		}
		if r := m.cursorRow(); r != nil && r.kind == rowProject {
			if m.state.Collapsed[r.key] {
				m.setCollapsed(r.key, false)
			} else {
				return m, m.step(1)
			}
		}
	case " ":
		if r := m.cursorRow(); r != nil && r.kind == rowProject {
			m.setCollapsed(r.key, !m.state.Collapsed[r.key])
		}
	case "z":
		// collapse every group except the one holding the open workspace
		keep := ""
		if v := m.wsViews[m.selWS]; v != nil {
			keep = m.projectKeyOf(v)
		}
		anyOpen := false
		for _, r := range m.rows {
			if r.kind == rowProject && r.key != keep && !m.state.Collapsed[r.key] {
				anyOpen = true
			}
		}
		for _, r := range m.rows {
			if r.kind == rowProject && r.key != keep {
				if anyOpen {
					m.state.Collapsed[r.key] = true
				}
			}
		}
		if !anyOpen {
			for k := range m.state.Collapsed {
				delete(m.state.Collapsed, k)
			}
		}
		m.setCollapsed(keep, false)
		if v := m.wsViews[m.selWS]; v != nil {
			m.revealWorkspace(v)
		}
	case "o":
		m.state.GroupByStatus = !m.state.GroupByStatus
		m.state.GroupSet = true
		saveState(m.hostKey, m.state)
		m.rebuildRows()
		if v := m.wsViews[m.selWS]; v != nil {
			m.revealWorkspace(v)
		}
	case "E":
		m.state.ShowEmpty = !m.state.ShowEmpty
		saveState(m.hostKey, m.state)
		m.rebuildRows()
		m.setStatus(map[bool]string{true: "Showing projects with nothing under them", false: "Hiding projects with nothing under them"}[m.state.ShowEmpty], false)
		if v := m.wsViews[m.selWS]; v != nil {
			m.revealWorkspace(v)
		}
	case "<", ">", ",", ".":
		if !m.resizeKey(k.String()) {
			m.setStatus("Nothing to resize here", true)
		}
	case "d":
		m.state.ShowDetails = !m.state.ShowDetails
		saveState(m.hostKey, m.state)
		m.layout()
		if m.state.ShowDetails && m.detailsW() == 0 {
			m.setStatus("Window too narrow for the details panel", true)
		}
	case "b", "ctrl+b":
		m.state.HideSidebar = !m.state.HideSidebar
		m.state.SidebarSet, m.state.SidebarDefault = true, true // an explicit choice survives the next start
		saveState(m.hostKey, m.state)
		m.layout()
		m.focusCurrent() // with the tree away the tab takes the keys back
	case "enter", "i":
		if r := m.cursorRow(); k.String() == "enter" && r != nil && r.kind == rowProject && !m.state.HideSidebar {
			m.setCollapsed(r.key, !m.state.Collapsed[r.key])
			return m, nil
		}
		if a != nil && k.String() == "enter" && len(m.perms[a.ID]) > 0 { // enter answers what the agent waits on; i always writes
			return m.openPending(a)
		}
		if m.selSub != nil {
			m.setStatus("Subagent transcripts are read-only — message the parent agent's tab", true)
			return m, nil
		}
		if a != nil {
			m.focus = focusInput
			return m, m.input.Focus()
		}
	case "pgup", "pgdown", "ctrl+u", "ctrl+d", "g", "G", "J", "K":
		return m.scroll(k.String())
	case "n":
		return m.openNewForm()
	case "N":
		return m.openNewFormMode(false, "")
	case "m":
		return m.openSettings()
	case "f":
		return m.openFork(false)
	case "r":
		return m.openRename()
	case "H":
		return m.openHistory()
	case "U":
		return m.openUsage()
	case "I":
		return m.openPreview()
	case "c":
		return m.openPrefs()
	case "e":
		return m.openPane(paneEditor)
	case "F":
		return m.openPane(paneFiles)
	case "l":
		return m.openPane(paneGit)
	case "L":
		return m.openPane(paneDotGit)
	case "T":
		return m, m.newTermTab()
	case "u":
		if m.selectedID != "" {
			parent := m.selectedID
			name := parent
			if a := m.current(); a != nil {
				name = agentLabel(*a)
			}
			m.subList = &SubList{parent: truncate(name, 50), entries: m.subagentsOf(parent), width: m.width, height: m.height}
			m.overlay = ovSubs
			return m, m.fetchSubagents(parent)
		}
	case "w", "ctrl+w":
		if it, ok := m.currentTab(); ok {
			return m, m.closeTab(it)
		}
	case "s":
		return m.openSessionPalette()
	case "X":
		if a != nil && m.selSub == nil {
			if a.Status != "running" {
				m.setStatus(agentLabel(*a)+" isn't running", true)
				return m, nil
			}
			id := a.ID
			return m.ask(confirmation{text: fmt.Sprintf("Stop %q?", agentLabel(*a)), again: "X", hint: "y stop · n cancel", yes: func() tea.Cmd {
				return m.call("Stopped", "cancel", map[string]any{"agentId": id})
			}})
		}
	case "a":
		return m.openArchiveMenu()
	case "delete":
		if a != nil && m.selSub == nil {
			return m.ask(deleteAgent(m, *a))
		}
	case "x":
		if a != nil && len(m.perms[a.ID]) > 0 {
			if p, qs, ok := m.pendingQuestion(a.ID); ok {
				return m, m.dismissQuestion(a.ID, p, qs)
			}
			return m, m.permit(a.ID, m.perms[a.ID][0], false)
		}
		// nothing is waiting on an answer, so x closes what is on screen, the
		// way tmux's prefix x kills the pane it is in
		if m.overlay == ovPane {
			if p := m.panes[m.paneShown]; p != nil {
				return m, m.closeTerm(p.info.ID)
			}
			m.overlay = ovNone
			return m, nil
		}
		if it, ok := m.currentTab(); ok {
			if m.selTerm != "" || m.selSub != nil {
				return m, m.closeTab(it)
			}
			return m.ask(closeSession(m, *a))
		}
	case "A":
		m.showAll = !m.showAll
		m.setStatus(map[bool]string{true: "Showing archived agents", false: "Hiding archived agents"}[m.showAll], false)
		return m, m.call("", "archived", map[string]any{"value": m.showAll})
	case "t":
		m.render.ShowThk = !m.render.ShowThk
		m.refreshViewport()
	case "v":
		m.render.Verbose = !m.render.Verbose
		m.refreshViewport()
	case "ctrl+t":
		return m.toggleTheme()
	case "ctrl+r":
		if m.br != nil && (!m.connected || m.connState != "connected") {
			return m, m.call("Reconnected", "reconnect", nil)
		}
		return m, m.watch()
	case "S":
		if m.down && m.local {
			m.setStatus("Starting daemon…", false)
			return m, m.call("Daemon started", "startDaemon", nil)
		}
	}
	return m, nil
}

// wheel scrolls the live transcript by the settings' lines per notch, speeding up
// (one line per step, up to the settings' fastest) while the wheel keeps
// spinning; a trackpad sends a wheel event every few milliseconds. Upward is copy
// mode, which owns the wheel once it is open.
func (m Model) wheel(up bool) (tea.Model, tea.Cmd) {
	if time.Since(m.lastWheel) < 60*time.Millisecond {
		m.wheelSpeed = min(m.wheelSpeed+1, m.prefs.Transcript.WheelMax)
	} else {
		m.wheelSpeed = m.prefs.Transcript.WheelLines
	}
	m.lastWheel = time.Now()
	n := max(1, m.wheelSpeed)
	if !up { // the live view is at its end already: there is nothing below it
		m.vp.LineDown(n)
		m.follow = m.vp.AtBottom()
		return m, nil
	}
	return m.scrolled(true, func(cm *copyMode) { cm.scrollBy(-n) })
}

// scroll is the transcript's keys. They move the snapshot, not the live viewport:
// the first one up freezes what is on screen, and the last one down goes back to
// the live tail.
func (m Model) scroll(key string) (tea.Model, tea.Cmd) {
	n := m.prefs.Transcript.KeyLines
	switch key {
	case "pgup":
		return m.scrolled(true, func(cm *copyMode) { cm.scrollBy(-cm.h + 1) })
	case "pgdown":
		return m.scrolled(false, func(cm *copyMode) { cm.scrollBy(cm.h - 1) })
	case "ctrl+u":
		return m.scrolled(true, func(cm *copyMode) { cm.scrollBy(-cm.h / 2) })
	case "ctrl+d":
		return m.scrolled(false, func(cm *copyMode) { cm.scrollBy(cm.h / 2) })
	case "K":
		return m.scrolled(true, func(cm *copyMode) { cm.scrollBy(-n) })
	case "J":
		return m.scrolled(false, func(cm *copyMode) { cm.scrollBy(n) })
	case "g":
		return m.scrolled(true, func(cm *copyMode) { cm.gotoLine(0) })
	case "G":
		if m.cm == nil { // already live: the end is where the viewport is
			m.follow = true
			m.vp.GotoBottom()
			return m, nil
		}
		m.cm.gotoLine(len(m.cm.lines) - 1)
	}
	return m, nil
}

// scrolled runs one gesture on the transcript. Scrolling up is copy mode: a
// transcript read back is a frozen one, so there is one state here, not a scroll
// offset beside a copy mode. Scrolling down when the snapshot has nothing left
// below drops it and puts the live tail back.
func (m Model) scrolled(up bool, move func(*copyMode)) (tea.Model, tea.Cmd) {
	switch {
	case m.cm == nil && !up:
		return m, nil // the live view is already at its end
	case m.cm == nil:
		if !m.freezable() {
			return m, nil
		}
		opened, _ := m.openCopyMode()
		m = opened.(Model)
		if m.cm == nil {
			return m, nil
		}
	case !up && m.cm.cur.line >= len(m.cm.lines)-1:
		return m.closeCopyMode(), nil
	}
	move(m.cm)
	return m, nil
}

// freezable says the transcript on screen has something above it to read back to:
// an agent's transcript, with no dialog over it and more lines than fit.
func (m Model) freezable() bool {
	if m.overlay != ovNone || m.selTerm != "" || m.current() == nil {
		return false
	}
	return len(m.vpLines) > m.vp.Height
}

// confirmation is a yes/no question in a dialog (ovConfirm).
type confirmation struct {
	text  string
	yes   func() tea.Cmd
	no    func() tea.Cmd // n answers no (deny); without it n just cancels, like esc
	again string         // pressing the key that asked again confirms: q q, s s
	hint  string         // the keys, default "y confirm · n cancel"
	quit  bool           // the quit question: ctrl+c confirms too
}

func (m Model) confirm(text string, fn func() tea.Cmd) (tea.Model, tea.Cmd) {
	return m.ask(confirmation{text: text, yes: fn})
}

func (m Model) ask(c confirmation) (tea.Model, tea.Cmd) {
	m.overlay, m.conf = ovConfirm, &c
	return m, nil
}

// openPending opens what the agent waits on: its question, else a dialog for its first permission.
func (m Model) openPending(a *Agent) (tea.Model, tea.Cmd) {
	if p, qs, ok := m.pendingQuestion(a.ID); ok {
		return m.openQuestion(a.ID, p, qs)
	}
	perms := m.perms[a.ID]
	p := perms[0]
	text := sBold.Render("Allow "+p.Name+"?") + "\n\n" + permissionDetail(p)
	if len(perms) > 1 {
		text += "\n\n" + sMuted.Render(fmt.Sprintf("%d more after this one", len(perms)-1))
	}
	id := a.ID
	return m.ask(confirmation{text: text, hint: "y allow · n deny · esc later",
		yes: func() tea.Cmd { return m.permit(id, p, true) },
		no:  func() tea.Cmd { return m.permit(id, p, false) }})
}

func (m *Model) permit(agentID string, p PermissionReq, allow bool) tea.Cmd {
	verb := map[bool]string{true: "Allowed", false: "Denied"}[allow]
	return m.call(verb+" "+p.Name, "permit", map[string]any{"agentId": agentID, "requestId": p.ID, "allow": allow})
}

func deleteAgent(m Model, a Agent) confirmation {
	id, name := a.ID, agentLabel(a)
	return confirmation{
		text: fmt.Sprintf("Permanently delete %q?\n\nIts chat history is gone for good; archiving keeps it restorable.", name),
		yes:  func() tea.Cmd { return m.call("Deleted "+name, "delete", map[string]any{"agentId": id}) },
	}
}

// lastTabOfWorkspace reports whether the open workspace has a single tab left, so
// closing it would leave nothing behind.
func (m *Model) lastTabOfWorkspace() bool {
	return m.selWS != "" && len(m.tabsOf(m.selWS)) == 1
}

// closeSession is ctrl+a x on an agent tab: the agent is archived, and with it
// the workspace when it was the last thing in it, the way tmux's prefix x ends
// what it opened.
func closeSession(m Model, a Agent) confirmation {
	name, agentID := agentLabel(a), a.ID
	last := m.lastTabOfWorkspace()
	wsID, wsName := "", ""
	if last {
		if v := m.wsViews[m.selWS]; v != nil && !v.ws.synthetic {
			wsID, wsName = v.ws.ID, v.ws.DisplayName()
		}
	}
	q := fmt.Sprintf("Close %q?", truncate(name, 50))
	switch {
	case wsID != "":
		q += "\n\nIt is the last tab in " + truncate(wsName, 40) + ", so its workspace is archived too. Both are restorable."
		if v := m.wsViews[m.selWS]; v != nil && v.ws.IsWorktree() {
			q += "\n" + sRed.Render("Its worktree is removed from disk.")
		}
	case last:
		// nothing else in this workspace and nothing to archive with it
	default:
		q += "\n\nIts workspace stays. The agent is archived, so it can be restored later."
	}
	return confirmation{
		text: q,
		hint: "y close · n cancel",
		yes:  func() tea.Cmd { return m.archiveSession(agentID, wsID, name) },
	}
}

// archiveSession archives the agent, then the workspace it was the last tab in.
func (m *Model) archiveSession(agentID, wsID, name string) tea.Cmd {
	br := m.br
	return func() tea.Msg {
		if agentID != "" {
			if _, err := br.Call("archive", map[string]any{"agentId": agentID}, 30*time.Second); err != nil {
				return actionDoneMsg{what: "Close " + truncate(name, 30), err: err}
			}
		}
		if wsID != "" {
			if _, err := br.Call("archiveWorkspace", map[string]any{"workspaceId": wsID}, 60*time.Second); err != nil {
				return actionDoneMsg{what: "Archive workspace", err: err}
			}
		}
		return actionDoneMsg{what: "Closed " + truncate(name, 30), err: nil}
	}
}

// openSessionPalette switches workspace the way tmux switches session: only
// workspaces, no actions.
// sessionDirsMsg carries the folders a session can start in.
type sessionDirsMsg struct {
	dirs []paletteDir
	err  error
}

// resync asks the bridge to watch the open agent again after a reconnect, so the
// transcript keeps up where it left off.
func (m *Model) resync() tea.Cmd {
	if m.br == nil || m.selectedID == "" {
		return nil
	}
	return m.watch()
}

// scanSessionDirs lists the folders a session can start in, on the daemon's
// machine: a folder is only startable where the agent would run.
func (m *Model) scanSessionDirs() tea.Cmd {
	br := m.br
	if br == nil {
		return nil
	}
	m.dirScanning = true
	return func() tea.Msg {
		list := func(path string) ([]dirEntry, error) {
			data, err := br.Call("listDirs", map[string]any{"root": "~", "path": path}, 30*time.Second)
			if err != nil {
				return nil, err
			}
			var out struct {
				Entries []struct {
					Name       string `json:"name"`
					Path       string `json:"path"`
					ModifiedAt string `json:"modifiedAt"`
				} `json:"entries"`
			}
			if err := json.Unmarshal(data, &out); err != nil {
				return nil, err
			}
			entries := make([]dirEntry, 0, len(out.Entries))
			for _, e := range out.Entries {
				entries = append(entries, dirEntry{name: e.Name, path: e.Path, modifiedAt: e.ModifiedAt})
			}
			return entries, nil
		}
		dirs, err := daemonDirs(list, sessionDirLevels)
		return sessionDirsMsg{dirs: dirs, err: err}
	}
}

func (m Model) openSessionPalette() (tea.Model, tea.Cmd) {
	m.palette = NewSessionPalette(&m)
	m.palette.SetSize(m.width, m.height)
	m.overlay = ovPalette
	if m.focus == focusInput {
		m.focus = focusList
		m.input.Blur()
	}
	cmd := m.palette.Init()
	// the folders come from the daemon, so they are read again after a while and
	// never from this machine's disk
	if m.connected && !m.dirScanning && time.Since(m.sessionDirsAt) > 5*time.Minute {
		cmd = tea.Batch(cmd, m.scanSessionDirs())
	}
	return m, cmd
}

func (m Model) openPalette() (tea.Model, tea.Cmd) {
	m.palette = NewPalette(&m)
	m.palette.SetSize(m.width, m.height)
	m.overlay = ovPalette
	if m.focus == focusInput {
		m.focus = focusList
		m.input.Blur()
	}
	return m, m.palette.Init()
}

func (m Model) openNewForm() (tea.Model, tea.Cmd) { return m.openNewFormMode(true, "") }

// openNewFormMode opens the New workspace form. asTab starts on "This workspace"
// (a new tab, like the desktop's New tab); projectID preselects a project.
func (m Model) openNewFormMode(asTab bool, projectID string) (tea.Model, tea.Cmd) {
	f := &NewAgentForm{
		prompt:   newPrompt(),
		branches: map[string][]string{},
		models:   map[string][]ModelInfo{},
		focus:    -1,
	}
	for prov, list := range m.modelCache {
		f.models[prov] = list
	}
	for _, p := range m.projects {
		if p.root != "" && !strings.HasPrefix(p.id, "cwd:") {
			f.projects = append(f.projects, projOpt{id: p.id, name: p.name, root: p.root, git: p.git})
		}
	}
	// the open workspace and its project
	if v := m.wsViews[m.selWS]; v != nil && !v.ws.synthetic {
		f.wsID, f.wsName, f.wsDir, f.wsProject = v.ws.ID, v.ws.ProjectName()+" › "+v.ws.DisplayName(), v.ws.WorkspaceDirectory, v.ws.ProjectID
		if projectID == "" {
			projectID = v.ws.ProjectID
		}
	}
	for i, p := range f.projects {
		if p.id == projectID {
			f.projIdx = i
		}
	}
	// remembered choices, then the focused agent's provider
	// new workspaces default to a worktree, or whatever was chosen last
	f.preferIso = isoWorktree
	if m.state.NewIsolation == "local" {
		f.preferIso = isoLocal
	}
	f.iso = f.preferIso
	if asTab && f.canThis() {
		f.iso = isoThis
	}
	f.fixIso()
	f.provider, f.model, f.thinking = m.state.NewProvider, m.state.NewModel, m.state.NewThinking
	if d := m.prefs.NewAgents; d.Provider != "" { // the default from the settings wins over the last choice
		f.provider, f.model, f.thinking = d.Provider, d.Model, d.Thinking
	}
	if a := m.current(); a != nil && f.provider == "" {
		f.provider, f.model = a.Snap.Provider, currentModel(a)
	}
	if m.providers != nil {
		f.SetProviders(m.providers)
	}
	f.SetSize(m.width, m.height)
	m.form = f
	m.overlay = ovNew

	cmds := []tea.Cmd{f.Init(), m.loadModels(f.provider)}
	if p := f.project(); p != nil {
		cmds = append(cmds, m.loadBranches(p.root))
	}
	cmds = append(cmds, m.loadProviders())
	return m, tea.Batch(cmds...)
}

// loadProviders asks for the providers once; providersMsg keeps them.
func (m *Model) loadProviders() tea.Cmd {
	if m.providers != nil || m.br == nil {
		return nil
	}
	br := m.br
	return func() tea.Msg {
		data, err := br.Call("providers", nil, 30*time.Second)
		var p []Provider
		if err == nil {
			err = json.Unmarshal(data, &p)
		}
		return providersMsg{provs: p, err: err}
	}
}

// startSessionIn starts a session in a folder the picker offered: the daemon adds
// it as a project, then the New workspace form opens on it, a prompt away from a
// running agent. A folder it already knows skips the round trip.
func (m Model) startSessionIn(dir string) (tea.Model, tea.Cmd) {
	mm, cmd := m.openNewFormMode(false, "")
	m = mm.(Model)
	if f := m.form; f != nil {
		// a folder you picked is the session's directory; a worktree would be a
		// different place than the one you chose
		f.preferIso, f.iso = isoLocal, isoLocal
		f.fixIso()
	}
	m.pendingNewForm = m.form
	m.overlay, m.form = ovNone, nil
	for i, p := range m.pendingNewForm.projects {
		if p.root == dir { // already a project: no need to ask the daemon again
			f := m.pendingNewForm
			m.pendingNewForm, m.form, m.overlay = nil, f, ovNew
			f.projIdx, f.picking = i, false
			f.preferIso, f.iso = isoLocal, isoLocal
			f.fixIso()
			return m, tea.Batch(cmd, m.loadBranches(dir))
		}
	}
	m.setStatus("Adding "+shortHome(dir)+"…", false)
	return m, tea.Batch(cmd, m.addProjectCmd(dir))
}

// openFork opens the New agent form as a fork of the focused agent: a new tab in
// this workspace (or, via Where, a new workspace) that starts from its chat
// history. fresh (/clear) starts with the same setup but without the history.
func (m Model) openFork(fresh bool) (tea.Model, tea.Cmd) {
	a := m.current()
	if a == nil || m.selSub != nil {
		m.setStatus("Open an agent tab to fork it", true)
		return m, nil
	}
	if m.br == nil || !m.connected {
		m.setStatus("Not connected to the daemon", true)
		return m, nil
	}
	mm, cmd := m.openNewFormMode(true, "")
	m = mm.(Model)
	f := m.form
	src := &forkSource{
		agentID: a.ID, name: agentLabel(*a), provider: a.Snap.Provider, cwd: a.Cwd,
		modeID: deref(a.Snap.CurrentModeID), options: a.Snap.Options, fresh: fresh,
	}
	f.fork = src
	f.provider, f.model, f.thinking = a.Snap.Provider, currentModel(a), deref(a.Snap.ThinkingOptionID)
	f.prompt.Placeholder = "What should the fork do next?"
	if fresh {
		f.prompt.Placeholder = "What should the new agent do?"
		return m, tea.Batch(cmd, m.loadModels(f.provider))
	}
	br := m.br
	load := func() tea.Msg {
		data, err := br.Call("forkContext", map[string]any{"agentId": src.agentID}, 30*time.Second)
		var res struct {
			Attachment json.RawMessage `json:"attachment"`
			ItemCount  int             `json:"itemCount"`
		}
		if err == nil {
			err = json.Unmarshal(data, &res)
		}
		return forkContextMsg{src: src, context: res.Attachment, items: res.ItemCount, err: err}
	}
	return m, tea.Batch(cmd, m.loadModels(f.provider), load)
}

func (m *Model) loadModels(provider string) tea.Cmd {
	if provider == "" || m.br == nil {
		return nil
	}
	if _, ok := m.modelCache[provider]; ok {
		return nil
	}
	br := m.br
	return func() tea.Msg {
		data, err := br.Call("models", map[string]any{"provider": provider}, 30*time.Second)
		var res struct {
			Models []ModelInfo `json:"models"`
		}
		if err == nil {
			err = json.Unmarshal(data, &res)
		}
		return modelsMsg{provider: provider, models: res.Models, err: err}
	}
}

func (m *Model) loadBranches(root string) tea.Cmd {
	if root == "" || m.br == nil {
		return nil
	}
	if m.form != nil {
		if _, ok := m.form.branches[root]; ok {
			return nil
		}
	}
	br := m.br
	return func() tea.Msg {
		data, err := br.Call("branches", map[string]any{"cwd": root}, 20*time.Second)
		var b []string
		if err == nil {
			err = json.Unmarshal(data, &b)
		}
		return branchesMsg{root: root, branches: b, err: err}
	}
}

// rememberNewChoices saves the form's choices whenever they change, like the desktop.
// A fork's choices come from its source agent, so they aren't remembered.
func (m *Model) rememberNewChoices(f *NewAgentForm) {
	if f.fork != nil {
		return
	}
	iso := map[int]string{isoLocal: "local", isoWorktree: "worktree"}[f.preferIso]
	if iso == m.state.NewIsolation && f.provider == m.state.NewProvider &&
		f.model == m.state.NewModel && f.thinking == m.state.NewThinking {
		return
	}
	if iso != "" {
		m.state.NewIsolation = iso
	}
	if f.provider != "" {
		m.state.NewProvider, m.state.NewModel, m.state.NewThinking = f.provider, f.model, f.thinking
	}
	saveState(m.hostKey, m.state)
}

type newAgentDoneMsg struct {
	agentID, workspaceID string
	err                  error
}

func (m *Model) submitNewForm() tea.Cmd {
	f := m.form
	op, fields := f.Request()
	m.rememberNewChoices(f)
	f.busy, f.err = true, ""
	br := m.br
	if br == nil {
		f.busy, f.err = false, "not connected"
		return nil
	}
	return func() tea.Msg {
		data, err := br.Call(op, fields, 10*time.Minute)
		var res struct {
			WorkspaceID string `json:"workspaceId"`
			AgentID     string `json:"agentId"`
		}
		if err == nil {
			_ = json.Unmarshal(data, &res)
		}
		return newAgentDoneMsg{agentID: res.AgentID, workspaceID: res.WorkspaceID, err: err}
	}
}

// quit asks before exiting (unless the settings say not to); open panes are
// always asked about, since they close with it.
func (m Model) quit(key string) (tea.Model, tea.Cmd) {
	if !m.prefs.Behavior.ConfirmQuit && len(m.runningPanes()) == 0 {
		m.shutdown()
		return m, tea.Quit
	}
	q := "Quit paseo-tui?"
	if ps := m.runningPanes(); len(ps) > 0 {
		var names []string
		for _, p := range ps {
			names = append(names, p.info.Name+" ("+filepath.Base(p.dir)+")")
		}
		q = fmt.Sprintf("Quit paseo-tui? %s still running in the background and will close too.\n\nUnsaved changes there are lost.",
			strings.Join(names, ", ")+map[bool]string{true: " is", false: " are"}[len(names) == 1])
	}
	return m.ask(confirmation{text: q, again: key, quit: true, yes: func() tea.Cmd {
		m.shutdown()
		return tea.Quit
	}})
}

// clearDraft throws away what has been typed but not sent, and says what the next
// ctrl+c would do. It reports whether there was anything to clear.
func (m *Model) clearDraft() bool {
	if strings.TrimSpace(m.input.Value()) == "" {
		return false
	}
	m.input.Reset()
	m.fitInput()
	m.slash = nil // its query was the text that has just gone
	if m.drafts != nil {
		delete(m.drafts, m.currentKey())
	}
	m.setStatus("Draft cleared · ctrl+c again quits", false)
	return true
}

func (m *Model) shutdown() {
	if m.session != nil {
		m.session.close() // the last frame carries the deletions, and no new picture
	}
	if m.br != nil {
		m.br.Close()
	}
	for _, p := range m.runningPanes() {
		if m.br != nil {
			_, _ = m.br.Call("termKill", map[string]any{"termId": p.info.ID}, 3*time.Second)
		}
	}
}

// ---------- view helpers ----------

func agentLabel(a Agent) string {
	if a.Name != "" && a.Name != "-" {
		return a.Name
	}
	return a.ShortID
}

func (m Model) statusDot(a Agent) string {
	switch {
	case len(m.perms[a.ID]) > 0:
		return sRed.Bold(true).Render("!")
	case a.Status == "running":
		return m.spin.View()
	case a.Snap.RequiresAttention:
		return sBlue.Render("◆") // finished, not yet looked at
	case a.Status == "idle":
		return sGreen.Render("●")
	case a.Status == "initializing":
		return sYellow.Render("◌")
	case a.Status == "error":
		return sRed.Render("●")
	}
	return sMuted.Render("○")
}

func elapsed(t time.Time) string {
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	if d < time.Hour {
		return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

func humanTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.0fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

// turnStarted is when the agent's current turn began, if it is running.
func (m Model) turnStarted(a Agent) time.Time {
	if a.Status != "running" {
		return time.Time{}
	}
	if p := m.progress[a.ID]; p != nil && !p.started.IsZero() {
		return p.started
	}
	if t := a.Snap.ActiveTurn; t != nil && t.StartedAt != nil {
		return *t.StartedAt
	}
	return time.Time{}
}

// activityLine describes what the watched agent is doing right now.
func (m Model) activityLine(a Agent) string {
	what := "Working"
	for i := len(m.timeline.Entries) - 1; i >= 0; i-- {
		e := m.timeline.Entries[i]
		if e.Kind == "tool" && e.Tool.Status == "running" {
			what = "Running " + toolSummary(e.Tool)
			break
		}
		if e.Kind == "reasoning" {
			what = "Thinking"
			break
		}
		if e.Kind == "assistant" {
			what = "Writing"
			break
		}
		if e.Kind == "tool" || e.Kind == "user" {
			break
		}
	}
	s := m.spin.View() + " " + sYellow.Render(what)
	if t := m.turnStarted(a); !t.IsZero() {
		s += sMuted.Render(" · " + elapsed(t))
	}
	if p := m.progress[a.ID]; p != nil && p.usage != nil {
		s += sMuted.Render(fmt.Sprintf(" · ↑%s ↓%s", humanTokens(p.usage.InputTokens+p.usage.CachedInputTokens), humanTokens(p.usage.OutputTokens)))
	}
	return s
}

// permissionSummary says what a permission request is for: the command or
// file from its tool detail, falling back to its description.
func permissionSummary(p PermissionReq) string {
	var d ToolDetail
	if len(p.Detail) > 0 && json.Unmarshal(p.Detail, &d) == nil {
		switch {
		case d.Command != "":
			return homeRelative(firstLine(d.Command))
		case d.FilePath != "":
			return homeRelative(d.FilePath)
		case d.URL != "":
			return d.URL
		}
	}
	return orDefault(p.Description, p.Title)
}

// permissionDetail is the whole request for the review dialog: the full
// command (up to 12 lines), else the summary, with the description under it.
func permissionDetail(p PermissionReq) string {
	s := permissionSummary(p)
	var d ToolDetail
	if len(p.Detail) > 0 && json.Unmarshal(p.Detail, &d) == nil && d.Command != "" {
		lines := strings.Split(strings.TrimSpace(d.Command), "\n")
		if len(lines) > 12 {
			lines = append(lines[:12], sMuted.Render(fmt.Sprintf("… %d more lines", len(lines)-12)))
		}
		s = strings.Join(lines, "\n")
	}
	if p.Description != "" && p.Description != s {
		s += "\n\n" + sMuted.Render(p.Description)
	}
	return s
}

func toolSummary(t *ToolEntry) string {
	d := t.Detail
	switch d.Type {
	case "shell":
		return "Bash: " + homeRelative(firstLine(d.Command))
	case "read", "write", "edit":
		return strings.ToUpper(d.Type[:1]) + d.Type[1:] + " " + homeRelative(d.FilePath)
	case "search":
		return "Search: " + d.Query
	case "fetch":
		return "Fetch " + d.URL
	case "sub_agent":
		return "subagent: " + d.Description
	}
	return t.Name
}

// ---------- view ----------

func (m Model) View() string {
	if m.width == 0 {
		return ""
	}
	if m.overlay == ovImage && m.preview != nil {
		// the preview floats over the transcript as it stood when it opened, so its
		// frame has to be built from that snapshot rather than from the live one, and
		// the transcript's own pictures go out with the frame that replaces them
		view := m.previewView()
		if m.session == nil {
			return view
		}
		return m.session.frame(m.images, transcriptBlocks, view)
	}
	screen := m.transcriptScreen()

	switch m.overlay {
	case ovHelp:
		return m.centerOver(screen, m.helpBox())
	case ovConfirm:
		text := lipgloss.NewStyle().Width(min(64, m.width-16)).Render(m.conf.text)
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cRed).Padding(1, 3).
			Render(text + "\n\n" + sMuted.Render(orDefault(m.conf.hint, "y confirm · n cancel")))
		return m.centerOver(screen, box)
	case ovNew:
		return m.centerOver(screen, m.form.View(m))
	case ovPalette:
		return m.palette.Overlay(m, screen)
	case ovSubs:
		return m.centerOver(screen, m.subList.View(m))
	case ovSettings:
		return m.centerOver(screen, m.settingsView())
	case ovMenu:
		return m.centerOver(screen, m.menuView())
	case ovProject:
		return m.centerOver(screen, m.projectFormView())
	case ovRename:
		return m.centerOver(screen, m.renameView())
	case ovUsage:
		return m.centerOver(screen, m.usageView())
	case ovPane:
		return m.centerOver(screen, m.paneView())
	case ovQuestion:
		return m.centerOver(screen, m.questionView())
	case ovHistory:
		return m.centerOver(screen, m.historyView())
	case ovPrefs:
		return m.centerOver(screen, m.prefsView())
	}
	return m.session.frame(m.images, m.transcriptProtocol(), screen)
}

// transcriptScreen is the whole screen as text: tab bar, sidebar, transcript and the
// notices that float over them, before any picture of its own is placed. The preview
// keeps a copy of it to draw around its popup.
func (m Model) transcriptScreen() string {
	bodyH := m.bodyH()

	// the tab bar runs the whole width, above the sidebar and the content, and the
	// divider row under it is the sidebar's top edge: with no sidebar there is
	// nothing to close off, so the row goes
	head := m.viewHeadRow(m.width, bodyH)
	if m.showDivider() {
		head = lipgloss.JoinVertical(lipgloss.Left, head, m.viewRuleRow(m.width))
	}

	main := m.viewMain(bodyH)
	if m.detailsW() > 0 {
		sep := lipgloss.NewStyle().Foreground(m.dividerColor(dragDetails)).Render(strings.Repeat("│\n", bodyH-1) + "│")
		main = lipgloss.JoinHorizontal(lipgloss.Top, main, sep, m.viewDetails(bodyH))
	}
	body := main
	if !m.state.HideSidebar {
		side := m.viewSidebar(bodyH)
		sep := lipgloss.NewStyle().Foreground(m.dividerColor(dragSidebar)).Render(strings.Repeat("│\n", bodyH-1) + "│")
		body = lipgloss.JoinHorizontal(lipgloss.Top, side, sep, main)
	}
	screen := lipgloss.JoinVertical(lipgloss.Left, head, body)
	if note := m.footerNotice(); note != "" {
		// messages sit on the bottom row, over the message box's rule
		note = truncate(note+" ", max(10, m.mainW()-4))
		screen = floatOver(screen, note, m.sidebarW()+2, m.height-1)
	}
	return screen
}

// centerOver floats a panel in the middle of the screen, over the live UI.
func (m Model) centerOver(screen, box string) string {
	lines := strings.Split(box, "\n")
	bw := 0
	for _, l := range lines {
		bw = max(bw, lipgloss.Width(l))
	}
	return floatOver(screen, box, max(0, (m.width-bw)/2), max(0, (m.height-len(lines))/2))
}

// bodyH: the rows above the footer. The footer line goes away with the keyboard hints.
func (m Model) bodyH() int {
	// the tab bar and its divider, and the keys live under the message box in
	// both presentations; messages float on the last row
	return max(1, m.height-m.headLines())
}

// statusNotice is the last thing that happened, kept for a few seconds: what was
// copied, what a key refused to do, how a command went. It sits in the top right
// corner where tmux shows its display-message.
func (m Model) statusNotice() string {
	if m.status == "" || time.Since(m.statusT) >= 8*time.Second {
		return ""
	}
	st := sGreen
	if m.isErr {
		st = sRed
	}
	return truncate(st.Render(m.status), max(12, m.width/2))
}

// footerNotice: what must be seen even without the footer line: the connection
// state, the latest message (for 8 seconds), or an available update.
func (m Model) footerNotice() string {
	if m.prefix { // nothing else matters until the next key runs
		return sAccent.Render(" PREFIX") + sMuted.Render(" · the next key runs an action · esc cancels")
	}
	if m.prefix { // the next key goes to an action, which matters more than any notice
		return sAccent.Bold(true).Render(" "+keyPrefix) + sGreen.Bold(true).Render(" PREFIX")
	}
	switch {
	case m.down && (m.connState == "connecting" || m.connState == "disconnected"):
		return sYellow.Render(" ● reconnecting…") + sMuted.Render(" · "+m.hostKey+" · "+keyPrefix+" ctrl+r now")
	case m.down:
		return sRed.Render(" ● daemon unreachable") + sMuted.Render(" · "+m.hostKey+" · "+keyPrefix+" ctrl+r retry")
	case m.loaded && (!m.connected || (m.connState != "" && m.connState != "connected")):
		return sYellow.Render(" ● "+orDefault(m.connState, "connecting")+"…") + sMuted.Render(" · "+m.hostKey)
	}
	if !m.prefs.General.KeyboardHints && m.updateAvail != "" {
		return sBlue.Render(" ↑ "+m.updateAvail+" available") + sMuted.Render(" · "+m.updateHint)
	}
	return ""
}

func (m Model) viewMain(h int) string {
	w := m.mainW()
	v := m.wsViews[m.selWS]
	a := m.current()
	if v == nil {
		msg := sMuted.Render("Select a workspace (" + keyPrefix + " p to search), or " + keyPrefix + " n to start an agent.")
		if !m.loaded {
			msg = m.spin.View() + sMuted.Render(" connecting to "+m.hostKey+"…")
		} else if m.down {
			msg = sRed.Render("Cannot reach the Paseo daemon.") + "\n\n" + sMuted.Render(truncate(m.downMsg, w-8))
			if m.downCode == "DAEMON_NOT_RUNNING" && m.local {
				msg += "\n\n" + sBold.Render("Press "+keyPrefix+" S to start it.")
			} else {
				msg += "\n\n" + sMuted.Render("Press "+keyPrefix+" ctrl+r to retry.")
			}
		}
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, msg)
	}

	if m.selTerm != "" {
		if m.cm != nil { // copy mode on a shell: the frozen scrollback, not the live screen
			return m.cm.view(w, h)
		}
		if t := m.terms[m.selTerm]; t != nil {
			return m.termTabView(t, w, h)
		}
	}

	if a == nil {
		msg := sMuted.Render("No agents in this workspace yet.") + "\n\n" + sBold.Render("Press "+keyPrefix+" n to start one here.")
		return lipgloss.NewStyle().Width(w).Height(h).MaxHeight(h).Render(
			lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, msg))
	}

	if ref := m.selSub; ref != nil {
		return m.viewSubTab(*ref, a, w, h)
	}

	// agent meta line for the focused tab
	var meta []string
	switch a.Status {
	case "running":
		st := m.spin.View() + sYellow.Render(" running")
		if t := m.turnStarted(*a); !t.IsZero() {
			st += sYellow.Render(" " + elapsed(t))
		}
		meta = append(meta, st)
	case "error":
		meta = append(meta, sRed.Render("error"))
	default:
		meta = append(meta, sGreen.Render(a.Status))
	}
	info := []string{a.Provider}
	if mode := deref(a.Snap.CurrentModeID); mode != "" {
		info = append(info, "mode "+mode)
	}
	info = append(info, "thinking "+a.Thinking)
	if u := a.Snap.LastUsage; u != nil {
		if u.ContextWindowMaxTokens > 0 {
			info = append(info, fmt.Sprintf("ctx %d%%", u.ContextWindowUsed*100/u.ContextWindowMaxTokens))
		}
		if u.TotalCostUsd > 0 {
			info = append(info, fmt.Sprintf("$%.2f", u.TotalCostUsd))
		}
	}
	info = append(info, a.ShortID)
	_ = info // the full agent status lives in the details panel (d)

	vp := m.viewportView()
	if m.slash != nil && m.focus == focusInput {
		box := m.slashView(w)
		vp = floatOver(vp, box, 0, max(0, strings.Count(vp, "\n")+1-lipgloss.Height(box)))
	}
	parts := []string{vp}

	if len(m.perms[a.ID]) > 0 {
		parts = append(parts, m.permBox(*a, w))
	}

	parts = append(parts, m.composerBox(m.input.View(), w))
	if att := m.viewAttachments(w); att != "" {
		parts = append(parts, att)
	}
	// the detail line under the input: what the agent is doing, its model, and
	// what the keys there do
	parts = append(parts, m.composerStatus(*a, w))

	return lipgloss.NewStyle().Width(w).Height(h).MaxHeight(h).Render(strings.Join(parts, "\n"))
}

// topRight overlays the copy mode readout on the head's first row, at the right
// end where tmux shows it. The tab bar in the tmux presentation already carries
// it, so that one is left alone.
func (m Model) topRight(head string, w int) string {
	if m.cm == nil || m.tmux() || head == "" {
		return head
	}
	note := sMuted.Render(m.cm.indicator(max(8, w/3)))
	if lipgloss.Width(note) >= w {
		return head
	}
	lines := strings.Split(head, "\n")
	first := ansi.Truncate(lines[0], max(0, w-lipgloss.Width(note)-1), "")
	lines[0] = first + strings.Repeat(" ", max(1, w-lipgloss.Width(first)-lipgloss.Width(note))) + note
	return strings.Join(lines, "\n")
}

// composerStatus is the line under the message box: what the agent is doing and the
// plugins' bubbles on the left, the model, subagents and scroll position on the
// right. The split is the app's: its composer track sits under the input too.
func (m Model) composerStatus(a Agent, w int) string {
	left := ""
	if a.Status == "running" && m.strandedAsk(a) {
		left = " " + sYellow.Bold(true).Render("? The agent asked with a form Paseo can't show") +
			sMuted.Render(" · reply with a message to continue, e.g. ask it to put the question in text (paseo#10471)")
	} else if a.Status == "running" {
		left = " " + m.activityLine(a)
	} else if len(m.perms[a.ID]) > 0 {
		left = " " + sRed.Bold(true).Render("! waiting for permission")
	}
	if ps := m.pillsOf(a.ID); len(ps) > 0 {
		if left != "" {
			left += sMuted.Render("  ")
		}
		left += pillRow(ps)
	}
	// right side parts, with what gives way first when the window is narrow: the
	// model and the send hints are the last to go, since they say what Enter does
	type part struct {
		text string
		drop int // higher goes first
	}
	var parts []part
	if subs := m.subagentsOf(a.ID); len(subs) > 0 {
		parts = append(parts, part{m.subagentSummary(subs), 3})
	}
	// the model and the keys live under the message box in both presentations, so
	// nothing moves when the sidebar opens
	if b := m.modelBadge(); b != "" && m.prefs.Tabs.Model {
		parts = append(parts, part{b, 2})
	}
	if m.prefs.General.KeyboardHints {
		hint := "i write · enter message"
		if m.focus == focusInput {
			hint = "enter send · esc done"
		}
		parts = append(parts, part{sMuted.Render(hint), 0})
	}
	if !m.vp.AtBottom() {
		pos := fmt.Sprintf("↓ %d%%", int(m.vp.ScrollPercent()*100))
		if m.prefs.General.KeyboardHints {
			pos += "  " + keyPrefix + " G to follow"
		}
		parts = append(parts, part{sMuted.Render(pos), 1})
	}
	joined := func() string {
		texts := make([]string, len(parts))
		for i, p := range parts {
			texts[i] = p.text
		}
		return strings.Join(texts, sMuted.Render("   "))
	}
	for len(parts) > 1 {
		if lipgloss.Width(left)+lipgloss.Width(joined())+1 <= w {
			break
		}
		worst := 0 // drop the least useful part that is left
		for i, p := range parts {
			if p.drop > parts[worst].drop {
				worst = i
			}
		}
		parts = append(parts[:worst], parts[worst+1:]...)
	}
	r := joined()
	if r != "" {
		r += " "
	}
	left = truncate(left, max(0, w-lipgloss.Width(r)-2))
	row := left + strings.Repeat(" ", max(1, w-lipgloss.Width(left)-lipgloss.Width(r))) + r
	return ansi.Truncate(row, w, "")
}

// strandedAsk: an omp agent is waiting in its ask tool, but the daemon has no
// question for it. omp 19 asks with an HTML form, which Paseo's omp adapter drops
// (getpaseo/paseo#10471); a message ends the wait and reaches the agent as the answer.
func (m Model) strandedAsk(a Agent) bool {
	if a.Snap.Provider != "omp" || len(m.perms[a.ID]) > 0 || a.ID != m.selectedID || m.selSub != nil {
		return false
	}
	for i := len(m.timeline.Entries) - 1; i >= 0; i-- {
		if e := m.timeline.Entries[i]; e.Kind == "tool" {
			return e.Tool.Status == "running" && e.Tool.Name == "ask"
		}
	}
	return false
}

// subagentSummary is the compact form of the subagent track: active states, then the total.
func (m Model) subagentSummary(subs []subagentEntry) string {
	counts := map[bucket]int{}
	for _, e := range subs {
		counts[e.bucket()]++
	}
	var segs []string
	for _, b := range []bucket{bNeedsInput, bFailed, bRunning, bAttention} {
		if n := counts[b]; n > 0 {
			segs = append(segs, m.bucketIcon(b, "")+" "+fmt.Sprintf("%d %s", n, strings.ToLower(bucketTitle[b])))
		}
	}
	total := fmt.Sprintf("%d subagent%s", len(subs), map[bool]string{true: "", false: "s"}[len(subs) == 1])
	if len(segs) == 0 {
		return sAccent.Render("⧉ ") + sMuted.Render(total)
	}
	return sAccent.Render("⧉ ") + strings.Join(segs, sMuted.Render(" · ")) + sMuted.Render(" of "+fmt.Sprint(len(subs)))
}

// composerBox is the message input between two rules that run the whole width.
// There is no frame: the rules are the box, and focus shows in their colour and
// in the detail line under them.
func (m Model) composerBox(content string, w int) string {
	rule := strings.Repeat("─", w)
	if m.focus == focusInput {
		rule = sAccent.Render(rule)
	} else {
		rule = sMuted.Foreground(cBorder).Render(rule)
	}
	return rule + "\n" + content + "\n" + rule
}

// showDivider says whether the window has a divider row under the tab bar. It is
// the sidebar's top edge, so it exists only while the sidebar does.
func (m Model) showDivider() bool { return m.state != nil && !m.state.HideSidebar }

// headLines is the chrome over everything: the tab bar, and the divider under it
// when the sidebar is on screen.
func (m Model) headLines() int {
	if m.showDivider() {
		return 2
	}
	return 1
}

// viewHeadRow is that row, tabs on the left and where you are on the right, as
// tmux puts its window list and its status-right.
func (m Model) viewHeadRow(w, bodyH int) string {
	v := m.wsViews[m.selWS]
	if v == nil {
		return strings.Repeat(" ", w)
	}
	bar := m.viewTabs(v, w)
	if m.cm == nil {
		return bar
	}
	// while a search is typed, its prompt takes the left of the row, as tmux
	// shows its copy-mode prompt; the mode readout stays on the right
	if q, on := m.cm.prompt(); on {
		left := sBold.Render(" " + q + "▏")
		right := sMuted.Render(m.cm.indicator(max(8, w/4)))
		pad := max(1, w-lipgloss.Width(left)-lipgloss.Width(right))
		return ansi.Truncate(left+strings.Repeat(" ", pad)+right, w, "")
	}
	return bar
}

// viewRuleRow is the divider under the tab bar: the window's top edge, with each
// pane's label inline in the line the way tmux's pane borders carry theirs, and
// the pane without the keyboard dimmed so the split says where you are.
func (m Model) viewRuleRow(w int) string {
	cut := m.sideWidth() // the column the sidebar's line sits in
	if cut <= 0 || cut >= w {
		return m.ruleWithLabel("", w, false)
	}
	side := m.focus == focusList
	tee := lipgloss.NewStyle().Foreground(m.dividerColor(dragSidebar)).Render("┬")
	left := m.ruleWithLabel(m.sidebarLabel(), cut, side)
	right := m.ruleWithLabel(m.mainLabel(), w-cut-1, !side)
	return ansi.Truncate(left+tee+right, w, "")
}

// ruleWithLabel is a piece of that line, the label inline near its left. A dimmed
// label belongs to the pane that does not have the keyboard.
func (m Model) ruleWithLabel(label string, w int, active bool) string {
	rule := lipgloss.NewStyle().Foreground(m.dividerColor(dragSidebar))
	limit := w - 3 // a rule and a space before the label, a space after it
	if label == "" || limit < 6 {
		return rule.Render(strings.Repeat("─", w))
	}
	label = truncate(ansi.Strip(label), limit)
	st := sFaint
	if active {
		st = sBold
	}
	rest := max(0, w-lipgloss.Width(label)-3)
	return rule.Render("─") + " " + st.Render(label) + " " + rule.Render(strings.Repeat("─", rest))
}

// sidebarLabel is what the sidebar holds and how it is ordered.
func (m Model) sidebarLabel() string {
	if m.state != nil && m.state.GroupByStatus {
		return "workspaces · by status"
	}
	return "workspaces · by project"
}

// mainLabel is the name of what is open in the content pane.
func (m Model) mainLabel() string {
	it, ok := m.currentTab()
	if !ok {
		return ""
	}
	name, _, _ := m.tabParts(it, 40)
	name = ansi.Strip(name)
	name = strings.TrimPrefix(strings.TrimPrefix(name, "↳ "), ">_ ")
	return name
}

// headMeta is where you are and what state the workspace is in, most important
// first, so a narrow window can drop the tail instead of wrapping.
func (m Model) headMeta(v *wsView) []string {
	h := m.prefs.Header
	ws := v.ws
	parts := []string{sMuted.Render(ws.ProjectName()+" ›") + " " + sBold.Render(v.title())}
	if h.Branch {
		if b := ws.Branch(); b != "" && b != ws.DisplayName() {
			parts = append(parts, sMuted.Render("⎇ "+b))
		} else if ws.IsWorktree() {
			parts = append(parts, sMuted.Render("⎇ worktree"))
		}
	}
	if gh := ws.GithubRuntime; h.PullRequest && gh != nil && gh.PullRequest != nil {
		parts = append(parts, sBlue.Render(fmt.Sprintf("PR #%d", gh.PullRequest.Number)))
	}
	if d := ws.DiffStat; h.Diff && d != nil && (d.Additions > 0 || d.Deletions > 0) {
		parts = append(parts, sGreen.Render(fmt.Sprintf("+%d", d.Additions))+" "+sRed.Render(fmt.Sprintf("−%d", d.Deletions)))
	}
	if a := m.current(); a != nil && m.selSub == nil {
		switch a.Status {
		case "running":
			parts = append(parts, m.spin.View()+sYellow.Render(" running"))
		case "error":
			parts = append(parts, sRed.Render("error"))
		}
	}
	return parts
}

// viewSubTab shows a provider subagent's transcript, read-only.
func (m Model) viewSubTab(ref subRef, parent *Agent, w, h int) string {
	sub := m.subs[ref.ParentID][ref.SubID]
	b, status, kind := bDone, "", ""
	if sub != nil {
		b, status, kind = sub.bucket(), sub.Status, deref(sub.Title)
	}
	icon := m.bucketIcon(b, "")
	if b == bDone {
		icon = sGreen.Render("✓")
	}
	parentName := ref.ParentID
	if parent != nil {
		parentName = agentLabel(*parent)
	}
	meta := " " + icon + " " + status + sMuted.Render(" · subagent")
	if kind != "" {
		meta += sMuted.Render(" · " + kind)
	}
	meta += sMuted.Render(" · of " + parentName)
	note := sMuted.Render("Read-only subagent transcript · " + keyPrefix + " w or × closes this tab")
	note += strings.Repeat("\n", max(0, m.input.Height()-1))
	return lipgloss.NewStyle().Width(w).Height(h).MaxHeight(h).Render(
		strings.Join([]string{m.viewportView(), truncate(meta, w), m.composerBox(note, w)}, "\n"))
}

// tabSpan is where a tab sits on the tab bar, for mouse clicks.
type tabSpan struct {
	start, end int // screen columns within the main pane
	closeAt    int // column of the × (−1 when the tab can't be closed)
	item       tabItem
}

// viewTabs is the workspace's tab bar: one tab per agent, like the desktop app.
func (m Model) viewTabs(v *wsView, w int) string {
	line, _ := m.tabLayout(v, w)
	return line
}

// tabParts is what a tab is called and what state it is in, for either bar.
func (m Model) tabParts(it tabItem, maxLabel int) (name string, b bucket, closable bool) {
	switch {
	case it.sub != nil:
		closable = true
		name = it.sub.SubID
		if sub := m.subs[it.sub.ParentID][it.sub.SubID]; sub != nil {
			b, name = sub.bucket(), sub.label()
		}
		name = "↳ " + truncate(name, maxLabel)
	case it.termID != "":
		closable, b, name = true, bDone, ">_ "+truncate(m.termName(it.termID), maxLabel)
	case m.agentByID(it.agentID) != nil:
		a := m.agentByID(it.agentID)
		b, name = agentBucket(a.Snap), truncate(agentLabel(*a), maxLabel)
		if childOf(*a) != "" {
			closable = true
			name = "↳ " + name
		}
	}
	return name, b, closable
}

// statusLayout is tmux's status line: numbered tabs on the left, where you are
// on the right, one row, no frames.
func (m Model) statusLayout(v *wsView, w int) (string, []tabSpan) {
	items := m.tabsOf(v.ws.ID)
	cur := m.currentKey()
	maxLabel := max(3, min(28, w/max(1, len(items))-6))
	type tab struct {
		s     string
		w     int
		item  tabItem
		close int
	}
	var tabs []tab
	selIdx := 0
	for i, it := range items {
		name, b, _ := m.tabParts(it, maxLabel)
		icon := ""
		switch {
		case it.termID != "": // a shell has no state to report
		case b == bDone:
			icon = "✓"
		default:
			icon = ansi.Strip(m.bucketIcon(b, ""))
		}
		num := ""
		if i < 9 {
			num = fmt.Sprint(i+1) + ":"
		}
		label := num + name
		if icon != "" {
			label += " " + icon
		}
		st := lipgloss.NewStyle()
		if it.key() == cur {
			selIdx, st = i, sTabNow
		}
		tabs = append(tabs, tab{s: st.Render(label), w: lipgloss.Width(label), item: it, close: -1})
	}

	// the strip scrolls so the focused tab stays in view, and metadata takes
	// whatever room is left, shedding its least useful parts first
	budget := w
	start := 0
	for start < selIdx {
		width := 0
		for i := start; i <= selIdx && i < len(tabs); i++ {
			width += tabs[i].w
			if i > start {
				width += 2
			}
		}
		if width <= budget {
			break
		}
		start++
	}
	line, col, spans := " ", 1, []tabSpan{} // one cell in, as tmux pads its list
	if start > 0 {
		line, col = " "+sMuted.Render("‹ "), 3
	}
	for i := start; i < len(tabs); i++ {
		add := tabs[i].w
		if i > start {
			add += 2
		}
		if col+add > budget {
			if col+2 <= budget { // room for the marker that says more are hidden
				line += sMuted.Render(" ›")
				col += 2
			}
			break
		}
		if i > start {
			line += "  "
			col += 2
		}
		spans = append(spans, tabSpan{start: col, end: col + tabs[i].w, closeAt: -1, item: tabs[i].item})
		line += tabs[i].s
		col += tabs[i].w
	}
	right := m.statusMeta(v, max(0, w-col-2))
	if m.cm != nil { // copy mode reads out where the meta sat, as tmux does
		if ind := m.cm.indicator(max(0, w-col-2)); ind != "" {
			right = ind
		}
	}
	if st := m.statusNotice(); st != "" { // the corner is where tmux shows a message
		right = st
		if m.cm != nil {
			if ind := m.cm.indicator(max(0, w/4)); ind != "" {
				right += "  " + ind
			}
		}
	}
	if right != "" {
		line += strings.Repeat(" ", max(1, w-col-lipgloss.Width(right))) + right
	}
	return ansi.Truncate(line, w, ""), spans
}

// statusMeta fits the workspace's identity into the room the tabs left.
func (m Model) statusMeta(v *wsView, room int) string {
	if v == nil || room < 8 {
		return ""
	}
	parts := m.headMeta(v)
	for len(parts) > 1 {
		if line := strings.Join(parts, "  "); lipgloss.Width(line) <= room {
			return line
		}
		parts = parts[:len(parts)-1]
	}
	return truncate(strings.Join(parts, "  "), room)
}

func (m Model) tabLayout(v *wsView, w int) (string, []tabSpan) {
	// one bar, styled like tmux's window list, whichever presentation is on
	return m.statusLayout(v, w)
}

// modelBadge is "model · thinking level" of the focused agent tab, in the
// labels the provider lists when its models are loaded.
func (m Model) modelBadge() string {
	a := m.current()
	if a == nil || m.selSub != nil {
		return ""
	}
	id := currentModel(a)
	model, thinking := id, a.Thinking
	if i := strings.LastIndex(model, "/"); i >= 0 {
		model = model[i+1:] // "anthropic/claude-opus-5-5" -> "claude-opus-5-5"
	}
	for _, md := range m.modelCache[a.Snap.Provider] {
		if md.ID != id {
			continue
		}
		model = orDefault(md.Label, model)
		for _, o := range md.ThinkingOptions {
			if o.ID == thinking {
				thinking = orDefault(o.Label, thinking)
			}
		}
	}
	if model == "" || model == "default" {
		model = a.Snap.Provider
	}
	return sMuted.Render(model + " · " + strings.ToLower(thinking))
}

// currentTab is the tab the keyboard is on, if there is one.
func (m *Model) currentTab() (tabItem, bool) {
	switch {
	case m.selTerm != "":
		return tabItem{termID: m.selTerm}, true
	case m.selSub != nil:
		return tabItem{sub: m.selSub}, true
	case m.selectedID != "":
		return tabItem{agentID: m.selectedID}, true
	}
	return tabItem{}, false
}

// closeTab closes a subagent tab (focused or not); agent tabs can't be closed.
func (m *Model) closeTab(t tabItem) tea.Cmd {
	delete(m.drafts, t.key())
	if t.termID != "" {
		return m.closeTerm(t.termID)
	}
	if t.key() == m.currentKey() {
		return m.closeSubTab()
	}
	list := m.subTabs[m.selWS]
	for i, x := range list {
		if x.key() == t.key() {
			m.subTabs[m.selWS] = append(list[:i:i], list[i+1:]...)
		}
	}
	return nil
}

// clickTab handles mouse clicks on the tab bar, the window's top row.
func (m *Model) clickTab(msg tea.MouseMsg) (bool, tea.Cmd) {
	v := m.wsViews[m.selWS]
	if v == nil || msg.Y != 0 || msg.Action != tea.MouseActionPress {
		return false, nil
	}
	x := msg.X - m.sidebarW()
	_, spans := m.tabLayout(v, m.mainW())
	for _, sp := range spans {
		if x < sp.start || x >= sp.end {
			continue
		}
		closable := sp.closeAt >= 0
		if closable && (msg.Button == tea.MouseButtonMiddle || (msg.Button == tea.MouseButtonLeft && x >= sp.closeAt-1)) {
			return true, m.closeTab(sp.item)
		}
		if msg.Button == tea.MouseButtonLeft {
			return true, m.selectItem(sp.item)
		}
		return true, nil
	}
	// "+ new" at the end of the bar, when the bar draws one
	if m.tmux() {
		return true, nil
	}
	if msg.Button == tea.MouseButtonLeft && len(spans) > 0 && x > spans[len(spans)-1].end && x < spans[len(spans)-1].end+8 {
		return true, func() tea.Msg { return openNewMsg{} }
	}
	return false, nil
}

type openNewMsg struct{}

// clickSidebar: click a workspace to open it, a project/status header to fold it; wheel scrolls.
func (m *Model) clickSidebar(msg tea.MouseMsg) (bool, tea.Cmd) {
	if m.state.HideSidebar || msg.X >= m.sideWidth() || msg.Y < 0 || msg.Y >= m.bodyH() {
		return false, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.sideScroll = max(0, m.sidebarStart(m.bodyH()-len(m.sidebarHead()))-1)
		return true, nil
	case tea.MouseButtonWheelDown:
		m.sideScroll = min(m.sidebarStart(m.bodyH()-len(m.sidebarHead()))+1, max(0, len(m.rows)-1))
		return true, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return true, nil
		}
		i := m.rowAtY(msg.Y)
		if i < 0 {
			return true, nil
		}
		keep := m.sideScroll
		m.focus = focusList
		m.input.Blur()
		switch r := m.rows[i]; r.kind {
		case rowProject:
			m.cursor = i
			m.setCollapsed(r.key, !m.state.Collapsed[r.key])
			m.sideScroll = keep
			return true, nil
		case rowWorkspace:
			cmd := m.moveCursor(i)
			m.sideScroll = keep // a click shouldn't make the list jump
			return true, cmd
		}
		return true, nil
	}
	return true, nil
}

// clickMain: the subagent track opens the list; the message box takes focus.
func (m *Model) clickMain(msg tea.MouseMsg) (bool, tea.Cmd) {
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress || msg.X < m.sidebarW() || msg.X >= m.sidebarW()+m.mainW() {
		return false, nil
	}
	a := m.current()
	if a == nil || m.selSub != nil {
		return false, nil
	}
	boxTop := m.bodyH() - m.input.Height()
	if !m.tmux() {
		boxTop -= 2 // the frame around the message box
	}
	if msg.Y >= boxTop && msg.Y < m.bodyH() {
		m.sel = selection{}
		m.focus = focusInput
		return true, m.input.Focus()
	}
	statusY := boxTop - m.attachHeight() - 1
	if msg.Y == statusY && len(m.subagentsOf(a.ID)) > 0 {
		m.focus = focusList
		m.input.Blur()
		mm, cmd := m.handleAction(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
		*m = mm.(Model)
		return true, cmd
	}
	return false, nil
}

func (m Model) dividerColor(t dragTarget) lipgloss.TerminalColor {
	if m.drag == t {
		return cAccent
	}
	return cBorder
}

func orDefault(s, d string) string {
	if s == "" || s == "disposed" {
		return d
	}
	return s
}

func shortHome(p string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, h) {
		return "~" + p[len(h):]
	}
	return p
}
