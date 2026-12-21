<div align="center">

# paseo-tui

**A fast, keyboard-first terminal client for [Paseo](https://github.com/getpaseo/paseo): run and steer your coding agents without leaving the terminal.**

[![CI](https://github.com/emielvangoor/paseo-tui/actions/workflows/ci.yml/badge.svg)](https://github.com/emielvangoor/paseo-tui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/emielvangoor/paseo-tui?sort=semver&color=a99bff)](https://github.com/emielvangoor/paseo-tui/releases/latest)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-555)
![Go](https://img.shields.io/github/go-mod/go-version/emielvangoor/paseo-tui)

<img src="docs/demo.gif" alt="A tour of paseo-tui: an agent streaming its work, moving to a finished agent with the details panel and its syntax-highlighted edit diff, the command center jumping to an agent that asks two questions, answering them in one form, slash commands, and the settings panel" width="100%">

</div>

Paseo runs AI coding agents (Claude Code, Codex, Copilot, OpenCode, Oh My Pi, and more) in isolated workspaces
and worktrees. Its desktop app is great, but if you live in the terminal you want the same power one keystroke
away. paseo-tui gives you the desktop app's model (**projects → workspaces → agent tabs**) as a snappy TUI.
It works with your local Paseo daemon or any remote one, over SSH or the network.

> [!NOTE]
> paseo-tui is an independent, community-built client. It is not affiliated with or endorsed by the Paseo project.

## Highlights

- **Everything live.** Agent state, transcripts, permissions, questions and subagents stream from the
  daemon in real time. Nothing is polled.
- **The desktop's mental model.** A sidebar of projects and numbered workspaces with status at a glance:
  needs input, failed, working, ready to review. Agents appear as tabs on top of each workspace, with their
  model and thinking level. Grouped by status by default, or by project.
- **Start work fast.** `N` opens **New workspace**: pick the project, the project directory or a fresh
  **git worktree**, the branch to start from, the provider, model and thinking level, then type the task.
  The daemon names the workspace and branch after your prompt.
- **Steer agents.** Send follow-ups, paste images, stop a run, and switch model, thinking or mode
  mid-session (`m`). **Fork** an agent (`f`) into a new tab or workspace that starts from its chat history,
  and **rename** agents (`r`).
- **Answer in place.** Tool permissions open for review, and questions (such as Claude's
  AskUserQuestion) open as one form with every question: pick options or type your own answer.
- **Slash commands and skills.** `/` lists the agent's commands and skills, as in the desktop.
  `/clear` starts a fresh agent with the same setup, `/exit` archives it.
- **See what's happening.** Markdown transcripts with tables, collapsible thinking, tool calls with
  output, a live progress line ("⠋ Running Bash: npm test · 1:24"), and a **details panel** with
  context-window use, tokens, cost and the agent's task list.
- **Syntax-highlighted diffs.** With `v`, edits show as diffs with line numbers, tinted added and
  removed lines, and colours for the file's language; files read or written are highlighted too.
- **Subagents.** Claude Code tasks, Oh My Pi runs and delegated Paseo agents appear as a track under the
  conversation, and each can open as its own tab. A delegated agent that got a worktree workspace of its
  own is that workspace's tab, the way the desktop opens it.
- **Find anything.** `p` fuzzy-searches every workspace *and the agents inside them*, plus actions.
  `H` opens **History**: every agent, archived ones too, restored with their worktree when you open one.
- **Plan usage.** `U` shows every provider account's limits as the desktop does: session and weekly
  windows with countdowns to their reset, a warning when the pace runs out early, credits and balances.
- **Peek at the code.** `e` opens the workspace in your editor, `F` in your file manager (ranger, yazi,
  lf or nnn), `l` in lazygit, in a pane floating over the UI while agents keep streaming behind it.
- **Terminals.** `T` opens a shell in the workspace as a tab beside the agents, and terminals the desktop
  opened appear there too. They run on the daemon, so the same keys reach a workspace on another machine
  over ssh. They take the size of the window they are drawn in and keep every plain key, `esc` included,
  so a shell's completer and vim's insert mode behave. Tabs switch with `ctrl+a 1…9` and close with
  `ctrl+a w`, even from inside one.
- **Make it yours.** `c` opens the settings: what to show on start, the default provider, model and
  thinking level for new agents, the header, model labels, workspace numbers, keyboard hints, scroll
  speed and more. They're saved to `config.toml`, and edits to that file apply while the app runs.
- **Mouse too.** Click workspaces and tabs, drag to resize panels, select text to copy it, and scroll with
  wheel acceleration.
- **One self-contained binary** for macOS, Linux and Windows (arm64 and amd64). It doesn't even need
  Node.js installed when the Paseo app is.

## Install

### Package managers (recommended)

```sh
# macOS and Linux: Homebrew
brew install emielvangoor/tap/paseo-tui

# Debian / Ubuntu, Fedora / RHEL / openSUSE, Alpine: the package from the latest release
sudo apt install ./paseo-tui_*_amd64.deb      # or: sudo dnf install ./paseo-tui-*.x86_64.rpm
                                              # or: sudo apk add --allow-untrusted ./paseo-tui_*.apk
```

```powershell
# Windows: Scoop
scoop bucket add emielvangoor https://github.com/emielvangoor/scoop-bucket
scoop install emielvangoor/paseo-tui
```

Each new release updates the Homebrew tap and the Scoop bucket automatically. Run
`brew update && brew upgrade paseo-tui` (plain `brew upgrade` refreshes the tap only once a day) or
`scoop update paseo-tui`. The `.deb`, `.rpm` and `.apk` files are attached to every
[release](https://github.com/emielvangoor/paseo-tui/releases/latest).

**Arch Linux:** there's no AUR package yet; see [#8](https://github.com/emielvangoor/paseo-tui/issues/8) if
you'd like to maintain one. Until then, use the [prebuilt binary](#prebuilt-binaries) (or Homebrew), and
`paseo-tui update` keeps it current.

### Prebuilt binaries

Download the archive for your platform from the **[latest release](https://github.com/emielvangoor/paseo-tui/releases/latest)**,
or use a one-liner:

```sh
# macOS (Apple Silicon)
curl -fsSL https://github.com/emielvangoor/paseo-tui/releases/latest/download/paseo-tui_darwin_arm64.tar.gz | tar -xz
sudo mv paseo-tui_darwin_arm64/paseo-tui /usr/local/bin/

# Linux (x86_64; use linux_arm64 on ARM)
curl -fsSL https://github.com/emielvangoor/paseo-tui/releases/latest/download/paseo-tui_linux_amd64.tar.gz | tar -xz
sudo mv paseo-tui_linux_amd64/paseo-tui /usr/local/bin/
```

```powershell
# Windows (PowerShell)
Invoke-WebRequest https://github.com/emielvangoor/paseo-tui/releases/latest/download/paseo-tui_windows_amd64.zip -OutFile paseo-tui.zip
Expand-Archive paseo-tui.zip .
.\paseo-tui_windows_amd64\paseo-tui.exe
```

| Platform | Archive |
|---|---|
| macOS, Apple Silicon | `paseo-tui_darwin_arm64.tar.gz` |
| macOS, Intel | `paseo-tui_darwin_amd64.tar.gz` |
| Linux, x86_64 / ARM64 | `paseo-tui_linux_amd64.tar.gz` / `paseo-tui_linux_arm64.tar.gz` |
| Windows, x86_64 / ARM64 | `paseo-tui_windows_amd64.zip` / `paseo-tui_windows_arm64.zip` |

Each release includes `checksums.txt` (SHA-256), and each archive has a signed build provenance
attestation; see [verifying a release](SECURITY.md#verifying-a-release). The macOS binaries aren't
notarized: if you download through a browser and macOS blocks the binary, run
`xattr -d com.apple.quarantine paseo-tui`.

### Updating

paseo-tui checks for a new release once a day, in the background, and shows `↑ vX.Y.Z available` in the
footer. To install it:

```sh
paseo-tui update           # download, verify and replace this binary
paseo-tui update --check   # only report whether there's a newer release
```

The update is installed only if the release's checksums carry a valid signature from the paseo-tui
release key, and the archive matches its checksum. Installed with a package manager? Then `update` tells
you to use it instead. To turn the check off, pass `--no-update-check` or set
`PASEO_TUI_NO_UPDATE_CHECK=1`. The check sends nothing beyond a plain request to GitHub's releases API.

### From source

Requires Go (see `go.mod`), Node.js 22+ and git.

```sh
git clone https://github.com/emielvangoor/paseo-tui.git && cd paseo-tui
make            # the first build fetches Paseo's source to build the bridge (a few minutes)
./paseo-tui
```

### Requirements

- A **Paseo daemon** to talk to. The [Paseo desktop app](https://github.com/getpaseo/paseo) runs one for you;
  without the app, start one with `paseo daemon start` (or press `S` in paseo-tui).
- A JavaScript runtime for the embedded bridge. paseo-tui uses `node` from your `PATH`, or else the
  runtime built into the Paseo app, so nothing extra is usually needed.
- A terminal with true color and mouse support (Ghostty, kitty, WezTerm, Alacritty, iTerm2,
  Windows Terminal, …). tmux works too.

## Usage

```sh
paseo-tui                              # your local Paseo daemon (~/.paseo)
paseo-tui --host 192.168.1.20:6767     # a daemon elsewhere: host:port, tcp://, SSH, or a pairing URL
paseo-tui --home ~/.paseo-work         # another local daemon home
paseo-tui --version
```

Press `?` inside the app for every shortcut.

<table>
<tr>
<td width="50%"><img src="docs/screenshot-main.png" alt="A finished agent's transcript with its task list, a syntax-highlighted edit diff with line numbers, its tabs, and the details panel with context use, cost and tasks"><br><sub><b>Workspaces and agents</b>: transcript with highlighted diffs (<code>v</code>), tabs and the details panel (<code>d</code>)</sub></td>
<td width="50%"><img src="docs/screenshot-palette.png" alt="The command center searching workspaces"><br><sub><b>Command center</b> (<code>p</code>): fuzzy search across workspaces and their agents</sub></td>
</tr>
<tr>
<td width="50%"><img src="docs/screenshot-question.png" alt="Two questions from an agent in one form, with checkboxes, radio buttons and a typed answer"><br><sub><b>Questions</b> (<code>enter</code>): every question in one form, or type your own answer</sub></td>
<td width="50%"><img src="docs/screenshot-new.png" alt="The New workspace form with project, worktree, branch, provider, model and thinking pickers"><br><sub><b>New workspace</b> (<code>N</code>): project, worktree, branch, model, prompt</sub></td>
</tr>
<tr>
<td width="50%"><img src="docs/screenshot-slash.png" alt="The slash command list above the message box, with commands and skills"><br><sub><b>Slash commands</b> (<code>/</code>): the agent's commands and skills</sub></td>
<td width="50%"><img src="docs/screenshot-settings.png" alt="The settings panel with sections for general, startup, header, tabs, sidebar and transcript"><br><sub><b>Settings</b> (<code>c</code>): saved to <code>config.toml</code> as you change them</sub></td>
</tr>
<tr>
<td width="50%"><img src="docs/screenshot-usage.png" alt="Plan usage: Claude and Codex accounts with session and weekly bars, reset countdowns, credits, a balance and an expired login"><br><sub><b>Plan usage</b> (<code>U</code>): limits, resets and credits of every account</sub></td>
<td width="50%"><img src="docs/screenshot-history.png" alt="History listing every agent with its project, workspace and provider"><br><sub><b>History</b> (<code>H</code>): every agent, archived ones too</sub></td>
</tr>
</table>

The screenshots and the GIF show made-up demo data; `make screenshots` and `make demo` record them with
[vhs](https://github.com/charmbracelet/vhs).

## Keyboard shortcuts

A prefix, as in tmux: press `ctrl+a`, then a key. On its own a key only moves around. It can no longer
archive an agent or stop one. `esc` puts an armed prefix away and clears a text selection, and `ctrl+c`
quits while the main view has the keys (it asks first). Every key below comes after `ctrl+a` unless the row
says otherwise. It works from the message box and from a shell too: a prefixed key is a binding there,
never a character in a draft. An agent tab holds the keyboard the way a shell tab does, so plain keys type
straight into the field; `esc` steps out, and `ctrl+o` moves around. Pressed twice, `ctrl+a` hands the key on to whatever has the keyboard.
Readline keeps its beginning of line, and vim its last buffer. `ctrl+a b` flips between
two presentations, and the app starts in the tmux one: a tab bar with numbered tabs on the left and where
you are on the right, a divider row under it, no sidebar and no footer. The other keeps the sidebar tree
and the bottom bar. Both put the message input between two rules that run the full width, with what the agent is doing,
its model and its keys on the line below, so the field has no frame to lose itself in. A draft belongs to
its tab: switching tabs brings back what you typed there, and sending clears it.

<details open>
<summary><b>Navigate</b></summary>

| Key | Action |
|---|---|
| `p` · `ctrl+p` · `:` | Command center: workspaces, agents, actions |
| `j` / `k` · `↓` / `↑` | Move through the sidebar (`home` / `end`: first / last row). With the sidebar away, or with `ctrl+o` on the content, they scroll the transcript instead |
| `{` / `}` | Previous / next workspace in tree order (works with the sidebar hidden) |
| `tab` · `shift+tab` · `1`…`9` | Next / previous tab, or jump to tab N, from anywhere a message box or a shell included |
| `alt+1`…`9` | Jump to session N in the sidebar order, which needs no prefix since it is not something inside a tab |
| `[` | Copy mode over the transcript, frozen where it stands (below) |
| `h` / `←` · `right` · `space` · `z` | Collapse a project · expand it · fold / unfold · collapse all the others |
| `o` | Group the sidebar by status (the default) or by project |
| `b` · `d` | Sidebar presentation ⇄ tmux presentation · the details panel |
| `ctrl+o` | Move the keyboard on: the list, the content, the message box. With the sidebar away it swaps the content and the box, and a focused shell takes every key, so there is nothing to swap |
| `<` `>` · `,` `.` | Resize the sidebar · the details panel (or drag the dividers) |

</details>

<details open>
<summary><b>Copy mode</b></summary>

`ctrl+a [` freezes the transcript, so the agent keeps streaming while you read, and nothing moves under
the cursor. The cursor starts on the last line with text, where the prompt is, and the mode reads out at
the right end of the top row the way tmux does: `[copy] 13/340`, plus `[copy v] … · 38 chars` or
`[copy V] … · lines 12-14` once something is selected. A search puts its query at the left of that row,
like tmux's copy-mode prompt. It reads the agent or subagent tab that is open, and on a shell tab it
reads that shell's scrollback over the screen it is showing, with the whole body to itself. Leaving puts
the live view back where you were, at the bottom while following or at the offset you had scrolled to.

| Key | Action |
|---|---|
| `h` `j` `k` `l` · arrows | Move the cursor, clamped to the line's display cells and scrolled into view |
| `w` `b` `e` · `W` `B` `E` | Next word, previous word, end of word. The capitals treat punctuation as part of a word, as vi does |
| `0` · `^` · `$` | First column · first non-blank · last display cell of the line (`home` / `end` too) |
| `gg` · `G` | First line · last line |
| `H` `M` `L` | Top, middle and bottom row of the screen |
| `ctrl+u` `ctrl+d` | Half a page up and down, the cursor staying on screen |
| `ctrl+b` `ctrl+f` · `pgup` `pgdown` | A whole page back and forward |
| `zz` `zt` `zb` | Put the cursor line in the middle, at the top, at the bottom |
| `v` · `V` | Character selection · whole-line selection. Press the same key again to drop it, or the other one to change the kind |
| `y` · `Y` | Copy the selection and leave · copy the selection and leave, or with none the cursor's line. Unlike tmux's `Y`, an active selection wins over the line |
| `enter` | Copy the selection, stay in copy mode and clear it, like `copy-pipe` + `clear-selection` in tmux |
| `/` · `?` | Search forwards · backwards. The query is typed on the top row's left, as tmux shows its prompt |
| `n` · `N` | Next match · the one before, wrapping around the transcript. Every hit keeps a mark, and the one under the cursor keeps the selection's reverse |
| `q` · `esc` | Leave without copying |
| wheel · drag | Scroll the snapshot · select on it and copy on release |

A resize keeps the snapshot as it was and moves the window over it. Lines are not re-wrapped, so a long
one is cut at the new width and the cursor is clamped back on screen.

Not supported: `yy` and `y` + motion operators (`yw`, `y$`, …), the `f` / `F` / `t` / `T` character
search, `%` bracket matching, marks, registers, search and rectangular blocks. Nothing here is a Vim
clone: what is listed above is what works.

</details>

<details open>
<summary><b>Work with agents</b></summary>

| Key | Action |
|---|---|
| `i` · `enter` | Write to the focused agent (`enter` sends, `alt+enter` adds a newline, `esc` leaves). An agent tab already holds the keyboard, so this is only needed after stepping out. When the agent waits on you, `enter` opens that instead |
| `/` | The agent's commands and skills, as in the desktop: `/` at the start of a message lists both, `/` later in a message lists skills. Type to filter, `↑` / `↓` choose, `tab` or `enter` inserts, `esc` closes |
| `/clear` · `/new` · `/exit` · `/q` | Handled by paseo-tui, as in the desktop: `/exit` archives the agent; `/clear` archives it and opens a fresh one with the same setup |
| `↑` / `↓` (in the composer) | Previous / next prompt from history |
| `ctrl+v` | Paste an image from the clipboard (pasting or dropping an image path works too) |
| `ctrl+g` | Write the prompt in `$EDITOR` instead, in the full screen the way tmux's `prefix e` does, and come back with what you saved |
| `n` | New agent in this workspace (a new tab) |
| `N` | New workspace (project directory or worktree, branch, provider, model, thinking) |
| `f` | Fork the agent: a new tab (or, via *Where*, a new workspace) with the same provider, model and mode that starts from its chat history |
| `r` | Rename the agent (its tab) |
| `m` | Agent settings: model, thinking level, mode, toggles such as Fast |
| `s` | Switch session: pick a workspace, or start one in a folder under `~/Developer`, the way `prefix s` picks a tmux session (the command center is `p`) |
| `X` | Stop the running agent (asks; `X` again or `y` confirms) |
| `x` | Deny or dismiss what the agent waits on. With nothing waiting, close the pane, shell or subagent tab on screen, as `prefix x` kills a tmux pane. On an agent tab it asks, then archives that agent, and its workspace too when it was the last tab in it |
| `enter` · `x` | A pending tool permission: review it (the full command; `y` allows, `n` denies, `esc` decides later) · deny it straight away |
| `enter` · `x` | A pending question (e.g. Claude's AskUserQuestion): answer it in one scrollable form with every question, picking options or typing your own answer · dismiss it |
| `u` | Subagents of this agent; open one as a `↳` tab (`w` closes it) |
| `a` | Archive the agent or the workspace, delete the agent, or remove a project (always confirms) |
| `delete` | Delete the agent permanently (asks; `fn+delete` on a Mac keyboard) |
| `H` | History, like the desktop's: every agent including archived ones, searchable; `enter` opens one, and restores it first (with its workspace or worktree) when archived |
| `U` | Plan usage, like the desktop's: each provider account's session and weekly limits, when they reset and whether the pace runs out first, credits and balances (`r` refreshes) |
| `c` | Settings: start-up view, default provider, model and thinking level for new agents, header (branch, PR, diff), model label, workspace numbers, thinking and tool output, scroll speed, keyboard hints, quit confirmation, terminal title, update check, light or dark, editor and file manager. Saved to `config.toml` on every change |
| `e` | Open the workspace in your editor in a floating pane: `$VISUAL`, `$EDITOR`, else nvim or vim (`ctrl+\` hides it, `ctrl+a e` brings it back, quitting the editor closes it). GUI editors need their terminal mode, e.g. `VISUAL="emacs -nw"` |
| `F` | Browse the workspace's files in a floating pane with ranger, yazi, lf or nnn (the first one installed; `ctrl+\` hides it, `ctrl+a F` brings it back); without one, it lists the directory |
| `l` | Review and commit the workspace in lazygit, in the same floating pane (`ctrl+\` hides it, `ctrl+a l` brings it back, quitting lazygit closes it) |
| `L` | Review and commit your dotfiles with lazygit through `yadm enter lazygit`, in the same kind of pane |
| `T` | A shell in the workspace's directory, as a terminal tab beside the agents. It keeps every plain key, `esc` included, so a shell's completer and vim's insert mode work. `1…9` or `tab` switch tabs and `w` closes one |

</details>

<details>
<summary><b>View</b></summary>

| Key | Action |
|---|---|
| `J` / `K` · mouse wheel | Scroll the transcript (the wheel accelerates) |
| `ctrl+d` / `ctrl+u` · `pgdn` / `pgup` | Scroll half a page · a page |
| `g` / `G` | Top / bottom of the transcript (`G` follows new output) |
| `esc` | Clear a dragged selection, with no prefix needed |
| `t` | Show / hide thinking |
| `v` | Verbose tool output: command output, and diffs and file contents with syntax highlighting |
| `alt+j` / `alt+k` · `alt+↓` / `alt+↑` | Scroll the details panel |
| `A` | Show archived agents |
| `ctrl+t` | Light or dark theme (with `auto`, it also runs `tinter cycle`) |
| `ctrl+r` · `S` | Reload / reconnect · start the local daemon |
| `?` | All shortcuts |
| `q` | Quit. It asks first: `y`, `q` again or `ctrl+c` confirms, and `ctrl+c` quits without the prefix while the main view has the keys |

</details>

**Mouse:** click a workspace to open it, a project header to fold it, and a tab to switch (`×` or a
middle-click closes a subagent tab). Drag a `│` divider to resize. Drag over the transcript to select text;
it's copied when you let go.

## How it works

```mermaid
flowchart LR
    TUI["paseo-tui<br/><sub>Go · Bubble Tea</sub>"] <-->|"NDJSON over stdio"| Bridge["bridge<br/><sub>Paseo's client library</sub>"]
    Bridge <-->|"WebSocket"| Daemon["Paseo daemon<br/><sub>local or remote</sub>"]
    Daemon --> Agents["Claude Code · Codex · Copilot<br/>OpenCode · Oh My Pi · …"]
```

The Go program draws the interface. All communication with Paseo goes through a small **bridge**: a
JavaScript bundle built from Paseo's own client library and CLI code, embedded in the binary and started on
demand. Because it is Paseo's real client, it handles the protocol handshake, authentication, relays and
version differences exactly like the desktop app and the `paseo` CLI do. The daemon pushes updates, so the
UI reacts instantly and nothing is polled.

## Theme

The interface wears [frog](https://git.daven.cc/nathan/frog), a base16 scheme with a dark and a light
variant. The palette lives in `theme.go`, and the markdown, the code in tool calls and the diffs are drawn
from the same slots, so the whole window reads as one scheme.

Which variant is drawn comes from [tinter](https://git.daven.cc/nathan/tinter), the theme manager for the
rest of the machine. `ctrl+t` switches the variant and, in the default `auto` mode, runs `tinter cycle` so
every app follows. A `tinter cycle` in any shell reaches an open window within a second.

```toml
[theme]
mode = "auto"  # auto follows tinter, dark and light pin it
```

## Files

| What | Where |
|---|---|
| UI state per host (folded projects, panel widths, grouping, New-workspace choices) | `<config dir>/paseo-tui/state.json` |
| Settings (`c`, or edit the file: changes apply while the app runs) | `<config dir>/paseo-tui/config.toml` |
| Prompt history | `~/.local/state/paseo-tui/history.json` (`$XDG_STATE_HOME`) |
| Unpacked bridge, pasted images | `<cache dir>/paseo-tui/` |

`<config dir>` and `<cache dir>` are your OS defaults: `~/.config` and `~/.cache` on Linux,
`~/Library/Application Support` and `~/Library/Caches` on macOS, `%AppData%` and `%LocalAppData%` on Windows.

## Troubleshooting

<details>
<summary><b>"Daemon unreachable" or no workspaces</b></summary>

paseo-tui connects to `~/.paseo` by default. If your agents live in another daemon (the desktop app on
another machine, or a VM host), pass `--host ssh://user@host:port` or `--host host:port`. A daemon that
wants a password gets it from `PASEO_PASSWORD`. To start a local daemon without the desktop app, run
`paseo daemon start` or press `S`. Everything below the connection runs on that daemon: a workspace on
another machine gets its own shells, editor, file manager and lazygit over the one connection.
</details>

<details>
<summary><b>"no JavaScript runtime found"</b></summary>

Install Node.js 20+ or the Paseo desktop app; paseo-tui uses either automatically. You can also point it at
a runtime with `--node /path/to/node`.
</details>

<details>
<summary><b>Colors look off or text selection doesn't work</b></summary>

Use a terminal with true color support. paseo-tui captures the mouse for clicks and selection; most
terminals still allow native selection with `shift`+drag (`option`+drag in iTerm2).
</details>

<details>
<summary><b>Pasting images</b></summary>

`ctrl+v` reads an image from the clipboard via `wl-paste` (Wayland), `xclip` (X11), AppleScript (macOS)
or PowerShell (Windows). Pasting or dragging an image file's path works everywhere.
</details>

## Contributing

Issues and pull requests are very welcome. See **[CONTRIBUTING.md](CONTRIBUTING.md)** for the dev setup
(`make`, `make test`, `make lint`), a map of the code, and how releases work. The changes in each version
are in the **[changelog](CHANGELOG.md)**.

## Acknowledgements

- [**Paseo**](https://github.com/getpaseo/paseo) by Mohamed Boudra, the agent platform this client is built
  for; the bridge is built from its source.
- [**Charm**](https://charm.sh): Bubble Tea, Bubbles, Lip Gloss and Glamour power the interface.

## License

[Apache-2.0](LICENSE). Release binaries embed code from Paseo (also Apache-2.0); see [NOTICE](NOTICE).
