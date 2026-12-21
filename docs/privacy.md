# What leaves the machine

The app collects nothing. There is no analytics SDK, no crash reporter, no usage counter and no device
identifier, in the Go binary or in the Node bridge it starts. `telemetry_test.go` keeps it that way: it
fails the suite if an analytics package shows up in either.

Two things do go over the network, and both are yours to control.

**The daemon.** The app talks to the Paseo daemon at the host you name, `--host`. It is `127.0.0.1` unless
you point it at a remote machine over SSH, and the bridge is the only thing that connects. Nothing is sent
anywhere else, and the transcripts, drafts and history stay on the two ends of that connection.

**The release check.** Once a day the app asks `api.github.com` for the latest release of this repo, and
sends nothing but the version string in a user agent, `paseo-tui/<version>`. It is there so a new release
is not invisible to you. Turn it off with `--no-update-check`, or put `PASEO_TUI_NO_UPDATE_CHECK=1` in the
environment, and nothing leaves except the daemon connection. The same switch covers `paseo-tui update`,
which is the only command that downloads anything, and it verifies the archive against an Ed25519-signed
checksum before installing.

## Watch the bridge, not us

The bridge is built from Paseo's own CLI and client at the pinned tag. An analytics dependency in upstream
Paseo would arrive here through a version bump, with no line of our code changing, so `telemetry_test.go`
scans the built bundle for the analytics and crash-reporting packages it knows. `docs/demo/demo-bridge.mjs`
speaks the whole protocol without a daemon, which is the other way to see what the bridge is asked to do.

## What it writes down

`~/.config/paseo-tui/` holds `config.toml` and `state.json`, on macOS under
`~/Library/Application Support/paseo-tui/`. The state keeps window furniture per host label: sidebar width
and whether it is showing, the grouping choice, collapsed projects, the last tab per workspace. The config
keeps your preferences, the default provider, model and thinking level, and the editor command. Neither
leaves the machine.
