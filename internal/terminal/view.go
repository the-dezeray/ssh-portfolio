package terminal

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"terminalapp/internal/board"
	"terminalapp/internal/images"
	"terminalapp/internal/profile"
)

const (
	headingFrom = "#5EEAD4"
	headingTo   = "#60A5FA"
)

// View renders the whole terminal. Bubble Tea owns the alternate screen and
// redraws only what changed, so every screen is a pure function of the model.
func (m Model) View() tea.View {
	var content string
	switch m.screen {
	case ScreenWelcome:
		content = m.viewWelcome()
	case ScreenHome:
		content = m.viewHome()
	case ScreenAbout:
		content = m.viewAbout()
	case ScreenProjects:
		content = m.viewProjects()
	case ScreenProjectDetail:
		content = m.viewProjectDetail()
	case ScreenBoard:
		content = m.viewBoard()
	case ScreenCompose:
		content = m.viewCompose()
	case ScreenContact:
		content = m.viewContact()
	case ScreenGallery:
		content = m.viewGallery()
	case ScreenHelp:
		content = m.viewHelp()
	case ScreenGoodbye:
		content = m.viewGoodbye()
	default:
		content = m.viewHome()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	title := m.opts.AppName + " · " + m.profile().Name
	v.WindowTitle = cleanLine(title, 64)
	v.MouseMode = tea.MouseModeNone
	return v
}

// contentWidth is the usable width inside the card, excluding its border and
// horizontal padding.
func (m Model) contentWidth() int {
	return clamp(m.width-14, 18, 78)
}

// compact reports whether the terminal is too small for the full chrome.
func (m Model) compact() bool {
	return m.width < 68 || m.height < 24
}

// bodyWidth is the width available to text on the current layout.
func (m Model) bodyWidth() int {
	if m.compact() {
		return clamp(m.width-6, 14, 64)
	}
	return m.contentWidth()
}

// cardWidth is the full outer width of the card.
func (m Model) cardWidth() int {
	return m.contentWidth() + 6
}

// bodyBudget is the number of lines a screen body may occupy without pushing
// the card past the bottom of the terminal.
func (m Model) bodyBudget() int {
	if m.compact() {
		// panel border (2) + blank + footer
		return clamp(m.height-4, 4, 200)
	}
	// top bar + blank + card chrome (4) + blank + footer
	return clamp(m.height-8, 4, 200)
}

// shell frames a screen body with a compact status bar, the card and a footer
// hint line, then centres the whole block on the alternate screen.
func (m Model) shell(body string) string {
	if m.compact() {
		inner := body
		if m.screen != ScreenGoodbye {
			footer := centerLine(m.bodyWidth(), m.footer())
			inner = strings.Join([]string{body, "", footer}, "\n")
		}
		return m.centerBlock(m.styles.Panel.Render(inner))
	}

	width := m.cardWidth()
	// Lip Gloss counts padding and border inside Width, so the full outer width
	// is what keeps the text area exactly contentWidth cells wide.
	card := m.styles.Card.Width(width)
	framed := card.Render(body)

	parts := []string{
		m.topBar(width),
		"",
		framed,
		"",
		centerLine(width, m.footer()),
	}
	return m.centerBlock(strings.Join(parts, "\n"))
}

func (m Model) topBar(width int) string {
	left := m.styles.Good.Render("●") + " " +
		m.styles.Header.Render(m.opts.AppName) +
		" " + m.styles.Faint.Render("/ SSH")

	user := m.session.User
	if strings.TrimSpace(user) == "" {
		user = "guest"
	}
	right := m.styles.Faint.Render(user + "@" + m.session.RemoteAddr)

	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

type keyHint struct {
	key   string
	label string
}

func (m Model) footer() string {
	parts := m.footerHints()
	line := strings.Join(parts, "   ")
	maxWidth := m.cardWidth()
	if m.compact() {
		maxWidth = m.bodyWidth()
	}
	for lipgloss.Width(line) > maxWidth && len(parts) > 1 {
		parts = parts[:len(parts)-1]
		line = strings.Join(parts, "  ")
	}
	return line
}

func (m Model) footerHints() []string {
	var hints []keyHint
	switch m.screen {
	case ScreenWelcome:
		hints = []keyHint{{"enter", "continue"}, {"q", "quit"}}
	case ScreenHome:
		hints = []keyHint{{"↑/↓", "move"}, {"enter", "open"}, {"esc", "exit"}, {"q", "quit"}}
	case ScreenAbout, ScreenContact:
		hints = []keyHint{{"↑/↓", "scroll"}, {"esc", "back"}, {"q", "quit"}}
		if m.screen == ScreenContact {
			hints = []keyHint{{"m", "message board"}, {"↑/↓", "scroll"}, {"esc", "back"}, {"q", "quit"}}
		}
	case ScreenProjects:
		hints = []keyHint{{"↑/↓", "select"}, {"enter", "open"}, {"esc", "back"}, {"q", "quit"}}
	case ScreenProjectDetail:
		hints = []keyHint{{"↑/↓", "scroll"}, {"←/→", "project"}, {"esc", "back"}, {"q", "quit"}}
	case ScreenBoard:
		hints = []keyHint{{"n", "new note"}, {"↑/↓", "scroll"}, {"r", "refresh"}, {"esc", "back"}, {"q", "quit"}}
	case ScreenCompose:
		hints = []keyHint{{"tab", "field"}, {"enter", "post"}, {"esc", "cancel"}}
	case ScreenGallery:
		hints = []keyHint{{"tab", "protocol"}, {"r", "reload"}, {"esc", "back"}, {"q", "quit"}}
	case ScreenHelp:
		hints = []keyHint{{"esc", "back"}, {"q", "quit"}}
	case ScreenGoodbye:
		hints = []keyHint{{"", "closing session"}}
	}

	out := make([]string, 0, len(hints))
	for _, h := range hints {
		if h.key == "" {
			out = append(out, m.styles.Faint.Render(h.label))
			continue
		}
		out = append(out, m.styles.Key.Render(h.key)+" "+m.styles.Faint.Render(h.label))
	}
	return out
}

// centerBlock centres every line horizontally and the block vertically.
func (m Model) centerBlock(s string) string {
	width := m.width
	if width < 20 {
		width = 20
	}
	height := m.height
	if height < 0 {
		height = 0
	}

	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lw := lipgloss.Width(line)
		if lw < width {
			lines[i] = strings.Repeat(" ", (width-lw)/2) + line
		}
	}

	if height > len(lines) {
		top := (height - len(lines)) / 2
		pad := make([]string, top)
		lines = append(pad, lines...)
	}
	return strings.Join(lines, "\n")
}

// --- Page builder and layout helpers ---------------------------------------

// page collects body lines up to a line budget so content can never push the
// shell past the terminal's height.
type page struct {
	lines []string
	max   int
}

func newPage(max int) *page {
	if max < 1 {
		max = 1
	}
	return &page{max: max}
}

func (p *page) remaining() int { return p.max - len(p.lines) }
func (p *page) full() bool     { return len(p.lines) >= p.max }

func (p *page) add(lines ...string) bool {
	if len(lines) == 0 {
		return true
	}
	if len(p.lines)+len(lines) > p.max {
		return false
	}
	p.lines = append(p.lines, lines...)
	return true
}

func (p *page) blank() bool { return p.add("") }

// addText wraps text and appends as many lines as fit. maxLines caps the block
// with an ellipsis; zero means unlimited.
func (p *page) addText(style lipgloss.Style, text string, width, maxLines int) int {
	lines := wrapPlain(profile.Clean(text), width)
	if maxLines > 0 && len(lines) > maxLines {
		lines = append([]string(nil), lines[:maxLines]...)
		lines[maxLines-1] = ellipsize(lines[maxLines-1], width)
	}
	if len(lines) > p.remaining() {
		lines = lines[:p.remaining()]
	}
	for _, line := range lines {
		p.lines = append(p.lines, style.Render(line))
	}
	return len(lines)
}

// addIndentedText is addText with a leading indent on every wrapped line.
func (p *page) addIndentedText(style lipgloss.Style, text string, width int, indent string) int {
	col := width - displayWidth(indent)
	if col < 8 {
		col = 8
	}
	lines := wrapPlain(profile.Clean(text), col)
	if len(lines) > p.remaining() {
		lines = lines[:p.remaining()]
	}
	for _, line := range lines {
		p.lines = append(p.lines, indent+style.Render(line))
	}
	return len(lines)
}

func (p *page) String() string { return strings.Join(p.lines, "\n") }

func displayWidth(s string) int { return lipgloss.Width(s) }

func runeWidth(r rune) int { return lipgloss.Width(string(r)) }

// heading renders a gradient title with an optional badge on the right. The
// badge is dropped when it would force the title itself to be truncated.
func (m Model) heading(left, badge string) string {
	w := m.bodyWidth()
	left = cleanLine(left, w)
	lw := lipgloss.Width(left)
	if badge != "" {
		bw := lipgloss.Width(badge)
		if lw+bw+2 <= w {
			gap := w - lw - bw
			return GradientBold(left, headingFrom, headingTo) + strings.Repeat(" ", gap) + badge
		}
	}
	return GradientBold(left, headingFrom, headingTo)
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, sep)
}

