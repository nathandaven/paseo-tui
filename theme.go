package main

// The frog theme: a base16 scheme in a dark and a light variant. Every colour
// the app draws comes from here. Which variant is drawn follows tinter, the
// theme manager for the rest of the machine, so `tinter cycle` in any shell
// switches this window too.

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
	cstyles "github.com/alecthomas/chroma/v2/styles"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
)

// The slots of a base16 scheme, in the order the scheme file lists them.
const (
	pageSlot    = iota // base00, the background
	raisedSlot         // base01, one step up from the page
	surfaceSlot        // base02, borders and selections
	commentSlot        // base03
	dimSlot            // base04
	inkSlot            // base05, the body text
	lightInkSlot
	brightSlot // base07
	redSlot
	orangeSlot
	yellowSlot
	greenSlot
	cyanSlot
	blueSlot
	magentaSlot
	brownSlot
)

// scheme is one variant of a base16 theme, its slots in order.
type scheme [16]string

var (
	// frogDark and frogLight are themes/frog-dark.yaml and themes/frog-light.yaml
	// of the frog repo, the same palettes tinter hands to every other app.
	frogDark = scheme{
		"#191914", "#3a3a2e", "#5b5b49", "#7c7c63", "#9c9c7d", "#bdbd97", "#dedeb2", "#ffffcc",
		"#ffbfa5", "#ffdc99", "#fff299", "#e7ff99", "#bfffc5", "#bfbfd9", "#f2bfd9", "#e5d6a6",
	}
	frogLight = scheme{
		"#f4f3ec", "#e7e6df", "#929181", "#878573", "#6c6b5a", "#5f5e4e", "#302f27", "#22221b",
		"#ba6236", "#ae7313", "#a5980d", "#7d9726", "#5b9d48", "#36a166", "#5f9182", "#9d6c7c",
	}
)

// theme is one variant in the roles the app draws with. The accent slots are
// picked for what they have to say rather than for their base16 number: frog's
// light slots are olives and rust, so base08 as "red" would be the healthiest
// colour on screen.
type theme struct {
	dark          bool
	page, ink     string // background and body text
	comment       string // the dimmest text that still has to read
	accent        string // headings, borders, the selection marker
	muted         string
	green, yellow string
	orange, red   string
	blue, magenta string
	cyan          string
	border, selBg string
	onAccent      string // text painted on top of the accent
	addBg, delBg  string // the tints behind added and removed lines
}

// frog builds one variant. Each ink starts from a slot and then walks the ramp
// until it reads on the page, because frog's light slots are mixed for swatches
// and fills and several of them wash out as text.
func frog(dark bool) theme {
	s := frogDark
	if !dark {
		s = frogLight
	}
	t := theme{dark: dark, page: s[pageSlot], ink: s[inkSlot], border: s[surfaceSlot],
		selBg: s[raisedSlot], onAccent: s[pageSlot]}
	comment, muted, accent := s[commentSlot], s[dimSlot], s[greenSlot]
	green, yellow, orange, red := s[cyanSlot], s[yellowSlot], s[orangeSlot], s[redSlot]
	blue, magenta, cyan := s[blueSlot], s[magentaSlot], s[brownSlot]
	if !dark { // the light slots that suit these roles best, before the walk
		blue, magenta, cyan = s[magentaSlot], s[brownSlot], s[blueSlot]
	}
	ink := func(c string) string { return readable(c, t.page, dark) }
	t.comment, t.muted, t.accent = ink(comment), ink(muted), ink(accent)
	t.green, t.yellow, t.orange, t.red = ink(green), ink(yellow), ink(orange), ink(red)
	t.blue, t.magenta, t.cyan = ink(blue), ink(magenta), ink(cyan)
	t.addBg = mix(t.page, t.green, 0.12)
	t.delBg = mix(t.page, t.red, 0.14)
	return t
}

