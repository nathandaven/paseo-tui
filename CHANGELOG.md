# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Plugin composer pills under the message box, on the left, as plain text in the grey the model and the
  keys wear. The daemon hands every client the same compiled plugin bundle the app runs, so the bridge
  evaluates it without the app's views and keeps whatever it registers as a pill: a label and its title,
  in the order the plugins registered them. A bundle gets the real plugin SDK, zod and React, so its
  settings schemas parse and its defaults hold, and an agent handle with the last usage, the agent's own
  updates and a timeline subscription shared by every plugin that follows that agent, which is enough for
  a plugin to measure a turn as it runs. The agent's activity keeps the left of the row, the model and
  the keys the right, and a pill's popover stays in the app where there is somewhere to draw it. A
  plugin the TUI cannot run is left out, and the rest still work.
- Scrolling the transcript up is copy mode, so reading back and copy mode are one state instead of two:
  the wheel, the arrows, `j`/`k` and `pgup` freeze what is on screen and scroll it at once, the text
  holding still under a cursor that walks the screen and stops on the row it runs into: pinned to the
  bottom on the way back, and on the way down a row per line until it reaches the top, where it stays. It
  keeps a cell of its own on the blank rows between turns, so it cannot blink out as the snapshot scrolls.
  A step down past the end of the snapshot is the live tail again, `ctrl+c` leaves copy mode at the bottom
  of the transcript, and `gg` and `G` still reach its first and last line.
- A tmux-style presentation, which is how the app now starts. Instead of a header row, a tab bar and a
  footer, there is a tab bar with a divider row under it: numbered tabs on the left, project, branch, PR,
  diff and the agent's state on the right, cut down rather than wrapped when the window is narrow. The tab
  you are in is bold in the terminal's own green, the colour tmux paints it with. The transcript and the
  shells get the rest of the window. The message input sits between two rules that run edge to edge, with
  the activity, the model and the send hints on the line under it: no frame, no sample text, just the
  cursor. `ctrl+a b` flips back to the sidebar presentation, with its tree and bottom bar.
- `ctrl+a 1…9` reaches tabs from anywhere, a message box or a shell included, and `ctrl+a ctrl+o` moves the
  keyboard on: the list, the content, the message box. A prefixed key is a binding wherever it is pressed,
  so it never types into a draft or sends one.
- A `ctrl+a` prefix, as in tmux: press it, then a key, and every shortcut in the app follows it. A key on
  its own only moves around, so a stray letter can no longer archive an agent or stop one.
- A draft belongs to its tab. Switching tabs brings back what you typed there, sending clears it, and a
  closed tab takes its draft with it, so a message can no longer reach the wrong agent. `ctrl+c` takes the
  draft before it takes the session: the first press clears what is typed and says so, and the next one
  asks to quit, the way other agents behave.
- `ctrl+a s` switches session, tmux style: a searchable picker of workspaces, with the one you are in
  marked, and under them the checkouts under `~/Developer`, so a session can start in a folder you have not
  opened yet. The list comes from the daemon, one directory at a time and with paths it resolves itself, so
  a remote daemon offers its own folders and never this machine's; a folder reached twice through a
  symlink is offered once. `ctrl+a p` is still the command center, with its agents and actions.
- `ctrl+a L` opens lazygit over your dotfiles through `yadm enter lazygit`, next to `ctrl+a l` for the
  workspace, so a commit to either is one key away.

### Changed

- The record of what the pictures did is off unless `PASEO_TUI_DEBUG` asks for it. It was on for every
  session while the pictures were misbehaving, and a variable left at `0` still writes nothing.
- An agent tab holds the keyboard, the way a shell tab does: plain keys type into the field and `esc`
  steps out to the tree. `ctrl+a` still reaches everything from there.
- The prefix wins over whatever has the keyboard, so a tab or session binding works while a message box or
  a shell is focused. Typing `ctrl+a` twice sends the one a program wanted, so readline keeps its
  beginning-of-line key, and in the message box it goes to the start of the line. Dialogs take their keys
  as typed, and a pane keeps every one but the prefix.
