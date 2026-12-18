// Package images renders the sample artwork for the terminal. It prefers a
// native image protocol when one can be identified from the SSH client's
// environment and otherwise falls back to Unicode half-blocks or ASCII.
package images

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"strings"

	termimg "github.com/blacktop/go-termimg"
)

// Protocol is a terminal image protocol supported by the prototype.
type Protocol string

const (
	Auto       Protocol = "auto"
	Kitty      Protocol = "kitty"
	ITerm2     Protocol = "iterm2"
	Sixel      Protocol = "sixel"
	Halfblocks Protocol = "halfblocks"
)

// Renderer is the small abstraction the UI talks to. Native protocols report
// SupportsImages as true; the Unicode half-block fallback reports false.
type Renderer interface {
	SupportsImages() bool
	Render(path string, width, height int) (string, error)
}

// Env is a small case-sensitive view over an SSH session's environment.
type Env map[string]string

// EnvFrom converts the "KEY=VALUE" list returned by ssh.Session.Environ into
// an Env. Last values win, matching normal environment behaviour.
func EnvFrom(pairs []string) Env {
	env := make(Env, len(pairs))
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		env[key] = value
	}
	return env
}

// Get returns an environment value, or the empty string.
func (e Env) Get(key string) string { return e[key] }

// Capabilities describes what the client's terminal appears to understand.
// Detection is intentionally conservative: a native protocol is only reported
// when the SSH environment contains a known indicator.
type Capabilities struct {
	Term        string
	TermProgram string
	Kitty       bool
	ITerm2      bool
	Sixel       bool
}

// Preferred returns the best native protocol, or Halfblocks.
func (c Capabilities) Preferred() Protocol {
	switch {
	case c.Kitty:
		return Kitty
	case c.ITerm2:
		return ITerm2
	case c.Sixel:
		return Sixel
	default:
		return Halfblocks
	}
}

// Detected returns protocols that have a positive environment hint.
func (c Capabilities) Detected() []Protocol {
	var out []Protocol
	if c.Kitty {
		out = append(out, Kitty)
	}
	if c.ITerm2 {
		out = append(out, ITerm2)
	}
	if c.Sixel {
		out = append(out, Sixel)
	}
	return out
}

// DetectCapabilities inspects TERM and the well-known terminal variables. This
// runs on the server, so it deliberately uses only the environment forwarded
// by the SSH client and never emits terminal queries.
func DetectCapabilities(env Env) Capabilities {
	term := strings.ToLower(env.Get("TERM"))
	program := env.Get("TERM_PROGRAM")
	lcTerminal := strings.ToLower(env.Get("LC_TERMINAL"))

	kitty := env.Get("KITTY_WINDOW_ID") != "" ||
		strings.Contains(term, "kitty") ||
		program == "ghostty" ||
		program == "WezTerm" ||
		program == "rio" ||
		env.Get("WEZTERM_PANE") != "" ||
		env.Get("WEZTERM_EXECUTABLE") != ""

	iterm2 := program == "iTerm.app" ||
		strings.Contains(lcTerminal, "iterm") ||
		env.Get("ITERM_SESSION_ID") != ""

	sixel := strings.Contains(term, "sixel") ||
		strings.Contains(term, "mlterm") ||
		strings.Contains(term, "foot") ||
		program == "WezTerm" ||
		program == "mintty" ||
		program == "rio"

	return Capabilities{
		Term:        term,
		TermProgram: program,
		Kitty:       kitty,
		ITerm2:      iterm2,
		Sixel:       sixel,
	}
}

// ParseProtocol turns a configuration value into a Protocol.
func ParseProtocol(value string) (Protocol, error) {
	switch Protocol(strings.ToLower(strings.TrimSpace(value))) {
	case "", Auto:
		return Auto, nil
	case Kitty:
		return Kitty, nil
	case ITerm2:
		return ITerm2, nil
	case Sixel:
		return Sixel, nil
	case Halfblocks:
		return Halfblocks, nil
	default:
		return "", fmt.Errorf("unknown image protocol %q", value)
	}
}

// Label is the human-facing protocol name.
func (p Protocol) Label() string {
	switch p {
	case Kitty:
		return "Kitty"
	case ITerm2:
		return "iTerm2"
	case Sixel:
		return "Sixel"
	case Halfblocks:
		return "Half-blocks"
	case Auto:
		return "Auto"
	default:
		return string(p)
	}
}

func (p Protocol) native() (termimg.Protocol, bool) {
	switch p {
	case Kitty:
		return termimg.Kitty, true
	case ITerm2:
		return termimg.ITerm2, true
	case Sixel:
		return termimg.Sixel, true
	default:
		return termimg.Halfblocks, false
	}
}

// Engine does the actual decoding and rendering. It is safe to reuse between
// sessions, but each session gets its own Engine because the selected protocol
// is session-specific.
type Engine struct {
	fsys       fs.FS
	caps       Capabilities
	protocol   Protocol
	protocols  []Protocol
	noColor    bool
	samplePath string
}

