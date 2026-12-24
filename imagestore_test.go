package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// A picture fetched from the daemon is kept on disk, so the next start reads it
// instead of asking the other machine again.
func TestPicturesAreCachedOnDisk(t *testing.T) {
	isolatedHome(t)
	data := mustRead(t, shot(t, 8, 8))
	path := "/home/ubuntu/.paseo/paseo-attachments/abc.png"
	if readCached(path) != nil {
		t.Fatal("something was cached before anything was read")
	}
	writeCached(path, data)
	got := readCached(path)
	if len(got) != len(data) {
		t.Fatalf("%d bytes cached, want %d", len(got), len(data))
	}
	if dir := cacheDir(); !strings.Contains(cachePath(path), dir) {
		t.Fatalf("the cache is at %s, outside %s", cachePath(path), dir)
	}
	if readCached("/other/path.png") != nil {
		t.Fatal("the cache answered for a path it never saw")
	}
}

// Only the pictures near the window are asked for: a transcript of a hundred
// screenshots should not read a hundred files to show the six that are in view.
func TestOnlyNearbyPicturesAreFetched(t *testing.T) {
	m := normalModel()
	m.images = newImageStore()
	m.render.Images = m.images
	m.render.Inline, m.render.ImgRows = true, 4
	m.vp.Width, m.vp.Height = 80, 10
	m.render.SetWidth(78)
	m.prefs.Images.Protocol = "off" // no protocol: blocks, no marks

	far := shot(t, 8, 8)
	near := shot(t, 8, 8)
	tl := &Timeline{}
	tl.push(userEntry(far))
	for range 300 {
		tl.Apply(json.RawMessage(`{"type":"assistant_message","text":"a line of text"}`))
	}
	tl.push(userEntry(near))
	m.timeline = tl
	m.refreshViewport()
	m.vp.GotoBottom()

	got := m.visibleImagePaths()
	if len(got) != 1 || got[0] != near {
		t.Fatalf("asked for %v, want only the picture near the bottom", got)
	}
}
