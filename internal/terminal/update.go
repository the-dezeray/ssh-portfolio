package terminal

import (
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"terminalapp/internal/animations"
	"terminalapp/internal/board"
	"terminalapp/internal/images"
)

// Update handles every message for one SSH session. The model is a value, so
// each client gets an independent screen, cursor, animation set and image
// renderer without any shared mutable UI state. Only the message board store
// is shared, and it is concurrency-safe.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg.Width, msg.Height)

	case tea.KeyPressMsg:
		next, cmd := m.handleKey(msg)
		// The screen is redrawn cell-by-cell as a diff. On some clients that
		// diff leaves stale characters behind when a line gets shorter or a
		// card changes height (switching screens, a compose box growing as
		// text wraps). A full repaint after each key keeps the frame exact.
		// Synchronized output makes the repaint atomic where supported.
		return next, withRepaint(cmd)

	case galleryStartMsg:
		return m.openGallery()

	case imageRenderedMsg:
		if msg.token != m.imageToken {
			return m, nil // stale render from an earlier protocol or resize
		}
		m.imageLoading = false
		m.hasLoading = false
		m.imageProtocol = msg.protocol
		m.imageBody = msg.content
		if msg.err != nil {
			m.imageErr = msg.err.Error()
		} else {
			m.imageErr = ""
		}
		// A large image replaces many rows at once; repaint cleanly so the
		// previous loading text cannot survive between image rows.
		return m, withRepaint(nil)

	case boardTickMsg:
		if msg.token != m.boardToken {
			return m, nil
		}
		before := m.boardMessages
		m.refreshBoard()
		if m.screen != ScreenBoard && m.screen != ScreenCompose {
			return m, nil
		}
		next := boardTick(msg.token)
		if boardMessagesChanged(before, m.boardMessages) {
			// New notes change the wrapping and height of the list.
			return m, withRepaint(next)
		}
		return m, next

	case pulseTickMsg:
		if msg.token != m.pulseToken || !m.motion {
			return m, nil
		}
		if m.screen != ScreenWelcome && m.screen != ScreenHome {
			return m, nil
		}
		m.pulsePhase = (m.pulsePhase + 1) % 4
		return m, pulseTick(msg.token)

	case quitAfterMsg:
		return m, tea.Quit

	case animations.TickMsg, animations.DoneMsg:
		return m.forwardAnimation(msg)
	}

	return m, nil
}

// withRepaint batches cmd with a full-screen repaint request.
func withRepaint(cmd tea.Cmd) tea.Cmd {
	return animations.Batch(cmd, tea.ClearScreen)
}

func boardMessagesChanged(before, after []board.Message) bool {
	if len(before) != len(after) {
		return true
	}
	for i := range before {
		if before[i] != after[i] {
			return true
		}
	}
	return false
}

