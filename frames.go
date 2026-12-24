package main

// What the terminal has been given, and what a frame still owes it.
//
// A frame is built on every message, but Bubble Tea buffers the last one and writes
// it from another goroutine. Bookkeeping done while building a frame is therefore a
// promise about bytes that may never be written: build two frames quickly and the
// first is dropped, taking its transmission with it. So the session keeps two sets.
//
// delivered is what a written frame has put in the terminal. Until a frame is
// written, its transmissions and deletions are still owed, and the next frame
// carries them again. A frame says which one it is with an invisible final escape,
// and the output filter reports the frames it actually writes. Only then does the
// session move them to delivered.
//
// Everything here runs under one lock: frames are built on the event goroutine and
// acknowledged on the renderer's.

import (
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// imageIDFor is the protocol id of a picture. The same picture keeps its id, so new
// bytes or a new size replace it rather than stacking a copy.
func imageIDFor(path string) int {
	h := fnv.New32a()
	h.Write([]byte(path))
	return 20001 + int(h.Sum32()%40000)
}

// String names a picture, its generation and its cells.
func (k cellKey) String() string {
	return fmt.Sprintf("%d:%s:%dx%d:%s", k.id, k.path, k.cols, k.rows, k.digest)
}

// frameMark is the invisible escape that names a frame to the writing side. OSC 9999
// is nobody's, so a terminal ignores it and nothing on screen changes.
const frameMark = "\x1b]9999;%d\x07"

var frameMarkRE = regexp.MustCompile(`\x1b\]9999;(\d+)\x07`)

// cellKey is one picture at the cells it was made for. The digest is the content, so
// new bytes for the same path invalidate a transmission even at the same length.
type cellKey struct {
	path     string
	digest   string
	id, cols int
	rows     int
}

// frameCommit says what one built frame asks the terminal for, so a write of that
// frame can make it true.
type frameCommit struct {
	seq     int
	sends   map[int]cellKey
	deletes []int
}

type imageSession struct {
	mu        sync.Mutex
	delivered map[int]cellKey // one generation per id, the one the terminal holds
	dead      map[int]bool    // data to delete, kept until a frame carrying it is written
	deadOrder []int
	closed    bool // shutting down: deletions only, never new data

	lastScreen string
	lastMode   transcriptProtocol
	lastGen    int // the pictures the last frame was drawn from
	lastFrame  string

	pending []frameCommit
	seq     int
}

func newImageSession() *imageSession {
	return &imageSession{delivered: map[int]cellKey{}, dead: map[int]bool{}}
}

// deleteData queues a picture's pixels for removal. Data, not just the placement: an
// id that is reused must not leave the old picture behind it.
func (s *imageSession) deleteData(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queueDelete(id)
}

func (s *imageSession) queueDelete(id int) {
	s.lastScreen = "" // what is owed changed, so the next frame is not the last one
	delete(s.delivered, id)
	if s.dead[id] {
		return
	}
	s.dead[id] = true
	s.deadOrder = append(s.deadOrder, id)
}

// dropAll queues every picture the terminal holds and forgets it, for a change of
// rendering mode: the cells that showed them are gone, and the mode owns new ones.
func (s *imageSession) dropAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastScreen = ""
	for id := range s.delivered {
		s.queueDelete(id)
	}
	s.delivered = map[int]cellKey{}
}

// forget clears the bookkeeping without writing anything, for the end of the
// program, where the store takes the terminal down with it.
func (s *imageSession) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dead, s.deadOrder = map[int]bool{}, nil
	s.delivered = map[int]cellKey{}
	s.lastScreen = ""
}

// close stops new pictures for good and queues every picture the terminal holds.
// Frames after it carry deletions and nothing else.
func (s *imageSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.delivered {
		s.queueDelete(id)
	}
	s.delivered = map[int]cellKey{}
	s.closed = true
	s.lastScreen = ""
}

// flushNow writes the queued deletions straight to w, for the end of the program,
// where there is no frame left to carry them. It is safe to call more than once.
func (s *imageSession) flushNow(w io.Writer) {
	s.mu.Lock()
	var b strings.Builder
	for _, id := range s.deadOrder {
		b.WriteString(kittyDeleteData(id))
	}
	s.dead, s.deadOrder = map[int]bool{}, nil
	s.delivered = map[int]cellKey{}
	s.mu.Unlock()
	if b.Len() > 0 {
		fmt.Fprint(w, b.String())
	}
}

