package main

import (
	"testing"
	"time"
)

// A fan-out worker gets a worktree of its own, so its workspace holds only that
// delegated agent. The desktop opens it as a tab, and so does the sidebar: an
// empty looking workspace is the bug, not the agent being delegated.
func TestAWorktreeOfItsOwnShowsItsWorker(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 0, 54, 0, 0, time.UTC)
	child := func(id string, at time.Duration) Agent {
		return Agent{
			ID: id, CreatedAt: t0.Add(at),
			Snap: Snapshot{Labels: map[string]string{parentLabel: "orchestrator"}},
		}
	}
	m := Model{
		wsKnown: true,
		workspaces: []Workspace{
			{ID: "wks_wt", Name: "agent/paseo-linux", WorkspaceKind: "worktree"},
			{ID: "wks_orch", Name: "main"},
		},
		// the orchestrator sits in its own workspace, the worker in the worktree
		agents: []Agent{
			{ID: "orch", CreatedAt: t0},
			child("worker", time.Minute),
		},
	}
	m.agents[0].WorkspaceID = ptr("wks_orch")
	m.agents[1].WorkspaceID = ptr("wks_wt")
	m.buildWorkspaces()

	v := m.wsViews["wks_wt"]
	if v == nil {
		t.Fatal("the worktree workspace is missing")
	}
	if len(v.agents) != 1 || v.agents[0].ID != "worker" {
		t.Fatalf("tabs=%v, want the worker as the tab of its own worktree", ids(v.agents))
	}
	if got := len(m.wsViews["wks_orch"].agents); got != 1 {
		t.Fatalf("orchestrator tabs=%d, want 1", got)
	}
}

// A workspace that already has a root agent keeps delegated ones in its subagent
// track: they do not become tabs beside it.
func TestDelegatedAgentsStayUnderTheirRoot(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 0, 54, 0, 0, time.UTC)
	m := Model{
		wsKnown:    true,
		workspaces: []Workspace{{ID: "wks", Name: "main"}},
		agents: []Agent{
			{ID: "root", CreatedAt: t0, WorkspaceID: ptr("wks")},
			{ID: "kid", CreatedAt: t0.Add(time.Minute), WorkspaceID: ptr("wks"),
				Snap: Snapshot{Labels: map[string]string{parentLabel: "root"}}},
		},
	}
	m.buildWorkspaces()
	if got := ids(m.wsViews["wks"].agents); len(got) != 1 || got[0] != "root" {
		t.Fatalf("tabs=%v, want only the root", got)
	}
}

func ptr(s string) *string { return &s }

func ids(agents []Agent) []string {
	out := make([]string, len(agents))
	for i, a := range agents {
		out[i] = a.ID
	}
	return out
}