func (m Model) resize(width, height int) (tea.Model, tea.Cmd) {
	m.width = width
	m.height = height
	if m.screen != ScreenGallery || m.renderer == nil {
		return m, nil
	}

	// The artwork is rendered at a fixed cell size, so a window change needs a
	// new frame. Keep the previous image visible while the replacement loads.
	m.imageToken++
	m.imageLoading = true
	return m, m.renderImageCmd(m.imageToken, m.imageProtocol)
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// ctrl+c is the escape hatch everywhere, including while composing.
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	// While writing a note every printable key belongs to the field, so q must
	// not quit the session there.
	if m.screen == ScreenCompose {
		return m.handleComposeKey(msg, key)
	}

	// Quit is global on every other screen.
	if key == "q" || key == "Q" {
		return m.beginExit()
	}

	switch m.screen {
	case ScreenWelcome:
		switch key {
		case "enter", "space", "tab", "right", "down", "s":
			return m.openHome()
		case "esc", "escape":
			return m.beginExit()
		}

	case ScreenHome:
		switch key {
		case "up", "k", "shift+tab":
			m.menuIndex = wrap(m.menuIndex-1, len(menuItems))
			return m, nil
		case "down", "j", "tab":
			m.menuIndex = wrap(m.menuIndex+1, len(menuItems))
			return m, nil
		case "home", "g":
			m.menuIndex = 0
			return m, nil
		case "end":
			m.menuIndex = len(menuItems) - 1
			return m, nil
		case "enter", "space", "right":
			return m.activateMenu()
		case "esc", "escape", "left", "backspace":
			return m.beginExit()
		default:
			if idx, ok := menuIndexForKey(key); ok {
				m.menuIndex = idx
				return m.activateMenu()
			}
		}

	case ScreenAbout:
		switch key {
		case "esc", "escape", "left", "backspace", "h":
			return m.openHome()
		}
		if delta, ok := scrollDelta(key, m.bodyBudget()); ok {
			m.aboutOffset = m.scrollContent(m.aboutContent(), m.aboutOffset, delta)
			return m, nil
		}

	case ScreenHelp:
		switch key {
		case "esc", "escape", "left", "backspace", "h":
			return m.openHome()
		}

	case ScreenContact:
		switch key {
		case "m", "M", "b", "B":
			return m.openBoard()
		case "esc", "escape", "left", "backspace", "h":
			return m.openHome()
		}
		if delta, ok := scrollDelta(key, m.bodyBudget()); ok {
			m.contactOffset = m.scrollContent(m.contactContent(), m.contactOffset, delta)
			return m, nil
		}

	case ScreenProjects:
		switch key {
		case "up", "k", "shift+tab":
			m.projectIndex = wrap(m.projectIndex-1, len(m.profile().Projects))
			return m, nil
		case "down", "j", "tab":
			m.projectIndex = wrap(m.projectIndex+1, len(m.profile().Projects))
			return m, nil
		case "home", "g":
			m.projectIndex = 0
			return m, nil
		case "end":
			if n := len(m.profile().Projects); n > 0 {
				m.projectIndex = n - 1
			}
			return m, nil
		case "enter", "space", "right":
			return m.openProjectDetail()
		case "esc", "escape", "left", "backspace", "h":
			return m.openHome()
		}

	case ScreenProjectDetail:
		switch key {
		case "left":
			m.projectIndex = wrap(m.projectIndex-1, len(m.profile().Projects))
			m.detailOffset = 0
			return m, nil
		case "right":
			m.projectIndex = wrap(m.projectIndex+1, len(m.profile().Projects))
			m.detailOffset = 0
			return m, nil
		case "esc", "escape", "backspace", "h":
			return m.openProjects()
		}
		if delta, ok := scrollDelta(key, m.bodyBudget()); ok {
			m.detailOffset = m.scrollContent(m.projectDetailContent(), m.detailOffset, delta)
			return m, nil
		}

	case ScreenBoard:
		switch key {
		case "n", "N", "enter", "space", "right":
			return m.openCompose()
		case "r", "R":
			m.refreshBoard()
			m.boardNotice = "Board refreshed."
			return m, nil
		case "esc", "escape", "left", "backspace", "h":
			return m.openHome()
		}
		if delta, ok := scrollDelta(key, m.bodyBudget()); ok {
			maxOff := max(0, len(m.boardLines(m.bodyWidth()))-m.boardAvail())
			m.boardOffset = clamp(m.boardOffset+delta, 0, maxOff)
			return m, nil
		}

	case ScreenGallery:
		switch key {
		case "esc", "escape", "left", "backspace", "h":
			return m.openHome()
		case "tab", "right", "l":
			return m.cycleProtocol(1)
		case "shift+tab":
			return m.cycleProtocol(-1)
		case "r", "R":
			return m.reloadImage()
		}

	case ScreenGoodbye:
		// Ignore input while the farewell is displayed; the quit tick ends the
		// session shortly.
		return m, nil
	}

	return m, nil
}

// scrollDelta maps navigation keys to a scroll step for the current page.
func scrollDelta(key string, pageHeight int) (int, bool) {
	switch key {
	case "up", "k":
		return -1, true
	case "down", "j":
		return 1, true
	case "pgup":
		return -max(1, pageHeight-2), true
	case "pgdown", " ":
		return max(1, pageHeight-2), true
	case "home":
		return -1 << 20, true
	case "end", "G":
		return 1 << 20, true
	}
	return 0, false
}