- A terminal tab keeps every plain key, `esc` included: it no longer leaves the tab at a shell prompt.
  `ctrl+a 1…9`, `ctrl+a tab` and `ctrl+a w` switch and close tabs, and a click works too.
- With the sidebar away, or with the content focused, the arrows and `j` / `k` scroll the transcript instead
  of walking a tree you cannot see, and `h` / `l` fold nothing. Moving around stays unprefixed in both
  presentations.
- The sidebar starts hidden, so a workspace gets the whole window. A state that never recorded a choice
  takes the new default, and once you toggle it that choice sticks.
- `ctrl+a x` closes an agent tab: it asks, then archives the agent, and its workspace too when it was the
  last tab in it. Panes, shells and subagent tabs still close without a question.
- Stopping the agent moved from `s` to `ctrl+a X`, out of the way of the session picker. `ctrl+a x` still
  denies or dismisses whatever the agent waits on, and now closes the pane, shell or subagent tab on
  screen when nothing does, the way `prefix x` kills a tmux pane. A root agent tab stays: closing one
  would archive a working agent, so `a` does that deliberately. A pane's program keeps every plain key,
  `esc` included, and hands over only the prefix.

### Added

- Copy mode (`ctrl+a [`): the transcript freezes so streaming cannot move the text under the cursor, with
  vi and tmux motions (`hjkl`, `w`/`b`/`e`, `0`/`^`/`$`, `gg`/`G`, `H`/`M`/`L`, `zz`/`zt`/`zb`, half and
  full pages), character and line selections (`v`, `V`), `y` and `Y`, and `enter` to copy and stay. It
  covers agent and subagent tabs, and now shell tabs too: there it reads the scrollback over the screen,
  so output that has scrolled out of the window can be found and copied.
- Moving between tabs moved off the brackets to `ctrl+a tab` and `shift+tab`, so `[` could become copy
  mode and `]` stays free.

- Copy mode searches: `/` forwards, `?` backwards, `n` and `N` step through the matches and wrap, with
  the query typed on the top row's left where tmux shows its prompt. Every hit of the search keeps a mark
  after you stop typing, so the whole search is on screen and not only the one the cursor landed on.
- A picture is a file in paseo's attachment directory, the one the harness writes an `Image → file://…`
  line for, and the pictures the platform says a prompt carried. Nothing else: a path a command printed, a
  file a tool read and a markdown image are text again, since they held a gap open for a picture that was
  never coming. A picture read twice is drawn under both entries that name it. Pictures are read four at a
  time, and one that is refused is asked for again twice before its place goes.
- `ctrl+g` writes the prompt in `$EDITOR` and brings it back into the message box.

### Changed

- Pictures in the transcript are cells and nothing else: placeholder cells on kitty with 24-bit colour, half
  blocks everywhere else. The iTerm2 inline escape is gone from the transcript, along with the code that
  tried to clear it, because a native image that scrolls away cannot be taken back and the copies landed
  over the message box. Clicking a thumbnail opens the picture in a popup in lazygit's shape, ninety per cent of
  the window with the transcript showing at the edges, headed by both the file the picture was
  read from on the agent's machine and the copy paseo kept, one arrow apart, over the transcript as it stood when it opened: `h` and
  `l`, the arrows and `n` and `p` step through the pictures in the order the transcript shows them, oldest
  first, and esc, q, enter, i or a click beside it close it, coming back to the line the transcript was on. Kitty, Ghostty and WezTerm place the
  picture with the kitty graphics protocol and delete it by id on the way out: in the picture's own line
  where the terminal keeps a placement in a layer of its own, and after the frame where it keeps the picture
  in the cells under it, as WezTerm does. Every other terminal gets half blocks. `[images] protocol` picks
  that escape again.
- The tab bar runs the whole width above the sidebar and the content. With the sidebar on screen a divider
  row sits under it, closing off the top of both panes, meeting the sidebar's line in a tee and carrying
  each pane's label inline in the rule the way tmux's pane borders do. The pane without the keyboard has
  its label dimmed, so the row says where you are without a second status line. With the sidebar away
  there is nothing to close off, so the row goes and the content starts under the tabs. The keys and the model sit under the message box instead of in a footer, and a
  shell tab is a plain pane with no frame.
