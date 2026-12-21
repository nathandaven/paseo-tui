package main

import (
	"os"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// ctrl+g opens the editor on the draft; the saved text comes back into the box
// with the keyboard, and the temporary file is gone afterwards.
func TestEditedPromptComesBackIntoTheBox(t *testing.T) {
	m := tmuxModel(120, 30)
	m.input.SetValue("half written")
	m.focus = focusList

	mm, _ := m.handleKey(key(tea.KeyCtrlA))
	m = mm.(Model)
	mm, cmd := m.handleKey(runes("g"))
	m = mm.(Model)
	_ = cmd // this path needs the prefix; ctrl+g is plain in the content

	// the editor's return carries the file it wrote
	f, err := os.CreateTemp("", "paseo-prompt-test-*.md")
	if err != nil {
		t.Fatal(err)
	}
	path := f.Name()
	if _, err := f.WriteString("a much longer prompt\nwith a second line\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	mm2, cmd2 := m.Update(promptEditedMsg{path: path})
	m = mm2.(Model)
	if cmd2 == nil {
		t.Fatal("the edited prompt did not take the keyboard back")
	}
	want := "a much longer prompt\nwith a second line"
	if m.input.Value() != want {
		t.Fatalf("box holds %q, want %q", m.input.Value(), want)
	}
	if m.focus != focusInput {
		t.Fatalf("focus=%v, want the message box", m.focus)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the temporary file was left behind")
	}
}

// An empty file leaves the draft as it was, so saving nothing is not a way to
// lose what was typed.
func TestEmptyEditorKeepsTheDraft(t *testing.T) {
	m := tmuxModel(120, 30)
	m.input.SetValue("keep me")
	f, err := os.CreateTemp("", "paseo-prompt-test-*.md")
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	mm, _ := m.Update(promptEditedMsg{path: f.Name()})
	m = mm.(Model)
	if got := m.input.Value(); got != "keep me" {
		t.Fatalf("box holds %q, want the draft untouched", got)
	}
}

// A shell tab keeps ctrl+g: it is the program's key there, and no editor opens
// over the terminal.
func TestPromptEditorStaysOffShellTabs(t *testing.T) {
	m := tmuxModel(120, 30)
	m.selectItem(tabItem{termID: "t1"})
	m.input.SetValue("untouched")
	mm, cmd := m.handleKey(key(tea.KeyCtrlG))
	m = mm.(Model)
	if cmd != nil {
		t.Fatal("ctrl+g opened an editor over a shell tab")
	}
	if m.status != "" {
		t.Fatalf("status %q, want the shell to take the key quietly", m.status)
	}
	if got := m.input.Value(); got != "untouched" {
		t.Fatalf("the draft changed to %q", got)
	}
}
