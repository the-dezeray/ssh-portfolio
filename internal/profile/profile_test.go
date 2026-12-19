package profile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultIsValidAndComplete(t *testing.T) {
	p := Default()
	if err := p.Validate(); err != nil {
		t.Fatalf("Default.Validate: %v", err)
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Role) == "" {
		t.Error("default profile is missing name or role")
	}
	if len(p.Projects) < 3 {
		t.Errorf("default profile has %d projects, want at least 3", len(p.Projects))
	}
	if len(p.About) == 0 || len(p.Skills) == 0 || len(p.Experience) == 0 {
		t.Error("default profile is missing core sections")
	}
}

// TestRepositoryProfileMatchesDefault keeps profile.json in sync with the
// built-in fallback so the same content appears with or without the file.
func TestRepositoryProfileMatchesDefault(t *testing.T) {
	path := filepath.Join("..", "..", "profile.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read profile.json: %v", err)
	}
	var fromFile, fromDefault Profile
	if err := json.Unmarshal(data, &fromFile); err != nil {
		t.Fatalf("parse profile.json: %v", err)
	}
	fromDefault = Default()

	a, _ := json.MarshalIndent(fromFile, "", "  ")
	b, _ := json.MarshalIndent(fromDefault, "", "  ")
	if string(a) != string(b) {
		t.Error("profile.json differs from profile.Default(); update both together")
	}
}

func TestLoadMissingUsesDefault(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "does-not-exist.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Name != Default().Name {
		t.Errorf("Name = %q, want default", got.Name)
	}

	empty, err := Load("")
	if err != nil {
		t.Fatalf("Load empty path: %v", err)
	}
	if empty.Role != Default().Role {
		t.Errorf("Role = %q, want default", empty.Role)
	}
}

func TestLoadOverridesFieldsAndKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.json")
	data := `{"name":"Ada Lovelace","role":"Analytical Engine Architect","projects":[{"name":"Notes","tagline":"First program"}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Name != "Ada Lovelace" || got.Role != "Analytical Engine Architect" {
		t.Errorf("overrides not applied: %+v", got)
	}
	if len(got.Projects) != 1 || got.Projects[0].Name != "Notes" {
		t.Errorf("Projects = %+v", got.Projects)
	}
	if len(got.Skills) == 0 {
		t.Error("omitted fields should keep defaults")
	}
}

func TestLoadRejectsInvalidProfiles(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"bad json", "{nope", "parse profile"},
		{"missing name", `{"name":"","role":"Engineer"}`, "name is required"},
		{"missing role", `{"name":"Ada","role":""}`, "role is required"},
		{"long tagline", `{"tagline":"` + strings.Repeat("x", maxTaglineRunes+1) + `"}`, "tagline"},
		{"unnamed project", `{"projects":[{"tagline":"no name"}]}`, "project 1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "profile.json")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestSkillLevelsValidation(t *testing.T) {
	valid := Default()
	valid.Skills = []SkillGroup{{
		Title:  "Languages",
		Skills: []string{"Go", "Python"},
		Levels: map[string]int{"go": 90},
	}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid levels rejected: %v", err)
	}
	if level, ok := valid.Skills[0].Level("Go"); !ok || level != 90 {
		t.Errorf("Level(Go) = (%d, %v), want (90, true)", level, ok)
	}
	if _, ok := valid.Skills[0].Level("Rust"); ok {
		t.Error("Level(Rust) should be absent")
	}

	tests := []struct {
		name string
		lvl  int
		want string
	}{
		{"zero", 0, "between 1 and 100"},
		{"too high", 101, "between 1 and 100"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Default()
			p.Skills = []SkillGroup{{
				Title:  "Languages",
				Skills: []string{"Go"},
				Levels: map[string]int{"Go": tc.lvl},
			}}
			err := p.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate error = %v, want %q", err, tc.want)
			}
		})
	}

	unknown := Default()
	unknown.Skills = []SkillGroup{{
		Title:  "Languages",
		Skills: []string{"Go"},
		Levels: map[string]int{"Rust": 80},
	}}
	if err := unknown.Validate(); err == nil || !strings.Contains(err.Error(), "unknown skill") {
		t.Fatalf("unknown skill error = %v", err)
	}
}

func TestCleanStripsControlCharacters(t *testing.T) {
	got := Clean("hello\x1b[31m\nworld")
	if strings.ContainsAny(got, "\x1b") || strings.Contains(got, "\n") {
		t.Errorf("Clean kept control characters: %q", got)
	}
}