func padRight(s string, width int) string {
	if w := displayWidth(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

// wrapPlain word-wraps text to lines of at most width terminal cells. Long
// words such as URLs are split rather than allowed to overflow.
func wrapPlain(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			for displayWidth(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				head, rest := splitWidth(word, width)
				out = append(out, head)
				word = rest
			}
			if word == "" {
				continue
			}
			switch {
			case line == "":
				line = word
			case displayWidth(line)+1+displayWidth(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func splitWidth(s string, width int) (string, string) {
	used := 0
	for i, r := range s {
		rw := runeWidth(r)
		if used+rw > width && used > 0 {
			return strings.TrimRight(s[:i], " "), strings.TrimLeft(s[i:], " ")
		}
		used += rw
	}
	return s, ""
}

func ellipsize(line string, width int) string {
	if width <= 1 {
		return truncateWidth(line, width)
	}
	if displayWidth(line)+1 <= width {
		return line + "…"
	}
	return truncateWidth(line+"…", width)
}

// tailWidth keeps the end of s so the compose cursor stays visible.
func tailWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	runes := []rune(s)
	used := 0
	start := len(runes)
	for start > 0 {
		rw := runeWidth(runes[start-1])
		if used+rw > width-1 {
			break
		}
		used += rw
		start--
	}
	return "…" + string(runes[start:])
}

func bulletLines(text string, width int) []string {
	col := width - 4
	if col < 8 {
		col = 8
	}
	parts := wrapPlain(profile.Clean(text), col)
	out := make([]string, len(parts))
	for i, part := range parts {
		if i == 0 {
			out[i] = "  • " + part
		} else {
			out[i] = "    " + part
		}
	}
	return out
}

func windowStart(selected, total, visible int) int {
	if visible >= total || total <= 0 {
		return 0
	}
	if selected < 0 {
		selected = 0
	}
	start := selected - visible/2
	if start < 0 {
		start = 0
	}
	if start+visible > total {
		start = total - visible
	}
	return start
}

// window clamps offset so lines slice to at most max rows.
func window(lines []string, offset, max int) ([]string, int) {
	if max < 1 {
		max = 1
	}
	if len(lines) <= max {
		return lines, 0
	}
	offset = clamp(offset, 0, len(lines)-max)
	return lines[offset : offset+max], offset
}

// --- Welcome ---------------------------------------------------------------

func (m Model) viewWelcome() string {
	p := m.profile()
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())

	badgeText := strings.ToUpper(strings.TrimSpace(p.Availability))
	if badgeText == "" {
		badgeText = "PORTFOLIO"
	}
	badge := m.pulseDot() + " " + m.styles.Badge.Render(truncateWidth(badgeText, max(8, w-20)))
	right := m.styles.Faint.Render(m.opts.AppName + " · SSH")
	pg.add(joinRow(badge, right, w))
	pg.blank()

	// Tarang renders the full typewriter frame, or its final frame when
	// reduced motion is enabled. The text is clamped to 34 cells at build time
	// so it fits the narrowest supported layout.
	anim := m.welcome.View()
	animLines := strings.Split(anim, "\n")
	if len(animLines) > 2 {
		animLines = animLines[:2]
	}
	if pg.add(animLines...) {
		pg.blank()
	}

	if !m.compact() {
		if pg.add(m.styles.Divider.Render(strings.Repeat("─", w))) {
			pg.blank()
		}
	}

	// Reserve room for the closing elements so the tagline never pushes the
	// call to action off the card.
	reserve := 2 // blank + button
	if !m.compact() {
		reserve = 6 // blank, faint note, blank, button, blank, session line
	}
	if pg.remaining() > 1 {
		maxTag := pg.remaining() - reserve
		if maxTag < 1 {
			maxTag = 1
		}
		pg.addText(m.styles.Subtitle, p.Tagline, w, maxTag)
	}

	if !m.compact() {
		if pg.remaining() >= reserve {
			pg.blank()
			pg.addText(m.styles.Faint, "No shell. No filesystem. Just the portfolio.", w, 1)
		}
	}

	if pg.remaining() >= 2 {
		pg.blank()
		pg.add(m.styles.Button.Render(" PRESS ENTER ") + " " + m.styles.ButtonHint.Render("to step inside"))
	}

	if !m.compact() && pg.remaining() >= 2 {
		pg.blank()
		pg.add(m.sessionLine())
	}

	return m.shell(pg.String())
}

func joinRow(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) sessionLine() string {
	term := cleanLine(m.session.Terminal, 32)
	if term == "" {
		term = "unknown terminal"
	}
	plain := fmt.Sprintf("%s  ·  %d×%d", term, m.width, m.height)
	if !m.motion {
		plain += "  ·  motion reduced"
	}
	// Truncate before styling: applying truncation to an already-styled string
	// would count ANSI sequence bytes as visible characters.
	return m.styles.Faint.Render(truncateWidth(plain, m.bodyWidth()))
}

// --- Home ------------------------------------------------------------------

func (m Model) viewHome() string {
	p := m.profile()
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())

	// Reserve one row per destination so the navigation is always complete.
	menuLines := len(menuItems)
	headerBudget := pg.remaining() - menuLines
	if headerBudget > 0 {
		header := newPage(headerBudget)

		badgeText := strings.ToUpper(strings.TrimSpace(p.Availability))
		if badgeText == "" {
			badgeText = "PORTFOLIO"
		}
		badge := m.pulseDot() + " " + m.styles.Badge.Render(truncateWidth(badgeText, max(8, w-20)))
		notes := m.opts.Board.Count()
		notesText := fmt.Sprintf("%d %s", notes, plural(notes, "note", "notes"))
		rightText := notesText
		if loc := cleanLine(p.Location, 40); loc != "" {
			candidate := loc + " · " + notesText
			if displayWidth(badge)+2+displayWidth(candidate) <= w {
				rightText = candidate
			}
		}
		header.add(joinRow(badge, m.styles.Faint.Render(rightText), w))

		header.add(m.renderTitle(w))
		header.add(m.styles.Role.Render(cleanLine(p.Role, w)))

		// Pick the dashboard density that fits above the navigation.
		// remaining is the space left after the three identity rows.
		remaining := header.remaining()
		messages := m.opts.Board.List()
		stacks := stackFootprint(p.Projects)

		switch {
		case remaining >= 11:
			m.buildFullDashboard(header, p, messages, stacks, w)
		case remaining >= 1:
			m.buildCompactDashboard(header, p, messages, w)
		}

		pg.add(header.lines...)
	}

	for i := range menuItems {
		if pg.full() {
			break
		}
		pg.add(m.menuRow(i, w))
	}

	return m.shell(pg.String())
}

// buildFullDashboard renders chips, the 14-day activity chart and stack bars
// for terminals with room above the menu.
func (m Model) buildFullDashboard(header *page, p profile.Profile, messages []board.Message, stacks []stackCount, w int) {
	header.blank()

	// Reserve room for the chart, stack header, at least two bars and the
	// divider so the tagline can never crowd the charts out.
	const dashboardFloor = 9
	maxTag := clamp(header.remaining()-dashboardFloor, 1, 2)
	header.addText(m.styles.Subtitle, p.Tagline, w, maxTag)

	// Metric chips appear when there is comfortable extra room.
	if header.remaining() >= 13 {
		header.add(m.chipsRow(w))
	}

	header.add(m.boardActivityLabelRow(w))
	header.add(m.boardChartLines(w, messages, 3)...)

	if len(stacks) > 0 && header.remaining() >= 3 {
		header.add(m.stackHeaderRow(w, len(stacks)))
		bars := m.stackBarLines(stacks, 6, w)
		for _, bar := range bars {
			if header.remaining() <= 1 {
				break // keep one row for the divider
			}
			header.add(bar)
		}
	}

	if header.remaining() >= 1 {
		header.add(m.styles.Divider.Render(strings.Repeat("─", w)))
	}
}

// buildCompactDashboard renders the one-line activity strip and stack summary
// for 80x24-style terminals.
func (m Model) buildCompactDashboard(header *page, p profile.Profile, messages []board.Message, w int) {
	remaining := header.remaining()
	if remaining >= 5 {
		header.blank()
		// Reserve one row each for the activity strip, stack strip and divider.
		maxTag := clamp(header.remaining()-3, 1, 2)
		header.addText(m.styles.Subtitle, p.Tagline, w, maxTag)
	}

	if header.remaining() >= 1 {
		header.add(m.activityStrip(w, "BOARD", m.styles.Accent2, messages, 14))
	}
	if header.remaining() >= 1 {
		header.add(m.stackMiniRow(w))
	}
	if header.remaining() >= 1 {
		header.add(m.styles.Divider.Render(strings.Repeat("─", w)))
	}
}

func (m Model) renderTitle(width int) string {
	name := m.profile().Name
	if m.hasTitle {
		if v := m.title.View(); strings.TrimSpace(v) != "" && displayWidth(v) <= width {
			return v
		}
	}
	return GradientBold(cleanLine(name, width), headingFrom, "#FBBF24")
}

func (m Model) menuRow(i, width int) string {
	item := menuItems[i]
	selected := i == m.menuIndex

	titleCol := 14
	showDesc := width >= 56

	plainTitle := padRight(truncateWidth(item.Title, titleCol), titleCol)

	if selected {
		line := "▸ " + item.Number + "  " + plainTitle
		if showDesc {
			descCol := width - displayWidth(line) - 2
			if descCol > 0 {
				line += "  " + truncateWidth(item.Description, descCol)
			}
		}
		return m.styles.Selected.Width(width).Render(truncateWidth(line, width))
	}

	line := "  " + m.styles.Accent.Render(item.Number) + "  " + m.styles.Item.Render(plainTitle)
	if showDesc {
		descCol := width - displayWidth(line) - 2
		if descCol > 1 {
			line += "  " + m.styles.ItemDesc.Render(truncateWidth(item.Description, descCol))
		}
	}
	return line
}

func (m Model) menuStatus() string {
	motion := m.styles.Good.Render("● motion")
	if !m.motion {
		motion = m.styles.Faint.Render("○ motion reduced")
	}

	image := m.styles.Badge.Render(strings.ToUpper(m.imageProtocol.Label()))
	if m.compact() {
		return motion + m.styles.Faint.Render("   ") + image
	}

	detected := "no native image hint"
	if m.renderer != nil {
		if d := m.renderer.Detected(); len(d) > 0 {
			detected = protocolLabels(d)
		}
	}

	return motion + m.styles.Faint.Render("   ") +
		image + " " + m.styles.Faint.Render(detected)
}

// --- About -----------------------------------------------------------------

func (m Model) viewAbout() string {
	lines, _ := window(m.aboutContent(), m.aboutOffset, m.bodyBudget())
	return m.shell(strings.Join(lines, "\n"))
}

func (m Model) aboutContent() []string {
	p := m.profile()
	w := m.bodyWidth()
	pg := newPage(1 << 20)

	pg.add(m.heading("About", m.styles.BadgeMuted.Render("PROFILE")))
	pg.blank()

	for i, para := range p.About {
		if i > 0 {
			pg.blank()
		}
		pg.addText(m.styles.Subtitle, para, w, 0)
	}

	if len(p.Skills) > 0 {
		pg.blank()
		pg.add(m.styles.Label.Render("SKILLS"))

		// Column width for compact groups that do not define levels.
		titleW := 8
		for _, g := range p.Skills {
			if l := displayWidth(profile.Clean(g.Title)); l > titleW {
				titleW = l
			}
		}
		titleW = clamp(titleW, 8, 12)
		colW := w - titleW - 4
		if colW < 14 {
			colW = 14
		}
		innerW := max(8, w-4)

		for gi, group := range p.Skills {
			if gi > 0 {
				pg.blank()
			}
			title := profile.Clean(group.Title)

			hasLevels := false
			for _, s := range group.Skills {
				if _, ok := group.Level(s); ok {
					hasLevels = true
					break
				}
			}

			if hasLevels {
				pg.add("  " + m.styles.Accent.Render(truncateWidth(title, w-2)))
				labelW := 6
				for _, s := range group.Skills {
					if clean := profile.Clean(s); clean != "" {
						if _, ok := group.Level(s); ok {
							if l := displayWidth(clean); l > labelW {
								labelW = l
							}
						}
					}
				}
				labelW = clamp(labelW, 6, min(16, max(4, innerW-8)))
				for _, s := range group.Skills {
					clean := profile.Clean(s)
					if clean == "" {
						continue
					}
					if level, ok := group.Level(s); ok {
						pg.add(m.skillBarRow(clean, level, labelW, innerW))
					} else {
						pg.add("    " + m.styles.ItemDesc.Render(truncateWidth(clean, w-4)))
					}
				}
				continue
			}

			parts := make([]string, 0, len(group.Skills))
			for _, s := range group.Skills {
				if clean := profile.Clean(s); clean != "" {
					parts = append(parts, clean)
				}
			}
			lines := wrapPlain(strings.Join(parts, " · "), colW)
			titlePad := padRight(truncateWidth(title, titleW), titleW)
			pg.add("  " + m.styles.Accent.Render(titlePad) + "  " + m.styles.ItemDesc.Render(lines[0]))
			for _, extra := range lines[1:] {
				pg.add(strings.Repeat(" ", 2+titleW+2) + m.styles.ItemDesc.Render(extra))
			}
		}
	}

	if len(p.Experience) > 0 {
		pg.blank()
		pg.add(m.styles.Label.Render("EXPERIENCE"))
		for i, exp := range p.Experience {
			if i > 0 {
				pg.blank()
			}
			for _, line := range wrapPlain(profile.Clean(exp.Role), w-2) {
				pg.add("  " + m.styles.Title.Render(line))
			}
			if meta := joinNonEmpty(" · ", profile.Clean(exp.Company), profile.Clean(exp.Period)); meta != "" {
				pg.add("  " + m.styles.Accent2.Render(cleanLine(meta, w-2)))
			}
			if strings.TrimSpace(exp.Summary) != "" {
				pg.addIndentedText(m.styles.ItemDesc, exp.Summary, w, "  ")
			}
			for _, h := range exp.Highlights {
				for _, line := range bulletLines(h, w-2) {
					pg.add("  " + m.styles.Muted.Render(line))
				}
			}
		}
	}

	return pg.lines
}

// --- Projects --------------------------------------------------------------

func (m Model) viewProjects() string {
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())
	projects := m.profile().Projects

	count := fmt.Sprintf("%d %s", len(projects), plural(len(projects), "PROJECT", "PROJECTS"))
	pg.add(m.heading("Projects", m.styles.Badge.Render(count)))

	if len(projects) == 0 {
		if pg.remaining() >= 3 {
			pg.blank()
			pg.addText(m.styles.Subtitle, "No projects have been published yet. Check back soon.", w, 2)
		}
		return m.shell(pg.String())
	}

	if pg.remaining() >= 2 {
		pg.blank()
	}

	idx := clamp(m.projectIndex, 0, len(projects)-1)

	// Keep room below the list for the selected project's summary.
	previewReserve := 4
	if pg.remaining() < previewReserve+1 {
		previewReserve = 1
	}
	rowsAvail := clamp(pg.remaining()-previewReserve, 1, len(projects))
	start := windowStart(idx, len(projects), rowsAvail)
	end := min(start+rowsAvail, len(projects))
	for i := start; i < end; i++ {
		pg.add(m.projectRow(i, w))
	}

	p := projects[idx]
	if pg.remaining() >= 3 {
		pg.blank()
		pg.add(m.styles.Label.Render("SELECTED"))
		pg.addText(m.styles.Item, p.Tagline, w, 2)
	}
	if pg.remaining() >= 1 && len(p.Stack) > 0 {
		pg.addText(m.styles.Faint, "Stack  "+strings.Join(p.Stack, " · "), w, 1)
	}
	if pg.remaining() >= 1 && strings.TrimSpace(p.Link) != "" {
		pg.addText(m.styles.Accent, p.Link, w, 1)
	}

	return m.shell(pg.String())
}

func (m Model) projectRow(i, width int) string {
	projects := m.profile().Projects
	p := projects[i]
	selected := i == m.projectIndex

	num := fmt.Sprintf("%02d", i+1)
	showYear := width >= 40 && strings.TrimSpace(p.Year) != ""
	showStack := width >= 50 && len(p.Stack) > 0

	prefixW := 6
	yearW := 0
	if showYear {
		yearW = 6 // two-space gap + four columns
	}
	titleW := clamp(width-prefixW-yearW-2, 10, 22)
	name := truncateWidth(profile.Clean(p.Name), titleW)
	year := truncateWidth(profile.Clean(p.Year), 4)

	if selected {
		plain := "▸ " + num + "  " + padRight(name, titleW)
		if showYear {
			plain += "  " + padRight(year, 4)
		}
		if showStack {
			rem := width - displayWidth(plain) - 2
			if rem >= 4 {
				plain += "  " + truncateWidth(strings.Join(p.Stack, " · "), rem-1)
			}
		}
		return m.styles.Selected.Width(width).Render(plain)
	}

	line := "  " + m.styles.Accent.Render(num) + "  " + m.styles.Item.Render(padRight(name, titleW))
	if showYear {
		line += "  " + m.styles.Faint.Render(padRight(year, 4))
	}
	if showStack {
		used := prefixW + titleW + yearW
		rem := width - used - 2
		if rem >= 4 {
			line += "  " + m.styles.Faint.Render(truncateWidth(strings.Join(p.Stack, " · "), rem-1))
		}
	}
	return line
}

func (m Model) viewProjectDetail() string {
	lines, _ := window(m.projectDetailContent(), m.detailOffset, m.bodyBudget())
	return m.shell(strings.Join(lines, "\n"))
}

func (m Model) projectDetailContent() []string {
	w := m.bodyWidth()
	pg := newPage(1 << 20)
	projects := m.profile().Projects
	if len(projects) == 0 {
		pg.add(m.heading("Projects", ""))
		pg.blank()
		pg.add(m.styles.Faint.Render("No projects have been published yet."))
		return pg.lines
	}

	p := projects[clamp(m.projectIndex, 0, len(projects)-1)]
	badge := "CASE STUDY"
	if year := strings.TrimSpace(profile.Clean(p.Year)); year != "" {
		badge = year
	}
	pg.add(m.heading(p.Name, m.styles.BadgeMuted.Render(truncateWidth(badge, 16))))
	if strings.TrimSpace(p.Tagline) != "" {
		pg.addText(m.styles.Subtitle, p.Tagline, w, 0)
	}

	if strings.TrimSpace(p.Description) != "" {
		pg.blank()
		pg.add(m.styles.Label.Render("OVERVIEW"))
		pg.addText(m.styles.ItemDesc, p.Description, w, 0)
	}

	if len(p.Highlights) > 0 {
		pg.blank()
		pg.add(m.styles.Label.Render("HIGHLIGHTS"))
		for _, h := range p.Highlights {
			for _, line := range bulletLines(h, w) {
				pg.add(m.styles.Item.Render(line))
			}
		}
	}

	if len(p.Stack) > 0 {
		pg.blank()
		pg.add(m.styles.Label.Render("STACK"))
		pg.addText(m.styles.Accent, strings.Join(p.Stack, " · "), w, 0)
	}

	if link := strings.TrimSpace(profile.Clean(p.Link)); link != "" {
		pg.blank()
		pg.add(m.styles.Label.Render("LINK"))
		pg.addText(m.styles.Accent, link, w, 0)
	}

	return pg.lines
}

// --- Message board ---------------------------------------------------------

func (m Model) buildBoardHeader(pg *page) {
	w := m.bodyWidth()
	notes := len(m.boardMessages)
	badge := fmt.Sprintf("%d %s", notes, plural(notes, "NOTE", "NOTES"))
	pg.add(m.heading("Message Board", m.styles.Badge.Render(badge)))

	if pg.remaining() >= 2 {
		pg.blank()
		pg.addText(m.styles.Faint, "A shared guestbook, newest first. Every note is stored on the server for the next visitor.", w, 2)
	}
	if pg.remaining() >= 2 {
		pg.blank()
		pg.add(m.activityStrip(w, "ACTIVITY", m.styles.Label, m.boardMessages, 7))
	}
	if m.boardNotice != "" && pg.remaining() >= 2 {
		pg.blank()
		pg.addText(m.styles.Notice, "● "+m.boardNotice, w, 1)
	}
}

func (m Model) boardAvail() int {
	pg := newPage(m.bodyBudget())
	m.buildBoardHeader(pg)
	if pg.remaining() >= 1 {
		pg.blank()
	}
	return max(pg.remaining(), 0)
}

func (m Model) viewBoard() string {
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())
	m.buildBoardHeader(pg)
	if pg.remaining() >= 1 {
		pg.blank()
	}

	if len(m.boardMessages) == 0 {
		if pg.remaining() >= 1 {
			pg.add(m.styles.Title.Render("No notes yet."))
		}
		if pg.remaining() >= 2 {
			pg.blank()
			pg.addText(m.styles.Subtitle, "Be the first visitor to leave a message. Press n to write a note for everyone who connects after you.", w, 3)
		}
		if pg.remaining() >= 2 {
			pg.blank()
			pg.addText(m.styles.Faint, "Notes are visible to every visitor and survive server restarts.", w, 2)
		}
		return m.shell(pg.String())
	}

	avail := pg.remaining()
	if avail < 1 {
		return m.shell(pg.String())
	}
	lines := m.boardLines(w)
	visible, _ := window(lines, m.boardOffset, avail)
	pg.add(visible...)
	return m.shell(pg.String())
}

