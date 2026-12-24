package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The settings of a build that used the platform's own directory move to the XDG
// one, and a file already there wins.
func TestMoveOldFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	old := filepath.Join(home, "Library", "Application Support", "paseo-tui")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "config.toml"), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "state.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	moveOldFiles()
	if b, err := os.ReadFile(configPath()); err != nil || string(b) != "x = 1\n" {
		t.Fatalf("config: %q %v", b, err)
	}
	if !strings.HasSuffix(configPath(), "/.config/paseo-tui/config.toml") {
		t.Fatalf("config lands at %s", configPath())
	}
	if !strings.HasSuffix(statePath(), "/.local/state/paseo-tui/state.json") {
		t.Fatalf("state lands at %s", statePath())
	}
	if _, err := os.Stat(statePath()); err != nil {
		t.Fatalf("state: %v", err)
	}

	// a second run leaves what is there alone
	if err := os.WriteFile(filepath.Join(old, "config.toml"), []byte("x = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	moveOldFiles()
	if b, _ := os.ReadFile(configPath()); string(b) != "x = 1\n" {
		t.Fatalf("config was overwritten: %q", b)
	}
}

// State kept beside the settings moves to the state directory.
func TestStateMovesOutOfConfigDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir(), "state.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	moveOldFiles()
	if _, err := os.Stat(statePath()); err != nil {
		t.Fatalf("state did not move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(configDir(), "state.json")); !os.IsNotExist(err) {
		t.Fatal("state is in both places")
	}
}

// The environment wins when it names an absolute path, and is ignored when it does not.
func TestXDGDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	if got, want := configPath(), filepath.Join(home, "cfg", "paseo-tui", "config.toml"); got != want {
		t.Fatalf("config at %s, want %s", got, want)
	}
	t.Setenv("XDG_CONFIG_HOME", "relative/nonsense")
	if got, want := configPath(), filepath.Join(home, ".config", "paseo-tui", "config.toml"); got != want {
		t.Fatalf("a relative path was taken: %s", got)
	}
}
