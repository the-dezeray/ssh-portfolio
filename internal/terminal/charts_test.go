package terminal

import (
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"terminalapp/internal/board"
	"terminalapp/internal/profile"
)

var testANSIRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)

func stripANSI(s string) string { return testANSIRE.ReplaceAllString(s, "") }

func TestDailyActivityBuckets(t *testing.T) {
	loc := time.FixedZone("test", 2*3600)
	base := time.Date(2026, 12, 20, 0, 0, 0, 0, loc)
	now := base.Add(15 * time.Hour)

	messages := []board.Message{
		{CreatedAt: base.Add(10 * time.Hour).UTC()},              // today
		{CreatedAt: base.Add(12 * time.Hour).UTC()},              // today
		{CreatedAt: base.AddDate(0, 0, -1).Add(5 * time.Hour)},   // yesterday
		{CreatedAt: base.AddDate(0, 0, -13).Add(1 * time.Hour)},  // oldest included day
		{CreatedAt: base.AddDate(0, 0, -14).Add(23 * time.Hour)}, // just outside 14 days
		{CreatedAt: base.AddDate(0, 0, 1).Add(2 * time.Hour)},    // tomorrow, outside
		{CreatedAt: time.Time{}},                                 // zero timestamp ignored
	}

	got := dailyActivity(messages, 14, now)
	if len(got) != 14 {
		t.Fatalf("len = %d, want 14", len(got))
	}
	if got[13] != 2 || got[12] != 1 || got[0] != 1 {
		t.Errorf("buckets = %v, want today=2 yesterday=1 oldest=1", got)
	}
	if sum := sumInts(got); sum != 4 {
		t.Errorf("sum = %d, want 4", sum)
	}

	week := dailyActivity(messages, 7, now)
	if len(week) != 7 || week[6] != 2 || week[5] != 1 || sumInts(week) != 3 {
		t.Errorf("7-day buckets = %v, want today=2 yesterday=1 total=3", week)
	}

	if got := dailyActivity(messages, 0, now); got != nil {
		t.Errorf("days=0 = %v, want nil", got)
	}
}

func TestStackFootprint(t *testing.T) {
	projects := []profile.Project{
		{Stack: []string{"Go", "Python", "go"}},
		{Stack: []string{"TypeScript", "Python", " CSS "}},
		{Stack: []string{"", "   "}},
	}
	got := stackFootprint(projects)
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4: %+v", len(got), got)
	}
	// Count descending, ties keep first-seen order: Go, Python, TypeScript, CSS.
	want := []stackCount{
		{Name: "Go", Count: 2},
		{Name: "Python", Count: 2},
		{Name: "TypeScript", Count: 1},
		{Name: "CSS", Count: 1},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := stackFootprint(nil); len(got) != 0 {
		t.Errorf("empty projects = %+v, want empty", got)
	}
}

func TestSparklineWidthAndLevels(t *testing.T) {
	values := []int{0, 1, 2, 4, 8}
	if got := displayWidth(sparkline(values, 10)); got != 5 {
		t.Errorf("width = %d, want 5", got)
	}
	if got := displayWidth(sparkline(values, 3)); got != 3 {
		t.Errorf("truncated width = %d, want 3", got)
	}
	if got := sparkline(nil, 10); got != "" {
		t.Errorf("nil values = %q, want empty", got)
	}
	if got := displayWidth(sparkline([]int{0, 0, 0, 0}, 10)); got != 4 {
		t.Errorf("zero values width = %d, want 4", got)
	}
	// The largest value should use the tallest block.
	if got := sparkline([]int{1, 8}, 2); !strings.Contains(got, "█") {
		t.Errorf("sparkline = %q, want a full block", got)
	}
}

