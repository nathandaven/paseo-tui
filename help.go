package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The keyboard help (?): shortcuts in sections, laid out in two columns when
// the window is wide enough, scrollable when it still doesn't fit.

type helpSection struct {
	title string
	rows  [][2]string
}

var helpSections = []helpSection{
	{"Prefix", [][2]string{
		{"ctrl+a", "arms the next key: every key below, unless it says plain"},
		{"esc", "puts an armed prefix away, and clears a text selection"},
		{"ctrl+c", "clear the draft, then quit (asks, and again confirms)"},
		{"plain keys", "an agent tab's field, dialogs and shells take them as typed; a pane keeps all but the prefix"},
	}},
	{"Navigate · ctrl+a, but moving around is plain", [][2]string{
		{"p · ctrl+p · :", "command center: workspaces, agents, actions"},
		{"j / k · ↑ / ↓", "move through projects and workspaces (with the sidebar away they scroll the transcript)"},
		{"home / end", "first / last row of the sidebar"},
		{"{ / }", "previous / next workspace (also with the sidebar hidden)"},
		{"h / ← · →", "collapse / expand a project (nothing to fold without the sidebar)"},
		{"space · enter", "fold / unfold the project under the cursor"},
		{"z", "collapse all other projects"},
		{"o", "group the sidebar by status / by project (status is the default)"},
		{"E", "show / hide projects with nothing under them (hidden by default)"},
		{"H", "history: all agents, archived ones too; enter restores"},
		{"U", "plan usage: limits and credits per account; r refreshes"},
		{"I", "the newest picture in this transcript, in a popup; click one, or h / l to step"},
	}},
	{"Tabs · ctrl+a", [][2]string{
		{"tab", "next agent tab (shift+tab back)"},
		{"1 … 9", "jump to tab N"},
		{"alt+1 … 9", "jump to session N, plain, tabs included"},
		{"u", "subagents; open one as a ↳ tab"},
		{"w", "close a subagent or terminal tab (or click its ×)"},
	}},
	{"Write · an agent tab holds the keys, so plain keys type", [][2]string{
		{"i", "back into the field after esc (alt+enter adds a line)"},
		{"enter", "same, or review what the agent waits on; sends"},
		{"/", "commands and skills of the agent"},
		{"/clear · /exit", "fresh agent with the same setup · archive it"},
		{"↑ / ↓", "previous / next prompt (in the message box)"},
		{"tab · ⇧tab", "next / previous tab while writing"},
		{"ctrl+v", "paste an image (or paste / drop its path)"},
		{"backspace", "remove the last image (empty message box)"},
		{"ctrl+g", "write the prompt in $EDITOR instead, and come back with it"},
		{"esc", "leave the message box"},
	}},
	{"Copy mode · scroll up, or ctrl+a [", [][2]string{
		{"h j k l · arrows", "move the cursor over the frozen transcript, or a shell's scrollback"}, {"wheel · k j", "a scroll up opens copy mode and scrolls the buffer at once; past its end is the live tail"},
		{"w / b / e · W / B / E", "next word, previous word, end of word (capitals ignore punctuation)"},
		{"0 · ^ · $", "first column, first non-blank, last column"},
		{"gg · G · H · M · L", "first line, last line, top, middle, bottom of the screen"},
		{"ctrl+u / ctrl+d", "half a page up / down (ctrl+b / ctrl+f, pgup / pgdown: a whole one)"},
		{"zz · zt · zb", "cursor line to the middle, top, bottom"},
		{"v · V", "character selection · whole-line selection (the same key drops it)"},
		{"y", "copy the selection and leave copy mode"},
		{"Y", "copy the selection and leave, or the cursor's line with none (tmux's Y takes the line regardless)"},
		{"enter", "copy the selection, stay, and clear it"},
		{"/ · ?", "search forward · backward, the query on the top row"},
		{"n · N", "next match · the one before"},
		{"q · esc", "leave copy mode without copying, back where you were"}, {"ctrl+c", "leave copy mode and go to the bottom, where the agent is writing"},
	}},
	{"Agents · ctrl+a", [][2]string{
		{"n", "new agent in this workspace"},
		{"N", "new workspace: project, worktree, branch, model"},
		{"ctrl+s", "in the New form: start it behind you, without jumping to it"},
		{"f", "fork into a new tab, with the chat history"},
		{"r", "rename the agent (its tab)"},
		{"m", "settings: model, thinking, mode, Fast"},
		{"s", "switch session: a workspace, or a folder under ~/Developer to start one in"},
		{"X", "stop the running agent (asks; X again stops)"},
		{"enter · x", "review (y allow · n deny) · deny a permission"},
		{"enter · x", "answer · dismiss a question"},
		{"a", "archive or delete agent / workspace, remove project"},
		{"delete", "delete the agent (asks; fn+delete on a Mac)"},
		{"A", "show / hide archived agents"},
	}},
	{"Files · ctrl+a (a terminal tab takes plain keys)", [][2]string{
		{"e", "the workspace in your editor, in a pane"},
		{"F", "the workspace in a file manager, in a pane"},
		{"l", "the workspace in lazygit, in a pane"},
		{"L", "your dotfiles in lazygit, through yadm, in a pane"},
		{"T", "a shell in the workspace, as a terminal tab"},
		{"ctrl+\\", "hide a pane (its own key brings it back)"},
		{keyPrefix + " esc", "leave a shell for the tree, opening the sidebar if it is away"},
		{keyPrefix + " x", "close the pane, shell or subagent tab on screen; on an agent tab it asks, then archives the agent (and the workspace when it was the last tab)"},
		{"1 … 9 · w", "switch to a tab · close the subagent or terminal tab you are on"},
		{"plain keys", "a terminal tab keeps them, esc included: switching and closing need the prefix"},
	}},
	{"Transcript · ctrl+a, but the arrows and page keys are plain", [][2]string{
		{"J / K", "scroll (as do j / k, ↑ / ↓, home / end)"},
		{"ctrl+d / u", "scroll half a page"},
		{"pgdn / pgup", "scroll a page"},
		{"g / G", "top / bottom (G follows new output)"},
		{"t · v", "show thinking · verbose tool output"},
		{"esc", "clear a text selection (no prefix needed)"},
	}},
	{"Mouse", [][2]string{
		{"click", "open a workspace or tab, fold a project"},
		{"mid-click · ×", "close a subagent tab"},
		{"drag a │", "resize the sidebar or the details panel"},
		{"drag", "select transcript text (copied on release)"},
		{"wheel", "scroll (it accelerates)"},
	}},
	{"Layout · ctrl+a", [][2]string{
		{"b · d", "sidebar presentation ⇄ tmux presentation · details panel"},
		{"ctrl+o", "move the keyboard on: the list, the content, the message box"},
		{"< > · , .", "resize the sidebar · details (or drag)"},
		{"alt+j / k", "scroll the details panel (alt+↓ / ↑)"},
	}},
	{"App · ctrl+a", [][2]string{
		{"? · q", "this help · quit (asks; q again or ctrl+c quits)"},
		{"c", "settings (saved to config.toml; edits there apply live)"},
		{"ctrl+t", "light / dark theme (runs tinter cycle, so every app follows)"},
		{"ctrl+r", "reload / reconnect"},
		{"S", "start the local daemon (when it's down)"},
	}},
}

