package terminal

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"terminalapp/internal/board"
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
		AppName:     "PORTFOLIO",
		Motion:      false,
		SampleImage: "images/sample.png",
	})
}

func testModelWithBoard(store *board.Store) Model {
	m := testModel()
	m.opts.Board = store
	return m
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

func typeText(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m = update(t, m, key(r, string(r), 0))
	}
	return m
}

// openHome moves a fresh model from the welcome screen to the home screen.
func openHome(t *testing.T) Model {
	t.Helper()
	m := update(t, testModel(), key(tea.KeyEnter, "", 0))
	if m.screen != ScreenHome {
		t.Fatalf("screen = %v, want home", m.screen)
	}
	return m
}

func openHomeWithBoard(t *testing.T, store *board.Store) Model {
	t.Helper()
	m := update(t, testModelWithBoard(store), key(tea.KeyEnter, "", 0))
	if m.screen != ScreenHome {
		t.Fatalf("screen = %v, want home", m.screen)
	}
	return m
}

// openBoardViaMenu uses the number shortcut from the home screen.
func openBoardViaMenu(t *testing.T, m Model) Model {
	t.Helper()
	m = update(t, m, key('3', "3", 0))
	if m.screen != ScreenBoard {
		t.Fatalf("screen = %v, want board", m.screen)
	}
	return m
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

func TestEnterOpensHome(t *testing.T) {
	m := update(t, testModel(), key(tea.KeyEnter, "", 0))
	if m.screen != ScreenHome {
		t.Fatalf("screen = %v, want home", m.screen)
	}
	if !m.hasTitle {
		t.Error("home should start its title animation")
	}
	view := m.View().Content
	for _, want := range []string{"About", "Projects", "Message Board", "Contact", "Gallery", "Help", "Exit"} {
		if !strings.Contains(view, want) {
			t.Errorf("home view should list %q", want)
		}
	}
}

func TestHomeNavigationWrapsAndJumps(t *testing.T) {
	m := openHome(t)

	m = update(t, m, key(tea.KeyUp, "", 0))
	if m.menuIndex != len(menuItems)-1 {
		t.Errorf("up from first = %d, want %d", m.menuIndex, len(menuItems)-1)
	}

	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.menuIndex != 0 {
		t.Errorf("down from last = %d, want 0", m.menuIndex)
	}

	m = update(t, m, key('2', "2", 0))
	if m.screen != ScreenProjects {
		t.Errorf("number jump 2 opened %v, want projects", m.screen)
	}

	// There is no eighth destination even though menuIndexForKey accepts 1-9.
	if _, ok := menuIndexForKey("8"); ok {
		t.Error("key 8 should not map to a destination")
	}
	if idx, ok := menuIndexForKey("7"); !ok || idx != len(menuItems)-1 {
		t.Errorf("key 7 mapped to (%d, %v)", idx, ok)
	}
}

func TestOpenAndBackFromHelp(t *testing.T) {
	m := openHome(t)
	m = update(t, m, key('6', "6", 0))
	if m.screen != ScreenHelp {
		t.Fatalf("screen = %v, want help", m.screen)
	}
	if !strings.Contains(m.View().Content, "NAVIGATION") {
		t.Error("help view should list key bindings")
	}

	m = update(t, m, key(tea.KeyEscape, "", 0))
	if m.screen != ScreenHome {
		t.Fatalf("screen = %v, want home after escape", m.screen)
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

func TestProjectsBrowseAndDetail(t *testing.T) {
	m := openHome(t)
	m = update(t, m, key('2', "2", 0))
	if m.screen != ScreenProjects {
		t.Fatalf("screen = %v, want projects", m.screen)
	}
	view := m.View().Content
	if !strings.Contains(view, "SSH Portfolio") || !strings.Contains(view, "SELECTED") {
		t.Error("projects view should show the project list and selected preview")
	}

	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.projectIndex != 1 {
		t.Errorf("projectIndex = %d, want 1", m.projectIndex)
	}

	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenProjectDetail {
		t.Fatalf("screen = %v, want project detail", m.screen)
	}
	// Gradient headings are styled per rune, so check body text that is
	// rendered as a single styled line.
	if got := m.View().Content; !strings.Contains(got, "Offline-first transcription and translation workflow.") || !strings.Contains(got, "OVERVIEW") {
		t.Error("project detail should render the selected case study")
	}

	// Left/right switch projects without leaving the detail view.
	m = update(t, m, key(tea.KeyRight, "", 0))
	if m.projectIndex != 2 || m.screen != ScreenProjectDetail {
		t.Errorf("right: index=%d screen=%v", m.projectIndex, m.screen)
	}
	m = update(t, m, key(tea.KeyLeft, "", 0))
	if m.projectIndex != 1 {
		t.Errorf("left: index=%d, want 1", m.projectIndex)
	}

	m = update(t, m, key(tea.KeyEscape, "", 0))
	if m.screen != ScreenProjects {
		t.Errorf("escape from detail: screen = %v, want projects", m.screen)
	}
	m = update(t, m, key(tea.KeyEscape, "", 0))
	if m.screen != ScreenHome {
		t.Errorf("escape from projects: screen = %v, want home", m.screen)
	}
}

func TestAboutAndContactScroll(t *testing.T) {
	m := openHome(t)
	m = update(t, m, key('1', "1", 0))
	if m.screen != ScreenAbout {
		t.Fatalf("screen = %v, want about", m.screen)
	}
	if m.aboutOffset != 0 {
		t.Fatalf("aboutOffset = %d, want 0", m.aboutOffset)
	}

	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.aboutOffset != 1 {
		t.Errorf("aboutOffset after down = %d, want 1", m.aboutOffset)
	}

	// End clamps to the last page; further presses must not overshoot.
	m = update(t, m, key(tea.KeyEnd, "", 0))
	last := m.aboutOffset
	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.aboutOffset != last {
		t.Errorf("aboutOffset grew past the end: %d -> %d", last, m.aboutOffset)
	}
	m = update(t, m, key(tea.KeyHome, "", 0))
	if m.aboutOffset != 0 {
		t.Errorf("home: aboutOffset = %d, want 0", m.aboutOffset)
	}

	// Contact can jump to the board with m.
	m = update(t, m, key(tea.KeyEscape, "", 0))
	m = update(t, m, key('4', "4", 0))
	if m.screen != ScreenContact {
		t.Fatalf("screen = %v, want contact", m.screen)
	}
	if got := m.View().Content; !strings.Contains(got, "chingwaru.desiree@gmail.com") {
		t.Error("contact view should show contact details")
	}
	m = update(t, m, key('m', "m", 0))
	if m.screen != ScreenBoard {
		t.Errorf("m from contact: screen = %v, want board", m.screen)
	}
}

func TestBoardEmptyStateAndComposeValidation(t *testing.T) {
	m := openBoardViaMenu(t, openHome(t))
	if got := m.View().Content; !strings.Contains(got, "No notes yet") {
		t.Error("empty board should explain how to start")
	}

	m = update(t, m, key('n', "n", 0))
	if m.screen != ScreenCompose {
		t.Fatalf("screen = %v, want compose", m.screen)
	}
	if m.composeAuthor != "guest" || m.composeField != 1 {
		t.Errorf("compose defaults: author=%q field=%d", m.composeAuthor, m.composeField)
	}

	// Submitting an empty message keeps the form open with an error.
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenCompose || m.composeErr == "" {
		t.Errorf("empty submit: screen=%v err=%q", m.screen, m.composeErr)
	}

	// Escape cancels back to the board without saving.
	m = update(t, m, key(tea.KeyEscape, "", 0))
	if m.screen != ScreenBoard {
		t.Errorf("escape: screen = %v, want board", m.screen)
	}
	if m.opts.Board.Count() != 0 {
		t.Errorf("board count = %d, want 0", m.opts.Board.Count())
	}
}

func TestBoardPostFromCompose(t *testing.T) {
	store := board.NewMemory()
	m := openBoardViaMenu(t, openHome(t))
	m.opts.Board = store

	m = update(t, m, key('n', "n", 0))
	if m.screen != ScreenCompose {
		t.Fatalf("screen = %v, want compose", m.screen)
	}

	// q is text while composing, not a quit key.
	m = typeText(t, m, "quiet hello")
	if m.screen != ScreenCompose {
		t.Fatalf("typing q left compose: screen = %v", m.screen)
	}
	if m.composeBody != "quiet hello" {
		t.Fatalf("composeBody = %q", m.composeBody)
	}

	// Backspace edits the body.
	m = update(t, m, key(tea.KeyBackspace, "", 0))
	if m.composeBody != "quiet hell" {
		t.Errorf("after backspace = %q", m.composeBody)
	}

	m = typeText(t, m, "o")
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenBoard {
		t.Fatalf("after submit: screen = %v, err=%q", m.screen, m.composeErr)
	}
	if m.composeErr != "" {
		t.Errorf("composeErr = %q", m.composeErr)
	}

	msgs := store.List()
	if len(msgs) != 1 || msgs[0].Author != "guest" || msgs[0].Body != "quiet hello" {
		t.Fatalf("stored messages = %+v", msgs)
	}
	view := m.View().Content
	if !strings.Contains(view, "quiet hello") || !strings.Contains(view, "Note posted") {
		t.Error("board view should show the new note and confirmation")
	}
}

func TestComposeNameFieldEditAndTab(t *testing.T) {
	store := board.NewMemory()
	m := openBoardViaMenu(t, openHome(t))
	m.opts.Board = store
	m = update(t, m, key('n', "n", 0))

	// shift+tab moves to the name field.
	m = update(t, m, key(tea.KeyTab, "", tea.ModShift))
	if m.composeField != 0 {
		t.Fatalf("composeField = %d, want 0", m.composeField)
	}
	m = update(t, m, key(tea.KeyBackspace, "", 0)) // remove one char from "guest"
	if m.composeAuthor != "gues" {
		t.Fatalf("composeAuthor = %q, want gues", m.composeAuthor)
	}
	m = typeText(t, m, "t!")
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.composeField != 1 || m.composeErr != "" {
		t.Fatalf("enter on name field: field=%d err=%q", m.composeField, m.composeErr)
	}
	if m.composeAuthor != "guest!" {
		t.Errorf("composeAuthor = %q, want guest!", m.composeAuthor)
	}

	m = typeText(t, m, "A note")
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenBoard {
		t.Fatalf("screen = %v, want board (err=%q)", m.screen, m.composeErr)
	}
	msgs := store.List()
	if len(msgs) != 1 || msgs[0].Author != "guest!" || msgs[0].Body != "A note" {
		t.Errorf("stored = %+v", msgs)
	}
}

func TestComposeRateLimit(t *testing.T) {
	store := board.NewMemory()
	m := openBoardViaMenu(t, openHome(t))
	m.opts.Board = store

	m = update(t, m, key('n', "n", 0))
	m = typeText(t, m, "first note")
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenBoard {
		t.Fatalf("first post failed: err=%q", m.composeErr)
	}

	// A second post within the cooldown is rejected.
	m = update(t, m, key('n', "n", 0))
	m = typeText(t, m, "second note")
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenCompose || !strings.Contains(m.composeErr, "wait") {
		t.Fatalf("expected rate limit, screen=%v err=%q", m.screen, m.composeErr)
	}
	if store.Count() != 1 {
		t.Fatalf("store count = %d, want 1", store.Count())
	}

	// After the cooldown the post succeeds.
	m.lastPost = time.Now().Add(-time.Minute)
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenBoard || store.Count() != 2 {
		t.Fatalf("post after cooldown: screen=%v count=%d err=%q", m.screen, store.Count(), m.composeErr)
	}
}

func TestBoardIsSharedBetweenModels(t *testing.T) {
	store := board.NewMemory()
	first := testModelWithBoard(store)
	second := testModelWithBoard(store)

	first = openBoardViaMenu(t, update(t, first, key(tea.KeyEnter, "", 0)))
	first = update(t, first, key('n', "n", 0))
	first = typeText(t, first, "hello from another session")
	first = update(t, first, key(tea.KeyEnter, "", 0))
	if first.screen != ScreenBoard {
		t.Fatalf("first post failed: %q", first.composeErr)
	}

	// The second model only sees the note once it opens the board.
	second = openBoardViaMenu(t, update(t, second, key(tea.KeyEnter, "", 0)))
	if got := second.View().Content; !strings.Contains(got, "hello from another session") {
		t.Error("second session should see the shared note")
	}
}

func TestBoardBackgroundRefresh(t *testing.T) {
	store := board.NewMemory()
	viewer := openBoardViaMenu(t, openHomeWithBoard(t, store))

	// Another visitor posts while the viewer is sitting on the board.
	if _, err := store.Post("Ada", "a live update"); err != nil {
		t.Fatalf("Post: %v", err)
	}

	// A tick with the active token refreshes the list and schedules the next one.
	viewer = update(t, viewer, boardTickMsg{token: viewer.boardToken})
	if got := viewer.View().Content; !strings.Contains(got, "a live update") {
		t.Error("tick did not refresh the board")
	}
	viewer = update(t, viewer, key(tea.KeyEscape, "", 0))

	// Leaving the board invalidates the token: stale ticks do nothing.
	if viewer.screen != ScreenHome {
		t.Fatalf("screen = %v, want home", viewer.screen)
	}
	if _, cmd := viewer.Update(boardTickMsg{token: viewer.boardToken - 1}); cmd != nil {
		t.Error("stale board tick should not schedule another refresh")
	}
}

func TestBoardScrollClamps(t *testing.T) {
	store := board.NewMemory()
	for i := 0; i < 8; i++ {
		if _, err := store.Post("guest", strings.Repeat("long message ", 6)); err != nil {
			t.Fatalf("Post: %v", err)
		}
	}
	m := testModelWithBoard(store)
	m.width, m.height = 80, 24
	m = openBoardViaMenu(t, update(t, m, key(tea.KeyEnter, "", 0)))

	top := m.View().Content
	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.boardOffset != 1 {
		t.Errorf("boardOffset = %d, want 1", m.boardOffset)
	}
	if m.View().Content == top {
		t.Error("scrolling should change the visible message lines")
	}

	m = update(t, m, key(tea.KeyEnd, "", 0))
	bottom := m.boardOffset
	if bottom <= 0 {
		t.Fatalf("end did not scroll: offset=%d", bottom)
	}
	m = update(t, m, key(tea.KeyDown, "", 0))
	if m.boardOffset != bottom {
		t.Errorf("offset grew past the end: %d -> %d", bottom, m.boardOffset)
	}
}

func TestGalleryLoadsAndCycles(t *testing.T) {
	m := openHome(t)
	m = update(t, m, key('5', "5", 0))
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
	base := testModel()
	screens := []Screen{
		ScreenWelcome, ScreenHome, ScreenAbout, ScreenProjects, ScreenProjectDetail,
		ScreenBoard, ScreenCompose, ScreenContact, ScreenGallery, ScreenHelp, ScreenGoodbye,
	}
	for _, screen := range screens {
		m := base
		m.screen = screen
		if got := m.View().Content; strings.TrimSpace(got) == "" {
			t.Errorf("%v view is empty", screen)
		}
	}
}

func TestViewSurvivesTinyTerminal(t *testing.T) {
	m := testModel()
	m.width, m.height = 24, 8
	for _, screen := range []Screen{
		ScreenWelcome, ScreenHome, ScreenAbout, ScreenProjects, ScreenProjectDetail,
		ScreenBoard, ScreenCompose, ScreenContact, ScreenGallery, ScreenHelp,
	} {
		m.screen = screen
		m.composeBody = strings.Repeat("tiny ", 40)
		_ = m.View()
	}
}

func TestModelsAreIndependent(t *testing.T) {
	first := openHome(t)
	second := openHome(t)

	first = update(t, first, key(tea.KeyDown, "", 0))
	first = update(t, first, key(tea.KeyDown, "", 0))

	if first.menuIndex != 2 {
		t.Errorf("first menuIndex = %d, want 2", first.menuIndex)
	}
	if second.menuIndex != 0 {
		t.Errorf("second menuIndex = %d, want 0", second.menuIndex)
	}

	// Without an explicit shared store, each model has its own memory board.
	first = update(t, first, key('3', "3", 0))
	first = update(t, first, key('n', "n", 0))
	first = typeText(t, first, "private")
	first = update(t, first, key(tea.KeyEnter, "", 0))
	second = update(t, second, key('3', "3", 0))
	if got := second.View().Content; strings.Contains(got, "private") {
		t.Error("models should not share an implicit message board")
	}
}

func TestEmptyProfileSectionsRender(t *testing.T) {
	m := testModel()
	m.opts.Profile.Projects = nil
	m.opts.Profile.Experience = nil
	m.opts.Profile.Skills = nil
	m.opts.Profile.About = nil
	m.opts.Profile.Socials = nil

	for _, screen := range []Screen{ScreenAbout, ScreenProjects, ScreenProjectDetail, ScreenContact} {
		m.screen = screen
		if got := m.View().Content; strings.TrimSpace(got) == "" {
			t.Errorf("%v view is empty with empty profile sections", screen)
		}
	}

	// Enter on an empty project list stays on the list instead of panicking.
	m.screen = ScreenProjects
	m = update(t, m, key(tea.KeyEnter, "", 0))
	if m.screen != ScreenProjects {
		t.Errorf("screen = %v, want projects", m.screen)
	}
	m = update(t, m, key(tea.KeyDown, "", 0))
	m = update(t, m, key(tea.KeyRight, "", 0))
	m.screen = ScreenProjectDetail
	_ = m.View()
}

func TestComposeFieldLimits(t *testing.T) {
	m := openBoardViaMenu(t, openHome(t))
	m = update(t, m, key('n', "n", 0))

	m = typeText(t, m, strings.Repeat("x", board.MaxBodyRunes+20))
	if got := len([]rune(m.composeBody)); got != board.MaxBodyRunes {
		t.Errorf("composeBody length = %d, want %d", got, board.MaxBodyRunes)
	}

	m = update(t, m, key(tea.KeyTab, "", tea.ModShift))
	m = update(t, m, key('u', "", tea.ModCtrl))
	if m.composeAuthor != "" {
		t.Errorf("ctrl+u did not clear author: %q", m.composeAuthor)
	}
	m = typeText(t, m, strings.Repeat("a", board.MaxAuthorRunes+5))
	if got := len([]rune(m.composeAuthor)); got != board.MaxAuthorRunes {
		t.Errorf("composeAuthor length = %d, want %d", got, board.MaxAuthorRunes)
	}
}

func TestCleanLine(t *testing.T) {
	got := cleanLine("hello\n\tworld   this is a long line", 12)
	if strings.ContainsAny(got, "\n\t") {
		t.Errorf("cleanLine kept control characters: %q", got)
	}
	if w := displayWidth(got); w > 12 {
		t.Errorf("cleanLine width = %d, want <= 12 (%q)", w, got)
	}
}

func TestWrapPlainRespectsWidth(t *testing.T) {
	text := "A portfolio and shared message board that lives entirely in your terminal. https://github.com/the-dezeray/ssh-portfolio"
	for _, width := range []int{18, 34, 54, 66, 78} {
		for _, line := range wrapPlain(text, width) {
			if w := displayWidth(line); w > width {
				t.Errorf("width %d: line %q is %d cells", width, line, w)
			}
		}
	}
}

func TestBoardMessagesChanged(t *testing.T) {
	now := time.Now()
	a := []board.Message{{ID: "1", Author: "Ada", Body: "hi", CreatedAt: now}}
	b := []board.Message{{ID: "1", Author: "Ada", Body: "hi", CreatedAt: now}}
	if boardMessagesChanged(a, b) {
		t.Error("identical boards should not count as changed")
	}
	if !boardMessagesChanged(a, nil) {
		t.Error("a removed note should count as changed")
	}
	c := []board.Message{{ID: "2", Author: "Grace", Body: "new", CreatedAt: now}}
	if !boardMessagesChanged(a, c) {
		t.Error("a new note should count as changed")
	}
}

func TestKeyPressSchedulesRepaint(t *testing.T) {
	m := openHome(t)
	_, cmd := m.Update(key(tea.KeyDown, "", 0))
	if cmd == nil {
		t.Fatal("key press should schedule a repaint command")
	}
	if msg := cmd(); msg == nil {
		t.Fatal("repaint command returned no message")
	}
}

func TestFormatWhen(t *testing.T) {
	now := time.Now()
	tests := []struct {
		when time.Time
		want string
	}{
		{now.Add(-10 * time.Second), "just now"},
		{now.Add(-5 * time.Minute), "5m ago"},
		{now.Add(-3 * time.Hour), "3h ago"},
		{now.Add(-2 * 24 * time.Hour), "2d ago"},
	}
	for _, tc := range tests {
		if got := formatWhen(tc.when); got != tc.want {
			t.Errorf("formatWhen(%v) = %q, want %q", tc.when, got, tc.want)
		}
	}
	if got := formatWhen(time.Time{}); got != "" {
		t.Errorf("zero time = %q, want empty", got)
	}
}
