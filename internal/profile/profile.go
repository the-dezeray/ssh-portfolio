// Package profile holds the portfolio content shown over SSH. The zero-config
// experience uses Default; deployments can point PROFILE_PATH at a JSON file
// with the same shape as profile.json in the repository root.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits keep the UI within its layout budget even when a profile is edited.
const (
	maxNameRunes        = 48
	maxRoleRunes        = 72
	maxTaglineRunes     = 180
	maxLocationRunes    = 60
	maxAvailabilityRune = 48
	maxProjectCount     = 12
	maxSkillGroupCount  = 8
	maxExperienceCount  = 12
	maxSocialCount      = 8
)

// Link is a contact or social row.
type Link struct {
	Label  string `json:"label"`
	Handle string `json:"handle"`
	URL    string `json:"url"`
}

// SkillGroup is one titled row of skills on the About screen. Levels is
// optional; when present it maps a skill name to a 1-100 proficiency that the
// About screen renders as a coloured bar.
type SkillGroup struct {
	Title  string         `json:"title"`
	Skills []string       `json:"skills"`
	Levels map[string]int `json:"levels,omitempty"`
}

// Level returns the configured proficiency for skill, matched
// case-insensitively. The second result is false when no level is set.
func (g SkillGroup) Level(skill string) (int, bool) {
	key := strings.ToLower(strings.TrimSpace(skill))
	for name, level := range g.Levels {
		if strings.ToLower(strings.TrimSpace(name)) == key {
			return level, true
		}
	}
	return 0, false
}

// Experience is one entry in the work history.
type Experience struct {
	Role       string   `json:"role"`
	Company    string   `json:"company"`
	Period     string   `json:"period"`
	Summary    string   `json:"summary"`
	Highlights []string `json:"highlights"`
}

// Project is one entry on the Projects screen and its case-study view.
type Project struct {
	Name        string   `json:"name"`
	Year        string   `json:"year"`
	Tagline     string   `json:"tagline"`
	Description string   `json:"description"`
	Stack       []string `json:"stack"`
	Highlights  []string `json:"highlights"`
	Link        string   `json:"link"`
}

// Profile is the complete set of content rendered by the portfolio.
type Profile struct {
	Name         string       `json:"name"`
	Role         string       `json:"role"`
	Tagline      string       `json:"tagline"`
	Location     string       `json:"location"`
	Availability string       `json:"availability"`
	Email        string       `json:"email"`
	ContactNote  string       `json:"contact_note"`
	About        []string     `json:"about"`
	Socials      []Link       `json:"socials"`
	Skills       []SkillGroup `json:"skills"`
	Experience   []Experience `json:"experience"`
	Projects     []Project    `json:"projects"`
}

