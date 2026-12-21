package main

import (
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// The message box is for short messages. ctrl+g writes the prompt in $EDITOR
// instead: the draft is text the TUI already holds, so the editor runs here, on
// the machine the window is on, and not through the daemon. It takes the screen
// the way tmux's prefix e does, and the text comes back into the box on save.

// promptEditedMsg carries the editor's exit back to the app.
type promptEditedMsg struct {
	path string
	err  error
}

// editPrompt writes the draft to a temporary file and opens it in the editor.
func (m Model) editPrompt() (tea.Model, tea.Cmd) {
	if m.current() == nil || m.selTerm != "" {
		m.setStatus("ctrl+g edits an agent's prompt: open an agent tab first", true)
		return m, nil
	}
	f, err := os.CreateTemp("", "paseo-prompt-*.md")
	if err != nil {
		m.setStatus("Prompt editor: "+err.Error(), true)
		return m, nil
	}
	path := f.Name()
	if _, err := f.WriteString(m.input.Value()); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		m.setStatus("Prompt editor: "+err.Error(), true)
		return m, nil
	}
	_ = f.Close()

	// the configured editor, else $VISUAL, $EDITOR, nvim, vim, vi
	_, command, args := paneProgram(paneEditor, m.prefs, m.workspaceDir())
	c := exec.Command(command, append(args, path)...)
	return m, tea.ExecProcess(c, func(err error) tea.Msg {
		return promptEditedMsg{path: path, err: err}
	})
}

// withEditedPrompt puts what the editor saved back into the message box, with the
// keyboard there, and throws the temporary file away.
func (m Model) withEditedPrompt(msg promptEditedMsg) (tea.Model, tea.Cmd) {
	defer func() { _ = os.Remove(msg.path) }()
	// a non-zero editor exit (":cq") normally leaves the file as it was, so what
	// matters is what is in it now, not the exit code
	b, err := os.ReadFile(msg.path)
	if err != nil {
		m.setStatus("Prompt editor: "+err.Error(), true)
		return m, nil
	}
	text := strings.TrimRight(string(b), "\n")
	if strings.TrimSpace(text) == "" {
		return m, nil // an empty file leaves the draft alone
	}
	m.input.SetHeight(composerMaxLines)
	m.input.SetValue(text)
	m.fitInput()
	m.input.CursorEnd()
	m.focus = focusInput
	return m, tea.Batch(m.input.Focus(), m.refreshSlash())
}
