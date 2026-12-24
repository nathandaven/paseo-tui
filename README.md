<div align="center">

# tmux styled paseo-tui

**Fork: a fast, tmux like keyboard-first terminal client for [Paseo](https://github.com/getpaseo/paseo): run and steer your coding agents without leaving the terminal.**

<img width="1058" height="565" alt="Bildschirmfoto 2026-12-20 um 11 40 45 PM" src="https://github.com/user-attachments/assets/a1a7e644-7d38-4499-983b-6f2d066c98eb" />

</div>

### **Fork info:**
- Custom theme
- Tmux like ergonomics. Uses prefix, and similar command mappings to tmux
- Full terminal tab support (prefix T)
- Lazygit popup
- Pi styled agent ui
- Sidebar togglable and closed by default, session picker under prefix s
- Screenshots and other images drawn in the transcript, under the path that names them (`[images] inline` in the settings). Kitty 0.28 or newer, with 24-bit colour, gets placeholder cells: the picture belongs to the cells, so it scrolls and clips with the text. Every other terminal, WezTerm included, gets half blocks in its own colours, and one without 24-bit colour keeps just the path. Click a picture to open it, or `ctrl+a I` for the newest one; `docs/images.md` has the table and the reason there is no native image in the transcript
- The preview is a popup in lazygit's shape: ninety per cent of the window, centred, with the transcript still behind it at the edges. The picture sits inside a border with its path and its place in the transcript, and `h` / `l` or the arrows step through the pictures in the order the transcript shows them. Kitty, Ghostty and WezTerm place the picture with the kitty graphics protocol and delete it by id on the way out; every other terminal gets half blocks. `[images] protocol` picks that escape, and `auto` reads it from the environment. Esc, q, enter, i or a click beside it closes it, and the transcript comes back where it was.
- Settings in `~/.config/paseo-tui/config.toml`, state in `~/.local/state/paseo-tui`, caches in `~/.cache/paseo-tui`. The usual `XDG_*` variables move them
- Scrolling up is copy mode, and it scrolls at once (`ctrl+a [` opens it too, `ctrl+c` leaves it at the
  bottom), with basic vim binds such as y, shift v, shift y, and / ? forward backward search
- Plugin composer pills under the message box on the left, as plain text: the bridge runs the plugins'
  client code and keeps the labels, next to the activity, with the model and keys on the right

What the pictures did is written to `~/.cache/paseo-tui/images.log` only with `PASEO_TUI_DEBUG=1`: every transmission and deletion, with the reason. `0` and an unset variable write nothing.

**No telemetry.** No analytics, no crash reporting, no usage counters. What does leave the machine, and how to turn off the one thing that can, is in [docs/privacy.md](docs/privacy.md).

**ORIGINAL PROJECT**: <https://github.com/emielvangoor/paseo-tui>

> [!NOTE]
> paseo-tui is an independent, community-built client. It is not affiliated with or endorsed by the Paseo project.

## Acknowledgements

- [**Paseo**](https://github.com/getpaseo/paseo) by Mohamed Boudra, the agent platform this client is built
  for; the bridge is built from its source.
- [**Charm**](https://charm.sh): Bubble Tea, Bubbles, Lip Gloss and Glamour power the interface.

## License

[Apache-2.0](LICENSE). Release binaries embed code from Paseo (also Apache-2.0); see [NOTICE](NOTICE).