// New creates an image engine for one SSH session.
//
// forced can be "auto" (use the detected protocol) or one of kitty, iterm2,
// sixel, halfblocks.
func New(fsys fs.FS, env Env, forced string) (*Engine, error) {
	requested, err := ParseProtocol(forced)
	if err != nil {
		return nil, err
	}

	caps := DetectCapabilities(env)
	selected := requested
	if selected == Auto {
		selected = caps.Preferred()
	}

	noColor := env.Get("NO_COLOR") != "" || strings.EqualFold(env.Get("TERM"), "dumb")

	return &Engine{
		fsys:      fsys,
		caps:      caps,
		protocol:  selected,
		protocols: []Protocol{Kitty, ITerm2, Sixel, Halfblocks},
		noColor:   noColor,
	}, nil
}

// Capabilities returns the detected client capabilities.
func (e *Engine) Capabilities() Capabilities { return e.caps }

// Current returns the protocol selected for this session.
func (e *Engine) Current() Protocol { return e.protocol }

// SupportsImages reports whether the current selection uses a native protocol.
func (e *Engine) SupportsImages() bool { return e.protocol != Halfblocks && e.protocol != Auto }

// Protocols returns the protocols that can be cycled through in the gallery.
func (e *Engine) Protocols() []Protocol {
	return append([]Protocol(nil), e.protocols...)
}

// Detected reports the native protocols hinted at by the client environment.
func (e *Engine) Detected() []Protocol { return e.caps.Detected() }

// SetProtocol changes the active protocol, rejecting unknown values.
func (e *Engine) SetProtocol(p Protocol) error {
	if _, err := ParseProtocol(string(p)); err != nil || p == Auto {
		return fmt.Errorf("unknown image protocol %q", p)
	}
	e.protocol = p
	return nil
}

// NextProtocol cycles to the next available protocol.
func (e *Engine) NextProtocol(current Protocol) Protocol {
	for i, p := range e.protocols {
		if p == current {
			return e.protocols[(i+1)%len(e.protocols)]
		}
	}
	return e.protocols[0]
}

// Render draws path at the requested cell size using the active protocol.
func (e *Engine) Render(path string, width, height int) (string, error) {
	return e.RenderWithProtocol(e.protocol, path, width, height)
}

// RenderWithProtocol draws path with an explicit protocol. Native failures
// fall back to half-blocks, and the returned error is still populated so the UI
// can explain what happened.
func (e *Engine) RenderWithProtocol(p Protocol, path string, width, height int) (string, error) {
	if e.fsys == nil {
		return "", fmt.Errorf("no asset filesystem configured")
	}
	data, err := fs.ReadFile(e.fsys, path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("decode %s: %w", path, err)
	}

	width = clamp(width, 8, 120)
	height = clamp(height, 2, 40)

	if p == Auto {
		p = e.protocol
	}
	if p == Halfblocks {
		return renderHalfblocks(img, width, height, e.noColor), nil
	}

	cellW, cellH := fitCells(img.Bounds().Dx(), img.Bounds().Dy(), width, height)

	out, nativeErr := e.renderNative(p, img, cellW, cellH)
	if nativeErr != nil {
		return renderHalfblocks(img, width, height, e.noColor), nativeErr
	}
	return out, nil
}

func (e *Engine) renderNative(p Protocol, img image.Image, width, height int) (string, error) {
	tp, ok := p.native()
	if !ok {
		return "", fmt.Errorf("%s is not a native protocol", p.Label())
	}
	renderer, err := termimg.GetRenderer(tp)
	if err != nil {
		return "", err
	}

	opts := termimg.RenderOptions{
		Width:     width,
		ScaleMode: termimg.ScaleFit,
	}
	switch p {
	case Kitty:
		// Unicode placeholders keep the image in the text flow, which is what
		// a Bubble Tea view needs. The kitty protocol is the most TUI-friendly
		// of the native protocols.
		opts.KittyOpts = &termimg.KittyOptions{
			Compression: true,
			UseUnicode:  true,
		}
	case ITerm2:
		opts.ITerm2Opts = &termimg.ITerm2Options{PreserveAspectRatio: true}
	case Sixel:
		opts.SixelOpts = &termimg.SixelOptions{
			Colors:    128,
			ClearMode: termimg.SixelClearPrecise,
		}
	}

	out, err := renderer.Render(img, opts)
	if err != nil {
		return "", fmt.Errorf("%s renderer: %w", p.Label(), err)
	}
	if strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("%s renderer produced no output", p.Label())
	}

	// Native protocols paint over the cells at the cursor. Reserve the rows
	// they cover so the rest of the dashboard keeps its layout.
	if p != Kitty {
		if height > 1 {
			out += strings.Repeat("\n", height-1)
		}
	}
	return out, nil
}

// fitCells keeps the image's aspect ratio while fitting it into a cell box.
// A terminal cell is roughly twice as tall as it is wide, hence the factor of
// two.
func fitCells(imgW, imgH, maxW, maxH int) (int, int) {
	if imgW <= 0 || imgH <= 0 {
		return clamp(maxW, 1, 120), clamp(maxH, 1, 40)
	}
	if maxW < 1 || maxH < 1 {
		return 1, 1
	}

	cellRatio := (2 * float64(imgW)) / float64(imgH)
	w := maxW
	h := int(float64(w)/cellRatio + 0.5)
	if h > maxH {
		h = maxH
		w = int(float64(h)*cellRatio + 0.5)
	}
	if h < 1 {
		h = 1
	}
	if w < 1 {
		w = 1
	}
	return w, h
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

var _ Renderer = (*Engine)(nil)

// backgroundColor is used when compositing transparent artwork.
var backgroundColor = color.RGBA{R: 0x0b, G: 0x0f, B: 0x19, A: 0xff}
