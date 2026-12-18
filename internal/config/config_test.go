package config

import (
	"strings"
	"testing"
	"time"
)

// clearEnv blanks every variable Load reads so the host environment cannot
// influence a test.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"SSH_ADDR", "SSH_HOST", "SSH_PORT", "PORT", "SSH_HOST_KEY_PATH",
		"APP_NAME", "PROFILE_PATH", "BOARD_PATH", "MOTION", "IMAGE_PROTOCOL",
		"SSH_IDLE_TIMEOUT", "SSH_MAX_TIMEOUT",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != "0.0.0.0:2222" {
		t.Errorf("Addr = %q, want 0.0.0.0:2222", cfg.Addr)
	}
	if cfg.HostKeyPath != ".ssh/id_ed25519" {
		t.Errorf("HostKeyPath = %q", cfg.HostKeyPath)
	}
	if cfg.AppName == "" {
		t.Error("AppName is empty")
	}
	if !cfg.Motion {
		t.Error("Motion should default to true")
	}
	if cfg.ImageProtocol != "auto" {
		t.Errorf("ImageProtocol = %q", cfg.ImageProtocol)
	}
	if cfg.ProfilePath != "profile.json" {
		t.Errorf("ProfilePath = %q, want profile.json", cfg.ProfilePath)
	}
	if cfg.BoardPath != ".data/messages.json" {
		t.Errorf("BoardPath = %q, want .data/messages.json", cfg.BoardPath)
	}
}

func TestLoadProfileAndBoardPaths(t *testing.T) {
	clearEnv(t)
	t.Setenv("PROFILE_PATH", "/etc/portfolio/profile.json")
	t.Setenv("BOARD_PATH", "/data/messages.json")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ProfilePath != "/etc/portfolio/profile.json" {
		t.Errorf("ProfilePath = %q", cfg.ProfilePath)
	}
	if cfg.BoardPath != "/data/messages.json" {
		t.Errorf("BoardPath = %q", cfg.BoardPath)
	}
}

func TestLoadPlatformPortAndHost(t *testing.T) {
	clearEnv(t)
	t.Setenv("SSH_HOST", "127.0.0.1")
	t.Setenv("SSH_PORT", "2200")
	t.Setenv("PORT", "8080")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != "127.0.0.1:8080" {
		t.Errorf("Addr = %q, want platform PORT to win", cfg.Addr)
	}
}

func TestSSHAddrWins(t *testing.T) {
	clearEnv(t)
	t.Setenv("SSH_ADDR", "127.0.0.1:2299")
	t.Setenv("PORT", "8080")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != "127.0.0.1:2299" {
		t.Errorf("Addr = %q", cfg.Addr)
	}
}

func TestLoadOptions(t *testing.T) {
	clearEnv(t)
	t.Setenv("MOTION", "off")
	t.Setenv("IMAGE_PROTOCOL", "SIXEL")
	t.Setenv("SSH_IDLE_TIMEOUT", "45m")
	t.Setenv("SSH_MAX_TIMEOUT", "8h")
	t.Setenv("APP_NAME", "TEST ROOM")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Motion {
		t.Error("Motion should be off")
	}
	if cfg.ImageProtocol != "sixel" {
		t.Errorf("ImageProtocol = %q", cfg.ImageProtocol)
	}
	if cfg.IdleTimeout != 45*time.Minute {
		t.Errorf("IdleTimeout = %v", cfg.IdleTimeout)
	}
	if cfg.MaxTimeout != 8*time.Hour {
		t.Errorf("MaxTimeout = %v", cfg.MaxTimeout)
	}
	if cfg.AppName != "TEST ROOM" {
		t.Errorf("AppName = %q", cfg.AppName)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	tests := []struct {
		name string
		key  string
		val  string
		want string
	}{
		{"motion", "MOTION", "sometimes", "MOTION"},
		{"protocol", "IMAGE_PROTOCOL", "telepathy", "IMAGE_PROTOCOL"},
		{"idle", "SSH_IDLE_TIMEOUT", "later", "SSH_IDLE_TIMEOUT"},
		{"addr", "SSH_ADDR", "not-an-address", "address"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tc.key, tc.val)
			_, err := Load()
			if err == nil {
				t.Fatalf("expected an error for %s=%q", tc.key, tc.val)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}