// frame is the screen with whatever it still owes the terminal around it. Building
// the same frame twice returns the same bytes, so a second View cannot drop the
// escapes of the first.
func (s *imageSession) frame(store *imageStore, mode transcriptProtocol, screen string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	gen := 0
	if store != nil {
		gen = store.gen
	}
	// a placeholder cell says nothing about the bytes behind it, so new bytes at the
	// same path and size leave the screen identical and the picture old
	if screen == s.lastScreen && mode == s.lastMode && gen == s.lastGen {
		return s.lastFrame
	}

	var prefix strings.Builder
	for _, id := range s.deadOrder {
		prefix.WriteString(kittyDeleteData(id))
	}

	sends := map[int]cellKey{}
	body := screen
	if !s.closed && store != nil && mode == transcriptKittyCells {
		body = cellsFrame(store, screen, sends, &prefix, s.delivered)
	}

	s.seq++
	s.lastScreen, s.lastMode, s.lastGen = screen, mode, gen
	s.lastFrame = prefix.String() + body + fmt.Sprintf(frameMark, s.seq)
	s.pending = append(s.pending, frameCommit{seq: s.seq, sends: sends, deletes: append([]int(nil), s.deadOrder...)})
	if len(s.pending) > 8 {
		s.pending = s.pending[len(s.pending)-8:]
	}
	return s.lastFrame
}

// cellsFrame hands over the pictures whose cells are in the frame, ahead of the
// cells themselves, and reports what it asked for.
//
// A picture the terminal already holds under this id is deleted first when its
// bytes or its cells changed: the id names one picture, and a transmission that
// reuses it should not be the only thing standing between the old pixels and the
// new ones.
func cellsFrame(store *imageStore, screen string, sends map[int]cellKey, prefix *strings.Builder, delivered map[int]cellKey) string {
	seen := map[int]bool{}
	for _, line := range strings.Split(screen, "\n") {
		for _, hit := range parseImageMarks(line) {
			cols, rows := placeholderSize(hit.cols, hit.rows)
			id := imageIDFor(hit.path)
			if seen[id] {
				continue
			}
			seen[id] = true
			key, seq, ok := store.cellEscape(hit.path, cols, rows, id)
			if !ok || delivered[id] == key {
				continue
			}
			if _, held := delivered[id]; held {
				prefix.WriteString(kittyDeleteData(id))
			}
			prefix.WriteString(seq)
			sends[id] = key
		}
	}
	return screen
}

// flushed carries out what the frame with this sequence asked for, and every older
// frame with it: a later frame was built without those promises already kept, so it
// carries them too, and the write that mattered is the newest one.
func (s *imageSession) flushed(seq int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	kept := s.pending[:0]
	for _, p := range s.pending {
		if p.seq > seq {
			kept = append(kept, p)
			continue
		}
		for id, key := range p.sends {
			s.delivered[id] = key // a later send for the id replaces the generation
			changed = true
		}
		for _, id := range p.deletes {
			if s.dead[id] {
				changed = true
			}
			delete(s.dead, id)
		}
	}
	s.pending = kept
	if changed {
		s.lastScreen = "" // the next frame owes less than the one just written
	}
	s.deadOrder = s.deadOrder[:0]
	for id := range s.dead {
		s.deadOrder = append(s.deadOrder, id)
	}
}

// writer is the output Bubble Tea should write through, so a frame that reaches the
// terminal can be acknowledged. Without it, delivery is a guess.
//
// A file stays a file. Bubble Tea asks its output for a size and puts it in raw mode,
// and it only does that for something with a descriptor: hand it a plain writer and
// the window is never sized, so nothing is drawn at all.
//
// A write that fails, or that stops short, acknowledges nothing: the terminal did not
// get the picture, and the frame that follows carries it again.
func (s *imageSession) writer(w io.Writer) io.Writer {
	if f, ok := w.(*os.File); ok {
		return frameFile{File: f, s: s}
	}
	return frameWriter{w: w, s: s}
}

// cleanUpImages takes every picture out of the terminal at the end of the program,
// and is safe to call more than once. The session is closed first, so the frame built
// after this cannot ask for a new one.
func (m Model) cleanUpImages(w io.Writer) {
	if m.session != nil {
		m.session.close()
		m.session.flushNow(w) // ids the store has already forgotten
	}
	if m.images != nil {
		m.images.cleanUp(w)
	}
	if m.session != nil {
		m.session.forget()
	}
}

// frameWriter reports every frame Bubble Tea actually writes.
type frameWriter struct {
	w io.Writer
	s *imageSession
}

func (f frameWriter) Write(p []byte) (int, error) { return f.ack(p, f.w) }

func (f frameWriter) ack(p []byte, w io.Writer) (int, error) {
	n, err := w.Write(p)
	if err != nil || n != len(p) {
		return n, err // a short write delivered nothing that can be relied on
	}
	for _, m := range frameMarkRE.FindAllSubmatch(p, -1) {
		if seq, e := strconv.Atoi(string(m[1])); e == nil {
			f.s.flushed(seq)
		}
	}
	return n, err
}

// frameFile is an output file that acknowledges the frames written through it. It
// answers for a descriptor and a name like the file it wraps, so the program can size
// the window and set the terminal up.
type frameFile struct {
	*os.File
	s *imageSession
}

func (f frameFile) Write(p []byte) (int, error) {
	return frameWriter{s: f.s}.ack(p, f.File)
}