func TestVerticalBarsFit(t *testing.T) {
	cases := [][]int{
		nil,
		{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		{1, 0, 3, 2, 0, 5, 4, 0, 1, 0, 2, 0, 6, 2},
		{5},
	}
	for _, values := range cases {
		for width := 8; width <= 90; width += 7 {
			for height := 1; height <= 4; height++ {
				rows, axis := verticalBars(values, width, height)
				if len(rows) != height {
					t.Fatalf("height %d: got %d rows", height, len(rows))
				}
				for i, row := range rows {
					if w := displayWidth(row); w > width {
						t.Errorf("width %d height %d row %d: %d cells (%q)", width, height, i, w, row)
					}
				}
				if w := displayWidth(axis); w > width {
					t.Errorf("width %d: axis %d cells (%q)", width, w, axis)
				}
			}
		}
	}
}

func TestActivityStripFits(t *testing.T) {
	store := board.NewMemory()
	for i := 0; i < 3; i++ {
		if _, err := store.Post("Ada", "hello"); err != nil {
			t.Fatal(err)
		}
	}
	m := testModelWithBoard(store)
	for _, width := range []int{14, 18, 24, 34, 54, 66, 78} {
		line := m.activityStrip(width, "BOARD", m.styles.Accent2, store.List(), 14)
		if w := displayWidth(line); w > width {
			t.Errorf("width %d: strip is %d cells: %q", width, w, line)
		}
	}
	line := m.activityStrip(66, "BOARD", m.styles.Accent2, store.List(), 14)
	if !strings.Contains(stripANSI(line), "3 this week") {
		t.Errorf("strip = %q, want it to mention this week's count", stripANSI(line))
	}
}

func TestHomeDashboardShowsCharts(t *testing.T) {
	store := board.NewMemory()
	for i := 0; i < 2; i++ {
		if _, err := store.Post("Ada", "hello"); err != nil {
			t.Fatal(err)
		}
	}

	m := testModelWithBoard(store)
	m.width, m.height = 100, 32
	m.screen = ScreenHome
	view := m.View().Content
	for _, want := range []string{"BOARD ACTIVITY", "STACK FOOTPRINT", "this week", "technologies"} {
		if !strings.Contains(view, want) {
			t.Errorf("home dashboard should contain %q", want)
		}
	}
	if !strings.ContainsAny(view, "▁▂▃▄▅▆▇█░") {
		t.Error("home dashboard should draw chart glyphs")
	}

	// 80x24 uses the compact strip and stack summary.
	m.width, m.height = 80, 24
	compact := stripANSI(m.View().Content)
	for _, want := range []string{"BOARD", "STACK", "this week"} {
		if !strings.Contains(compact, want) {
			t.Errorf("compact home should contain %q", want)
		}
	}
	if !strings.ContainsAny(compact, "▁▂▃▄▅▆▇█░") {
		t.Error("compact home should draw chart glyphs")
	}
}

func TestBoardShowsActivityStrip(t *testing.T) {
	store := board.NewMemory()
	if _, err := store.Post("Ada", "hello"); err != nil {
		t.Fatal(err)
	}
	m := testModelWithBoard(store)
	m.width, m.height = 80, 24
	m = openBoardViaMenu(t, openHomeWithBoard(t, store))
	view := stripANSI(m.View().Content)
	if !strings.Contains(view, "ACTIVITY") || !strings.Contains(view, "this week") {
		t.Errorf("board view should show the activity strip:\n%s", view)
	}
}

func TestSkillBarsInAbout(t *testing.T) {
	m := testModel()
	m.screen = ScreenAbout
	m.aboutOffset = 0
	view := m.View().Content
	if !strings.ContainsAny(view, "█░") {
		t.Error("About should render skill bars when levels are configured")
	}
	if !strings.Contains(stripANSI(view), "88") {
		t.Error("About should show the numeric skill level")
	}

	// Without levels the compact grouped row is used and no bars are drawn.
	m.opts.Profile.Skills = []profile.SkillGroup{{
		Title:  "Languages",
		Skills: []string{"Go", "Python"},
	}}
	plain := stripANSI(m.View().Content)
	if strings.ContainsAny(plain, "█░") {
		t.Error("About should not draw bars without levels")
	}
	if !strings.Contains(plain, "Go · Python") {
		t.Errorf("About should fall back to grouped skills:\n%s", plain)
	}
}

func TestPulseAnimation(t *testing.T) {
	if cmd := testModel().pulseCmd(); cmd != nil {
		t.Error("motion-disabled model should not schedule pulse ticks")
	}

	m := NewModel(Session{
		User:       "guest",
		RemoteAddr: "127.0.0.1:1",
		Width:      100,
		Height:     32,
		Env:        map[string]string{"TERM": "xterm-256color"},
	}, nil, Options{AppName: "PORTFOLIO", Motion: true})
	if m.Init() == nil {
		t.Fatal("Init should schedule animation commands")
	}

	// Active token on Welcome advances the phase and schedules the next tick.
	next, cmd := m.Update(pulseTickMsg{token: m.pulseToken})
	pm, ok := next.(Model)
	if !ok {
		t.Fatal("Update returned wrong model type")
	}
	if pm.pulsePhase != 1 {
		t.Errorf("pulsePhase = %d, want 1", pm.pulsePhase)
	}
	if cmd == nil {
		t.Error("active pulse tick should schedule the next tick")
	}

	// A stale token is ignored.
	before := pm.pulsePhase
	pm = update(t, pm, pulseTickMsg{token: pm.pulseToken - 1})
	if pm.pulsePhase != before {
		t.Errorf("stale pulse tick changed phase to %d", pm.pulsePhase)
	}

	// Moving to a sub-screen invalidates the pulse ticker.
	home := update(t, pm, key(tea.KeyEnter, "", 0))
	if home.screen != ScreenHome {
		t.Fatalf("screen = %v, want home", home.screen)
	}
	token := home.pulseToken
	about := update(t, home, key('1', "1", 0))
	if about.screen != ScreenAbout {
		t.Fatalf("screen = %v, want about", about.screen)
	}
	if _, cmd := about.Update(pulseTickMsg{token: token}); cmd != nil {
		t.Error("pulse tick should stop after leaving Home")
	}

	// Returning Home restarts the ticker with a fresh token.
	back := update(t, about, key(tea.KeyEscape, "", 0))
	if back.screen != ScreenHome {
		t.Fatalf("screen = %v, want home", back.screen)
	}
	if _, cmd := back.Update(pulseTickMsg{token: back.pulseToken}); cmd == nil {
		t.Error("returning Home should restart the pulse ticker")
	}
}
