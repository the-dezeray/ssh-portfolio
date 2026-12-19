package terminal

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"terminalapp/internal/board"
)

// TestLayoutFitsCommonTerminals guards the responsive layout: no line may be
// wider than the client's terminal and no screen may be taller than it.
func TestLayoutFitsCommonTerminals(t *testing.T) {
	sizes := [][2]int{
		{120, 40}, {100, 32}, {80, 24}, {68, 24}, {60, 20}, {40, 15}, {100, 18}, {80, 20},
	}

	// A representative board with short and maximum-length notes.
	sampleStore := board.NewMemory()
	if _, err := sampleStore.Post("Ada", "Short and sweet."); err != nil {
		t.Fatal(err)
	}
	if _, err := sampleStore.Post("Grace", strings.Repeat("A long note that needs wrapping across several lines to test the board layout. ", 3)); err != nil {
		t.Fatal(err)
	}

	base := testModel()
	base.opts.Board = sampleStore

	variants := func() []struct {
		name  string
		setup func(m Model) Model
	} {
		return []struct {
			name  string
			setup func(m Model) Model
		}{
			{"welcome", func(m Model) Model { m.screen = ScreenWelcome; return m }},
			{"home", func(m Model) Model { m.screen = ScreenHome; return m }},
			{"home-empty", func(m Model) Model {
				m.screen = ScreenHome
				m.opts.Board = board.NewMemory()
				return m
			}},
			{"home-narrow", func(m Model) Model {
				m.screen = ScreenHome
				m.opts.Profile.Tagline = strings.Repeat("tagline ", 20)
				m.opts.Profile.Availability = "Open to new opportunities"
				return m
			}},
			{"about", func(m Model) Model { m.screen = ScreenAbout; return m }},
			{"about-end", func(m Model) Model { m.screen = ScreenAbout; m.aboutOffset = 1 << 20; return m }},
			{"projects", func(m Model) Model { m.screen = ScreenProjects; return m }},
			{"projects-last", func(m Model) Model {
				m.screen = ScreenProjects
				m.projectIndex = len(m.profile().Projects) - 1
				return m
			}},
			{"project-detail", func(m Model) Model { m.screen = ScreenProjectDetail; return m }},
			{"project-detail-last", func(m Model) Model {
				m.screen = ScreenProjectDetail
				m.projectIndex = len(m.profile().Projects) - 1
				return m
			}},
			{"project-detail-end", func(m Model) Model { m.screen = ScreenProjectDetail; m.detailOffset = 1 << 20; return m }},
			{"board-empty", func(m Model) Model {
				m.screen = ScreenBoard
				m.opts.Board = board.NewMemory()
				m.refreshBoard()
				return m
			}},
			{"board", func(m Model) Model { m.screen = ScreenBoard; m.refreshBoard(); return m }},
			{"board-notice", func(m Model) Model {
				m.screen = ScreenBoard
				m.boardNotice = "Note posted — thank you."
				m.refreshBoard()
				return m
			}},
			{"board-end", func(m Model) Model { m.screen = ScreenBoard; m.refreshBoard(); m.boardOffset = 1 << 20; return m }},
			{"compose", func(m Model) Model { m.screen = ScreenCompose; m.composeAuthor = "guest"; m.composeField = 1; return m }},
			{"compose-typed", func(m Model) Model {
				m.screen = ScreenCompose
				m.composeAuthor = "Desiree"
				m.composeBody = strings.Repeat("This is a long draft message that wraps. ", 6)
				m.composeField = 1
				return m
			}},
			{"compose-error", func(m Model) Model {
				m.screen = ScreenCompose
				m.composeAuthor = ""
				m.composeBody = ""
				m.composeField = 0
				m.composeErr = "please enter your name"
				return m
			}},
			{"contact", func(m Model) Model { m.screen = ScreenContact; return m }},
			{"contact-end", func(m Model) Model { m.screen = ScreenContact; m.contactOffset = 1 << 20; return m }},
			{"gallery", func(m Model) Model {
				m.screen = ScreenGallery
				m.hasLoading = false
				w, h := m.imageSize()
				row := strings.Repeat("▀", w)
				m.imageBody = strings.Repeat(row+"\n", h-1) + row
				return m
			}},
			{"gallery-error", func(m Model) Model {
				m.screen = ScreenGallery
				m.hasLoading = false
				w, h := m.imageSize()
				row := strings.Repeat("▀", w)
				m.imageBody = strings.Repeat(row+"\n", h-1) + row
				m.imageErr = "a long native protocol failure message that should stay inside the card"
				return m
			}},
			{"help", func(m Model) Model { m.screen = ScreenHelp; return m }},
			{"goodbye", func(m Model) Model { m.screen = ScreenGoodbye; return m }},
		}
	}

	for _, size := range sizes {
		width, height := size[0], size[1]
		for _, variant := range variants() {
			m := base
			m.width, m.height = width, height
			// Provide a clock-stable but recent timestamp for board entries.
			msgs := sampleStore.List()
			for i := range msgs {
				msgs[i].CreatedAt = time.Now().Add(-time.Duration(i+1) * time.Hour)
			}
			m.boardMessages = msgs
			m = variant.setup(m)

			lines := strings.Split(m.View().Content, "\n")
			if len(lines) > height {
				t.Errorf("%dx%d %s: %d lines exceed height %d", width, height, variant.name, len(lines), height)
			}
			for i, line := range lines {
				if got := lipgloss.Width(line); got > width {
					t.Errorf("%dx%d %s: line %d is %d cells wide: %q", width, height, variant.name, i, got, line)
					break
				}
			}
		}
	}
}

// TestBoardMessagesStayFullyReadable verifies that scrolling reaches every
// line of a long note on a normal terminal.
func TestBoardMessagesStayFullyReadable(t *testing.T) {
	store := board.NewMemory()
	body := "oldest " + strings.Repeat("segment ", 30) + "lastmarker"
	if _, err := store.Post("Ada", body); err != nil {
		t.Fatal(err)
	}
	// Two newer notes push the first one below the fold on an 80×24 terminal.
	for _, author := range []string{"Grace", "Linus"} {
		if _, err := store.Post(author, "newest "+strings.Repeat("filler ", 34)); err != nil {
			t.Fatal(err)
		}
	}
	home := openHomeWithBoard(t, store)
	home.width, home.height = 80, 24
	m := openBoardViaMenu(t, home)
	if strings.Contains(m.View().Content, "lastmarker") {
		t.Fatal("older note should start below the fold")
	}

	m = update(t, m, key(tea.KeyEnd, "", 0))
	if got := m.View().Content; !strings.Contains(got, "lastmarker") {
		t.Error("scrolling to the end should reveal the end of the note")
	}
	m = update(t, m, key(tea.KeyHome, "", 0))
	if m.boardOffset != 0 {
		t.Errorf("home: boardOffset = %d, want 0", m.boardOffset)
	}
}