func (m Model) boardLines(width int) []string {
	var out []string
	for i, msg := range m.boardMessages {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, m.messageBlock(msg, width)...)
	}
	return out
}

func (m Model) messageBlock(msg board.Message, width int) []string {
	when := cleanLine(formatWhen(msg.CreatedAt), 16)
	authorW := clamp(width-displayWidth(when)-5, 8, 40)
	first := m.styles.Accent.Render("▎ ") +
		m.styles.Title.Render(cleanLine(msg.Author, authorW)) +
		m.styles.Faint.Render("  "+when)
	lines := []string{first}
	body := profile.Clean(msg.Body)
	for _, line := range wrapPlain(body, max(8, width-2)) {
		lines = append(lines, "  "+m.styles.ItemDesc.Render(line))
	}
	return lines
}

func formatWhen(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Now().Sub(t)
	switch {
	case d < 0:
		return t.Local().Format("2 Jan 2006")
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Local().Format("2 Jan 2006")
	}
}

// --- Compose ---------------------------------------------------------------

func (m Model) viewCompose() string {
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())

	pg.add(m.heading("New Note", m.styles.Badge.Render("MESSAGE BOARD")))

	if pg.remaining() >= 13 {
		pg.blank()
		pg.addText(m.styles.Subtitle, "Leave a note for future visitors. It is saved on the server and visible to everyone who connects.", w, 2)
	}

	if pg.remaining() >= 5 {
		pg.blank()
		pg.add(m.labelRow("Name", "as it will appear on the board", w))

		innerW := max(6, w-2)
		focused := m.composeField == 0
		style := m.styles.Field
		content := ""
		if focused {
			style = m.styles.FieldFocused
			if m.composeAuthor == "" {
				content = "▌"
			} else {
				content = tailWidth(m.composeAuthor, innerW-1) + "▌"
			}
		} else if m.composeAuthor == "" {
			content = "Your name"
		} else {
			content = tailWidth(m.composeAuthor, innerW)
		}
		pg.add(style.Width(w).Render(content))
	}

	if pg.remaining() >= 5 {
		pg.blank()
		counter := fmt.Sprintf("%d / %d", utf8.RuneCountInString(m.composeBody), board.MaxBodyRunes)
		pg.add(m.labelRow("Message", counter, w))

		// Reserve the box borders (2) and the hint line (1).
		contentLines := max(1, pg.remaining()-3)
		boxLines := m.renderMessageBox(contentLines, w)
		if len(boxLines) > pg.remaining()-1 {
			boxLines = boxLines[:max(1, pg.remaining()-1)]
		}
		pg.add(boxLines...)
	}

	if pg.remaining() >= 1 {
		if m.composeErr != "" {
			pg.addText(m.styles.Bad, "! "+m.composeErr, w, 1)
		} else {
			pg.addText(m.styles.Faint, "tab switches field · enter posts from the message field", w, 1)
		}
	}

	return m.shell(pg.String())
}

