package main

// The bytes behind the pictures in the transcript. A reference names a path, and
// the bytes come from this machine when the file is here, or from the daemon's
// machine when the agent runs somewhere else, which is where Paseo keeps the
// images it hands to a provider.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type imageStore struct {
	bytes    map[string][]byte
	pending  map[string]time.Time // reads on their way, and when each started
	failed   map[string]int       // how often a picture was refused, by both machines
	refused  map[string]time.Time // when it was last refused
	blocks   map[string][]string  // drawn blocks, by path, generation and size
	escapes  map[string]string    // encoded cell escapes, by content, cells and id
	sized_   map[string]sized     // a picture at the width of the cells it fills
	onForget func(int)            // told the id of a picture evicted from the store
	ids      map[int]bool         // the ids handed to the terminal, to take them back at exit
	digests  map[string]string    // enough of each picture to tell a repeat of it from another
	gen      int                  // how many times the pictures have changed, for a frame that must notice
	order    []string             // the paths as they were added, for dropping the oldest
	total    int                  // the bytes held
	origin   map[string]string    // the file a picture was read from, where that is known
}

const (
	// maxHeldBytes is how much of the terminal's memory the pictures may take. A
	// transcript scrolled through for a while would otherwise keep every screenshot
	// it ever showed.
	maxHeldBytes = 96 << 20
	// maxImageReads is how many pictures are asked for at once. One bridge carries
	// them, and a transcript that scrolls into twenty screenshots should not open
	// twenty transfers to find the daemon slower than the timeout.
	maxImageReads = 4
	// imageReadCall is how long one read is waited for, and it is shorter than
	// imageReadWait so a read that is merely slow is not asked for twice.
	imageReadCall = 60 * time.Second
	// imageReadWait is how long a read may be silent before it is asked for again.
	// A read that answers after this is still taken: the store keeps one picture per
	// path, and the second answer finds the first already there.
	imageReadWait = 75 * time.Second
	// imageRetryWait is how long a picture both machines refused is left alone, and
	// maxImageTries how often it is asked for at all.
	imageRetryWait = 20 * time.Second
	maxImageTries  = 3
)

func newImageStore() *imageStore {
	return &imageStore{
		bytes:   map[string][]byte{},
		pending: map[string]time.Time{},
		failed:  map[string]int{},
		refused: map[string]time.Time{},
		blocks:  map[string][]string{},
		escapes: map[string]string{},
		ids:     map[int]bool{},
		digests: map[string]string{},
		sized_:  map[string]sized{},
		origin:  map[string]string{},
	}
}

func (s *imageStore) has(path string) bool { _, ok := s.bytes[path]; return ok }

// noteOrigin records the file a picture was read from: paseo stores what a tool reads as
// an attachment of its own, and the path the tool named is the one on the agent's machine,
// which is what a reader recognises.
func (s *imageStore) noteOrigin(picture, source string) {
	if picture == "" || source == "" || picture == source || s.origin[picture] == source {
		return
	}
	if strings.Contains(source, paseoAttachments) {
		return
	}
	s.origin[picture] = source
}

// originOf is the file a picture was read from, or "" when the transcript never said.
func (s *imageStore) originOf(picture string) string { return s.origin[picture] }

// sameBytes is whether two paths hold the same picture, which is what a message that
// names one screenshot by its local path and again by the path the agent has comes to.
// Both are known only once the bytes are, so an unanswered pair is not the same.
func (s *imageStore) sameBytes(a, b string) bool {
	da, oka := s.digests[a]
	db, okb := s.digests[b]
	return oka && okb && da == db
}

// generation names the bytes a path holds now. A cache keyed by length alone hands
// back a drawing of the picture that was there before a screenshot was overwritten.
func (s *imageStore) generation(path string) string {
	if d, ok := s.digests[path]; ok {
		return d
	}
	return strconv.Itoa(len(s.bytes[path]))
}

// shortDigest names a picture's content, for a cache key that must notice new bytes
// at the same length.
func shortDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// digestOf is enough of a picture to tell it from another: its length and the start of
// it, which is a great deal cheaper than hashing megabytes on the render path.
func digestOf(data []byte) string {
	h := fnv.New64a()
	h.Write(data[:min(len(data), 8192)])
	return fmt.Sprintf("%d:%d", h.Sum64(), len(data))
}

// arriving is whether a picture is still coming, which is what decides if a place
// should be kept for it: one that both machines refused often enough is not going to
// fill the rows, so it gets none of them.
func (s *imageStore) arriving(path string) bool {
	return s.failed[path] < maxImageTries
}

// claimable is whether a picture is worth a read now: not here, not on its way,
// not waiting out a refusal, and not given up on. A read that has gone quiet for
// imageReadWait is taken to have been lost and is asked for again, which is what a
// transcript stuck behind a blank block needs.
func (s *imageStore) claimable(path string) bool {
	if s.has(path) || s.failed[path] >= maxImageTries {
		return false
	}
	if at, ok := s.pending[path]; ok && time.Since(at) < imageReadWait {
		return false
	}
	if at, ok := s.refused[path]; ok && time.Since(at) < imageRetryWait {
		return false
	}
	return true
}

