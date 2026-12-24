package main

import (
	"os"
	"strings"
	"testing"
)

// The record is only written when it is asked for, into the cache directory, so a
// session can be replayed from what it says happened.
func TestTheRecordIsWrittenWhenAsked(t *testing.T) {
	isolatedHome(t)
	t.Setenv("PASEO_TUI_DEBUG", "1")
	resetImageLog()

	imageLogf("hello %d", 7)
	data, err := os.ReadFile(join(cacheDir(), "images.log"))
	if err != nil {
		t.Fatalf("no log at %s: %v", join(cacheDir(), "images.log"), err)
	}
	if !strings.Contains(string(data), "hello 7") {
		t.Fatalf("the log says %q", data)
	}
	if !strings.Contains(string(data), "===") {
		t.Fatal("the log does not say where it starts")
	}
}

// Nothing is written when it is turned off: a record of nothing is not worth the
// writes.
func TestTheRecordIsSilentWhenTurnedOff(t *testing.T) {
	t.Setenv("PASEO_TUI_DEBUG", "0")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	resetImageLog()
	imageLogf("not written")
	if _, err := os.Stat(join(cacheDir(), "images.log")); err == nil {
		t.Fatal("a log was written with nothing asking for one")
	}
}

// The record is off unless it is asked for: a session that never mentions the
// variable writes nothing, however the pictures behave.
func TestTheRecordIsOffByDefault(t *testing.T) {
	t.Setenv("PASEO_TUI_DEBUG", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	resetImageLog()
	imageLogf("not written")
	if _, err := os.Stat(join(cacheDir(), "images.log")); err == nil {
		t.Fatal("a log was written without the variable asking for one")
	}
}
