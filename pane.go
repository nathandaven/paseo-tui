package main

// Floating terminal panes: e runs your editor, F a file manager, l lazygit, and L
// lazygit over your dotfiles, which yadm keeps in a bare repository outside them. The
// program runs on the daemon, in the workspace's directory, so a pane works the
// same whatever machine the daemon is on. Its screen is drawn in a box over
// the UI while agents keep updating behind it. Every key goes to the program.
// ctrl+\ hides the pane, and it keeps running, so the same key brings it back;
// ctrl+a x kills it, the way tmux's prefix x kills a pane.
// The pane goes away when the program exits or its terminal is killed. Each
// workspace directory has its own panes, so switching workspaces never shows
// another one's.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	uv "github.com/charmbracelet/ultraviolet"
)

type paneKind int

const (
	paneEditor paneKind = iota // e
	paneFiles                  // F
	paneGit                    // l, lazygit
	paneDotGit                 // L, lazygit over the dotfiles yadm keeps
	paneTab                    // T, a terminal tab instead of a floating pane
)

var paneKeys = [...]string{paneEditor: "e", paneFiles: "F", paneGit: "l", paneDotGit: "L", paneTab: ""}

// paneID identifies a pane: one of each kind per workspace directory.
type paneID struct {
	kind paneKind
	dir  string
}

// firstInstalled returns the first command whose program is on the PATH.
func firstInstalled(cmds ...string) []string {
	for _, c := range cmds {
		if argv := strings.Fields(c); len(argv) > 0 {
			if _, err := exec.LookPath(argv[0]); err == nil {
				return argv
			}
		}
	}
	return nil
}

// filesManagers are the terminal file managers F looks for, in order.
var filesManagers = []string{"ranger", "yazi", "lf", "nnn"}

// paneProgram is what a pane runs on the daemon: the command set in the
// settings, else the first default the machine has. The daemon starts it, so the
// check runs here and the program has to exist where the workspace lives.
func paneProgram(kind paneKind, prefs *Config, dir string) (name string, command string, args []string) {
	switch kind {
	case paneGit:
		return "lazygit", "lazygit", nil
	case paneDotGit: // yadm points git at its own bare repository, so lazygit sees the dotfiles
		return "dotfiles", "yadm", []string{"enter", "lazygit"}
	case paneFiles:
		if set := strings.TrimSpace(prefs.Tools.FileManager); set != "" {
			argv := strings.Fields(set)
			return filepath.Base(argv[0]), argv[0], argv[1:]
		}
		if argv := firstInstalled(filesManagers...); argv != nil {
			return argv[0], argv[0], argv[1:]
		}
		return "files", "sh", []string{"-lc", "ls -A"}
	}
	if set := strings.TrimSpace(prefs.Tools.Editor); set != "" {
		argv := strings.Fields(set)
		return filepath.Base(argv[0]), argv[0], argv[1:]
	}
	if argv := firstInstalled(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "nvim", "vim", "vi"); argv != nil {
		return argv[0], argv[0], argv[1:]
	}
	return "editor", "sh", []string{"-lc", "ls -A"}
}

// ---------- geometry ----------

// paneBox is the pane's outer size. The emulator gets it minus the border and the header row.
func (m Model) paneBox() (w, h int) {
	w = min(m.width-2, max(40, m.width*92/100))
	h = min(m.height-2, max(10, m.height*90/100))
	return w, h
}

// paneOrigin is the screen position of the emulator's top-left cell.
func (m Model) paneOrigin() (x, y int) {
	w, h := m.paneBox()
	return max(0, (m.width-w)/2) + 1, max(0, (m.height-h)/2) + 2
}

// openPane shows this workspace's pane of this kind, creating the terminal when
// it isn't running yet.
func (m *Model) openPane(kind paneKind) (tea.Model, tea.Cmd) {
	dir := m.workspaceDir()
	if dir == "" {
		m.setStatus("Open a workspace first", true)
		return *m, nil
	}
	id := paneID{kind, dir}
	if t := m.panes[id]; t != nil && !t.dead { // still running: bring it back
		w, h := m.paneBox()
		m.overlay, m.paneShown = ovPane, id
		m.resizeTerm(t, w-2, h-3)
		if m.focus == focusInput {
			m.focus = focusList
			m.input.Blur()
		}
		return *m, nil
	}
	name, command, args := paneProgram(kind, m.prefs, dir)
	return *m, m.openTerm(m.selWS, dir, name, command, args, kind)
}

// ---------- input ----------

