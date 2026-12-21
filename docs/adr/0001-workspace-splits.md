# Workspace splits are a client-side layout tree

Splits arrived as a request rather than a bug: the WebUI puts two tabs side by side, so the TUI wants the
same. Paseo's daemon has no concept of a pane. The WebUI keeps a layout tree in the app's own storage over
the workspace's tabs, which means nothing in the protocol or the bridge changes. We take the same model,
and we build it after the one-chrome-row presentation has settled rather than during it.

## The model

```ts
type SplitNode = { kind: "pane"; pane: SplitPane } | { kind: "group"; group: SplitGroup }
interface SplitGroup { id: string; direction: "horizontal" | "vertical"; children: SplitNode[]; sizes: number[] }
interface SplitPane { id: string; tabIds: string[]; focusedTabId: string | null; hidden?: boolean }
```

A workspace owns one tree. A leaf holds tab IDs and which of them is focused, a group holds children with
relative sizes along one axis. The tree persists per workspace in the state file, beside the sidebar width
and the grouping choice that already live there.

Two consequences follow from that shape, and both are the reason the work is a week rather than an
afternoon:

- Every tab renderer stays as it is, and panes are rectangles composed with `JoinHorizontal` and
  `JoinVertical`. Rendering is the cheap half.
- Everything that says "the tab on screen" has to become "the tab in the focused pane". That is the
  selection state, the viewport and its scroll offset, the composer's width and height budget, the
  terminal emulator's size, mouse hit-testing and the drag handles. Drafts are already per tab, so they
  come along unchanged.

## What we build first

The two-pane cut: one vertical split of the focused pane, even sizes, no drag-resize, `ctrl+a |` to split
and `ctrl+a x` to close. It covers the case that motivates the request, an agent next to a shell, without
the tree's edge cases. The tree model goes in from the start so growing to nested splits and draggable
ratios is additive rather than a rewrite.

Edge cases to settle then, in the order they hurt: a pane whose last tab closes, a tab of an agent that is
archived elsewhere, a workspace restored from disk with a stale tree, and a terminal pane claiming a
resize intent for a size the daemon has not seen.

## Considered options

**Daemon-side panes.** Making the daemon own the layout would let the desktop and the TUI agree on it, and
would give panes to every client for free. It also means a protocol change, a migration for existing
workspaces, and a server release before the TUI can show anything. The WebUI already chose the other way,
so we match it.

**One tab bar for the window, tmux style.** Keeps the chrome exactly as it is now and makes splits a pure
content change. Rejected for the first cut: two panes hold different tab sets, so the bar needs a marker
for which set it lists, and that marker becomes a second bar in disguise. The per-pane bar is uglier in
theory and clearer in practice.

**Splits now, chrome later.** Tempting while the presentation is still fresh. Rejected: the divider row,
the pane labels and the corner message all assume one content pane, so all three would be rewritten
twice.

## Consequences

The chrome grows a second level: a bar and a divider per pane, with the labels carrying the focus. Copy
mode takes its snapshot from the focused pane and keeps its readout in the global corner. A split ratio
lives as sizes on a group, so a resize normalises rather than storing pixels.