func (m Model) labelRow(left, right string, width int) string {
	l := m.styles.Label.Render(left)
	r := m.styles.Faint.Render(right)
	gap := width - lipgloss.Width(l) - lipgloss.Width(r)
	if gap < 1 {
		return l
	}
	return l + strings.Repeat(" ", gap) + r
}

func (m Model) renderMessageBox(contentLines, width int) []string {
	focused := m.composeField == 1
	innerW := max(6, width-4) // border (2) + horizontal padding (2)

	var lines []string
	if m.composeBody == "" {
		if focused {
			lines = []string{m.styles.Faint.Render("Write a short note…") + m.styles.Accent.Render("▌")}
		} else {
			lines = []string{m.styles.Faint.Render("Write a short note…")}
		}
	} else if focused {
		lines = wrapPlain(profile.Clean(m.composeBody)+"▌", innerW)
	} else {
		lines = wrapPlain(profile.Clean(m.composeBody), innerW)
	}
	if len(lines) > contentLines {
		lines = lines[len(lines)-contentLines:]
	}

	style := m.styles.InputBox
	if focused {
		style = m.styles.InputBoxActive
	}
	box := style.Width(width).Render(strings.Join(lines, "\n"))
	return strings.Split(box, "\n")
}

// --- Contact ---------------------------------------------------------------