// Default returns the built-in sample portfolio. It mirrors profile.json so
// the server still works when no profile file is present.
func Default() Profile {
	return Profile{
		Name:         "Desiree Chingwaru",
		Role:         "Software Engineer",
		Tagline:      "I build dependable systems and thoughtful interfaces — from backend services to tools people genuinely enjoy using.",
		Location:     "Botswana · Remote-friendly",
		Availability: "Open to new opportunities",
		Email:        "chingwaru.desiree@gmail.com",
		ContactNote:  "I'm always happy to talk about backend engineering, developer tools, speech technology or new opportunities. Email is the quickest way to reach me.",
		About: []string{
			"I'm a software engineer who enjoys turning ambiguous problems into simple, reliable systems. My work sits at the intersection of backend engineering, developer tooling and product design.",
			"I care about clean architecture, measurable performance and interfaces that respect people's time. Lately I've been building with Go, TypeScript and Python — and shipping small tools that make everyday work faster.",
		},
		Socials: []Link{
			{Label: "GitHub", Handle: "@the-dezeray", URL: "https://github.com/the-dezeray"},
			{Label: "Email", Handle: "chingwaru.desiree@gmail.com", URL: "mailto:chingwaru.desiree@gmail.com"},
		},
		Skills: []SkillGroup{
			{Title: "Languages", Skills: []string{"Go", "TypeScript", "Python", "SQL"}, Levels: map[string]int{"Go": 88, "TypeScript": 84, "Python": 82, "SQL": 78}},
			{Title: "Backend", Skills: []string{"REST", "PostgreSQL", "Redis", "Docker"}, Levels: map[string]int{"REST": 86, "PostgreSQL": 80, "Redis": 74, "Docker": 82}},
			{Title: "Frontend", Skills: []string{"React", "Next.js", "Tailwind CSS"}, Levels: map[string]int{"React": 78, "Next.js": 76, "Tailwind CSS": 82}},
			{Title: "Practices", Skills: []string{"Testing", "CI/CD", "System design"}, Levels: map[string]int{"Testing": 84, "CI/CD": 80, "System design": 82}},
		},
		Experience: []Experience{
			{
				Role:    "Independent Software Engineer",
				Company: "Self-directed",
				Period:  "Present",
				Summary: "Designing and shipping full-stack tools across speech technology, publishing and developer tooling.",
				Highlights: []string{
					"Built AfriScribe, an offline speech transcription and translation app for African languages.",
					"Created HumanOnly, a human-participation evidence layer for online publishing.",
					"Built this SSH portfolio as a single Go binary with no shell access.",
				},
			},
			{
				Role:    "Open Source & Research",
				Company: "Community projects",
				Period:  "Ongoing",
				Summary: "Publishing reproducible research and practical open tools, from speech models to local-first search.",
				Highlights: []string{
					"Fine-tuned Whisper for Setswana with a measured, reproducible evaluation ladder.",
					"Exploring local-first search across files, documents and handwritten notes.",
				},
			},
		},
		Projects: []Project{
			{
				Name:        "SSH Portfolio",
				Year:        "2026",
				Tagline:     "A portfolio and shared message board that lives entirely in your terminal.",
				Description: "A single Go binary that turns an SSH connection into a fast, keyboard-driven portfolio. It renders a responsive Bubble Tea interface, supports native terminal artwork, and includes a shared, persisted message board for visitors. No shell, no filesystem exposure, no web server required.",
				Stack:       []string{"Go", "Wish v2", "Bubble Tea v2", "Lip Gloss v2", "SSH"},
				Highlights: []string{
					"Zero-install: visitors simply run ssh and step into the portfolio.",
					"Shared message board persisted as JSON with atomic writes.",
					"Responsive layout that adapts to terminal size and capabilities.",
				},
				Link: "https://github.com/the-dezeray/ssh-portfolio",
			},
			{
				Name:        "AfriScribe",
				Year:        "2026",
				Tagline:     "Offline speech transcription and translation for African languages.",
				Description: "A web application that transcribes and translates African-language speech entirely offline, making speech tooling usable without reliable connectivity or paid cloud APIs.",
				Stack:       []string{"Python", "JavaScript", "HTML", "CSS"},
				Highlights: []string{
					"Offline-first transcription and translation workflow.",
					"Designed for low-connectivity environments.",
				},
				Link: "https://github.com/the-dezeray/afriscribe",
			},
			{
				Name:        "Setswana Whisper",
				Year:        "2026",
				Tagline:     "Fine-tuning Whisper for Setswana with a reproducible evaluation ladder.",
				Description: "A reproducible research project that fine-tunes Whisper for Setswana (tsn): a measured model-size sweep, a documented data ladder and a technical report so results can be verified and extended.",
				Stack:       []string{"Python", "Whisper", "Machine Learning"},
				Highlights: []string{
					"Measured size sweep across model variants.",
					"Reproducible data and evaluation pipeline.",
				},
				Link: "https://github.com/the-dezeray/setswana-whisper",
			},
			{
				Name:        "HumanOnly",
				Year:        "2026",
				Tagline:     "A human-participation evidence layer for online publishing.",
				Description: "A prototype exploring how online publishing can prove meaningful human participation. Built for the BUILD 4 ALL prototype programme.",
				Stack:       []string{"TypeScript", "CSS", "JavaScript"},
				Highlights: []string{
					"Prototype evidence layer for human-authored content.",
					"Built rapidly for the BUILD 4 ALL programme.",
				},
				Link: "https://github.com/the-dezeray/humanonly",
			},
		},
	}
}

