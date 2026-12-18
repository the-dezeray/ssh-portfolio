package terminal

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"terminalapp/internal/animations"
	"terminalapp/internal/images"
)

// Update handles every message for one SSH session. The model is a value, so
// each client gets an independent screen, cursor, animation set and image
// renderer without any shared mutable UI state.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg.Width, msg.Height)

	case tea.KeyPressMsg:
		return m.handleKey(msg)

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
		return m, nil

	case quitAfterMsg:
		return m, tea.Quit

	case animations.TickMsg, animations.DoneMsg:
		return m.forwardAnimation(msg)
	}

	return m, nil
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

	// Quit is global. ctrl+c is the escape hatch even while an animation or
	// image render is still running.
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "q", "Q":
		return m.beginExit()
	}

	switch m.screen {
	case ScreenWelcome:
		switch key {
		case "enter", "space", "tab", "right", "down", "s":
			return m.openMenu()
		case "esc", "escape":
			return m.beginExit()
		}

	case ScreenMenu:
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
		case "1", "2", "3", "4":
			m.menuIndex = int(key[0] - '1')
			return m.activateMenu()
		case "enter", "space", "right":
			return m.activateMenu()
		case "esc", "escape", "left", "backspace":
			return m.beginExit()
		}

	case ScreenAbout, ScreenHelp:
		switch key {
		case "esc", "escape", "left", "backspace", "h":
			return m.openMenu()
		}

	case ScreenGallery:
		switch key {
		case "esc", "escape", "left", "backspace", "h":
			return m.openMenu()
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

func (m Model) openMenu() (tea.Model, tea.Cmd) {
	// Stop the welcome reveal in the background so returning to the menu does
	// not leave an idle animation ticking.
	m.welcome.Pause()

	m.screen = ScreenMenu
	m.back = ScreenWelcome
	m.imageToken++
	m.imageLoading = false
	m.hasLoading = false
	m.title = m.titleAnimation()
	m.hasTitle = true
	return m, m.title.Init()
}

func (m Model) activateMenu() (tea.Model, tea.Cmd) {
	if m.menuIndex < 0 || m.menuIndex >= len(menuItems) {
		return m, nil
	}
	target := menuItems[m.menuIndex].Target
	switch target {
	case ScreenGallery:
		return m.openGallery()
	case ScreenAbout, ScreenHelp:
		m.screen = target
		m.back = ScreenMenu
		return m, nil
	case ScreenGoodbye:
		return m.beginExit()
	default:
		return m, nil
	}
}

func (m Model) beginExit() (tea.Model, tea.Cmd) {
	if m.screen == ScreenGoodbye {
		return m, nil
	}
	m.screen = ScreenGoodbye
	m.imageLoading = false
	m.hasLoading = false
	m.welcome.Pause()
	return m, quitAfter(900 * time.Millisecond)
}

func (m Model) openGallery() (tea.Model, tea.Cmd) {
	m.screen = ScreenGallery
	m.back = ScreenMenu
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
		return clamp(m.bodyWidth(), 14, 64), clamp(m.height-10, 4, 12)
	}
	width := clamp(m.contentWidth(), 18, 78)
	height := clamp(m.height-16, 5, 20)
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

// cleanLine keeps error text inside the card and removes control characters
// that would disturb the layout.
func cleanLine(s string, width int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if width > 0 && len(runes) > width {
		if width <= 1 {
			return string(runes[:width])
		}
		return string(runes[:width-1]) + "…"
	}
	return s
}
