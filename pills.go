package main

import "strings"

// Pill is one plugin bubble for an agent's message box. Plugins contribute these
// through the app's composer-pill API, and the bridge runs their client code with
// nothing to draw on, so what arrives here is the two strings a terminal can use:
// the label to show and the title behind it. The popover a pill opens in the app
// has no equivalent, so the title is the whole of it.
type Pill struct {
	AgentID string `json:"agentId"`
	ID      string `json:"id"`
	Label   string `json:"label"`
	Title   string `json:"title"`
}

// pillsOf is the bubbles for one agent, in the order the plugins registered them.
func (m Model) pillsOf(agentID string) []Pill {
	if agentID == "" || len(m.pills) == 0 {
		return nil
	}
	out := make([]Pill, 0, len(m.pills))
	for _, p := range m.pills {
		if p.AgentID == agentID && strings.TrimSpace(p.Label) != "" {
			out = append(out, p)
		}
	}
	return out
}

// pillRow draws the labels as one line of plain text, in the same quiet grey the
// model and the keys wear on the right, so the row reads as a sentence of statuses
// rather than a strip of boxes a terminal cannot round off.
func pillRow(ps []Pill) string {
	cells := make([]string, len(ps))
	for i, p := range ps {
		cells[i] = sMuted.Render(p.Label)
	}
	return strings.Join(cells, sMuted.Render(" · "))
}