// scrollContent clamps a scroll offset to the scrollable range for lines.
func (m Model) scrollContent(lines []string, offset, delta int) int {
	maxOff := max(0, len(lines)-m.bodyBudget())
	return clamp(offset+delta, 0, maxOff)
}

func menuIndexForKey(key string) (int, bool) {
	if len(key) != 1 || key[0] < '1' || key[0] > '9' {
		return 0, false
	}
	idx := int(key[0] - '1')
	if idx >= len(menuItems) {
		return 0, false
	}
	return idx, true
}

func (m Model) openHome() (tea.Model, tea.Cmd) {
	// Stop the welcome reveal in the background so returning to the menu does
	// not leave an idle animation ticking.
	m.welcome.Pause()

	m.screen = ScreenHome
	m.back = ScreenWelcome
	m.imageToken++
	m.imageLoading = false
	m.hasLoading = false
	m.boardToken++ // stop any board refresh tick
	m.boardNotice = ""
	m.pulseToken++ // restart the pulse ticker on Home
	m.pulsePhase = 0
	m.title = m.titleAnimation()
	m.hasTitle = true
	return m, animations.Batch(m.title.Init(), m.pulseCmd())
}

func (m Model) activateMenu() (tea.Model, tea.Cmd) {
	if m.menuIndex < 0 || m.menuIndex >= len(menuItems) {
		return m, nil
	}
	target := menuItems[m.menuIndex].Target
	switch target {
	case ScreenBoard:
		return m.openBoard()
	case ScreenGallery:
		return m.openGallery()
	case ScreenAbout, ScreenProjects, ScreenContact, ScreenHelp:
		m.screen = target
		m.back = ScreenHome
		m.boardToken++
		m.boardNotice = ""
		m.pulseToken++ // leaving Home stops the pulse ticker
		switch target {
		case ScreenAbout:
			m.aboutOffset = 0
		case ScreenContact:
			m.contactOffset = 0
		case ScreenProjects:
			if n := len(m.profile().Projects); n > 0 {
				m.projectIndex = clamp(m.projectIndex, 0, n-1)
			} else {
				m.projectIndex = 0
			}
		}
		return m, nil
	case ScreenGoodbye:
		return m.beginExit()
	default:
		return m, nil
	}
}

func (m Model) openProjects() (tea.Model, tea.Cmd) {
	m.screen = ScreenProjects
	m.back = ScreenHome
	if n := len(m.profile().Projects); n > 0 {
		m.projectIndex = clamp(m.projectIndex, 0, n-1)
	} else {
		m.projectIndex = 0
	}
	return m, nil
}

func (m Model) openProjectDetail() (tea.Model, tea.Cmd) {
	if len(m.profile().Projects) == 0 {
		return m, nil
	}
	m.projectIndex = clamp(m.projectIndex, 0, len(m.profile().Projects)-1)
	m.screen = ScreenProjectDetail
	m.back = ScreenProjects
	m.detailOffset = 0
	return m, nil
}

func (m Model) openBoard() (tea.Model, tea.Cmd) {
	m.screen = ScreenBoard
	m.back = ScreenHome
	m.imageToken++
	m.imageLoading = false
	m.hasLoading = false
	m.boardToken++
	m.boardNotice = ""
	m.boardOffset = 0
	m.pulseToken++ // leaving Home stops the pulse ticker
	m.refreshBoard()
	return m, boardTick(m.boardToken)
}

func (m *Model) refreshBoard() {
	m.boardMessages = m.opts.Board.List()
	total := len(m.boardLines(m.bodyWidth()))
	maxOff := max(0, total-m.boardAvail())
	m.boardOffset = clamp(m.boardOffset, 0, maxOff)
}

