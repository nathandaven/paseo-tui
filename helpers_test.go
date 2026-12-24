package main

import "testing"

// isolatedHome sends every XDG directory to a temp dir, since the machine running
// the tests sets them, and a test that only moves HOME still writes to the real
// state and cache directories.
func isolatedHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	for _, env := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(env, "")
	}
	return dir
}
