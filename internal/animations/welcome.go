// Package animations wraps the Tarang Bubble Tea adapter so the terminal
// package does not need to know about effect configuration, colour profiles,
// or motion preferences.
package animations

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang"
	bttarang "github.com/vyrx-dev/tarang/adapters/bubbletea"
	"github.com/vyrx-dev/tarang/effects"
)

// Settings controls how an animation is built for one session.
type Settings struct {
	// ReducedMotion renders the final frame immediately and schedules no
	// ticks. This is the non-animated fallback.
	ReducedMotion bool
	// Profile limits the ANSI colour depth to what the client can display.
	Profile tarang.ColorProfile
}

// Model is the Bubble Tea component returned by Tarang's adapter.
type Model = bttarang.Model

// TickMsg and DoneMsg let callers route Tarang messages without importing the
// adapter package directly.
type TickMsg = bttarang.TickMsg
type DoneMsg = bttarang.DoneMsg

// ProfileFromEnv chooses an ANSI colour profile from the SSH client's
// environment. The server process' own environment is irrelevant here.
func ProfileFromEnv(env map[string]string) tarang.ColorProfile {
	if env["NO_COLOR"] != "" || strings.EqualFold(env["TERM"], "dumb") {
		return tarang.ProfileNone
	}

	colorTerm := strings.ToLower(env["COLORTERM"])
	if strings.Contains(colorTerm, "truecolor") || strings.Contains(colorTerm, "24bit") {
		return tarang.ProfileTrueColor
	}
	if strings.Contains(strings.ToLower(env["TERM"]), "256color") {
		return tarang.ProfileANSI256
	}
	return tarang.ProfileANSI16
}

// ReducedMotionFromEnv honours the conventional REDUCED_MOTION variable.
func ReducedMotionFromEnv(env map[string]string) bool {
	v := strings.ToLower(strings.TrimSpace(env["REDUCED_MOTION"]))
	return v != "" && v != "0" && v != "false"
}

func options(s Settings) []bttarang.Option {
	playerOpts := []tarang.Option{
		tarang.WithColorProfile(s.Profile),
	}
	if s.ReducedMotion {
		playerOpts = append(playerOpts, tarang.WithReducedMotion(true))
	}
	return []bttarang.Option{
		bttarang.WithFPS(30),
		bttarang.WithPlayerOptions(playerOpts...),
	}
}

func accentGradient() tarang.Gradient {
	return tarang.NewGradient(
		tarang.MustHex("#5eead4"),
		tarang.MustHex("#38bdf8"),
		tarang.MustHex("#fbbf24"),
	)
}

// Welcome is the typewriter reveal used on the opening screen.
func Welcome(title, tagline string, s Settings) Model {
	text := title + "\n" + tagline
	fx := effects.Typewriter(
		effects.WithTypewriterDuration(1100*time.Millisecond),
		effects.WithTypewriterCursor('▌'),
		effects.WithTypewriterGradient(accentGradient()),
	)
	return bttarang.New(text, fx, options(s)...)
}

// Title is a short one-shot highlight used when the main menu opens.
func Title(title string, s Settings) Model {
	fx := effects.Highlight(
		effects.WithHighlightDuration(850*time.Millisecond),
		effects.WithHighlightGradient(accentGradient()),
	)
	return bttarang.New(title, fx, options(s)...)
}

// Loading is a dot-matrix print reveal used while artwork is being prepared.
func Loading(label string, s Settings) Model {
	fx := effects.Print(
		effects.WithPrintDuration(750*time.Millisecond),
		effects.WithPrintHead('█'),
		effects.WithPrintGradient(accentGradient()),
	)
	return bttarang.New(label, fx, options(s)...)
}

// Batch combines commands and drops nils, matching tea.Batch semantics while
// keeping call sites terse.
func Batch(cmds ...tea.Cmd) tea.Cmd {
	filtered := make([]tea.Cmd, 0, len(cmds))
	for _, cmd := range cmds {
		if cmd != nil {
			filtered = append(filtered, cmd)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	if len(filtered) == 1 {
		return filtered[0]
	}
	return tea.Batch(filtered...)
}
