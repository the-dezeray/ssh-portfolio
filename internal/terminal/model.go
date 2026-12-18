package terminal

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"terminalapp/internal/animations"
	"terminalapp/internal/board"
	"terminalapp/internal/images"
	"terminalapp/internal/profile"
)

// Screen identifies one top-level view.
type Screen int

const (
	ScreenWelcome Screen = iota
	ScreenHome
	ScreenAbout
	ScreenProjects
	ScreenProjectDetail
	ScreenBoard
	ScreenCompose
	ScreenContact
	ScreenGallery
	ScreenHelp
	ScreenGoodbye
)

func (s Screen) String() string {
	switch s {
	case ScreenWelcome:
		return "welcome"
	case ScreenHome:
		return "home"
	case ScreenAbout:
		return "about"
	case ScreenProjects:
		return "projects"
	case ScreenProjectDetail:
		return "project"
	case ScreenBoard:
		return "board"
	case ScreenCompose:
		return "compose"
	case ScreenContact:
		return "contact"
	case ScreenGallery:
		return "gallery"
	case ScreenHelp:
		return "help"
	case ScreenGoodbye:
		return "goodbye"
	default:
		return "unknown"
	}
}

// MenuItem is one row on the home screen.
type MenuItem struct {
	Number      string
	Title       string
	Description string
	Target      Screen
}

var menuItems = []MenuItem{
	{Number: "01", Title: "About", Description: "Background, toolkit and experience", Target: ScreenAbout},
	{Number: "02", Title: "Projects", Description: "Selected work and case studies", Target: ScreenProjects},
	{Number: "03", Title: "Message Board", Description: "Leave a note for future visitors", Target: ScreenBoard},
	{Number: "04", Title: "Contact", Description: "Ways to get in touch", Target: ScreenContact},
	{Number: "05", Title: "Gallery", Description: "Artwork rendered in the terminal", Target: ScreenGallery},
	{Number: "06", Title: "Help", Description: "Keys and navigation", Target: ScreenHelp},
	{Number: "07", Title: "Exit", Description: "Close this SSH session", Target: ScreenGoodbye},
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
	Profile     profile.Profile
	Board       *board.Store
}

// Model is the Bubble Tea model. Every SSH connection gets its own value; the
// message board store is the only state shared between sessions.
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

	// Scroll offsets for long-form screens.
	aboutOffset   int
	detailOffset  int
	contactOffset int

	// Projects
	projectIndex int

	// Message board. boardToken invalidates refresh ticks after leaving.
	boardMessages []board.Message
	boardOffset   int
	boardNotice   string
	boardToken    int

	// Compose form
	composeField  int
	composeAuthor string
	composeBody   string
	composeErr    string
	lastPost      time.Time
}

// NewModel constructs the initial model for a connection.
func NewModel(session Session, renderer *images.Engine, opts Options) Model {
	if opts.AppName == "" {
		opts.AppName = "PORTFOLIO"
	}
	if opts.SampleImage == "" {
		opts.SampleImage = "images/sample.png"
	}
	if opts.Profile.Name == "" {
		opts.Profile = profile.Default()
	}
	if opts.Board == nil {
		opts.Board = board.NewMemory()
	}

	reduced := !opts.Motion || animations.ReducedMotionFromEnv(session.Env)
	m := Model{
		width:    session.Width,
		height:   session.Height,
		screen:   ScreenWelcome,
		back:     ScreenWelcome,
		session:  session,
		opts:     opts,
		styles:   NewStyles(),
		renderer: renderer,
		motion:   !reduced,
		welcome: animations.Welcome(
			cleanLine(opts.Profile.Name, 34),
			cleanLine(opts.Profile.Role, 34),
			animations.Settings{
				ReducedMotion: reduced,
				Profile:       animations.ProfileFromEnv(session.Env),
			},
		),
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
	return animations.Title(cleanLine(m.profile().Name, 42), m.animSettings())
}

func (m Model) loadingAnimation() animations.Model {
	return animations.Loading("PREPARING GALLERY", m.animSettings())
}

func (m Model) profile() profile.Profile {
	return m.opts.Profile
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

type boardTickMsg struct {
	token int
}

func quitAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return quitAfterMsg{} })
}

// boardTick schedules a background refresh while the visitor is reading or
// writing on the message board. Leaving the board invalidates the token.
func boardTick(token int) tea.Cmd {
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg {
		return boardTickMsg{token: token}
	})
}