func (m Model) viewContact() string {
	lines, _ := window(m.contactContent(), m.contactOffset, m.bodyBudget())
	return m.shell(strings.Join(lines, "\n"))
}

type contactRow struct {
	label string
	value string
	style lipgloss.Style
}

func (m Model) contactContent() []string {
	p := m.profile()
	w := m.bodyWidth()
	pg := newPage(1 << 20)

	badgeText := strings.ToUpper(strings.TrimSpace(profile.Clean(p.Availability)))
	if badgeText == "" {
		badgeText = "GET IN TOUCH"
	}
	pg.add(m.heading("Contact", m.styles.BadgeMuted.Render(truncateWidth(badgeText, 30))))
	pg.blank()

	note := joinNonEmpty(" ", profile.Clean(p.ContactNote), profile.Clean(p.Tagline))
	if strings.TrimSpace(profile.Clean(p.ContactNote)) != "" {
		note = profile.Clean(p.ContactNote)
	}
	if note != "" {
		pg.addText(m.styles.Subtitle, note, w, 0)
	}

	rows := make([]contactRow, 0, len(p.Socials)+2)
	hasEmail := false
	for _, s := range p.Socials {
		label := profile.Clean(s.Label)
		handle := profile.Clean(s.Handle)
		url := profile.Clean(s.URL)
		value := handle
		if value == "" {
			value = shortenURL(url)
		} else if url != "" && !strings.HasPrefix(url, "mailto:") {
			short := shortenURL(url)
			if short != "" && !strings.Contains(value, short) && !strings.HasPrefix(value, "@") {
				value = value + "  ·  " + short
			}
		}
		if label == "" {
			label = "Link"
		}
		if strings.EqualFold(label, "email") {
			hasEmail = true
		}
		rows = append(rows, contactRow{label: label, value: value, style: m.styles.Item})
	}
	if email := profile.Clean(p.Email); email != "" && !hasEmail {
		rows = append(rows, contactRow{label: "Email", value: email, style: m.styles.Item})
	}
	if loc := profile.Clean(p.Location); loc != "" {
		rows = append(rows, contactRow{label: "Location", value: loc, style: m.styles.Muted})
	}

	if len(rows) > 0 {
		pg.blank()
		labelW := 8
		for _, r := range rows {
			if l := displayWidth(r.label); l > labelW {
				labelW = l
			}
		}
		labelW = clamp(labelW, 8, 12)

		narrow := w < 46
		for _, r := range rows {
			label := padRight(truncateWidth(r.label, labelW), labelW)
			if narrow {
				pg.add("  " + m.styles.InfoLabel.Render(r.label))
				for _, line := range wrapPlain(r.value, w-4) {
					pg.add("    " + r.style.Render(line))
				}
				continue
			}
			valueW := w - 2 - labelW - 2
			if valueW < 12 {
				valueW = 12
			}
			for j, line := range wrapPlain(r.value, valueW) {
				if j == 0 {
					pg.add("  " + m.styles.InfoLabel.Render(label) + "  " + r.style.Render(line))
				} else {
					pg.add(strings.Repeat(" ", 2+labelW+2) + r.style.Render(line))
				}
			}
		}
	}

	pg.blank()
	pg.addText(m.styles.ItemDesc, "Have a question, an idea or just want to say hello? Leave a note on the shared message board.", w, 0)
	pg.blank()
	pg.add(m.styles.Key.Render("m") + " " + m.styles.Faint.Render("open the message board"))

	return pg.lines
}