// The colours and styles the app draws with. applyTheme fills them in, and every
// draw reads them at render time, so switching costs a repaint and no reflow.
var (
	cAccent                 lipgloss.Color
	cMuted                  lipgloss.Color
	cGreen                  lipgloss.Color
	cYellow                 lipgloss.Color
	cRed                    lipgloss.Color
	cBlue                   lipgloss.Color
	cBorder                 lipgloss.Color
	cSelBg                  lipgloss.Color
	cPage                   lipgloss.Color
	cOnAccent               lipgloss.Color
	cDiffAddBg              lipgloss.Color
	cDiffDelBg              lipgloss.Color
	sMuted, sAccent         lipgloss.Style
	sGreen, sYellow, sRed   lipgloss.Style
	sBlue, sBold, sItalic   lipgloss.Style
	sBorder                 lipgloss.Style
	sUserBar, sTab, sTabSel lipgloss.Style
	// sFaint is a label for the pane that does not have the keyboard: the grey of
	// sMuted taken down a stop, so the focused pane reads first
	sFaint lipgloss.Style
	// sTabNow is the focused tab on tmux's status line: the terminal's own green,
	// the colour tmux paints it with, so the line reads as the window you are in
	sTabNow lipgloss.Style
)

// applyTheme points the palette at one variant and rebuilds the styles drawn
// from it.
func applyTheme(dark bool) {
	t := frog(dark)
	cAccent = lipgloss.Color(t.accent)
	cMuted = lipgloss.Color(t.muted)
	cGreen = lipgloss.Color(t.green)
	cYellow = lipgloss.Color(t.yellow)
	cRed = lipgloss.Color(t.red)
	cBlue = lipgloss.Color(t.blue)
	cBorder = lipgloss.Color(t.border)
	cSelBg = lipgloss.Color(t.selBg)
	cPage = lipgloss.Color(t.page)
	cOnAccent = lipgloss.Color(t.onAccent)
	cDiffAddBg = lipgloss.Color(t.addBg)
	cDiffDelBg = lipgloss.Color(t.delBg)

	sMuted = lipgloss.NewStyle().Foreground(cMuted)
	sFaint = lipgloss.NewStyle().Foreground(cMuted).Faint(true)
	sAccent = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sGreen = lipgloss.NewStyle().Foreground(cGreen)
	sYellow = lipgloss.NewStyle().Foreground(cYellow)
	sRed = lipgloss.NewStyle().Foreground(cRed)
	sBlue = lipgloss.NewStyle().Foreground(cBlue)
	sBold = lipgloss.NewStyle().Bold(true)
	sItalic = lipgloss.NewStyle().Foreground(cMuted).Italic(true)
	sBorder = lipgloss.NewStyle().Foreground(cBorder)
	sUserBar = lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).BorderForeground(cAccent).PaddingLeft(1)
	sTabSel = lipgloss.NewStyle().Background(cAccent).Foreground(cOnAccent).Bold(true).Padding(0, 1)
	sTabNow = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Bold(true)
	sTab = lipgloss.NewStyle().Foreground(cMuted).Padding(0, 1)
}

// ---------- where the variant comes from ----------

// tinterStatePath is the file `tinter dark`, `tinter light` and `tinter cycle`
// write their mode to. It is global, so the answer is the same from any folder.
func tinterStatePath() string {
	if path := os.Getenv("TINTER_STATE"); path != "" {
		return path
	}
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		return filepath.Join(xdg, "tinter", "mode")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state", "tinter", "mode")
}