// start marks a picture as on its way, so it is not asked for twice.
func (s *imageStore) start(path string) { s.pending[path] = time.Now() }

// claim is claimable and start together.
func (s *imageStore) claim(path string) bool {
	if !s.claimable(path) {
		return false
	}
	s.start(path)
	return true
}

// inFlight is how many pictures are being read now.
func (s *imageStore) inFlight() int { return len(s.pending) }

// shownSize is the picture at the width a terminal can use, worked out while the
// bytes are on their way rather than in the middle of a frame.
func shownSize(data []byte) []byte {
	small, _, _ := shrinkPNG(data, shownWidth)
	return small
}

func (s *imageStore) add(path string, data []byte) {
	imageLogf("add %s, %d bytes", terse(path), len(data))
	s.digests[path] = digestOf(data)
	s.gen++ // a frame built before these bytes is not the frame these bytes need
	delete(s.pending, path)
	delete(s.refused, path)
	s.failed[path] = 0
	if len(data) == 0 || len(data) > maxImageBytes {
		s.failed[path] = maxImageTries
		return
	}
	if _, ok := s.bytes[path]; !ok {
		s.order = append(s.order, path)
		s.total += len(data)
	}
	s.bytes[path] = data
	// new bytes are a new picture even at the same length: nothing made from the old
	// ones may answer for them
	for k := range s.sized_ {
		if strings.HasPrefix(k, path+":") {
			delete(s.sized_, k)
		}
	}
	s.escapes = map[string]string{}
	s.evict()
}

// evict drops the pictures that came in first, so a long session's transcript does
// not hold every screenshot it ever showed. The disk cache has them back in a read.
func (s *imageStore) evict() {
	for s.total > maxHeldBytes && len(s.order) > 1 {
		old := s.order[0]
		s.order = s.order[1:]
		if data, ok := s.bytes[old]; ok {
			s.total -= len(data)
			delete(s.bytes, old)
			if s.onForget != nil {
				s.onForget(imageIDFor(old)) // its pixels belong to nobody now
			}
		}
	}
}

// ---------- the disk cache ----------

// cachePath is where a picture's bytes are kept between runs, named after the path
// they belong to. A screenshot on another machine is fetched once, not once a
// session, and a picture that is here already is read from the file itself.
func cachePath(path string) string {
	dir := join(cacheDir(), "images")
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(path))
	return filepath.Join(dir, hex.EncodeToString(sum[:16]))
}

func readCached(path string) []byte {
	name := cachePath(path)
	if name == "" {
		return nil
	}
	b, err := os.ReadFile(name)
	if err != nil || len(b) == 0 || len(b) > maxImageBytes {
		return nil
	}
	return b
}

func writeCached(path string, data []byte) {
	name := cachePath(path)
	if name == "" || len(data) == 0 || len(data) > maxImageBytes {
		return
	}
	if os.MkdirAll(filepath.Dir(name), 0o755) != nil {
		return
	}
	_ = os.WriteFile(name, data, 0o644)
}

func (s *imageStore) refuse(path string) {
	imageLogf("refused %s, %d so far", terse(path), s.failed[path]+1)
	delete(s.pending, path)
	s.failed[path]++
	s.refused[path] = time.Now()
}

// block is the half-block drawing of a picture, made once per size and kept.
func (s *imageStore) block(path string, cols, rows int) []string {
	data, ok := s.bytes[path]
	if !ok {
		return nil
	}
	key := path + ":" + s.generation(path) + ":" + strconv.Itoa(cols) + "x" + strconv.Itoa(rows)
	if lines, ok := s.blocks[key]; ok {
		return lines
	}
	if len(s.blocks) >= 64 { // pictures scrolled away from are not worth the memory
		s.blocks = map[string][]string{}
	}
	lines := imageLines(data, cols, rows)
	s.blocks[key] = lines
	return lines
}

// cellEscape is the escape that hands a picture to the terminal and makes a virtual
// placement of it for the transcript's placeholder cells. The key says which
// generation it is: same picture, same cells. The digest makes new bytes a new one,
// even when they are the same length.
func (s *imageStore) cellEscape(path string, cols, rows, id int) (cellKey, string, bool) {
	data, w, h := s.sized(path, cols)
	if len(data) == 0 {
		return cellKey{}, "", false
	}
	key := cellKey{path: path, digest: shortDigest(data), id: id, cols: cols, rows: rows}
	if seq, ok := s.escapes["cell:"+key.String()]; ok {
		return key, seq, true
	}
	s.ids[id] = true
	seq := kittyCellImage(data, w, h, cols, rows, id)
	s.keepEscape("cell:"+key.String(), seq)
	imageLogf("cells %s id=%d %dx%d, %d bytes", terse(path), id, cols, rows, len(data))
	return key, seq, true
}

