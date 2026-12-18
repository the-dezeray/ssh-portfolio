package sshserver

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"

	"terminalapp/internal/config"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func waitFor(t *testing.T, out *syncBuffer, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q in output:\n%s", want, out.String())
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		Addr:          "127.0.0.1:0",
		HostKeyPath:   filepath.Join(t.TempDir(), ".ssh", "id_ed25519"),
		AppName:       "TEST TERMINAL",
		Motion:        false,
		ImageProtocol: "halfblocks",
	}
}

func startServer(t *testing.T, cfg config.Config) (net.Listener, func()) {
	t.Helper()
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("server did not stop")
		}
	}
	return ln, cleanup
}

func dial(t *testing.T, addr string) *gossh.Client {
	t.Helper()
	client, err := gossh.Dial("tcp", addr, &gossh.ClientConfig{
		User:            "guest",
		Auth:            []gossh.AuthMethod{gossh.Password("guest")},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return client
}

func openShell(t *testing.T, client *gossh.Client) (*gossh.Session, io.WriteCloser, *syncBuffer) {
	t.Helper()
	sess, err := client.NewSession()
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	if err := sess.RequestPty("xterm-256color", 32, 100, gossh.TerminalModes{}); err != nil {
		t.Fatalf("request pty: %v", err)
	}

	in, err := sess.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}

	out := &syncBuffer{}
	sess.Stdout = out
	sess.Stderr = out
	if err := sess.Shell(); err != nil {
		t.Fatalf("shell: %v", err)
	}
	return sess, in, out
}

func TestServerWelcomeAndQuit(t *testing.T) {
	cfg := testConfig(t)
	ln, stop := startServer(t, cfg)
	defer stop()

	if _, err := os.Stat(cfg.HostKeyPath); err != nil {
		t.Fatalf("host key was not generated: %v", err)
	}

	client := dial(t, ln.Addr().String())
	defer client.Close()

	sess, in, out := openShell(t, client)
	defer sess.Close()

	waitFor(t, out, "served entirely over SSH", 5*time.Second)

	if _, err := io.WriteString(in, "q"); err != nil {
		t.Fatalf("send quit: %v", err)
	}
	waitFor(t, out, "Your terminal is being restored", 5*time.Second)

	waited := make(chan error, 1)
	go func() { waited <- sess.Wait() }()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("session did not close after quitting")
	}
}

func TestTwoSessionsAreIsolated(t *testing.T) {
	cfg := testConfig(t)
	ln, stop := startServer(t, cfg)
	defer stop()

	firstClient := dial(t, ln.Addr().String())
	defer firstClient.Close()
	secondClient := dial(t, ln.Addr().String())
	defer secondClient.Close()

	first, firstIn, firstOut := openShell(t, firstClient)
	defer first.Close()
	second, secondIn, secondOut := openShell(t, secondClient)
	defer second.Close()

	waitFor(t, firstOut, "served entirely over SSH", 5*time.Second)
	waitFor(t, secondOut, "served entirely over SSH", 5*time.Second)

	// Advance only the first session to the menu. The second session must stay
	// on its welcome screen.
	if _, err := io.WriteString(firstIn, "\r"); err != nil {
		t.Fatalf("send enter: %v", err)
	}
	waitFor(t, firstOut, "Image Gallery", 5*time.Second)

	if strings.Contains(secondOut.String(), "Image Gallery") {
		t.Error("second session advanced when the first session was used")
	}

	io.WriteString(secondIn, "q") //nolint:errcheck
	waitFor(t, secondOut, "Your terminal is being restored", 5*time.Second)
}
