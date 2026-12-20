package main

import (
	"os"
	"testing"
)

// TestFrogReads checks every ink of both variants against the page it sits on.
// frog's light slots are mixed for swatches and fills, so a slot that reads fine
// as a block of colour can still wash out as a line of text.
func TestFrogReads(t *testing.T) {
	for _, dark := range []bool{true, false} {
		th := frog(dark)
		name := map[bool]string{true: "dark", false: "light"}[dark]
		inks := map[string]string{
			"ink": th.ink, "comment": th.comment, "muted": th.muted, "accent": th.accent,
			"green": th.green, "yellow": th.yellow, "orange": th.orange, "red": th.red,
			"blue": th.blue, "magenta": th.magenta, "cyan": th.cyan,
		}
		for role, ink := range inks {
			if got := contrast(ink, th.page); got < 4.5 {
				t.Errorf("%s %s %s on %s reads only %.2f:1", name, role, ink, th.page, got)
			}
		}
		// the selected tab and a markdown heading paint text on the accent
		if got := contrast(th.onAccent, th.accent); got < 4.5 {
			t.Errorf("%s %s on the accent %s reads only %.2f:1", name, th.onAccent, th.accent, got)
		}
	}
}

// TestContrast checks the ratio against the two ends of the scale.
func TestContrast(t *testing.T) {
	if got := contrast("#000000", "#ffffff"); got < 20.9 || got > 21.1 {
		t.Errorf("black on white = %.2f, want 21", got)
	}
	if got := contrast("#f4f3ec", "#f4f3ec"); got != 1 {
		t.Errorf("a colour on itself = %.2f, want 1", got)
	}
	if got := contrast("garbage", "#000000"); got != 1 {
		t.Errorf("an unreadable colour = %.2f, want black on black", got)
	}
}

// TestMix checks both ends of a blend and that it keeps the hex shape.
func TestMix(t *testing.T) {
	if got := mix("#000000", "#ffffff", 0); got != "#000000" {
		t.Errorf("t=0 = %s, want the first colour", got)
	}
	if got := mix("#000000", "#ffffff", 1); got != "#ffffff" {
		t.Errorf("t=1 = %s, want the second colour", got)
	}
	if got := mix("#191914", "#e7ff99", 0.5); len(got) != 7 {
		t.Errorf("halfway = %q, want a #rrggbb colour", got)
	}
}

// TestThemeMode checks the variant at start-up: the setting wins, then what
// tinter applied, then the terminal.
func TestThemeMode(t *testing.T) {
	cases := []struct {
		setting, tinter string
		want            bool
	}{
		{"dark", "light", true},
		{"light", "dark", false},
		{"auto", "dark", true},
		{"auto", "light", false},
		{"", "dark", true}, // an empty mode is auto, which is what loadConfig clamps to
	}
	for _, c := range cases {
		prefs := defaultConfig()
		prefs.Theme.Mode = c.setting
		if got := themeDark(prefs, c.tinter); got != c.want {
			t.Errorf("setting %q with tinter %q = %v, want %v", c.setting, c.tinter, got, c.want)
		}
	}
}

// TestTinterMode checks the state file tinter writes, and that anything else in
// it counts as no answer at all rather than as a mode.
func TestTinterMode(t *testing.T) {
	path := t.TempDir() + "/mode"
	t.Setenv("TINTER_STATE", path)

	if got := tinterMode(); got != "" {
		t.Errorf("with no file = %q, want an empty mode", got)
	}
	for contents, want := range map[string]string{
		"dark\n": "dark", "light\n": "light", " light \n": "light", "sepia\n": "", "\n": "",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatalf("write %q: %v", contents, err)
		}
		if got := tinterMode(); got != want {
			t.Errorf("file %q = %q, want %q", contents, got, want)
		}
	}
}
