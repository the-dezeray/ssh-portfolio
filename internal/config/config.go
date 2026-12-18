// Package config loads the small amount of runtime configuration needed by
// the SSH terminal prototype.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultPort is the port the SSH server listens on when nothing overrides it.
const DefaultPort = "2222"

// Config contains the server configuration. All values can be supplied through
// environment variables so the same binary works locally, in Docker, and on a
// platform such as Railway.
type Config struct {
	// Addr is the TCP address the SSH server listens on.
	Addr string
	// HostKeyPath is the private host key. It is generated when missing.
	HostKeyPath string
	// AppName is shown in the top bar and in the terminal window title.
	AppName string
	// ProfilePath points at the portfolio content JSON. A missing file falls
	// back to the built-in sample profile.
	ProfilePath string
	// BoardPath is the JSON file backing the shared message board.
	BoardPath string
	// Motion enables the Tarang entrance animations.
	Motion bool
	// ImageProtocol can be auto, kitty, sixel, iterm2, or halfblocks.
	ImageProtocol string
	// IdleTimeout and MaxTimeout are passed to the SSH server. Zero disables
	// the corresponding timeout.
	IdleTimeout time.Duration
	MaxTimeout  time.Duration
}

// Default returns the configuration used when no environment is present.
func Default() Config {
	return Config{
		Addr:          net.JoinHostPort("0.0.0.0", DefaultPort),
		HostKeyPath:   ".ssh/id_ed25519",
		AppName:       "PORTFOLIO",
		ProfilePath:   "profile.json",
		BoardPath:     ".data/messages.json",
		Motion:        true,
		ImageProtocol: "auto",
	}
}

// Load builds a Config from environment variables.
//
// Supported variables:
//
//	SSH_ADDR            full listen address, e.g. 0.0.0.0:2222
//	SSH_HOST            listen host when SSH_ADDR is not set
//	SSH_PORT            listen port when SSH_ADDR is not set
//	PORT                platform-provided port (Railway); wins over SSH_PORT
//	SSH_HOST_KEY_PATH   private host key path
//	APP_NAME            application title shown in the top bar
//	PROFILE_PATH        portfolio content JSON (missing file uses built-in sample)
//	BOARD_PATH          shared message board JSON file
//	MOTION              on/off (also accepts true/false, 1/0)
//	IMAGE_PROTOCOL      auto, kitty, sixel, iterm2, halfblocks
//	SSH_IDLE_TIMEOUT    Go duration, e.g. 30m
//	SSH_MAX_TIMEOUT     Go duration, e.g. 8h
func Load() (Config, error) {
	cfg := Default()

	if addr := strings.TrimSpace(os.Getenv("SSH_ADDR")); addr != "" {
		cfg.Addr = addr
	} else {
		host := envOr("SSH_HOST", "0.0.0.0")
		port := envOr("SSH_PORT", DefaultPort)
		if platformPort := strings.TrimSpace(os.Getenv("PORT")); platformPort != "" {
			port = platformPort
		}
		cfg.Addr = net.JoinHostPort(host, port)
	}

	if v := strings.TrimSpace(os.Getenv("SSH_HOST_KEY_PATH")); v != "" {
		cfg.HostKeyPath = v
	}
	if v := strings.TrimSpace(os.Getenv("APP_NAME")); v != "" {
		cfg.AppName = v
	}
	if v := strings.TrimSpace(os.Getenv("PROFILE_PATH")); v != "" {
		cfg.ProfilePath = v
	}
	if v := strings.TrimSpace(os.Getenv("BOARD_PATH")); v != "" {
		cfg.BoardPath = v
	}
	if v, ok := lookupEnv("MOTION"); ok {
		on, err := parseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("MOTION: %w", err)
		}
		cfg.Motion = on
	}
	if v := strings.TrimSpace(os.Getenv("IMAGE_PROTOCOL")); v != "" {
		cfg.ImageProtocol = strings.ToLower(v)
	}
	if v := strings.TrimSpace(os.Getenv("SSH_IDLE_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("SSH_IDLE_TIMEOUT: %w", err)
		}
		cfg.IdleTimeout = d
	}
	if v := strings.TrimSpace(os.Getenv("SSH_MAX_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("SSH_MAX_TIMEOUT: %w", err)
		}
		cfg.MaxTimeout = d
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks the values that would otherwise fail much later.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Addr) == "" {
		return fmt.Errorf("ssh address is empty")
	}
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return fmt.Errorf("invalid SSH address %q: %w", c.Addr, err)
	}
	if strings.TrimSpace(c.HostKeyPath) == "" {
		return fmt.Errorf("host key path is empty")
	}
	if strings.TrimSpace(c.BoardPath) == "" {
		return fmt.Errorf("message board path is empty")
	}
	switch c.ImageProtocol {
	case "", "auto", "kitty", "sixel", "iterm2", "halfblocks":
	default:
		return fmt.Errorf("invalid IMAGE_PROTOCOL %q (want auto, kitty, sixel, iterm2, or halfblocks)", c.ImageProtocol)
	}
	if c.IdleTimeout < 0 || c.MaxTimeout < 0 {
		return fmt.Errorf("SSH timeouts cannot be negative")
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func lookupEnv(key string) (string, bool) {
	v, ok := os.LookupEnv(key)
	return strings.TrimSpace(v), ok
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "on", "true", "yes", "1", "enabled":
		return true, nil
	case "off", "false", "no", "0", "disabled":
		return false, nil
	default:
		if n, err := strconv.Atoi(v); err == nil {
			return n != 0, nil
		}
		return false, fmt.Errorf("invalid boolean %q", v)
	}
}
