# Pictures in the transcript

A local picture an entry names is drawn under the line that names it, as cells
like any other text. There are two ways to draw one, and neither puts a native
image into a scrolling transcript.

What counts as a picture is a file in paseo's own attachment directory, the one the
harness writes an `Image → file://…` line for, in a message or in a tool's text. The
line itself is not matched: the arrow on it is drawn by whatever renders the text,
so the path is what is looked for, and nothing else in a transcript has that
directory in it. The pictures the platform says a prompt carried count too.

A picture read again later in the transcript is drawn again where it is named, the
way the web UI shows it: a reread is a second place in the transcript, not a repeat
of the first. The same picture named twice inside one entry is drawn once, since
that is one thing said in two ways.

Nothing else is a picture. A path a command printed, a file a tool read and a
markdown image are text. Drawing those held a gap open for a picture that was never
coming.

| Terminal | Transcript | Preview |
|---|---|---|
| Kitty 0.28 or newer, with 24-bit colour | placeholder cells the terminal draws the picture under | the picture, from the kitty graphics protocol |
| Ghostty | half blocks | the picture, from the kitty graphics protocol |
| WezTerm | half blocks | the picture, from the kitty graphics protocol, placed after the frame |
| iTerm2, rio, and every other terminal | half blocks | half blocks |

## Why not a native image in the transcript

The iTerm2 inline escape paints where the cursor stands and keeps no handle to
take the picture back. WezTerm attaches an image to the cells it covers, and
erases it only when those cells are written again, which a renderer that skips
unchanged lines will not do. The escapes were removed for that reason: a picture
that had scrolled away stayed on the screen, and the copies landed over the
message box and the entries beside it.

Half blocks and placeholder cells have no such problem. Both are text. A
redrawn line, a truncated line, a viewport that starts in the middle of a
picture, and copy mode all work because there is nothing outside the cells to
keep in step.

## Clicking one

Every thumbnail records a rectangle while the transcript is rendered: its path,
the content lines it takes and the columns it fills. A left click tests those
rectangles through the sidebar, the transcript's origin and its scroll position,
before text selection gets the event. A click on a picture opens it, and a click
anywhere else selects text as it always did. Hovering does nothing.

The preview is lazygit's popup in shape: ninety per cent of the window each way,
centred, with the transcript still showing at the edges. A share rather than a column
count, so it is the same shape on a wide terminal as on a narrow one.
That still is what keeps the picture safe while it is up. The transcript behind it
does not scroll, nothing arrives on it, and every frame the preview asks for is
byte-identical to the last, so no cell of the picture is written twice.

The border carries both paths: the file the picture was read from on the agent's
machine, an arrow, the name of the copy paseo kept, then the picture's place in the
transcript and its size. A hashed copy is named by its first twelve characters, which
is as much of one as anyone reads. A picture usually has two entries then: the tool that
read it, and the line paseo writes for the copy it kept. The paths a tool named wait in
a queue while the frame is built and are paired with the pictures that follow, in order,
which is the order the harness writes them in.
The keys go under it. `h` and `l`, the arrows, `j` and `k`, and `n` and `p` step
through the pictures in the order the transcript shows them, oldest first, so next
walks down the screen the way reading does. Esc, q, enter, i and I close it, as
does a click beside the picture. The scroll position and the follow
state are put back afterwards. `ctrl+a I` opens the newest picture.

## The terminal's own graphics

The kitty graphics protocol is used everywhere a native picture is drawn, because
it is the only one that can delete a picture again by id. Where the escape goes
depends on what the terminal does with it.

Kitty and Ghostty keep a placement in a layer of its own, so the escape is spliced
into the picture's first row at its own column. It carries `C=1`, so the cursor
stays there while the rest of the row and the rows under it are written as usual.

WezTerm keeps the picture in the cells it covers: `assign_image_to_cells` in
`term/src/terminalstate/image.rs` ends in `cell.attrs_mut().attach_image(img)` and
`set_cell` for every cell the picture spans, and a cell write drops an image that
has no placement id (`VecStorage::set_cell`). A frame is written from the top down,
so the rows under an inline placement are written after it and the picture goes
with them. The frame is therefore written first, with the picture's rows left
blank, and the placement is appended to it: a carriage return, a relative move up
to the picture's row, a relative move across to its column, and the escape. No row
of the screen is named, and nothing is written over the picture afterwards.

The iTerm2 inline escape is refused. It has no delete, and every terminal that
speaks it attaches the picture to the cells under it, which is what left copies of
the picture over the transcript.

Under tmux a placement works only with `set -g allow-passthrough on`, and it then
lands where the outer terminal puts it rather than inside the pane, since the pane's
coordinates mean nothing to the terminal drawing the picture.

## Loading

Four pictures are read at a time, which is what one bridge can carry without the
last of twenty screenshots timing out behind the first. A picture that is refused
is asked for again after twenty seconds, twice, and the transcript holds a place
for it until then: a read can be lost to a busy daemon and answered a moment
later. Only after the third refusal does the place go, since a gap that never
closes is worse than one that closes late.

## The preview's lifecycle

Every way into, through and out of a native preview does the same four things, in
this order:

1. delete the picture's id from the terminal
2. erase the screen and tell the renderer to write every line of the next frame
3. write the frame once, with the escape in it or after it, wherever that terminal
   needs it
4. draw nothing more until the preview changes, since the frame is identical and the
   renderer has nothing to write

That is the case on open, on next and previous, after a resize, on close, and on
quit, where the alternative screen takes the placement with it and `cleanUpImages`
deletes the id as a backstop. A native preview is static while it is up: no
transcript tick, no spinner and no message box change the frame, so no cell of the
picture is rewritten behind it.

## Checked by hand

None of the manual checks for this change have been run yet. The automated tests
cover the hit regions, the click and hover paths, every close path, the scroll and
follow restoration, the frame boundary and the deletions.

Unverified by hand:

- scrolling on WezTerm 20260117, directly and inside tmux 3.8, with no leftover
  pixels over the message box
- the click, hover and every close path in a real terminal
- the WezTerm pass: open, next, previous, resize, close and quit, with a crisp
  picture and no leftover pixels
- selection and copying around a thumbnail
- the kitty pass: transcript scrolling, selection, resize, preview close and quit