func shortenURL(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "mailto:")
	s = strings.TrimSuffix(s, "/")
	return s
}

// --- Gallery ---------------------------------------------------------------

func (m Model) viewGallery() string {
	var b strings.Builder

	b.WriteString(m.heading("Image Gallery", m.styles.Badge.Render(strings.ToUpper(m.imageProtocol.Label()))))
	b.WriteString("\n")
	meta := fmt.Sprintf("%s  ·  %d×%d cells  ·  %s",
		m.opts.SampleImage, m.imageSizeWidth(), m.imageSizeHeight(), m.protocolHint())
	b.WriteString(m.styles.Faint.Render(cleanLine(meta, m.bodyWidth())))
	b.WriteString("\n\n")

	switch {
	case m.imageBody != "":
		b.WriteString(m.imageBody)
	case m.hasLoading:
		b.WriteString(m.loading.View())
	case m.imageErr != "":
		b.WriteString(m.styles.Bad.Render("The artwork could not be rendered."))
	default:
		b.WriteString(m.styles.Faint.Render("Rendering artwork…"))
	}

	if m.imageErr != "" {
		b.WriteString("\n\n")
		b.WriteString(m.styles.Warn.Render("! " + cleanLine(m.imageErr, m.bodyWidth()-2)))
	}

	b.WriteString("\n\n")
	switch {
	case m.imageLoading && m.imageBody != "":
		b.WriteString(m.styles.Faint.Render("refreshing artwork…"))
	case m.compact():
		b.WriteString(m.styles.Faint.Render("tab protocol  ·  r reload"))
	default:
		b.WriteString(m.styles.Faint.Render("tab cycles protocol  ·  r reloads"))
	}

	return m.shell(b.String())
}

