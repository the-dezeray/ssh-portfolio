package terminal

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"terminalapp/internal/images"
)

func testModel() Model {
	return NewModel(Session{
		User:       "guest",
		RemoteAddr: "127.0.0.1:54321",
		Terminal:   "xterm-256color",
		Width:      100,
		Height:     32,
		Env:        map[string]string{"TERM": "xterm-256color"},
	}, nil, Options{
		AppName:     "TEST TERMINAL",
		Motion:      false,
		SampleImage: "images/sample.png",
	})
}

func key(code rune, text string, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text, Mod: mod}
}

func update(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, _ := m.Update(msg)
	got, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want terminal.Model", next)
	}
	return got
}

func TestStartsOnWelcome(t *testing.T) {
	m := testModel()
	if m.screen != ScreenWelcome {
		t.Fatalf("screen = %v, want welcome", m.screen)
	}
	if got := m.View().Content; got == "" {
		t.Error("welcome view is empty")
	}
}

func TestEnterOpensMenu(t *testing.T) {
	m := update(t, testModel(), key(tea.KeyEnter, "", 0))
	if m.screen != ScreenMenu {
		t.Fatalf("screen = %v, want menu", m.screen)
	}
	if !m.hasTitle {
		t.Error("menu should start its title animation")
	}
	if !strings.Contains(m.View().Content, "Image Gallery") {
		t.Error("menu view should list destinations")
	}
}

func TestMenuNavigationWraps(t *testing.T) {
	m := update(t, testModel(), key(tea.KeyEnter, "", 0))

	m = update(t, m, key(tea.KeyUp, "", 0))
	if m.menuIndex != len(menuItems)-1 {
		t.Errorf("up from first = %d, want %d", m.menuIndex, len(menuItems)-1)
	}

	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.menuIndex != 0 {
		t.Errorf("down from last = %d, want 0", m.menuIndex)
	}

	m = update(t, m, key('2', "2", 0))
	if m.menuIndex != 1 {
		t.Errorf("number jump = %d, want 1", m.menuIndex)
	}
}

func TestOpenAndBackFromHelp(t *testing.T) {
	m := update(t, testModel(), key(tea.KeyEnter, "", 0))
	m = update(t, m, key('3', "3", 0))
	if m.screen != ScreenHelp {
		t.Fatalf("screen = %v, want help", m.screen)
	}

	m = update(t, m, key(tea.KeyEscape, "", 0))
	if m.screen != ScreenMenu {
		t.Fatalf("screen = %v, want menu after escape", m.screen)
	}
}

func TestQuitShowsGoodbyeThenQuits(t *testing.T) {
	m := update(t, testModel(), key('q', "q", 0))
	if m.screen != ScreenGoodbye {
		t.Fatalf("screen = %v, want goodbye", m.screen)
	}
	if got := m.View().Content; !strings.Contains(got, "restored") {
		t.Error("goodbye view should explain the session is closing")
	}

	next, cmd := m.Update(quitAfterMsg{})
	if cmd == nil {
		t.Fatal("expected a quit command")
	}
	if _, ok := next.(Model); !ok {
		t.Fatal("Update did not return a model")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("command returned %T, want tea.QuitMsg", cmd())
	}
}

func TestGalleryLoadsAndCycles(t *testing.T) {
	m := update(t, testModel(), key(tea.KeyEnter, "", 0))
	m = update(t, m, key('1', "1", 0))
	if m.screen != ScreenGallery {
		t.Fatalf("screen = %v, want gallery", m.screen)
	}
	if !m.hasLoading || !m.imageLoading {
		t.Error("gallery should show a loading state")
	}

	// A render result for the active token is accepted.
	token := m.imageToken
	m = update(t, m, imageRenderedMsg{
		token:    token,
		protocol: images.Halfblocks,
		content:  "ARTWORK",
	})
	if m.imageLoading {
		t.Error("imageLoading should be false after a render")
	}
	if m.imageBody != "ARTWORK" {
		t.Errorf("imageBody = %q", m.imageBody)
	}

	// A stale result is discarded.
	m = update(t, m, imageRenderedMsg{token: token - 1, content: "STALE"})
	if m.imageBody != "ARTWORK" {
		t.Error("stale render should be ignored")
	}
}

func TestEveryScreenRenders(t *testing.T) {
	m := testModel()
	for _, screen := range []Screen{
		ScreenWelcome, ScreenMenu, ScreenAbout, ScreenHelp, ScreenGallery, ScreenGoodbye,
	} {
		m.screen = screen
		if got := m.View().Content; got == "" {
			t.Errorf("%v view is empty", screen)
		}
	}
}

func TestViewSurvivesTinyTerminal(t *testing.T) {
	m := testModel()
	m.width, m.height = 24, 8
	for _, screen := range []Screen{ScreenWelcome, ScreenMenu, ScreenAbout, ScreenHelp, ScreenGallery} {
		m.screen = screen
		_ = m.View()
	}
}

func TestModelsAreIndependent(t *testing.T) {
	first := update(t, testModel(), key(tea.KeyEnter, "", 0))
	second := update(t, testModel(), key(tea.KeyEnter, "", 0))

	first = update(t, first, key(tea.KeyDown, "", 0))
	first = update(t, first, key(tea.KeyDown, "", 0))

	if first.menuIndex != 2 {
		t.Errorf("first menuIndex = %d, want 2", first.menuIndex)
	}
	if second.menuIndex != 0 {
		t.Errorf("second menuIndex = %d, want 0", second.menuIndex)
	}
}

func TestCleanLine(t *testing.T) {
	got := cleanLine("hello\n\tworld   this is a long line", 12)
	if strings.ContainsAny(got, "\n\t") {
		t.Errorf("cleanLine kept control characters: %q", got)
	}
	if len([]rune(got)) > 12 {
		t.Errorf("cleanLine = %q, longer than 12 runes", got)
	}
}