- The sidebar has no title of its own, since the divider row under the tab bar carries its label.
- Short-lived messages ("Copied 72 characters", "No match for …", what a key refused) sit in the top
  right corner of the tab bar, where tmux shows its display-message, instead of floating on the bottom
  row where they covered the message box's last line.
- `ctrl+a esc` leaves a shell for the tree, opening the sidebar first when it is away. A shell keeps
  every plain key, so the prefix is the way out without stopping the program.
- The sidebar groups by status by default.
- `alt+1`…`9` jump to sessions, since `ctrl+a 1`…`9` already jump to tabs.

### Fixed

- Typing reaches the message box again after a tab or session swap with the sidebar away, and from the
  first keystroke after a start. The box's own focus and the app's idea of it could drift apart, so a
  focused-looking box dropped every key. The hint under it now says what the keyboard does there:
  `i write` while the tree has it, `enter send` while the box does.
- A delegated agent that works in a worktree of its own shows up as that workspace's tab again. Only root
  agents became tabs, so a fan-out worker's workspace read "No agents in this workspace yet" while the
  desktop showed it running.
- A dropped connection comes back on its own: the bridge retries with a backoff, discards the dead
  connection instead of asking it, re-subscribes the terminal streams and the open agent, and the app says
  it is reconnecting instead of only failing on the next keystroke. `ctrl+a ctrl+r` still nudges it.

## [0.12.0] - 2026-11-30

### Added

- A default provider, model and thinking level for new agents, under **New agents** in the settings
  (`c`, `[new_agents]` in `config.toml`). New workspace (`N`) and new tabs (`n`) start with them;
  left empty, they start with what you picked last, as before. The lists come from your daemon.

## [0.11.3] - 2026-11-30

### Fixed

- The command center (`p`) no longer runs off the bottom of the window. A full list sat one eighth
  down from the top and pushed its last line and bottom border off screen; it now moves up to fit.
- The message box grows as soon as a word wraps to the next line. It counted characters, so the word
  that moved down stayed hidden until a few more words filled the line. The own-answer field of a
  question had the same problem.
- An Oh My Pi checklist you're allowed to leave empty can be sent with nothing checked. "Send answers"
  asked you to answer it first.
- An Oh My Pi checklist that comes back with options already checked shows them checked when its
  "(N selected)" count covers every option, so unchecking one actually unchecks it. When the count
  can't tell which are checked (after a restart), the form says how many are, instead of showing them
  all unchecked.

## [0.11.2] - 2026-11-29

### Fixed

- Oh My Pi multiple-choice questions can be sent again. Its newer `ask` puts the "(1 selected)"
  count after the question's header, so after the first pick paseo-tui stopped answering, and the
  question came back as an empty form. A required multiple choice, which Oh My Pi first asks without
  "Done selecting", now comes back with your earlier picks checked, and only the changes are sent.

## [0.11.1] - 2026-11-29

### Fixed

- The keyboard help (`?`) lists the shortcuts it was missing: `space` and `enter` fold a project,
  `shift+tab`, `ctrl+b` and `ctrl+c`, the message box's `tab`, `backspace` (removes the last image),
  `/clear` and `/exit`, `esc` to clear a selection, and a Mouse section.
- Questions no longer cut off long answers. In the form, an option's label and description wrap
  onto as many lines as they need, the description under the label. Your own answer wraps too and grows
  to 6 lines. The form scrolls to keep the whole row under the cursor in view, and its key hints wrap
  instead of being cut off. Long options also wrap in the question box above the message field.

## [0.11.0] - 2026-11-27

### Added

- **Plan usage** (`U`, also in the command center), like the desktop's: every provider account the host
  knows, with its session and weekly windows, how much is used, when each resets, a warning when the
  pace so far runs out before the reset, credits, balances and details. An expired or rejected login says
  how to sign in again and shows the last reading. `r` asks the providers again instead of the host's
  cache.

### Changed

- With **Keyboard hints** off, the bottom bar is gone too, giving the transcript one more line.
  Messages, the connection state and an available update show on the message box's bottom border
  instead.

## [0.10.0] - 2026-11-27

### Added

