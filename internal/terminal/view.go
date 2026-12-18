package terminal

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"terminalapp/internal/images"
)

// View renders the whole terminal. Bubble Tea owns the alternate screen and
// redraws only what changed, so every screen is a pure function of the model.
func (m Model) View() tea.View {
	var content string
	switch m.screen {
	case ScreenWelcome:
		content = m.viewWelcome()
	case ScreenMenu:
		content = m.viewMenu()
	case ScreenAbout:
		content = m.viewAbout()
	case ScreenHelp:
		content = m.viewHelp()
	case ScreenGallery:
		content = m.viewGallery()
	case ScreenGoodbye:
		content = m.viewGoodbye()
	default:
		content = m.viewMenu()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = m.opts.AppName + " · SSH"
	v.MouseMode = tea.MouseModeNone
	return v
}

// contentWidth is the usable width inside the card, excluding its border and
// horizontal padding.
func (m Model) contentWidth() int {
	return clamp(m.width-14, 18, 78)
}

// compact reports whether the terminal is too small for the full chrome. The
// limit is deliberately a little generous: the about and help screens need
// nearly the whole height even at 80×24.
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

func (m Model) footer() string {
	hint := func(key, label string) string {
		return m.styles.Key.Render(key) + " " + m.styles.Faint.Render(label)
	}

	var parts []string
	switch m.screen {
	case ScreenWelcome:
		parts = []string{hint("enter", "continue"), hint("q", "quit")}
	case ScreenMenu:
		parts = []string{hint("↑/↓", "move"), hint("enter", "open"), hint("esc", "exit"), hint("q", "quit")}
	case ScreenGallery:
		parts = []string{hint("tab", "protocol"), hint("r", "reload"), hint("esc", "back"), hint("q", "quit")}
	case ScreenAbout, ScreenHelp:
		parts = []string{hint("esc", "back"), hint("q", "quit")}
	case ScreenGoodbye:
		parts = []string{hint("", "closing session")}
	}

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

// --- Welcome ---------------------------------------------------------------

func (m Model) viewWelcome() string {
	var b strings.Builder

	b.WriteString(m.styles.BadgeMuted.Render(" REMOTE INTERFACE "))
	b.WriteString(" ")
	b.WriteString(m.styles.Faint.Render("v1.0"))
	b.WriteString("\n\n")

	// Tarang renders the full typewriter frame, or its final frame when
	// reduced motion is enabled.
	b.WriteString(m.welcome.View())
	b.WriteString("\n\n")

	if m.compact() {
		b.WriteString(wrapText(m.styles.Subtitle, "A tiny terminal experience, served entirely over SSH.", m.bodyWidth()))
		b.WriteString("\n\n")
		b.WriteString(m.styles.Button.Render(" PRESS ENTER "))
		b.WriteString(" ")
		b.WriteString(m.styles.ButtonHint.Render("to step inside"))
		return m.shell(b.String())
	}

	b.WriteString(m.styles.Divider.Render(strings.Repeat("─", m.contentWidth())))
	b.WriteString("\n\n")

	b.WriteString(m.styles.Subtitle.Render("A tiny terminal experience, served entirely over SSH."))
	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("No shell. No filesystem. Just the interface."))
	b.WriteString("\n\n")

	b.WriteString(m.styles.Button.Render(" PRESS ENTER "))
	b.WriteString(" ")
	b.WriteString(m.styles.ButtonHint.Render("to step inside"))

	b.WriteString("\n\n")
	b.WriteString(m.sessionLine())

	return m.shell(b.String())
}

func (m Model) sessionLine() string {
	term := m.session.Terminal
	if term == "" {
		term = "unknown terminal"
	}
	size := fmt.Sprintf("%d×%d", m.width, m.height)
	parts := []string{
		m.styles.Faint.Render(term),
		m.styles.Faint.Render(size),
	}
	if !m.motion {
		parts = append(parts, m.styles.Warn.Render("motion reduced"))
	}
	return strings.Join(parts, m.styles.Faint.Render("  ·  "))
}

// --- Menu ------------------------------------------------------------------

func (m Model) viewMenu() string {
	var b strings.Builder

	b.WriteString(m.renderTitle())
	b.WriteString("\n")
	if !m.compact() {
		b.WriteString(m.styles.Subtitle.Render("Choose a destination."))
		b.WriteString("\n\n")
	}

	for i := range menuItems {
		b.WriteString(m.menuRow(i))
		if i < len(menuItems)-1 {
			b.WriteString("\n")
		}
	}

	b.WriteString("\n\n")
	b.WriteString(m.menuStatus())

	return m.shell(b.String())
}

func (m Model) renderTitle() string {
	if m.hasTitle {
		return m.title.View()
	}
	return GradientBold(m.opts.AppName, "#38BDF8", "#F472B6")
}

func (m Model) menuRow(i int) string {
	item := menuItems[i]
	selected := i == m.menuIndex

	width := m.bodyWidth()
	titleCol := 22
	if width < 56 {
		titleCol = 18
	}

	plainTitle := fmt.Sprintf("%-*s", titleCol, item.Title)
	showDesc := width >= 64

	if selected {
		line := "▸ " + item.Number + "  " + plainTitle
		if showDesc {
			line += "  " + item.Description
		}
		return m.styles.Selected.Width(width).Render(line)
	}

	line := "  " + m.styles.Accent.Render(item.Number) + "  " + m.styles.Item.Render(plainTitle)
	if showDesc {
		line += "  " + m.styles.ItemDesc.Render(item.Description)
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
	var b strings.Builder

	b.WriteString(GradientBold("About", "#38BDF8", "#C084FC"))
	b.WriteString("\n\n")

	if m.compact() {
		if m.height >= 18 {
			b.WriteString(wrapText(m.styles.Subtitle, "A single Go binary turns an SSH connection into a small, self-contained terminal application. No shell, no shared state.", m.bodyWidth()))
			b.WriteString("\n\n")
		}
		b.WriteString(m.sectionLabel("STACK"))
		b.WriteString("\n")
		b.WriteString(m.stackRow("Wish v2", "SSH transport"))
		b.WriteString(m.stackRow("Bubble Tea v2", "state and rendering"))
		b.WriteString(m.stackRow("Lip Gloss v2", "layout and colour"))
		b.WriteString(m.stackRow("Tarang", "entrance motion"))
		b.WriteString(m.stackRow("go-termimg", "terminal artwork"))
		if m.height >= 20 {
			b.WriteString("\n")
			b.WriteString(m.styles.Faint.Render("Every connection gets an isolated model and renderer."))
		}
		return m.shell(b.String())
	}

	b.WriteString(wrapText(m.styles.Subtitle, "A single Go binary turns an SSH connection into a small, self-contained terminal application.", m.bodyWidth()))
	b.WriteString("\n")
	b.WriteString(wrapText(m.styles.Subtitle, "Every session is its own Bubble Tea program: no shell, no shared state, no way out to the host.", m.bodyWidth()))
	b.WriteString("\n\n")

	b.WriteString(m.sectionLabel("STACK"))
	b.WriteString("\n")
	b.WriteString(m.stackRow("Wish v2", "SSH transport and session lifecycle"))
	b.WriteString(m.stackRow("Bubble Tea v2", "state, input and rendering"))
	b.WriteString(m.stackRow("Lip Gloss v2", "layout, colour and typography"))
	b.WriteString(m.stackRow("Tarang", "entrance and loading motion"))
	b.WriteString(m.stackRow("go-termimg", "Kitty, iTerm2, Sixel and half-block art"))

	if m.height >= 30 {
		b.WriteString("\n")
		b.WriteString(m.sectionLabel("SESSION"))
		b.WriteString("\n")
		b.WriteString(m.infoRow("user", fallback(m.session.User, "guest")))
		b.WriteString(m.infoRow("remote", fallback(m.session.RemoteAddr, "unknown")))
		b.WriteString(m.infoRow("client", cleanLine(fallback(m.session.ClientVersion, "unknown"), m.bodyWidth()-14)))
		b.WriteString(m.infoRow("terminal", fallback(m.session.Terminal, "unknown")))
		b.WriteString(m.infoRow("viewport", fmt.Sprintf("%d × %d cells", m.width, m.height)))
	} else {
		b.WriteString("\n")
		b.WriteString(m.styles.Faint.Render("Every connection gets an isolated model and renderer."))
	}

	return m.shell(b.String())
}

func (m Model) stackRow(name, desc string) string {
	if m.bodyWidth() < 52 {
		return "\n  " + m.styles.Accent.Render(name)
	}
	nameStyled := m.styles.Accent.Render(fmt.Sprintf("%-*s", 15, name))
	return "\n  " + nameStyled + m.styles.Faint.Render(desc)
}

func (m Model) infoRow(label, value string) string {
	return "\n  " + m.styles.InfoLabel.Render(fmt.Sprintf("%-*s", 12, label)) + m.styles.InfoValue.Render(value)
}

func (m Model) sectionLabel(label string) string {
	return m.styles.Faint.Render(label)
}

// --- Help ------------------------------------------------------------------

type keyHelp struct {
	keys  string
	label string
}

func (m Model) viewHelp() string {
	var b strings.Builder

	b.WriteString(GradientBold("Help", "#38BDF8", "#34D399"))
	b.WriteString("\n\n")

	if m.compact() {
		b.WriteString(m.sectionLabel("KEYS"))
		b.WriteString("\n")
		for _, row := range []keyHelp{
			{"↑ ↓", "move"},
			{"enter", "open"},
			{"esc", "back"},
			{"tab", "protocol"},
			{"r", "reload"},
			{"q", "quit"},
			{"ctrl+c", "quit now"},
		} {
			b.WriteString("\n  ")
			b.WriteString(m.styles.Key.Render(fmt.Sprintf("%-8s", row.keys)))
			b.WriteString(m.styles.ItemDesc.Render(row.label))
		}
		return m.shell(b.String())
	}

	b.WriteString(m.styles.Subtitle.Render("Everything is keyboard driven."))
	b.WriteString("\n\n")
	b.WriteString(m.sectionLabel("NAVIGATION"))
	b.WriteString("\n")

	rows := []keyHelp{
		{"↑ / ↓  ·  k / j", "move between destinations"},
		{"enter  ·  space", "open the selected destination"},
		{"esc  ·  ←", "go back (exit from the menu)"},
		{"1 – 4", "jump straight to a destination"},
		{"tab  ·  shift+tab", "cycle the image protocol"},
		{"r", "re-render the sample artwork"},
		{"q", "close the session"},
		{"ctrl+c", "close immediately"},
	}

	for _, row := range rows {
		b.WriteString("\n  ")
		b.WriteString(m.styles.Key.Render(fmt.Sprintf("%-*s", 19, row.keys)))
		b.WriteString(m.styles.ItemDesc.Render(row.label))
	}

	if m.height >= 28 {
		b.WriteString("\n\n")
		b.WriteString(m.sectionLabel("GOOD TO KNOW"))
		b.WriteString("\n")
		b.WriteString(wrapText(m.styles.Faint, "Native image protocols are only used when the client forwards a known terminal hint. Otherwise the artwork falls back to Unicode half-blocks, and then to ASCII when colour is disabled.", m.bodyWidth()))
	}
	if !m.motion {
		b.WriteString("\n")
		b.WriteString(m.styles.Warn.Render("Motion is reduced for this session."))
	}

	return m.shell(b.String())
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

func (m Model) heading(left, badge string) string {
	left = GradientBold(left, "#38BDF8", "#F472B6")
	gap := m.bodyWidth() - lipgloss.Width(left) - lipgloss.Width(badge)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + badge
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

// --- Goodbye ---------------------------------------------------------------

func (m Model) viewGoodbye() string {
	var b strings.Builder

	b.WriteString(m.styles.Good.Render("●") + " " + m.styles.Faint.Render("DISCONNECTING"))
	b.WriteString("\n\n")
	b.WriteString(GradientBold("Until next time.", "#38BDF8", "#F472B6"))
	b.WriteString("\n\n")
	b.WriteString(wrapText(m.styles.Subtitle, "Your terminal is being restored.", m.bodyWidth()))

	if m.compact() {
		if m.bodyWidth() >= 32 {
			b.WriteString("\n\n")
			b.WriteString(m.styles.Panel.Render(m.styles.Accent.Render("ssh -p 2222 guest@localhost")))
		}
		b.WriteString("\n")
		b.WriteString(m.styles.Faint.Render("Reconnect any time."))
		return m.shell(b.String())
	}

	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("Thanks for visiting the terminal."))
	b.WriteString("\n\n")
	b.WriteString(m.styles.Panel.Render(m.styles.Accent.Render("ssh -p 2222 guest@localhost")))
	b.WriteString("\n")
	b.WriteString(m.styles.Faint.Render("Reconnect any time."))

	return m.shell(b.String())
}

// --- helpers ---------------------------------------------------------------

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fallback(value, def string) string {
	if strings.TrimSpace(value) == "" {
		return def
	}
	return value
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
	if width < 8 {
		return style.Render(text)
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}

	var lines []string
	line := words[0]
	for _, word := range words[1:] {
		if len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = word
			continue
		}
		line += " " + word
	}
	lines = append(lines, line)
	return style.Render(strings.Join(lines, "\n"))
}
