# SSH Terminal Experience

A small, polished terminal application served entirely over SSH. Connect and
you get a full-screen, keyboard-driven interface — not a shell.

Built with [Wish](https://github.com/charmbracelet/wish),
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Lip Gloss](https://github.com/charmbracelet/lipgloss),
[Tarang](https://github.com/vyrx-dev/tarang) and
[go-termimg](https://github.com/blacktop/go-termimg).

![Sample artwork](assets/images/sample.png)

## What it does

- **SSH, not a website.** One Go binary listens for SSH sessions, allocates a
  PTY and runs a Bubble Tea program per connection.
- **No shell, no escape.** Sessions only ever render the application. There is
  no command execution, file browser or host shell behind it.
- **Independent clients.** Every connection gets its own model, menu cursor,
  animation set and image renderer. Two simultaneous clients do not share UI
  state.
- **Responsive.** The layout adapts to the client's window size, with a compact
  mode for small terminals. Window changes are forwarded as resize messages.
- **Animated, but optional.** Tarang drives the typewriter welcome, the menu
  title highlight and the gallery loading reveal. Motion can be disabled
  server-side or per client.
- **Real terminal images.** Kitty, iTerm2 and Sixel are supported through
  go-termimg, with a built-in Unicode half-block renderer and an ASCII fallback
  when colour is unavailable. Capabilities are detected conservatively from the
  client environment; nothing is assumed.

## Quick start

Requirements:

- Go **1.26 or newer** (the Tarang Bubble Tea adapter requires it; tested with
  Go 1.27.4).

```sh
go mod download
go run ./cmd/server
```

The server generates `.ssh/id_ed25519` on first run and listens on port `2222`.

Connect from another terminal:

```sh
ssh -p 2222 guest@localhost
```

Any username and any password/key is accepted by default because this is a
prototype. The UI uses the SSH username as the display name.

### Keys

| Key | Action |
| --- | --- |
| `↑` / `↓`, `k` / `j` | Move through the menu |
| `enter`, `space`, `→` | Open the selected destination |
| `1` – `4` | Jump directly to a destination |
| `esc`, `←`, `backspace` | Go back (exit from the menu) |
| `tab` / `shift+tab` | Cycle image protocol in the gallery |
| `r` | Re-render the sample artwork |
| `q` | Close the session (shows a farewell screen) |
| `ctrl+c` | Close immediately |

## Configuration

Everything is environment-driven, so the same build works locally, in Docker
and on a platform such as Railway.

| Variable | Default | Purpose |
| --- | --- | --- |
| `SSH_ADDR` | `0.0.0.0:2222` | Full listen address. Wins over the host/port variables. |
| `SSH_HOST` | `0.0.0.0` | Listen host when `SSH_ADDR` is unset. |
| `SSH_PORT` | `2222` | Listen port when `SSH_ADDR` is unset. |
| `PORT` | — | Platform-provided port. Wins over `SSH_PORT`. |
| `SSH_HOST_KEY_PATH` | `.ssh/id_ed25519` | Private host key. Generated when missing. |
| `APP_NAME` | `TERMINAL EXPERIENCE` | Title shown in the UI and terminal window. |
| `MOTION` | `on` | `on`/`off`, `true`/`false`, `1`/`0`. |
| `IMAGE_PROTOCOL` | `auto` | `auto`, `kitty`, `iterm2`, `sixel` or `halfblocks`. |
| `SSH_IDLE_TIMEOUT` | disabled | Go duration, e.g. `30m`. |
| `SSH_MAX_TIMEOUT` | disabled | Go duration, e.g. `8h`. |

Client-side environment is also respected:

- `NO_COLOR` and `TERM=dumb` switch the palette and artwork to plain output.
- `REDUCED_MOTION=1` disables animation for that session.
- `TERM`/`COLORTERM` choose the colour profile.
- `KITTY_WINDOW_ID`, `TERM_PROGRAM`, `WEZTERM_PANE`, `ITERM_SESSION_ID`, etc.
  provide image-protocol hints.

OpenSSH only forwards environment variables that are explicitly sent, so if a
terminal hint is not in `TERM`, pass it yourself:

```sh
ssh -p 2222 -o SetEnv=TERM_PROGRAM=iTerm.app guest@localhost
ssh -p 2222 -o SetEnv=REDUCED_MOTION=1 guest@localhost
```

The gallery always lets you cycle protocols with `tab`, so a missed hint is
never fatal.

## Image behaviour

The server cannot query the client's terminal, so detection uses only the SSH
environment. The rules are deliberately conservative:

1. If `IMAGE_PROTOCOL` names a protocol, that protocol is used.
2. Otherwise a native protocol is selected only when the environment contains a
   known hint (`kitty` in `TERM`, `KITTY_WINDOW_ID`, `TERM_PROGRAM=iTerm.app`,
   Sixel-capable `TERM`, WezTerm, etc.).
3. Otherwise the Unicode half-block renderer is used.
4. If a native renderer fails at runtime, the gallery falls back to half-blocks
   and displays the error rather than leaving a blank screen.
5. With `NO_COLOR`/`TERM=dumb`, the half-block renderer emits luminance ASCII.

Kitty uses Unicode placeholders so the image stays in the text flow. iTerm2 and
Sixel reserve their rows manually in the card layout.

If your SSH client strips or does not forward the useful variables, forcing a
protocol is the most reliable option:

```sh
IMAGE_PROTOCOL=kitty go run ./cmd/server
```

## Architecture

```text
cmd/server/            process entry point, signals, graceful shutdown
internal/config/       environment configuration and validation
internal/sshserver/    Wish server, per-session model/renderer wiring
internal/terminal/     Bubble Tea model, update loop, views, styles
internal/animations/   Tarang wrappers for welcome/title/loading effects
internal/images/       protocol detection, go-termimg integration, fallbacks
assets/                embedded PNG artwork
```

Notable design choices:

- **One model per connection.** `handler` constructs a new `terminal.Model` and
  `images.Engine` for each SSH session. No global mutable UI state exists.
- **Animations are just commands.** Tarang's adapter schedules ticks as Bubble
  Tea commands; there is no second render loop. A finished or reduced-motion
  animation schedules nothing.
- **Images render off the event loop.** Decoding and rasterising happen inside a
  `tea.Cmd`. Tokens discard stale results after a protocol switch or resize.
- **View fields, not program options.** Alt-screen, window title and mouse mode
  are declared on `tea.View`, following Bubble Tea v2.
- **No OS shell.** The session handler returns a model; it never starts a
  process or reads host files.

## Docker

```sh
docker build -t ssh-terminal .
docker run --rm -p 2222:2222 \
  -v ssh-terminal-key:/data \
  ssh-terminal
```

The image runs as an unprivileged user. `/data` holds the generated host key, so
mount a volume if you want clients to see a stable host key between restarts.

## Railway

The repository includes a multi-stage `Dockerfile` and `railway.toml`.

1. Create a Railway project from the repository (the Dockerfile builder is
   selected automatically).
2. Railway injects `PORT`; the server binds `0.0.0.0:$PORT`.
3. Attach a volume mounted at `/data` so `SSH_HOST_KEY_PATH` survives deploys.
   Without a volume the key is regenerated and SSH clients will warn about a
   changed host key.
4. Expose the service over TCP. Railway's public networking supports raw TCP;
   connect with the host and port it gives you:

   ```sh
   ssh -p <railway-port> guest@<railway-host>
   ```

Optional variables: `APP_NAME`, `MOTION=off`, `IMAGE_PROTOCOL=auto`.

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

The Tarang Bubble Tea adapter is published as a separate module that declares
its root dependency as `v0.0.0` for in-repo development. `go.mod` pins both to
the same commit with a `replace` directive; keep them in sync when upgrading.

Tests cover configuration parsing, protocol detection, half-block rendering,
menu navigation, per-model isolation, responsive layout at several terminal
sizes, view rendering at tiny sizes, and an SSH integration test that connects
with a real client, requests a PTY, reads the welcome screen and quits. The
integration test also verifies that two simultaneous sessions advance
independently.

## Security notes

This is a prototype. By default Wish accepts every client without
authentication. That is convenient for a local demo, but before exposing it to
the internet add authentication, connection rate limiting and host-key
management appropriate to your deployment. The application itself still does not
provide a shell or file access, but the SSH endpoint is open.

## Limitations

- Detection is hint-based; it cannot probe the client terminal. Use
  `IMAGE_PROTOCOL` or the gallery's protocol switcher when in doubt.
- Native protocol output depends on the client and any multiplexer (tmux, screen)
  in between. Half-blocks are the dependable baseline.
- No persistence: sessions are ephemeral by design.
- No audio, mouse interaction or collaborative features.