// tinterMode is the mode tinter applied last, or an empty string when it never
// ran here. tinter outranks the terminal, which only guesses at its own
// background and can't know about a light theme on a dark terminal.
func tinterMode() string {
	path := tinterStatePath()
	if path == "" {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return modeOf(strings.TrimSpace(string(raw)))
}

// modeOf keeps the two modes tinter writes and drops anything else.
func modeOf(mode string) string {
	if mode == "dark" || mode == "light" {
		return mode
	}
	return ""
}

// themeDark picks the variant: the setting if it pins one, else what tinter
// applied, else what the terminal reports.
func themeDark(prefs *Config, tinter string) bool {
	switch prefs.Theme.Mode {
	case "dark":
		return true
	case "light":
		return false
	}
	switch tinter {
	case "dark":
		return true
	case "light":
		return false
	}
	return lipgloss.HasDarkBackground()
}

// wantDark is the variant to draw now, including a flip made in this session.
func (m Model) wantDark() bool {
	if m.themeFlip != nil {
		return *m.themeFlip
	}
	return themeDark(m.prefs, m.tinter)
}

// checkThemeMode repaints when tinter applied another mode, so a `tinter cycle`
// in a shell reaches this window within a second.
func (m *Model) checkThemeMode() {
	mode := tinterMode()
	if mode == m.tinter {
		return
	}
	m.tinter = mode
	m.themeFlip = nil // tinter has the last word again
	m.useTheme(m.wantDark())
}

// useTheme draws every frame from the other variant. Moving to a variant is
// cheap: the styles and the renderers are rebuilt, the layout stays.
func (m *Model) useTheme(dark bool) {
	m.dark = dark
	applyTheme(dark)
	m.render.SetDark(dark)
	m.input.FocusedStyle.Prompt = sAccent
	m.input.BlurredStyle.Prompt = sMuted
	m.spin.Style = sYellow
	m.refreshViewport()
}

// themeCycledMsg reports the result of the tinter run behind ctrl+t.
type themeCycledMsg struct{ err error }

// cycleTinter asks tinter for the other mode, so the whole desktop follows this
// window instead of only this window following the desktop.
func cycleTinter() tea.Cmd {
	path, err := exec.LookPath("tinter")
	if err != nil {
		return nil
	}
	return func() tea.Msg {
		return themeCycledMsg{err: exec.Command(path, "cycle").Run()}
	}
}

// toggleTheme (ctrl+t) switches the light and dark variant. The mode belongs to
// tinter, so the app asks it to cycle and picks the new mode up from its state
// file. Without a tinter to ask, the flip lasts for this session.
func (m Model) toggleTheme() (tea.Model, tea.Cmd) {
	dark := !m.dark
	m.useTheme(dark)
	name := map[bool]string{true: "dark", false: "light"}[dark]

	if _, err := exec.LookPath("tinter"); err == nil && m.prefs.Theme.Mode == "auto" {
		m.setStatus(fmt.Sprintf("Theme: frog %s · tinter cycle", name), false)
		return m, cycleTinter()
	}
	m.themeFlip = &dark
	if mode := m.prefs.Theme.Mode; mode != "auto" {
		m.setStatus(fmt.Sprintf("Theme: frog %s for this session · set to %s in the settings", name, mode), false)
		return m, nil
	}
	m.setStatus("Theme: frog "+name, false)
	return m, nil
}

// ---------- colours ----------

// readable walks c toward the far end of the ramp until it clears 4.5:1 against
// the page, the ratio WCAG asks of body text.
func readable(c, page string, dark bool) string {
	target := "#000000"
	if dark {
		target = "#ffffff"
	}
	for range 60 {
		if contrast(c, page) >= 4.5 {
			break
		}
		c = mix(c, target, 0.04)
	}
	return c
}

// mix blends b into a by t: 0 keeps a, 1 gives b.
func mix(a, b string, t float64) string {
	ar, ag, ab := rgb(a)
	br, bg, bb := rgb(b)
	return hexOf(ar+(br-ar)*t, ag+(bg-ag)*t, ab+(bb-ab)*t)
}

// contrast is the WCAG ratio between two colours, from 1 (alike) to 21 (black
// on white).
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// luminance is the WCAG relative luminance of a hex colour.
func luminance(c string) float64 {
	r, g, b := rgb(c)
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

// linear undoes the sRGB gamma curve on one channel.
func linear(v float64) float64 {
	if v <= 0.03928 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// rgb reads a #rrggbb colour as three channels between 0 and 1, and reads
// anything else as black so a typo renders instead of panicking.
func rgb(c string) (float64, float64, float64) {
	if len(c) != 7 || c[0] != '#' {
		return 0, 0, 0
	}
	v, err := strconv.ParseUint(c[1:], 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255
}

// hexOf writes three channels back out as #rrggbb.
func hexOf(r, g, b float64) string {
	clamp := func(v float64) uint32 {
		return uint32(min(255, max(0, v*255+0.5)))
	}
	return fmt.Sprintf("#%02x%02x%02x", clamp(r), clamp(g), clamp(b))
}

// ---------- code and markdown ----------

// tokenInk is one chroma token's colour and attributes.
type tokenInk struct {
	fg, bg string
	bold   bool
	italic bool
}

// frogTokens maps chroma's token types to frog. It lists the groups chroma walks
// up, so a lexer's finer tokens inherit a colour without a line each.
func frogTokens(t theme) map[chroma.TokenType]tokenInk {
	return map[chroma.TokenType]tokenInk{
		chroma.Text:                {fg: t.ink},
		chroma.Error:               {fg: t.page, bg: t.red},
		chroma.Comment:             {fg: t.comment, italic: true},
		chroma.CommentPreproc:      {fg: t.comment},
		chroma.Keyword:             {fg: t.magenta, bold: true},
		chroma.KeywordNamespace:    {fg: t.magenta},
		chroma.KeywordType:         {fg: t.blue},
		chroma.Operator:            {fg: t.orange},
		chroma.Punctuation:         {fg: t.muted},
		chroma.Name:                {fg: t.ink},
		chroma.NameBuiltin:         {fg: t.cyan},
		chroma.NameTag:             {fg: t.red},
		chroma.NameAttribute:       {fg: t.yellow},
		chroma.NameClass:           {fg: t.yellow},
		chroma.NameConstant:        {fg: t.orange},
		chroma.NameDecorator:       {fg: t.magenta},
		chroma.NameFunction:        {fg: t.blue},
		chroma.LiteralString:       {fg: t.green},
		chroma.LiteralStringEscape: {fg: t.cyan},
		chroma.LiteralNumber:       {fg: t.orange},
		chroma.GenericDeleted:      {fg: t.red},
		chroma.GenericInserted:     {fg: t.green},
		chroma.GenericEmph:         {italic: true},
		chroma.GenericStrong:       {bold: true},
		chroma.GenericSubheading:   {fg: t.muted, bold: true},
	}
}

// frogChromaName is the name glamour looks a markdown code block up by. It
// differs per variant because a chroma style name is registered once, so the
// first one would win for the whole session.
func frogChromaName(dark bool) string {
	if dark {
		return "frog-dark"
	}
	return "frog-light"
}

// frogChroma turns the token map into the chroma style for the code in tool
// calls, and registers it for glamour to draw fenced code with the same colours.
func frogChroma(t theme) *chroma.Style {
	name := frogChromaName(t.dark)
	if style, ok := cstyles.Registry[name]; ok {
		return style
	}
	b := chroma.NewStyleBuilder(name)
	for tt, ink := range frogTokens(t) {
		var entry []string
		if ink.fg != "" {
			entry = append(entry, ink.fg)
		}
		if ink.bg != "" {
			entry = append(entry, "bg:"+ink.bg)
		}
		if ink.bold {
			entry = append(entry, "bold")
		}
		if ink.italic {
			entry = append(entry, "italic")
		}
		if len(entry) > 0 {
			b.Add(tt, strings.Join(entry, " "))
		}
	}
	style, err := b.Build()
	if err != nil {
		return cstyles.Fallback
	}
	cstyles.Register(style)
	return style
}

// markdownStyles is glamour's config in frog. Body text keeps the terminal's own
// foreground, because the terminal already wears the theme, and only what
// glamour would otherwise invent is set here.
func markdownStyles(dark bool) ansi.StyleConfig {
	t := frog(dark)
	style := styles.DarkStyleConfig
	if !dark {
		style = styles.LightStyleConfig
	}
	style.Document.Color = nil
	style.Heading.Color = colorPtr(t.accent)
	style.H1.Color, style.H1.BackgroundColor = colorPtr(t.page), colorPtr(t.accent)
	style.H6.Color = colorPtr(t.muted)
	style.Link.Color, style.Link.Underline = colorPtr(t.accent), boolPtr(true)
	style.LinkText.Color = colorPtr(t.blue)
	style.Image.Color = colorPtr(t.accent)
	style.ImageText.Color = colorPtr(t.muted)
	style.HorizontalRule.Color = colorPtr(t.border)
	style.Code.Color, style.Code.BackgroundColor = colorPtr(t.magenta), colorPtr(t.selBg)
	style.CodeBlock.Chroma = nil
	style.CodeBlock.Theme = frogChromaName(dark)
	return style
}

// colorPtr and boolPtr fill glamour's optional fields, which are pointers so
// that "not set" and "set to zero" stay apart.
func colorPtr(s string) *string { return &s }

func boolPtr(b bool) *bool { return &b }
