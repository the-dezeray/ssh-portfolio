# SSH Portfolio

A professional portfolio and shared message board served entirely over SSH.
Connect and you get a full-screen, keyboard-driven experience — not a shell.

Built with [Wish](https://github.com/charmbracelet/wish),
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Lip Gloss](https://github.com/charmbracelet/lipgloss),
[Tarang](https://github.com/vyrx-dev/tarang) and
[go-termimg](https://github.com/blacktop/go-termimg).

![Sample artwork](assets/images/sample.png)

## What it does

- **A portfolio in the terminal.** Visitors land on an animated welcome, then
  move through a home screen, About, Projects with full case studies, Contact
  and Help — all keyboard driven and responsive to the terminal size.
- **A live dashboard.** The home screen draws a coloured 14-day message-board
  activity chart, a stack-footprint bar chart aggregated from the projects and
  metric chips, adapting from a compact sparkline strip at 80×24 up to the full
  dashboard on taller terminals. The message board shows a 7-day activity strip
  and About renders optional skill bars when levels are set in `profile.json`.
- **A shared message board.** Visitors can read notes, write new ones and see
  other people's messages. Notes are persisted to a JSON file with atomic
  writes, shared across every session, and refreshed in the background while
  the board is open.
- **SSH, not a website.** One Go binary listens for SSH sessions, allocates a
  PTY and runs a Bubble Tea program per connection.
- **No shell, no escape.** Sessions only ever render the application. There is
  no command execution, file browser or host shell behind it.
- **Independent clients.** Every connection gets its own model, menu cursor,
  scroll position, animation set and image renderer. The only shared state is
  the read-only profile and the mutex-guarded message board store.
- **Responsive.** The layout adapts to the client's window size, with a compact
  mode for small terminals. Long pages scroll instead of overflowing.
- **Animated, but optional.** Tarang drives the typewriter welcome, the title
  highlight and the gallery loading reveal, and the availability dot on the
  Welcome and Home screens breathes through mint shades. Motion can be disabled
  server-side or per client.
- **Real terminal images.** Kitty, iTerm2 and Sixel are supported through
  go-termimg, with a built-in Unicode half-block renderer and an ASCII fallback
  when colour is unavailable. The Gallery screen demonstrates this.

## Quick start

Requirements:

- Go **1.26 or newer** (the Tarang Bubble Tea adapter requires it; tested with
  Go 1.27.5).

```sh
go mod download
go run ./cmd/server
```

The server generates `.ssh/id_ed25519` on first run and listens on port `2222`.

Connect from another terminal:

```sh
ssh -p 2222 guest@localhost
```

Any username and any password/key is accepted by default because authentication
is left to the deployment (see [Security notes](#security-notes)). Your SSH
username becomes the display name in the top bar and the default author name
when writing a note on the message board.

### Keys

| Key | Action |
| --- | --- |
| `↑` / `↓`, `k` / `j` | Move through menus and scroll long pages |
| `enter`, `space`, `→` | Open the selected destination |
| `←` / `→` | Switch projects in a case study |
| `1` – `7` | Jump directly to a destination from home |
| `esc`, `←`, `backspace`, `h` | Go back (exit from home) |
| `n` | Write a new note on the message board |
| `r` | Refresh the message board or reload the gallery artwork |
| `tab` / `shift+tab` | Switch compose fields / cycle the image protocol |
| `pgup` / `pgdown`, `home` / `end` | Page through long content |
| `q` | Close the session (shows a farewell screen) |
| `ctrl+c` | Close immediately |

While the compose form is open, every printable key — including `q` — is text.
`ctrl+u` clears the focused field, `enter` on the name field moves to the
message, and `enter` on the message field posts the note.

## Customising the portfolio

All portfolio content lives in [`profile.json`](profile.json) in the repository
root. Edit it and restart the server (or point `PROFILE_PATH` at another file).
The built-in fallback in `internal/profile` mirrors `profile.json`, so the
server still starts if the file is missing. Invalid JSON or missing required
fields (`name`, `role`, project names) fail fast at startup.

```json
{
  "name": "Desiree Chingwaru",
  "role": "Software Engineer",
  "tagline": "…",
  "location": "Botswana · Remote-friendly",
  "availability": "Open to new opportunities",
  "email": "…",
  "contact_note": "…",
  "about": ["Paragraph one.", "Paragraph two."],
  "socials": [{ "label": "GitHub", "handle": "@the-dezeray", "url": "https://github.com/the-dezeray" }],
  "skills": [{ "title": "Languages", "skills": ["Go", "TypeScript", "Python"], "levels": { "Go": 88, "TypeScript": 84, "Python": 82 } }],
  "experience": [{ "role": "…", "company": "…", "period": "…", "summary": "…", "highlights": ["…"] }],
  "projects": [{ "name": "…", "year": "2026", "tagline": "…", "description": "…", "stack": ["Go"], "highlights": ["…"], "link": "https://…" }]
}
```

Omitted keys keep their built-in defaults; lists you do include replace the
default list entirely. Limits (for example 12 projects, 48-character name,
280-character tagline) are validated at startup so the layout cannot be broken
by an overlong field. `levels` is optional on each skill group: map skill names
to a number from 1 to 100 to render coloured proficiency bars on About. Skills
without a level are listed as text, and unknown skill names or out-of-range
levels fail validation at startup.

## Message board

- Notes are stored newest first in a single JSON file (`BOARD_PATH`, default
  `.data/messages.json`).
- Writes go to a temporary file in the same directory, are synced, and then
  atomically rename over the board file; a crash mid-write cannot corrupt it.
- Author names are limited to 24 characters and messages to 280 characters.
  Control characters (including ANSI escapes) are stripped before storage, so
  one visitor cannot inject terminal sequences into another visitor's session.
- The newest 200 notes are kept.
- Each session is rate limited to one post every 5 seconds.
- While the board is open it refreshes every 4 seconds, so notes from other
  sessions appear without leaving the screen. `r` forces an immediate refresh.
- Messages are shared by every visitor who can reach the SSH endpoint. Treat
  the board as public; there is no moderation UI. Delete the JSON file to reset
  the board.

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
| `APP_NAME` | `PORTFOLIO` | Title shown in the top bar and terminal window. |
| `PROFILE_PATH` | `profile.json` | Portfolio content JSON. Missing file uses the built-in sample. |
| `BOARD_PATH` | `.data/messages.json` | Shared message board JSON file. |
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

## Screens

| Screen | Contents |
| --- | --- |
| Welcome | Animated name/role reveal, availability, tagline, session info. |
| Home | Name, role, tagline, board activity chart, stack footprint bars, metric chips and seven destinations. |
| About | Bio paragraphs, skill bars or grouped skills, experience with highlights. Scrollable. |
| Projects | Project list with year/stack, selected summary preview, scrollable case studies. |
| Message Board | Shared guestbook with a 7-day activity strip, newest-first notes, relative timestamps and live refresh. |
| New Note | Compose form for name and message with validation, counters and rate limiting. |
| Contact | Contact note, email/social rows, location shortcut, link to the board. |
| Gallery | Sample artwork rendered via Kitty/iTerm2/Sixel/half-blocks. |
| Help | Complete key reference. |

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
internal/profile/      portfolio schema, validation and default content
internal/board/        concurrency-safe, file-backed message board store
internal/sshserver/    Wish server, loads profile + board, wires sessions
internal/terminal/     Bubble Tea model, update loop, views, styles
internal/animations/   Tarang wrappers for welcome/title/loading effects
internal/images/       protocol detection, go-termimg integration, fallbacks
assets/                embedded PNG artwork
profile.json           editable portfolio content
```

Notable design choices:

- **One model per connection.** `handler` constructs a new `terminal.Model` and
  `images.Engine` for each SSH session. No global mutable UI state exists.
- **Shared only where intended.** The profile is immutable after startup and
  the board store serialises reads and writes behind a mutex.
- **Persistence that fails safely.** A note is written to disk before it is
  added to the in-memory board, so a failed write never shows a phantom post.
- **Untrusted text is cleaned twice.** Compose input, stored notes and profile
  strings are stripped of control characters before rendering.
- **Layout budgets.** Every screen draws into a line budget derived from the
  terminal height; long-form screens (About, Project detail, Contact, Message
  board) scroll inside that window. Tests assert no line exceeds the terminal
  width or height at sizes from 40×15 to 120×40.
- **Animations are just commands.** Tarang's adapter schedules ticks as Bubble
  Tea commands; there is no second render loop.
- **No OS shell.** The session handler returns a model; it never starts a
  process or reads host files.

## Docker

```sh
docker build -t ssh-portfolio .
docker run --rm -p 2222:2222 \
  -v ssh-portfolio-data:/data \
  ssh-portfolio
```

The image runs as an unprivileged user. `/data` holds the generated host key
and the message board (`BOARD_PATH=/data/messages.json`), so mount a volume to
keep both stable between restarts. To customise the profile in Docker, mount
your own file and point `PROFILE_PATH` at it:

```sh
docker run --rm -p 2222:2222 \
  -v ssh-portfolio-data:/data \
  -v "$PWD/profile.json:/app/profile.json:ro" \
  ssh-portfolio
```

## Railway

The repository includes a multi-stage `Dockerfile` and `railway.toml`.

1. Create a Railway project from the repository (the Dockerfile builder is
   selected automatically).
2. Railway injects `PORT`; the server binds `0.0.0.0:$PORT`.
3. Attach a volume mounted at `/data` so the SSH host key and the message board
   survive deploys. Without a volume the host key is regenerated (clients warn
   about a changed host key) and posted notes are lost on restart.
4. Expose the service over TCP. Railway's public networking supports raw TCP;
   connect with the host and port it gives you:

   ```sh
   ssh -p <railway-port> guest@<railway-host>
   ```

Optional variables: `APP_NAME`, `MOTION=off`, `IMAGE_PROTOCOL=auto`.
`PROFILE_PATH=/app/profile.json` and `BOARD_PATH=/data/messages.json` are set in
the image.

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

The Tarang Bubble Tea adapter is published as a separate module that declares
its root dependency as `v0.0.0` for in-repo development. `go.mod` pins both to
the same commit with a `replace` directive; keep them in sync when upgrading.

Tests cover configuration parsing, profile loading and validation, the message
board store (sanitisation, limits, persistence, corruption handling, concurrent
writers), skill-level validation, daily activity bucketing, stack aggregation,
sparkline and bar-chart sizing, the pulsing status ticker, protocol detection,
half-block rendering, navigation, compose validation and rate limiting,
scrolling and pagination, per-model isolation, responsive layout at eight
terminal sizes across all screens and states, and SSH integration tests that
connect real clients, exercise the welcome/quit flow and post a note from one
session that a second session reads back.

## Security notes

This is a prototype. By default Wish accepts every client without
authentication. That is convenient for a local demo, but before exposing it to
the internet add authentication, connection rate limiting and host-key
management appropriate to your deployment. The application itself does not
provide a shell or file access, but the SSH endpoint is open.

The message board is public to anyone who can connect. Input is sanitised and
size-limited, posts are rate limited per session, and the store is capped at
200 notes, but there is no content moderation or authentication of authors.

## Limitations

- Detection is hint-based; it cannot probe the client terminal. Use
  `IMAGE_PROTOCOL` or the gallery's protocol switcher when in doubt.
- Native protocol output depends on the client and any multiplexer (tmux, screen)
  in between. Half-blocks are the dependable baseline.
- Message board storage is a single JSON file intended for modest traffic; a
  database would be a better fit for very busy deployments.
- No audio or mouse interaction.