const (
	helpKeyW = 15 // key column
	helpGap  = 4  // between the two columns
)

// helpLines renders the sections in one or two columns for a box of inner width w.
func helpLines(w int) []string {
	render := func(s helpSection, colW int) []string {
		descW := colW - helpKeyW
		out := []string{sAccent.Render(s.title)}
		for _, r := range s.rows {
			key := sBold.Render(fmt.Sprintf("%-*s", helpKeyW, r[0]))
			desc := strings.Split(lipgloss.NewStyle().Width(descW).Render(r[1]), "\n")
			for i, d := range desc {
				d = sMuted.Render(strings.TrimRight(d, " "))
				if i == 0 {
					out = append(out, key+d)
				} else {
					out = append(out, strings.Repeat(" ", helpKeyW)+d)
				}
			}
		}
		return append(out, "")
	}
	colW := (w - helpGap) / 2
	if colW-helpKeyW < 30 { // too narrow for two columns
		var out []string
		for _, s := range helpSections {
			out = append(out, render(s, min(w, helpKeyW+60))...)
		}
		return out
	}
	// sections stay in order; split them where the taller column is shortest
	var blocks [][]string
	total := 0
	for _, s := range helpSections {
		b := render(s, colW)
		blocks = append(blocks, b)
		total += len(b)
	}
	split, best, run := 0, total, 0
	for i, b := range blocks {
		run += len(b)
		if h := max(run, total-run); h < best {
			split, best = i+1, h
		}
	}
	var left, right []string
	for i, b := range blocks {
		if i < split {
			left = append(left, b...)
		} else {
			right = append(right, b...)
		}
	}
	out := make([]string, max(len(left), len(right)))
	for i := range out {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		out[i] = l + strings.Repeat(" ", max(0, colW+helpGap-lipgloss.Width(l))) + r
	}
	return out
}

func (m Model) helpInner() int { return min(m.width-6, 2*(helpKeyW+52)+helpGap) } // border and padding take 4, keep 2 free

func (m Model) helpRoom() int { return max(3, m.height-6) } // body rows: border, title, footer and a free line around

// helpBody is everything below the title: the sections and the legend.
func (m Model) helpBody() []string {
	legend := sMuted.Render("legend ") + sRed.Bold(true).Render("!") + sMuted.Render(" needs input  ") + sRed.Render("✗") +
		sMuted.Render(" failed  ") + sYellow.Render("⠋") + sMuted.Render(" working  ") + sBlue.Render("◆") +
		sMuted.Render(" ready to review  · ⎇ done")
	return append(helpLines(m.helpInner()), legend)
}

// helpBox is the help panel, scrolled to m.helpScroll when it's taller than the window.
func (m Model) helpBox() string {
	body := m.helpBody()
	room, total := m.helpRoom(), len(body)
	foot := "esc close"
	if total > room {
		scroll := min(max(0, m.helpScroll), total-room)
		body = body[scroll : scroll+room]
		foot = fmt.Sprintf("j/k ↑↓ scroll · space/pgdn page · esc close   %d%%", (scroll+room)*100/total)
	}
	head := sAccent.Render("paseo-tui") + sMuted.Render("  keyboard shortcuts")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cAccent).Padding(0, 1).
		Render(head + "\n" + strings.Join(body, "\n") + "\n" + sMuted.Render(foot))
}

// helpKey scrolls or closes the help.
func (m *Model) helpKey(k tea.KeyMsg) {
	switch k.String() {
	case "j", "down":
		m.helpScroll++
	case "k", "up":
		m.helpScroll--
	case " ", "pgdown", "ctrl+d":
		m.helpScroll += max(1, m.height-8)
	case "pgup", "ctrl+u":
		m.helpScroll -= max(1, m.height-8)
	case "g", "home":
		m.helpScroll = 0
	case "G", "end":
		m.helpScroll = 1 << 20
	default: // esc, q, ? and anything else close it
		m.overlay = ovNone
	}
	m.helpScroll = min(max(0, m.helpScroll), m.helpMaxScroll())
}

func (m Model) helpMaxScroll() int { return max(0, len(m.helpBody())-m.helpRoom()) }
