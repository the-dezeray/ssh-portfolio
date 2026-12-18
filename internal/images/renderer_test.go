package images

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDetectCapabilities(t *testing.T) {
	tests := []struct {
		name string
		env  Env
		want Protocol
	}{
		{"kitty term", Env{"TERM": "xterm-kitty"}, Kitty},
		{"kitty window", Env{"KITTY_WINDOW_ID": "1"}, Kitty},
		{"wezterm", Env{"TERM": "xterm-256color", "TERM_PROGRAM": "WezTerm"}, Kitty},
		{"iterm", Env{"TERM": "xterm-256color", "TERM_PROGRAM": "iTerm.app"}, ITerm2},
		{"sixel", Env{"TERM": "xterm-sixel"}, Sixel},
		{"foot", Env{"TERM": "foot"}, Sixel},
		{"plain", Env{"TERM": "xterm-256color"}, Halfblocks},
		{"dumb", Env{"TERM": "dumb"}, Halfblocks},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectCapabilities(tc.env).Preferred(); got != tc.want {
				t.Errorf("Preferred() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectedReturnsAllHints(t *testing.T) {
	caps := DetectCapabilities(Env{
		"TERM":         "xterm-kitty",
		"TERM_PROGRAM": "WezTerm",
	})
	got := caps.Detected()
	want := []Protocol{Kitty, Sixel}
	if len(got) != len(want) {
		t.Fatalf("Detected() = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Detected()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestParseProtocol(t *testing.T) {
	for _, value := range []string{"", "auto", "KITTY", " sixel ", "iterm2", "halfblocks"} {
		if _, err := ParseProtocol(value); err != nil {
			t.Errorf("ParseProtocol(%q): %v", value, err)
		}
	}
	if _, err := ParseProtocol("nope"); err == nil {
		t.Error("expected an error for an unknown protocol")
	}
}

func TestEngineHalfblocksRender(t *testing.T) {
	engine, err := New(testFS(t), Env{"TERM": "xterm-256color"}, "halfblocks")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if engine.SupportsImages() {
		t.Error("half-blocks should not report native image support")
	}

	out, err := engine.Render("images/sample.png", 20, 6)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(out, "▀") {
		t.Error("half-block output should contain the upper block glyph")
	}
	if got := len(strings.Split(out, "\n")); got != 6 {
		t.Errorf("rendered %d lines, want 6", got)
	}
}

func TestEnginePlainFallback(t *testing.T) {
	engine, err := New(testFS(t), Env{"NO_COLOR": "1"}, "halfblocks")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	out, err := engine.Render("images/sample.png", 12, 4)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(out, "\x1b[") {
		t.Error("NO_COLOR output should not contain ANSI escapes")
	}
	if got := len(strings.Split(out, "\n")); got != 4 {
		t.Errorf("rendered %d lines, want 4", got)
	}
}

func TestNextProtocolCycles(t *testing.T) {
	engine, err := New(testFS(t), Env{}, "halfblocks")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	seen := map[Protocol]bool{}
	current := engine.Current()
	for i := 0; i < len(engine.Protocols()); i++ {
		current = engine.NextProtocol(current)
		seen[current] = true
	}
	if !seen[Kitty] || !seen[ITerm2] || !seen[Sixel] || !seen[Halfblocks] {
		t.Errorf("cycle missed a protocol: %v", seen)
	}
}

func TestImageSizeClamped(t *testing.T) {
	engine, err := New(testFS(t), Env{}, "halfblocks")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	out, err := engine.Render("images/sample.png", 1, 1)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.TrimSpace(out) == "" {
		t.Error("tiny renders should still produce content")
	}
}

func testFS(t *testing.T) fstest.MapFS {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 15),
				G: uint8(y * 25),
				B: 180,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test image: %v", err)
	}
	return fstest.MapFS{
		"images/sample.png": &fstest.MapFile{Data: buf.Bytes()},
	}
}
