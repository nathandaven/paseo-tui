package main

import "testing"

// a new shell is numbered after the ones the workspace already has, so the tabs
// from an earlier run keep their names
func TestNextTermName(t *testing.T) {
	m := Model{termTabs: map[string][]string{}, terms: map[string]*daemonTerm{}}
	if got := m.nextTermName(); got != "terminal 1" {
		t.Fatalf("empty workspace: got %q", got)
	}
	m.selWS = "w"
	m.termTabs["w"] = []string{"a", "b"}
	m.terms["a"] = &daemonTerm{info: TermInfo{ID: "a", Name: "terminal 1"}}
	m.terms["b"] = &daemonTerm{info: TermInfo{ID: "b", Name: "terminal 3"}}
	if got := m.nextTermName(); got != "terminal 2" {
		t.Fatalf("with terminals 1 and 3: got %q, want the free number", got)
	}
}