func (m Model) openCompose() (tea.Model, tea.Cmd) {
	m.screen = ScreenCompose
	m.boardNotice = ""
	m.composeAuthor = board.PrefillAuthor(m.session.User)
	m.composeBody = ""
	m.composeErr = ""
	m.boardNotice = ""
	if strings.TrimSpace(m.composeAuthor) != "" {
		m.composeField = 1
	} else {
		m.composeField = 0
	}
	return m, nil
}

func (m Model) handleComposeKey(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "escape":
		m.screen = ScreenBoard
		m.composeErr = ""
		m.refreshBoard()
		return m, nil
	case "tab", "down":
		m.composeField = 1
		m.composeErr = ""
		return m, nil
	case "shift+tab", "up":
		m.composeField = 0
		m.composeErr = ""
		return m, nil
	case "enter":
		if m.composeField == 0 {
			author, err := board.ValidateAuthor(m.composeAuthor)
			if err != nil {
				m.composeErr = err.Error()
				return m, nil
			}
			m.composeAuthor = author
			m.composeField = 1
			m.composeErr = ""
			return m, nil
		}
		return m.submitCompose()
	case "backspace", "ctrl+h", "delete":
		if m.composeField == 0 {
			m.composeAuthor = dropLastRune(m.composeAuthor)
		} else {
			m.composeBody = dropLastRune(m.composeBody)
		}
		m.composeErr = ""
		return m, nil
	case "ctrl+u":
		if m.composeField == 0 {
			m.composeAuthor = ""
		} else {
			m.composeBody = ""
		}
		m.composeErr = ""
		return m, nil
	}

	// Printable input, including space and pasted text.
	text := msg.Text
	if key == "space" && text == "" {
		text = " "
	}
	if text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return m, nil
	}
	m.appendComposeText(text)
	return m, nil
}

func (m *Model) appendComposeText(text string) {
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, text)
	if clean == "" {
		return
	}

	if m.composeField == 0 {
		runes := []rune(m.composeAuthor)
		for _, r := range clean {
			if len(runes) >= board.MaxAuthorRunes {
				break
			}
			runes = append(runes, r)
		}
		m.composeAuthor = string(runes)
	} else {
		runes := []rune(m.composeBody)
		for _, r := range clean {
			if len(runes) >= board.MaxBodyRunes {
				break
			}
			runes = append(runes, r)
		}
		m.composeBody = string(runes)
	}
	m.composeErr = ""
}

func (m Model) submitCompose() (tea.Model, tea.Cmd) {
	author, err := board.ValidateAuthor(m.composeAuthor)
	if err != nil {
		m.composeErr = err.Error()
		return m, nil
	}
	body, err := board.ValidateBody(m.composeBody)
	if err != nil {
		m.composeErr = err.Error()
		return m, nil
	}

	const postInterval = 5 * time.Second
	now := time.Now()
	if !m.lastPost.IsZero() && now.Sub(m.lastPost) < postInterval {
		m.composeErr = "Please wait a moment before posting another note."
		return m, nil
	}

	if _, err := m.opts.Board.Post(author, body); err != nil {
		slog.Error("post message board note", "error", err)
		m.composeErr = "Could not save your note. Please try again."
		return m, nil
	}

	m.lastPost = now
	m.composeAuthor = author
	m.composeBody = ""
	m.composeErr = ""
	m.boardOffset = 0
	m.boardNotice = "Note posted — thank you."
	m.screen = ScreenBoard
	m.refreshBoard()
	return m, nil
}

func dropLastRune(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	return string(runes[:len(runes)-1])
}

func (m Model) beginExit() (tea.Model, tea.Cmd) {
	if m.screen == ScreenGoodbye {
		return m, nil
	}
	m.screen = ScreenGoodbye
	m.imageLoading = false
	m.hasLoading = false
	m.boardToken++
	m.pulseToken++
	m.welcome.Pause()
	return m, quitAfter(900 * time.Millisecond)
}