// Load reads a JSON profile from path. An empty or missing file yields the
// built-in Default. Fields omitted from the file keep their default values so
// a profile can override just a handful of keys.
func Load(path string) (Profile, error) {
	prof := Default()
	path = strings.TrimSpace(path)
	if path == "" {
		return prof, prof.Validate()
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return prof, prof.Validate()
	}
	if err != nil {
		return Profile{}, fmt.Errorf("read profile %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return prof, prof.Validate()
	}

	// Decode through a raw field map so only keys present in the file replace
	// defaults. Unmarshalling straight into Default would merge nested objects
	// into existing slice elements, silently inheriting unrelated fields.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return Profile{}, fmt.Errorf("parse profile %s: %w", path, err)
	}
	if fields == nil {
		return Profile{}, fmt.Errorf("profile %s: expected a JSON object", path)
	}

	apply := func(key string, dst any) error {
		raw, ok := fields[key]
		if !ok {
			return nil
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("field %q: %w", key, err)
		}
		return nil
	}

	for key, dst := range map[string]any{
		"name":         &prof.Name,
		"role":         &prof.Role,
		"tagline":      &prof.Tagline,
		"location":     &prof.Location,
		"availability": &prof.Availability,
		"email":        &prof.Email,
		"contact_note": &prof.ContactNote,
	} {
		if err := apply(key, dst); err != nil {
			return Profile{}, fmt.Errorf("profile %s: %w", path, err)
		}
	}
	// List fields start empty before decoding so replacement is exact; omitted
	// lists keep their default content.
	if _, ok := fields["about"]; ok {
		prof.About = nil
		if err := apply("about", &prof.About); err != nil {
			return Profile{}, fmt.Errorf("profile %s: %w", path, err)
		}
	}
	if _, ok := fields["socials"]; ok {
		prof.Socials = nil
		if err := apply("socials", &prof.Socials); err != nil {
			return Profile{}, fmt.Errorf("profile %s: %w", path, err)
		}
	}
	if _, ok := fields["skills"]; ok {
		prof.Skills = nil
		if err := apply("skills", &prof.Skills); err != nil {
			return Profile{}, fmt.Errorf("profile %s: %w", path, err)
		}
	}
	if _, ok := fields["experience"]; ok {
		prof.Experience = nil
		if err := apply("experience", &prof.Experience); err != nil {
			return Profile{}, fmt.Errorf("profile %s: %w", path, err)
		}
	}
	if _, ok := fields["projects"]; ok {
		prof.Projects = nil
		if err := apply("projects", &prof.Projects); err != nil {
			return Profile{}, fmt.Errorf("profile %s: %w", path, err)
		}
	}

	if err := prof.Validate(); err != nil {
		return Profile{}, fmt.Errorf("profile %s: %w", path, err)
	}
	return prof, nil
}

// Validate checks required fields and bounds so layout problems surface at
// startup instead of inside a terminal session.
func (p Profile) Validate() error {
	switch {
	case strings.TrimSpace(p.Name) == "":
		return errors.New("name is required")
	case utf8.RuneCountInString(p.Name) > maxNameRunes:
		return fmt.Errorf("name must be %d characters or fewer", maxNameRunes)
	case strings.TrimSpace(p.Role) == "":
		return errors.New("role is required")
	case utf8.RuneCountInString(p.Role) > maxRoleRunes:
		return fmt.Errorf("role must be %d characters or fewer", maxRoleRunes)
	case utf8.RuneCountInString(p.Tagline) > maxTaglineRunes:
		return fmt.Errorf("tagline must be %d characters or fewer", maxTaglineRunes)
	case utf8.RuneCountInString(p.Location) > maxLocationRunes:
		return fmt.Errorf("location must be %d characters or fewer", maxLocationRunes)
	case utf8.RuneCountInString(p.Availability) > maxAvailabilityRune:
		return fmt.Errorf("availability must be %d characters or fewer", maxAvailabilityRune)
	case len(p.Projects) > maxProjectCount:
		return fmt.Errorf("at most %d projects are supported", maxProjectCount)
	case len(p.Skills) > maxSkillGroupCount:
		return fmt.Errorf("at most %d skill groups are supported", maxSkillGroupCount)
	case len(p.Experience) > maxExperienceCount:
		return fmt.Errorf("at most %d experience entries are supported", maxExperienceCount)
	case len(p.Socials) > maxSocialCount:
		return fmt.Errorf("at most %d social links are supported", maxSocialCount)
	}
	for i, project := range p.Projects {
		if strings.TrimSpace(project.Name) == "" {
			return fmt.Errorf("project %d: name is required", i+1)
		}
	}
	for i, group := range p.Skills {
		if strings.TrimSpace(group.Title) == "" {
			return fmt.Errorf("skill group %d: title is required", i+1)
		}
		if len(group.Levels) > 32 {
			return fmt.Errorf("skill group %d: at most 32 skill levels are supported", i+1)
		}
		known := make(map[string]bool, len(group.Skills))
		for _, skill := range group.Skills {
			known[strings.ToLower(strings.TrimSpace(skill))] = true
		}
		for name, level := range group.Levels {
			key := strings.ToLower(strings.TrimSpace(name))
			if key == "" {
				return fmt.Errorf("skill group %d: skill level name is empty", i+1)
			}
			if !known[key] {
				return fmt.Errorf("skill group %d: level for unknown skill %q", i+1, name)
			}
			if level < 1 || level > 100 {
				return fmt.Errorf("skill group %d: level for %q must be between 1 and 100", i+1, name)
			}
		}
	}
	for i, exp := range p.Experience {
		if strings.TrimSpace(exp.Role) == "" {
			return fmt.Errorf("experience %d: role is required", i+1)
		}
	}
	return nil
}

// Clean removes control characters from profile strings before rendering.
// JSON files are editable by hand, so this keeps stray escapes out of the UI.
func Clean(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsPrint(r):
			return r
		default:
			return -1
		}
	}, value)
}
