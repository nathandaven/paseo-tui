package main

// Where paseo-tui keeps its files: the XDG base directories, the same on macOS as
// on Linux. Go's own os.UserConfigDir, os.UserCacheDir and os.UserStateDir name
// ~/Library/... on macOS, which is not where the rest of this machine puts
// anything, and the app would be alone in there.

import (
	"os"
	"path/filepath"
)

// xdgDir is one base directory: the variable when it names an absolute path, which
// is all the specification allows, and the fallback under $HOME otherwise.
func xdgDir(env, fallback string) string {
	if v := os.Getenv(env); filepath.IsAbs(v) {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, fallback)
}

// configDir holds the settings, which a person edits.
func configDir() string { return under(xdgDir("XDG_CONFIG_HOME", ".config")) }

// stateDir holds what the app remembers: the open workspace, the prompt history.
func stateDir() string { return under(xdgDir("XDG_STATE_HOME", filepath.Join(".local", "state"))) }

// cacheDir holds what can be made again: pastes, the unpacked bridge, the update
// check.
func cacheDir() string { return under(xdgDir("XDG_CACHE_HOME", ".cache")) }

func under(base string) string {
	if base == "" {
		return ""
	}
	return filepath.Join(base, "paseo-tui")
}

// join is filepath.Join that answers "" when there is no directory to join to.
func join(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}