func (m Model) openGallery() (tea.Model, tea.Cmd) {
	m.screen = ScreenGallery
	m.back = ScreenHome
	m.boardToken++
	m.boardNotice = ""
	m.pulseToken++ // leaving Home stops the pulse ticker
	m.imageToken++
	m.imageLoading = true
	m.imageBody = ""
	m.imageErr = ""

	m.loading = m.loadingAnimation()
	m.hasLoading = true

	return m, animations.Batch(
		m.loading.Init(),
		m.renderImageCmd(m.imageToken, m.imageProtocol),
	)
}

func (m Model) reloadImage() (tea.Model, tea.Cmd) {
	if m.renderer == nil {
		m.imageErr = "no image renderer is configured"
		return m, nil
	}
	m.imageToken++
	m.imageLoading = true
	m.imageErr = ""
	return m, m.renderImageCmd(m.imageToken, m.imageProtocol)
}

func (m Model) cycleProtocol(step int) (tea.Model, tea.Cmd) {
	if m.renderer == nil {
		m.imageErr = "no image renderer is configured"
		return m, nil
	}
	protocols := m.renderer.Protocols()
	if len(protocols) == 0 {
		return m, nil
	}

	current := 0
	for i, p := range protocols {
		if p == m.imageProtocol {
			current = i
			break
		}
	}
	next := wrap(current+step, len(protocols))

	m.imageProtocol = protocols[next]
	m.imageToken++
	m.imageLoading = true
	m.imageBody = ""
	m.imageErr = ""

	m.loading = m.loadingAnimation()
	m.hasLoading = true

	return m, animations.Batch(
		m.loading.Init(),
		m.renderImageCmd(m.imageToken, m.imageProtocol),
	)
}

// renderImageCmd decodes and rasterises the artwork off the event loop. Native
// protocol failures still return half-block content, so the UI keeps working
// while showing the error from the attempted protocol.
func (m Model) renderImageCmd(token int, protocol images.Protocol) tea.Cmd {
	engine := m.renderer
	path := m.opts.SampleImage
	width, height := m.imageSize()
	return func() tea.Msg {
		if engine == nil {
			return imageRenderedMsg{
				token:    token,
				protocol: protocol,
				err:      fmt.Errorf("no image renderer is configured"),
			}
		}
		content, err := engine.RenderWithProtocol(protocol, path, width, height)
		return imageRenderedMsg{
			token:    token,
			protocol: protocol,
			content:  content,
			err:      err,
		}
	}
}

// imageSize fits the sample artwork into the card while leaving room for the
// title, status line and footer hints. Bubble Tea images are plain text, so
// the width must never exceed the card's inner content width or the frame will
// wrap and break the layout.
func (m Model) imageSize() (int, int) {
	if m.compact() {
		return clamp(m.bodyWidth(), 14, 64), clamp(m.height-12, 4, 12)
	}
	width := clamp(m.contentWidth(), 18, 78)
	height := clamp(m.height-18, 5, 20)
	return width, height
}

// forwardAnimation updates every live Tarang model and batches the ticks they
// schedule. The adapter scopes ticks by model ID, so sharing the message is
// safe and keeps a single render loop.
func (m Model) forwardAnimation(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := make([]tea.Cmd, 0, 3)

	var cmd tea.Cmd
	m.welcome, cmd = m.welcome.Update(msg)
	cmds = append(cmds, cmd)

	if m.hasTitle {
		m.title, cmd = m.title.Update(msg)
		cmds = append(cmds, cmd)
	}
	if m.hasLoading {
		m.loading, cmd = m.loading.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, animations.Batch(cmds...)
}

func wrap(i, n int) int {
	if n <= 0 {
		return 0
	}
	i %= n
	if i < 0 {
		i += n
	}
	return i
}

// cleanLine keeps text inside one line of the card: control characters are
// replaced and the value is truncated to width terminal cells.
func cleanLine(s string, width int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	return truncateWidth(s, width)
}

// truncateWidth shortens s to fit in width cells, adding an ellipsis when it
// had to cut text. width <= 0 returns an empty string.
func truncateWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := runeWidth(r)
		if used+rw > width-1 {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return strings.TrimRight(b.String(), " ") + "…"
}