func (m Model) protocolHint() string {
	if m.renderer == nil {
		return "no renderer"
	}
	d := m.renderer.Detected()
	if len(d) == 0 {
		return "no native hint detected"
	}
	return "detected " + protocolLabels(d)
}

func (m Model) imageSizeWidth() int  { w, _ := m.imageSize(); return w }
func (m Model) imageSizeHeight() int { _, h := m.imageSize(); return h }

// --- Help ------------------------------------------------------------------

type keyHelp struct {
	keys  string
	label string
}

func (m Model) viewHelp() string {
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())

	pg.add(m.heading("Help", m.styles.BadgeMuted.Render("KEYS")))
	if !m.compact() && pg.remaining() >= 3 {
		pg.blank()
		pg.addText(m.styles.Subtitle, "Everything is keyboard driven. No mouse required.", w, 1)
	}
	if pg.remaining() >= 2 {
		pg.blank()
	}
	pg.add(m.styles.Label.Render("NAVIGATION"))

	rows := []keyHelp{
		{"↑ / ↓  ·  k / j", "move or scroll"},
		{"enter  ·  space", "open the selected item"},
		{"esc  ·  ←  ·  h", "go back"},
		{"1 – 7", "jump to a section from home"},
		{"n", "write a note on the message board"},
		{"r", "refresh the board or reload artwork"},
		{"tab", "switch field or cycle image protocol"},
		{"q", "close the session"},
		{"ctrl+c", "close immediately"},
	}
	if m.compact() {
		rows = []keyHelp{
			{"↑ ↓", "move or scroll"},
			{"enter", "open"},
			{"esc", "back"},
			{"n", "new note"},
			{"r", "refresh"},
			{"q", "quit"},
			{"ctrl+c", "quit now"},
		}
	}

	keyW := 19
	if w < 56 {
		keyW = 10
	}
	for _, row := range rows {
		if pg.full() {
			break
		}
		keys := padRight(truncateWidth(row.keys, keyW-1), keyW)
		label := truncateWidth(row.label, max(1, w-2-keyW))
		pg.add("  " + m.styles.Key.Render(keys) + m.styles.ItemDesc.Render(label))
	}

	if !m.motion && pg.remaining() >= 2 {
		pg.blank()
		pg.add(m.styles.Warn.Render("Motion is reduced for this session."))
	}

	if !m.compact() && pg.remaining() >= 2 {
		pg.blank()
		pg.addText(m.styles.Faint, "Message board notes are stored on the server and shared with every visitor.", w, 2)
	}

	return m.shell(pg.String())
}

