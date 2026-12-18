package terminal

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// TestLayoutFitsCommonTerminals guards the responsive layout: no line may be
// wider than the client's terminal and no screen may be taller than it.
func TestLayoutFitsCommonTerminals(t *testing.T) {
	sizes := [][2]int{
		{120, 40}, {100, 32}, {80, 24}, {60, 20}, {40, 15}, {100, 18},
	}
	screens := []Screen{
		ScreenWelcome, ScreenMenu, ScreenAbout, ScreenHelp, ScreenGallery, ScreenGoodbye,
	}

	for _, size := range sizes {
		width, height := size[0], size[1]
		for _, screen := range screens {
			m := testModel()
			m.width, m.height = width, height
			m.screen = screen
			if screen == ScreenGallery {
				// Stand in for a rendered frame at the exact size the gallery
				// requests from the image engine.
				m.hasLoading = false
				w, h := m.imageSize()
				row := strings.Repeat("▀", w)
				m.imageBody = strings.Repeat(row+"\n", h-1) + row
			}

			lines := strings.Split(m.View().Content, "\n")
			if len(lines) > height {
				t.Errorf("%dx%d %v: %d lines exceed height", width, height, screen, len(lines))
			}
			for i, line := range lines {
				if got := lipgloss.Width(line); got > width {
					t.Errorf("%dx%d %v: line %d is %d cells wide", width, height, screen, i, got)
					break
				}
			}
		}
	}
}
