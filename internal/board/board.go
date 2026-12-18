// Package board implements the shared, file-backed message board.
//
// Every SSH session shares one Store. Reads and writes are serialised with a
// mutex and persisted to a single JSON file using an atomic replace, so a
// crash mid-write can never leave a half-written file behind.
package board

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxAuthorRunes is the longest accepted display name.
	MaxAuthorRunes = 24
	// MaxBodyRunes is the longest accepted message.
	MaxBodyRunes = 280
	// DefaultMaxMessages bounds the size of the board file. The newest
	// messages are kept when the limit is reached.
	DefaultMaxMessages = 200
	// fileVersion is written into the store so the format can evolve safely.
	fileVersion = 1
)

// Validation errors are safe to show directly in the UI.
var (
	ErrAuthorRequired = errors.New("please enter your name")
	ErrAuthorTooLong  = fmt.Errorf("name must be %d characters or fewer", MaxAuthorRunes)
	ErrBodyRequired   = errors.New("please write a short message")
	ErrBodyTooLong    = fmt.Errorf("message must be %d characters or fewer", MaxBodyRunes)
)

// Message is one note on the board.
type Message struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type fileFormat struct {
	Version  int       `json:"version"`
	Messages []Message `json:"messages"`
}

// Store is a concurrency-safe, optionally persistent message board.
// Messages are kept newest first.
type Store struct {
	mu       sync.RWMutex
	path     string
	max      int
	messages []Message

	// now and newID are injectable for tests.
	now   func() time.Time
	newID func() string
}

// Open loads a Store from path. A missing or empty file starts an empty board.
// The parent directory is created on the first write.
func Open(path string) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("message board path is empty")
	}

	s := &Store{
		path:  path,
		max:   DefaultMaxMessages,
		now:   time.Now,
		newID: randomID,
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read message board %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return s, nil
	}

	var file fileFormat
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse message board %s: %w", path, err)
	}

	loaded := make([]Message, 0, len(file.Messages))
	for _, m := range file.Messages {
		clean, err := normalizeLoaded(m)
		if err != nil {
			continue // drop corrupt or hand-edited invalid entries
		}
		loaded = append(loaded, clean)
	}
	if len(loaded) > s.max {
		loaded = loaded[:s.max]
	}
	s.messages = loaded
	return s, nil
}

// NewMemory returns a Store that never touches disk. Useful for tests and for
// keeping the UI usable when no board path is configured.
func NewMemory() *Store {
	return &Store{
		max:   DefaultMaxMessages,
		now:   time.Now,
		newID: randomID,
	}
}

// List returns a copy of every message, newest first.
func (s *Store) List() []Message {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Message, len(s.messages))
	copy(out, s.messages)
	return out
}

// Count returns the number of stored messages.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.messages)
}

// Post validates and stores a new message. The message is written to disk
// before the in-memory state changes, so a failed write never claims success.
func (s *Store) Post(author, body string) (Message, error) {
	author, err := ValidateAuthor(author)
	if err != nil {
		return Message{}, err
	}
	cleanBody, err := ValidateBody(body)
	if err != nil {
		return Message{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now().UTC()
	msg := Message{
		ID:        s.newID(),
		Author:    author,
		Body:      cleanBody,
		CreatedAt: now,
	}

	next := make([]Message, 0, len(s.messages)+1)
	next = append(next, msg)
	next = append(next, s.messages...)
	if len(next) > s.max {
		next = next[:s.max]
	}

	if s.path != "" {
		if err := s.writeLocked(next); err != nil {
			return Message{}, err
		}
	}
	s.messages = next
	return msg, nil
}

// Sanitize removes control characters and collapses whitespace. It is safe to
// call on untrusted input from any terminal.
func Sanitize(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		case unicode.IsPrint(r):
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// ValidateAuthor returns the cleaned author name or a user-facing error.
func ValidateAuthor(raw string) (string, error) {
	clean := Sanitize(raw)
	if clean == "" {
		return "", ErrAuthorRequired
	}
	if utf8.RuneCountInString(clean) > MaxAuthorRunes {
		return "", ErrAuthorTooLong
	}
	return clean, nil
}

// ValidateBody returns the cleaned message body or a user-facing error.
func ValidateBody(raw string) (string, error) {
	clean := Sanitize(raw)
	if clean == "" {
		return "", ErrBodyRequired
	}
	if utf8.RuneCountInString(clean) > MaxBodyRunes {
		return "", ErrBodyTooLong
	}
	return clean, nil
}

// PrefillAuthor turns an SSH username into a sensible default display name
// that already fits the author limit.
func PrefillAuthor(user string) string {
	clean := Sanitize(user)
	if clean == "" {
		return "guest"
	}
	runes := []rune(clean)
	if len(runes) > MaxAuthorRunes {
		runes = runes[:MaxAuthorRunes]
	}
	return strings.TrimSpace(string(runes))
}

func normalizeLoaded(m Message) (Message, error) {
	author, err := ValidateAuthor(m.Author)
	if err != nil {
		return Message{}, err
	}
	body, err := ValidateBody(m.Body)
	if err != nil {
		return Message{}, err
	}
	m.Author = author
	m.Body = body
	if strings.TrimSpace(m.ID) == "" {
		m.ID = randomID()
	}
	return m, nil
}

// writeLocked persists messages. The caller must hold s.mu.
func (s *Store) writeLocked(messages []Message) error {
	data, err := json.MarshalIndent(fileFormat{
		Version:  fileVersion,
		Messages: messages,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode message board: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(s.path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create message board directory: %w", err)
		}
	}

	tmp, err := os.CreateTemp(dir, ".messages-*.tmp")
	if err != nil {
		return fmt.Errorf("create message board temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write message board: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync message board: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close message board: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace message board: %w", err)
	}
	cleanup = false
	return nil
}

func randomID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("m%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