// paneKey sends a key to the shown pane's program. ctrl+\ hides the pane instead.
func (m *Model) paneKey(k tea.KeyMsg) {
	p := m.panes[m.paneShown]
	if p == nil {
		m.overlay = ovNone
		return
	}
	if k.Type == tea.KeyCtrlBackslash {
		m.overlay = ovNone
		m.setStatus(p.info.Name+" hidden; "+paneKeys[p.kind()]+" brings it back", false)
		return
	}
	m.sendKey(p, k)
}

// kind is the pane a terminal serves.
func (t *daemonTerm) kind() paneKind { return t.popup }

// final bytes of the xterm sequences for modified cursor, editing and function keys
var paneKeyCSI = map[string]string{
	"up": "A", "down": "B", "right": "C", "left": "D", "home": "H", "end": "F",
	"f1": "P", "f2": "Q", "f3": "R", "f4": "S",
	"insert": "2~", "delete": "3~", "pgup": "5~", "pgdown": "6~",
	"f5": "15~", "f6": "17~", "f7": "18~", "f8": "19~", "f9": "20~", "f10": "21~", "f11": "23~", "f12": "24~",
}

var paneKeyCode = map[string]rune{
	"up": uv.KeyUp, "down": uv.KeyDown, "right": uv.KeyRight, "left": uv.KeyLeft,
	"home": uv.KeyHome, "end": uv.KeyEnd, "insert": uv.KeyInsert, "delete": uv.KeyDelete,
	"pgup": uv.KeyPgUp, "pgdown": uv.KeyPgDown,
	"f1": uv.KeyF1, "f2": uv.KeyF2, "f3": uv.KeyF3, "f4": uv.KeyF4, "f5": uv.KeyF5, "f6": uv.KeyF6,
	"f7": uv.KeyF7, "f8": uv.KeyF8, "f9": uv.KeyF9, "f10": uv.KeyF10, "f11": uv.KeyF11, "f12": uv.KeyF12,
}

// paneKeySeq is what a terminal sends for k. Unmodified cursor and function
// keys return ok=false with their key code, so the emulator encodes them for
// the program's current cursor-key mode.
func paneKeySeq(k tea.KeyMsg) (seq string, code rune, ok bool) {
	esc := ""
	if k.Alt {
		esc = "\x1b"
	}
	switch {
	case k.Type == tea.KeyRunes:
		return esc + string(k.Runes), 0, true
	case k.Type == tea.KeySpace:
		return esc + " ", 0, true
	case k.Type >= 0 && k.Type <= 31 || k.Type == 127: // control characters, enter, tab, esc, backspace
		return esc + string(rune(k.Type)), 0, true
	}
	name := strings.TrimPrefix(k.String(), "alt+")
	if name == "shift+tab" {
		return esc + "\x1b[Z", 0, true
	}
	ctrl := strings.HasPrefix(name, "ctrl+")
	shift := strings.Contains(name, "shift+")
	name = strings.TrimPrefix(strings.TrimPrefix(name, "ctrl+"), "shift+")
	if !ctrl && !shift {
		if c, ok := paneKeyCode[name]; ok {
			return "", c, false
		}
	}
	mod := 1 // xterm's modifier parameter: 1 + shift(1) + alt(2) + ctrl(4)
	if shift {
		mod++
	}
	if k.Alt {
		mod += 2
	}
	if ctrl {
		mod += 4
	}
	final, ok := paneKeyCSI[name]
	if !ok {
		return "", 0, true // nothing to send
	}
	if num, isTilde := strings.CutSuffix(final, "~"); isTilde {
		return fmt.Sprintf("\x1b[%s;%d~", num, mod), 0, true
	}
	return fmt.Sprintf("\x1b[1;%d%s", mod, final), 0, true
}

// paneMouse forwards mouse events inside the shown pane (the program gets them
// when it asked the terminal for mouse reporting).
func (m *Model) paneMouse(msg tea.MouseMsg) {
	p := m.panes[m.paneShown]
	if p == nil {
		return
	}
	ox, oy := m.paneOrigin()
	m.termMouse(p, ox, oy, msg)
}

// ---------- view ----------

func (m Model) paneView() string {
	p := m.panes[m.paneShown]
	if p == nil {
		return ""
	}
	lines := p.screenLines(p.w, p.h)
	header := rightAlign(sAccent.Render(" "+p.info.Name)+sMuted.Render(" · "+shortHome(p.info.Cwd)),
		sMuted.Render("ctrl+\\ hide · "+keyPrefix+" x close "), p.w)
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).
		Render(header + "\n" + strings.Join(lines, "\n"))
}

// runningPanes lists the panes still running, shown or hidden, in a stable
// order: by directory, editor before files before lazygit.
func (m Model) runningPanes() []*daemonTerm {
	out := make([]*daemonTerm, 0, len(m.panes))
	for _, p := range m.panes {
		if !p.dead {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir < out[j].dir
		}
		return out[i].popup < out[j].popup
	})
	return out
}
