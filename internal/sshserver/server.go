// Package sshserver wires the Wish SSH transport to the Bubble Tea terminal.
// It deliberately exposes no shell: every session runs one interactive model.
package sshserver

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	wishtea "charm.land/wish/v2/bubbletea"

	"terminalapp/assets"
	"terminalapp/internal/board"
	"terminalapp/internal/config"
	"terminalapp/internal/images"
	"terminalapp/internal/profile"
	"terminalapp/internal/terminal"
)

// New builds a configured SSH server. The caller owns its lifecycle.
//
// The portfolio content is loaded once and shared read-only by every session.
// The message board store is opened once and shared safely behind a mutex, so
// notes written by one visitor appear for everyone else.
func New(cfg config.Config) (*ssh.Server, error) {
	if err := ensureHostKeyDir(cfg.HostKeyPath); err != nil {
		return nil, err
	}

	prof, err := profile.Load(cfg.ProfilePath)
	if err != nil {
		return nil, fmt.Errorf("load profile: %w", err)
	}
	store, err := board.Open(cfg.BoardPath)
	if err != nil {
		return nil, fmt.Errorf("open message board: %w", err)
	}

	options := []ssh.Option{
		wish.WithAddress(cfg.Addr),
		wish.WithHostKeyPath(cfg.HostKeyPath),
		wish.WithMiddleware(
			wishtea.Middleware(handler(cfg, prof, store)),
			activeterm.Middleware(),
		),
	}
	if cfg.IdleTimeout > 0 {
		options = append(options, wish.WithIdleTimeout(cfg.IdleTimeout))
	}
	if cfg.MaxTimeout > 0 {
		options = append(options, wish.WithMaxTimeout(cfg.MaxTimeout))
	}

	srv, err := wish.NewServer(options...)
	if err != nil {
		return nil, fmt.Errorf("create ssh server: %w", err)
	}
	return srv, nil
}

func ensureHostKeyDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create host key directory %s: %w", dir, err)
	}
	return nil
}

// handler returns a fresh model and renderer for every connection. UI state is
// never shared, which is what makes simultaneous clients independent; only
// the read-only profile and the mutex-guarded board store are common.
func handler(cfg config.Config, prof profile.Profile, store *board.Store) wishtea.Handler {
	return func(sess ssh.Session) (tea.Model, []tea.ProgramOption) {
		pty, _, _ := sess.Pty()

		// TERM arrives with the PTY request rather than the environment list,
		// so add it explicitly before both detection and Bubble Tea's own
		// colour-profile detection.
		envPairs := append([]string(nil), sess.Environ()...)
		if pty.Term != "" {
			envPairs = append(envPairs, "TERM="+pty.Term)
		}
		env := images.EnvFrom(envPairs)

		engine, err := images.New(assets.FS, env, cfg.ImageProtocol)
		if err != nil {
			// Keep the session usable: the gallery will report the missing
			// renderer instead of taking the connection down.
			slog.Error("image engine", "error", err)
			engine = nil
		}

		width, height := pty.Window.Width, pty.Window.Height
		if width <= 0 {
			width = 80
		}
		if height <= 0 {
			height = 24
		}

		session := terminal.Session{
			User:          sess.User(),
			RemoteAddr:    sess.RemoteAddr().String(),
			ClientVersion: sess.Context().ClientVersion(),
			Terminal:      pty.Term,
			Width:         width,
			Height:        height,
			Env:           map[string]string(env),
		}

		model := terminal.NewModel(session, engine, terminal.Options{
			AppName:     cfg.AppName,
			Motion:      cfg.Motion,
			SampleImage: assets.SampleImage,
			Profile:     prof,
			Board:       store,
		})

		opts := []tea.ProgramOption{
			tea.WithEnvironment(envPairs),
		}
		if pty.Window.Width > 0 && pty.Window.Height > 0 {
			opts = append(opts, tea.WithWindowSize(pty.Window.Width, pty.Window.Height))
		}

		return model, opts
	}
}
