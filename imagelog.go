package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// imageLog records what the pictures did, and only when PASEO_TUI_DEBUG asks for it:
// why one of them stayed away cannot be answered from outside, because the terminal
// says nothing about what it dropped.
var imageLog struct {
	once  sync.Once
	file  *os.File
	gone  bool
	start time.Time
	n     int
}

// imageDebug is whether the record is wanted: off unless PASEO_TUI_DEBUG is set to
// anything but 0, so a variable left at 0, or unset, writes nothing.
func imageDebug() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PASEO_TUI_DEBUG"))) {
	case "", "0", "false", "no", "off":
		return false
	}
	return true
}

// imageLogf writes one line, and never fails: a few hundred of them from a session are
// all that is needed to see what happened.
func imageLogf(format string, args ...any) {
	if !imageDebug() {
		return
	}
	imageLog.once.Do(func() {
		imageLog.start = time.Now()
		os.MkdirAll(cacheDir(), 0o755)
		path := join(cacheDir(), "images.log")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			imageLog.gone = true
			return
		}
		info, err := f.Stat()
		if err == nil && info.Size() > 4<<20 {
			f.Truncate(0) // a session's worth is plenty
		}
		fmt.Fprintf(f, "\n=== %s %s/%s %s\n", time.Now().Format(time.RFC3339),
			runtime.GOOS, runtime.GOARCH, envOr("TERM", "-"))
		imageLog.file = f
	})
	if imageLog.gone || imageLog.file == nil {
		return
	}
	imageLog.n++
	fmt.Fprintf(imageLog.file, "%7.3f %4d %s\n", time.Since(imageLog.start).Seconds(),
		imageLog.n, fmt.Sprintf(format, args...))
}

// envOr is an environment variable, or what to use instead.
func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// terse shortens a path, since the tail of it is what names a screenshot.
func terse(path string) string {
	if len(path) <= 42 {
		return path
	}
	return "…" + path[len(path)-41:]
}

// resetImageLog is for the tests: the record belongs to the run, not the file.
func resetImageLog() {
	if imageLog.file != nil {
		imageLog.file.Close()
	}
	imageLog.once = sync.Once{}
	imageLog.file, imageLog.gone, imageLog.n = nil, false, 0
}