// --- Goodbye ---------------------------------------------------------------

func (m Model) viewGoodbye() string {
	p := m.profile()
	w := m.bodyWidth()
	pg := newPage(m.bodyBudget())

	pg.add(m.styles.Good.Render("●") + " " + m.styles.Faint.Render("DISCONNECTING"))
	pg.blank()
	pg.add(GradientBold("Until next time.", headingFrom, "#FBBF24"))
	pg.blank()
	pg.addText(m.styles.Subtitle, fmt.Sprintf("Your terminal is being restored. Thanks for visiting, %s.", firstName(p.Name)), w, 2)

	if pg.remaining() >= 3 {
		pg.blank()
		cmd := "ssh -p 2222 guest@localhost"
		pg.add(m.styles.Panel.Render(m.styles.Accent.Render(cleanLine(cmd, max(8, w-4)))))
		if pg.remaining() >= 1 {
			pg.add(m.styles.Faint.Render("Reconnect any time."))
		}
	}

	return m.shell(pg.String())
}

func firstName(name string) string {
	name = cleanLine(name, 48)
	if fields := strings.Fields(name); len(fields) > 0 {
		return fields[0]
	}
	return "friend"
}

// --- small helpers ---------------------------------------------------------

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func fallback(value, def string) string {
	if strings.TrimSpace(value) == "" {
		return def
	}
	return value
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func protocolLabels(protocols []images.Protocol) string {
	labels := make([]string, 0, len(protocols))
	for _, p := range protocols {
		labels = append(labels, p.Label())
	}
	return strings.Join(labels, ", ")
}

// wrapText applies a small word wrap while preserving the style. It is used
// for prose so the card keeps its shape on narrow terminals.
func wrapText(style lipgloss.Style, text string, width int) string {
	lines := wrapPlain(text, width)
	return style.Render(strings.Join(lines, "\n"))
}
