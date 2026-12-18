package terminal

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/vyrx-dev/tarang"

	"terminalapp/internal/animations"
	"terminalapp/internal/images"
)

// Screen identifies one top-level view.
type Screen int

const (
	ScreenWelcome Screen = iota
	ScreenMenu
	ScreenAbout
	ScreenHelp
	ScreenGallery
	ScreenGoodbye
)

func (s Screen) String() string {
	switch s {
	case ScreenWelcome:
		return "welcome"
	case ScreenMenu:
		return "menu"
	case ScreenAbout:
		return "about"
	case ScreenHelp:
		return "help"
	case ScreenGallery:
		return "gallery"
	case ScreenGoodbye:
		return "goodbye"
	default:
		return "unknown"
	}
}

// MenuItem is one row on the main navigation screen.
type MenuItem struct {
	Number      string
	Title       string
	Description string
	Target      Screen
}

var menuItems = []MenuItem{
	{Number: "01", Title: "Image Gallery", Description: "Render a sample over SSH", Target: ScreenGallery},
	{Number: "02", Title: "About", Description: "Architecture, stack and session", Target: ScreenAbout},
	{Number: "03", Title: "Help", Description: "Keys and navigation", Target: ScreenHelp},
	{Number: "04", Title: "Exit", Description: "Close this SSH session", Target: ScreenGoodbye},
}

// Session is the immutable connection information shown in the UI.
type Session struct {
	User          string
	RemoteAddr    string
	ClientVersion string
	Terminal      string
	Width         int
	Height        int
	Env           map[string]string
}

// Options configures the experience for one session.
type Options struct {
	AppName     string
	Motion      bool
	SampleImage string
}

// Model is the Bubble Tea model. Every SSH connection gets its own value.
type Model struct {
	width, height int
	screen        Screen
	back          Screen
	menuIndex     int

	session Session
	opts    Options
	styles  Styles

	renderer *images.Engine

	motion bool
	// welcome is long-lived; title and loading are rebuilt for each play so a
	// finished adapter never needs to be rewound in place. The booleans guard
	// the zero value: a zero Tarang model panics from View.
	welcome    animations.Model
	title      animations.Model
	loading    animations.Model
	hasTitle   bool
	hasLoading bool

	imageProtocol images.Protocol
	imageBody     string
	imageErr      string
	imageLoading  bool
	imageToken    int

	notice string
}

// NewModel constructs the initial model for a connection.
func NewModel(session Session, renderer *images.Engine, opts Options) Model {
	if opts.AppName == "" {
		opts.AppName = "TERMINAL EXPERIENCE"
	}
	if opts.SampleImage == "" {
		opts.SampleImage = "images/sample.png"
	}

	m := Model{
		width:    session.Width,
		height:   session.Height,
		screen:   ScreenWelcome,
		back:     ScreenWelcome,
		session:  session,
		opts:     opts,
		styles:   NewStyles(),
		renderer: renderer,
		motion:   opts.Motion && !animations.ReducedMotionFromEnv(session.Env),
		welcome: animations.Welcome(opts.AppName, "Explore something different.", animations.Settings{
			ReducedMotion: !opts.Motion || animations.ReducedMotionFromEnv(session.Env),
			Profile:       animations.ProfileFromEnv(session.Env),
		}),
		imageProtocol: images.Halfblocks,
	}
	if renderer != nil {
		m.imageProtocol = renderer.Current()
	}
	return m
}

// Init starts the welcome reveal. When motion is disabled the Tarang player is
// built in reduced-motion mode and schedules nothing.
func (m Model) Init() tea.Cmd {
	return m.welcome.Init()
}

func (m Model) animSettings() animations.Settings {
	return animations.Settings{
		ReducedMotion: !m.motion,
		Profile:       animations.ProfileFromEnv(m.session.Env),
	}
}

func (m Model) titleAnimation() animations.Model {
	return animations.Title(m.opts.AppName, m.animSettings())
}

func (m Model) loadingAnimation() animations.Model {
	return animations.Loading("PREPARING GALLERY", m.animSettings())
}

// messages used by asynchronous image work and the graceful exit screen.
type imageRenderedMsg struct {
	token    int
	protocol images.Protocol
	content  string
	err      error
}

type galleryStartMsg struct{}

type quitAfterMsg struct{}

func quitAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return quitAfterMsg{} })
}

// profile returns the Tarang ANSI profile for this session. Kept as a helper
// so future screens can build their own animated pieces consistently.
func (m Model) profile() tarang.ColorProfile {
	return animations.ProfileFromEnv(m.session.Env)
}