// nativeEscape is the preview's placement: the picture at the cursor, in the cells it
// was measured to fill, under the id the preview owns. The delete comes first, so an id
// that comes back after a resize or a step forward and back is placed again rather than
// leaving the picture that was there.
func (s *imageStore) nativeEscape(path string, cols, rows int) string {
	data, w, h := s.sized(path, cols)
	if len(data) == 0 {
		return ""
	}
	key := fmt.Sprintf("native:%s:%dx%d:%s", path, cols, rows, shortDigest(data))
	if seq, ok := s.escapes[key]; ok {
		return seq
	}
	s.ids[imageID] = true // so the end of the program takes it away
	seq := kittyDeleteData(imageID) + kittyPlace(data, w, h, cols, rows, imageID)
	s.keepEscape(key, seq)
	imageLogf("preview %s id=%d %dx%d, %d bytes", terse(path), imageID, cols, rows, len(data))
	return seq
}

func (s *imageStore) keepEscape(key, seq string) {
	if len(s.escapes) >= 32 {
		s.escapes = map[string]string{}
	}
	s.escapes[key] = seq
}

// cleanUp takes the pictures out of the terminal. A screen the app has walked away
// from should not keep them, and a terminal that leaves them behind leaves them
// everywhere.
func (s *imageStore) cleanUp(w io.Writer) {
	var b strings.Builder
	for id := range s.ids {
		b.WriteString(kittyDeleteData(id)) // the pixels, not just the placements
	}
	if b.Len() > 0 {
		fmt.Fprint(w, b.String())
	}
	s.ids = map[int]bool{}
	s.escapes = map[string]string{}
}

type imageBytesMsg struct {
	path string
	data []byte
	err  error
}

// fetchImages queues the pictures an entry points at and starts the reads there is
// room for.
func (m *Model) fetchImages(paths []string) tea.Cmd {
	return m.queueImages(paths)
}

// queueImages adds the pictures that are worth asking for and starts as many reads as
// may run at once: the rest wait their turn rather than arriving all at once.
func (m *Model) queueImages(paths []string) tea.Cmd {
	for _, p := range paths {
		if m.images.claimable(p) {
			m.imgQueue = append(m.imgQueue, p)
		}
	}
	return m.nextImage()
}

// nextImage starts one read per free slot.
func (m *Model) nextImage() tea.Cmd {
	var cmds []tea.Cmd
	for len(m.imgQueue) > 0 && m.images.inFlight() < maxImageReads {
		path := m.imgQueue[0]
		m.imgQueue = m.imgQueue[1:]
		if !m.images.claimable(path) {
			continue
		}
		m.images.start(path)
		cmds = append(cmds, m.readImage(path))
	}
	return tea.Batch(cmds...)
}

// readImage asks for one picture's bytes. A picture on this machine is read here, one
// that only the daemon can see is asked for over the bridge, so a session on another
// host shows its screenshots too.
func (m *Model) readImage(path string) tea.Cmd {
	br, path := m.br, path
	cwd := m.render.Cwd
	if p := m.current(); p != nil && p.Cwd != "" {
		cwd = p.Cwd
	}
	return func() tea.Msg {
		if data, err := os.ReadFile(path); err == nil {
			return imageBytesMsg{path: path, data: shownSize(data)}
		}
		if data := readCached(path); data != nil {
			return imageBytesMsg{path: path, data: shownSize(data)}
		}
		if br == nil {
			return imageBytesMsg{path: path, err: os.ErrNotExist}
		}
		data, err := br.Call("readImage", map[string]any{"path": path, "cwd": cwd}, imageReadCall)
		var res struct {
			Data string `json:"data"`
		}
		if err == nil {
			err = json.Unmarshal(data, &res)
		}
		if err != nil {
			return imageBytesMsg{path: path, err: err}
		}
		raw, err := base64.StdEncoding.DecodeString(res.Data)
		if err == nil {
			writeCached(path, raw) // the next start reads it instead of asking again
			raw = shownSize(raw)
		}
		return imageBytesMsg{path: path, data: raw, err: err}
	}
}

// visibleImagePaths is the pictures whose lines are near the window: one screen
// above, two below. A transcript of a hundred screenshots should not read a
// hundred files to show the six that are on the screen.
func (m *Model) visibleImagePaths() []string {
	if m.images == nil || len(m.render.Spans) == 0 {
		return nil
	}
	top := m.vp.YOffset - m.vp.Height
	bottom := m.vp.YOffset + 2*m.vp.Height
	var out []string
	seen := map[string]bool{}
	for _, sp := range m.render.Spans {
		if sp.End < top || sp.Start > bottom {
			continue
		}
		for _, p := range m.render.entryImages(sp.Entry) {
			if seen[p] || m.images.has(p) {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// imagesNow asks for the pictures the frame just made room for.
func (m *Model) imagesNow() tea.Cmd {
	paths := m.wantImages
	m.wantImages = nil
	return m.queueImages(paths) // and one more read for every slot a picture just left
}
