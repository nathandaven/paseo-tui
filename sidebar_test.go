package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// rowLabels is the sidebar's project headers, in order.
func rowLabels(m *Model) []string {
	var out []string
	for _, r := range m.rows {
		if r.kind == rowProject {
			out = append(out, r.label)
		}
	}
	return out
}

// A project with no workspaces under it is spent space. It stays out of the
// sidebar until E asks for it, and goes away again when E is pressed twice.
func TestProjectsWithNothingUnderThemStayHidden(t *testing.T) {
	isolatedHome(t) // the toggle writes the UI state
	m := normalModel()
	m.wsKnown = true
	m.workspaces = []Workspace{{ID: "wks", ProjectID: "p1", ProjectDisplayName: "one", Name: "main"}}
	m.emptyProjects = []EmptyProject{{ProjectID: "p2", ProjectDisplayName: "two"}}
	m.rebuildRows()
	if got := rowLabels(&m); len(got) != 1 || got[0] != "one" {
		t.Fatalf("headers=%v, want only the project with a workspace", got)
	}

	m.prefix = true
	mm, _ := m.handleKey(runes("E"))
	m = mm.(Model)
	if got := rowLabels(&m); len(got) != 2 {
		t.Fatalf("headers=%v after E, want both", got)
	}

	m.prefix = true
	mm, _ = m.handleKey(runes("E"))
	m = mm.(Model)
	if got := rowLabels(&m); len(got) != 1 {
		t.Fatalf("headers=%v after E again, want the empty one hidden", got)
	}
}

// The number keys are text in the message box. The prefix still reaches the tab
// they name.
func TestDigitsTypeUnlessTheKeyIsPrefixed(t *testing.T) {
	m := normalModel()
	m.wsKnown = true
	m.workspaces = []Workspace{{ID: "wks", ProjectID: "p1", ProjectDisplayName: "one", Name: "main"}}
	m.agents = []Agent{
		{ID: "a1", WorkspaceID: ptr("wks")},
		{ID: "a2", WorkspaceID: ptr("wks")},
	}
	m.rebuildRows()
	m.selWS, m.selectedID, m.focus = "wks", "a1", focusInput

	mm, _ := m.handleKey(runes("1"))
	m = mm.(Model)
	if got := m.input.Value(); got != "1" {
		t.Fatalf("message box holds %q, want the digit typed", got)
	}
	if m.selectedID != "a1" {
		t.Fatalf("typing 1 opened %q, want the tab left alone", m.selectedID)
	}

	m.prefix = true
	mm, _ = m.handleKey(runes("2"))
	m = mm.(Model)
	if m.selectedID != "a2" {
		t.Fatalf("prefix 2 opened %q, want the second tab", m.selectedID)
	}
}

// A created agent arrives in a later snapshot, in a workspace of its own. The
// selection follows it there instead of staying on the old agent.
func TestACreatedAgentOpensWhenItArrives(t *testing.T) {
	m := normalModel()
	m.wsKnown = true
	m.workspaces = []Workspace{{ID: "wks", ProjectID: "p1", ProjectDisplayName: "one", Name: "main"}}
	m.agents = []Agent{{ID: "a1", WorkspaceID: ptr("wks")}}
	m.rebuildRows()
	m.selWS, m.selectedID = "wks", "a1"

	m.pendingID = "a2" // the form's answer came before the daemon listed it
	m.workspaces = append(m.workspaces, Workspace{ID: "wks2", ProjectID: "p1", ProjectDisplayName: "one", Name: "worktree"})
	m.agents = append(m.agents, Agent{ID: "a2", WorkspaceID: ptr("wks2")})
	m.reconcile(0)

	if m.selectedID != "a2" || m.selWS != "wks2" {
		t.Fatalf("selection %q in %q, want the new agent in its own workspace", m.selectedID, m.selWS)
	}
	if m.pendingID != "" {
		t.Fatalf("pending %q, want it cleared once opened", m.pendingID)
	}
}

// ctrl+s in the New form starts the agent without the selection following it.
// enter goes back to starting it in the open one.
func TestCtrlSStartsInTheBackground(t *testing.T) {
	f := &NewAgentForm{prompt: newPrompt(), provider: "claude", projects: []projOpt{{id: "p1", name: "one", root: "/tmp/one"}}}
	f.prompt.SetValue("say hi")
	f.focus, f.background = -1, true
	if _, submit, _, _ := f.Update(tea.KeyMsg{Type: tea.KeyEnter}); !submit || f.background {
		t.Fatalf("enter: submit=%v background=%v, want a submit that opens the agent", submit, f.background)
	}
	if _, submit, _, _ := f.Update(tea.KeyMsg{Type: tea.KeyCtrlS}); !submit || !f.background {
		t.Fatalf("ctrl+s: submit=%v background=%v, want a background submit", submit, f.background)
	}
}