- Syntax highlighting for code in tool calls (`v`, verbose tool output): edit diffs get line numbers,
  tinted backgrounds on added and removed lines, and colours for the file's language. Files read or
  written show their first lines highlighted the same way. An edit that reports only the old and new
  text, without a diff, is shown as one too.

## [0.9.1] - 2026-11-27

### Changed

- The **Keyboard hints** setting moved to a new **General** section (`[general] keyboard_hints` in
  `config.toml`; a file from 0.9.0 with `[footer] hints` still works and is rewritten). Off now hides
  every shortcut hint, not only the bottom line: `+ new ctrl+n` on the tab bar, `t to show` on folded
  thinking, `u to open` under subagents, `G to follow`, and the action keys on the right of the bottom
  line (the question and permission boxes keep theirs).
- The README opens with an animated tour and shows more screenshots: questions, slash commands and
  settings. They're recorded from made-up demo data with `make screenshots` and `make demo` (needs
  [vhs](https://github.com/charmbracelet/vhs)).

### Fixed

- A markdown table that came out one column wider than the transcript at some widths had its rows
  broken across lines, which also pushed the details panel out of line.

## [0.9.0] - 2026-11-26

### Added

- Settings (`c`, also in the command center), in sections: what opens at start (the most recent agent,
  the command center or the New workspace form), the header and what it shows (branch, pull request, diff), the model label
  on the tab bar, workspace numbers, thinking and verbose tool output by default, scroll speed (wheel
  and `J` / `K`), the keyboard hints at the bottom, asking before quitting, the terminal title, the
  update check, and the editor (`e`) and file manager (`F`) commands. They are saved to
  `<config dir>/paseo-tui/config.toml` (TOML, every setting described in a comment) on every change.
  Editing that file applies it while paseo-tui runs; a broken file is reported and not applied.

## [0.8.0] - 2026-11-26

### Added

- `/clear` (or `/new`) and `/exit` (or `/quit`, `/q`) work as in the desktop app instead of being sent to
  the agent: `/exit` archives the agent, `/clear` archives it and opens a fresh agent in this workspace
  with the same provider, model, thinking level, mode and options. Both are listed under `/`.
- When an omp agent is stuck in its `ask` tool, the line above the message box says so: omp 19 asks with an
  HTML form, which Paseo's omp adapter drops ([getpaseo/paseo#10471](https://github.com/getpaseo/paseo/issues/10471)),
  so no question ever arrives. Sending a message ends the wait and reaches the agent as the answer.
- A pending question shows its options in the box above the message field (all of them when there are
  10 or fewer), not only after pressing `enter`.

### Changed

- The question dialog shows every question of a request in one scrollable form: options as radio buttons
  or checkboxes, and an "Other" field on the same list where you type your own answer directly (typing on
  any option starts it). `↑` / `↓` move, `tab` jumps to the next question, `enter` picks, `ctrl+s` or
  "Send answers" sends; sending with a question left open points at it.
- Oh My Pi's multiple choice is one checkbox list instead of one pick per round: paseo-tui sends omp's
  rounds itself (each pick, "Other" and its text, then "Done selecting"), and opens the form's next
  question on its own when omp asks it.

## [0.7.0] - 2026-11-25

### Added

- The focused agent's model and thinking level show at the right end of the tab bar
  (e.g. `Claude Opus 5.5 · high`). They take no extra space and are left out when the tabs need the room.

### Changed

- Scrolling is calmer. A wheel notch moves 2 lines, and a fast spin (or trackpad swipe) speeds up to at
  most 8 lines per step instead of 20; the scroll keys move 3 lines instead of 6.
- The keyboard help (`?`) is grouped into sections (Navigate, Tabs, Write, Agents, Files, Transcript,
  Layout, App), laid out in two columns when the window is wide enough, and scrolls when it still
  doesn't fit (`j` / `k`, `↑` / `↓`, `space` / `pgdn`, the mouse wheel). Other keys close it.
- Shortcuts follow the usual terminal-app conventions (lazygit, k9s, tig):
  - `j` / `k` move through the sidebar, like `↓` / `↑`; `J` / `K` scroll the transcript.
  - `r` renames the agent (was `R`); `ctrl+r` reloads / reconnects (was `r`).
  - `s` stops the running agent only after asking (`s s` or `s y`).
  - A pending permission is reviewed in a dialog: `enter` opens it with the full command, `y` allows,
    `n` denies, `esc` decides later. `x` still denies straight away; `y` alone no longer allows.
  - Deleting an agent is in the `a` menu, or the `delete` key; `D` is gone, so a slip of shift on `d`
    (details panel) can't start a delete.
  - `1`…`9` jump to tab N, as `alt+1…9` do (Option often doesn't send `alt` in macOS terminals).
  - `:` opens the command center too; `c` no longer opens a new agent (`n` does).

### Fixed

- Markdown tables wider than the transcript are laid out to fit its full width: long cells wrap inside their column.
  Before, every row was broken across lines, which scrambled the table.

## [0.6.0] - 2026-11-25

### Added

- `/` lists the agent's slash commands and skills above the message box, like the desktop's composer.
  A `/` at the start of a message lists both, a `/` later in it lists only skills. Type to filter,
  `↑` / `↓` to choose, `tab` or `enter` to insert, `esc` to close. Pressing `/` outside the message box
  starts one.
- Questions from agents (Claude's `AskUserQuestion` and other question requests) can be answered.
  The pending question shows above the message box; `enter` or `y` opens a form like the desktop's
  question card (pick an option, toggle several for multiple choice, or type your own answer), and `x`
  dismisses it. Before, `y` approved the question without an answer.
- `H` opens History, like the desktop's: every agent on the host, archived ones included, most recently
  active first, with search (title, workspace, branch, project). `enter` opens an agent; an archived one
  is restored first, together with its workspace (an archived worktree is recreated). Also in the
  command center.

### Changed

- `/` no longer opens the command center (it starts a slash command); `p` and `ctrl+p` still do. With
  no agent open, `/` still opens the command center.
- The subagents list (`u`) shows the newest subagent on top. Nested subagents stay under the one that
  started them, newest first too.
- Workspaces are numbered under their sidebar heading (project, status group or Pinned), in the sidebar
  and the header (`paseo-tui › 1. main`), so moving with `J` / `K` or `{` / `}` shows which way you're going.

## [0.5.0] - 2026-11-24

### Added

- `f` forks the focused agent, like the desktop's fork menu: a new tab (or, via *Where*, a new
  workspace) with the same provider, model, thinking, mode and options, whose first prompt carries
  the source agent's chat history. Also in the command center.
- `R` renames the focused agent, which is also its tab label. Also in the command center.
- `e` opens the focused workspace's directory in your editor (`$VISUAL`, `$EDITOR`, else nvim or vim)
  in a pane floating over the UI, so agents keep updating behind it. `ctrl+\` hides the pane and `e`
  brings it back; quitting the editor closes it. Quitting paseo-tui with the editor still open asks first.
- `F` browses the focused workspace's files in a floating pane, like `e`, with the first terminal file
  manager installed: ranger, yazi, lf or nnn. Without one it opens the directory in Finder on macOS,
  Explorer on Windows, or the file manager on Linux (`xdg-open`). Also in the command center.
  Each workspace has its own `e` and `F` panes, so switching workspaces opens that workspace's directory.

### Changed

- `j` / `k` scroll the transcript and `J` / `K` move through the sidebar (they were the other way round).
  `↑` / `↓` still move through the sidebar.
- `q` and `ctrl+c` ask "Quit paseo-tui?" before exiting. `y`, `enter` or the same key again confirms.

### Fixed

- The Homebrew update hint is now `brew update && brew upgrade paseo-tui`. Plain `brew upgrade`
  refreshes the tap only once a day, so it could report the old version as up to date.

## [0.4.0] - 2026-11-24

### Added

- The terminal title follows the selection: `workspace · agent tab — project`. It is cleared when
  paseo-tui exits.

### Changed

- In the command center, `ctrl+p` moves up (like `ctrl+n` moves down) instead of closing it. `esc` closes it.
- The AUR package isn't published yet, because it has no maintainer
  ([#8](https://github.com/emielvangoor/paseo-tui/issues/8)). The 0.3.0 notes listed it by mistake.
  Releases skip the AUR until it's set up.

## [0.3.0] - 2026-11-24

### Added

- **Package managers.** Install with Homebrew (`brew install emielvangoor/tap/paseo-tui`, macOS and Linux),
  the AUR (`paseo-tui-bin`), or Scoop on Windows. Every release also ships `.deb`, `.rpm` and `.apk`
  packages for x86_64 and ARM64.

### Changed

- `paseo-tui update` leaves package-managed installs alone and tells you the right command. The footer's
  update notice shows that command too, such as `brew upgrade paseo-tui`.

## [0.2.0] - 2026-11-24

### Added

- **Update notices and `paseo-tui update`.** A daily background check shows `↑ vX.Y.Z available` in the
  footer, and `paseo-tui update` installs the new release in place after verifying its signature and
  checksum. Turn the check off with `--no-update-check` or `PASEO_TUI_NO_UPDATE_CHECK=1`.

### Security

- Updated `golang.org/x/text` (GO-2026-5970) and `github.com/yuin/goldmark` (GO-2026-5320).
- Release archives now come with signed build provenance attestations, and `checksums.txt` is signed
  with the release key (`checksums.txt.sig`).

### Changed

- The release pipeline runs the full test suite on all three platforms before building, builds without
  write access, and publishes a release only once all its files are uploaded. Published releases are
  never changed.

Upgrading from 0.1.0: download this release once by hand. From here on, `paseo-tui update` does it for you.

## [0.1.0] - 2026-11-24

The first public release.

### Added

- **Workspace sidebar** that mirrors the desktop app: Pinned, then projects → workspaces, with the
  desktop's status icons (needs input, failed, working, ready to review, done), branch, PR and diff
  stats. `o` switches to grouping by status. Projects and workspaces are sorted by activity and can be
  folded; the layout is remembered per host.
- **Agent tabs** for each workspace, with `[` `]`, `tab` or `alt+1…9` to switch and mouse clicks.
- **Live transcript** streamed from the daemon: Markdown rendering, collapsible thinking, tool calls with
  verbose output (`v`), and a progress line with the running tool and the turn timer.
- **Command center** (`p`): fuzzy search across workspaces and the agents inside them, plus actions.
- **New workspace** (`N`) and **new agent** (`n`): project, project directory or new worktree, starting
  branch, provider, model and thinking, created in one call so the daemon names the workspace and branch
  after your prompt. Includes **add project** (existing folder, new folder, GitHub clone).
- **Subagents**: a track above the composer for Paseo child agents and provider subagents (Claude Code
  tasks, Oh My Pi runs). `u` lists them, and one can open as a read-only `↳` tab.
- **Agent settings** (`m`): switch model, thinking level and mode, and toggles such as Fast.
- **Details panel** (`d`): status, model, a context-window bar, tokens, cost, task list, subagents and
  workspace facts. Scrollable.
- **Archive menu** (`a`): archive an agent or a workspace, or remove a project, with confirmation and a
  warning about uncommitted changes.
- **Composer**: grows with your text, prompt history on `↑`/`↓`, image paste with `ctrl+v` or a dropped
  file path.
- **Permissions**: allow or deny pending tool permissions with `y` / `x`.
- **Mouse support**: click workspaces, project headers and tabs; drag the panel dividers to resize; select
  transcript text to copy it; the scroll wheel accelerates.
- **Self-contained binaries** for macOS, Linux and Windows (arm64 and amd64). The bridge is embedded,
  and Paseo's own runtime is used when Node.js isn't installed.

[Unreleased]: https://github.com/emielvangoor/paseo-tui/compare/v0.12.0...HEAD
[0.12.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.11.3...v0.12.0
[0.11.3]: https://github.com/emielvangoor/paseo-tui/compare/v0.11.2...v0.11.3
[0.11.2]: https://github.com/emielvangoor/paseo-tui/compare/v0.11.1...v0.11.2
[0.11.1]: https://github.com/emielvangoor/paseo-tui/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/emielvangoor/paseo-tui/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/emielvangoor/paseo-tui/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/emielvangoor/paseo-tui/releases/tag/v0.1.0
