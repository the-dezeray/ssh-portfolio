package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestOpenMissingStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "messages.json")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := store.List(); len(got) != 0 {
		t.Fatalf("List = %d messages, want 0", len(got))
	}
	if got := store.Count(); got != 0 {
		t.Fatalf("Count = %d, want 0", got)
	}
}

func TestPostPersistsAndListsNewestFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "messages.json")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return base }
	first, err := store.Post("  Ada  ", "  Hello   from\nAda  ")
	if err != nil {
		t.Fatalf("Post first: %v", err)
	}
	if first.Author != "Ada" || first.Body != "Hello from Ada" {
		t.Errorf("not sanitized: %+v", first)
	}
	if first.ID == "" {
		t.Error("message has no ID")
	}

	store.now = func() time.Time { return base.Add(time.Minute) }
	second, err := store.Post("Grace", "Second note")
	if err != nil {
		t.Fatalf("Post second: %v", err)
	}

	got := store.List()
	if len(got) != 2 {
		t.Fatalf("List = %d, want 2", len(got))
	}
	if got[0].ID != second.ID || got[1].ID != first.ID {
		t.Errorf("List order = %q, %q; want newest first", got[0].Body, got[1].Body)
	}

	// A fresh store reads the same file back.
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	again := reopened.List()
	if len(again) != 2 || again[0].Body != "Second note" || again[1].Body != "Hello from Ada" {
		t.Fatalf("reopened board = %+v", again)
	}
	if !again[0].CreatedAt.Equal(base.Add(time.Minute)) {
		t.Errorf("CreatedAt = %v", again[0].CreatedAt)
	}
	if strings.Contains(again[0].ID, "/") {
		t.Errorf("unexpected ID %q", again[0].ID)
	}

	// The file itself is valid JSON in the documented envelope.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	var file fileFormat
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("file is not valid JSON: %v", err)
	}
	if file.Version != fileVersion || len(file.Messages) != 2 {
		t.Errorf("file = %+v", file)
	}
}

func TestPostValidation(t *testing.T) {
	store := NewMemory()

	tests := []struct {
		name   string
		author string
		body   string
		want   error
	}{
		{"empty author", "   ", "hello", ErrAuthorRequired},
		{"long author", strings.Repeat("a", MaxAuthorRunes+1), "hello", ErrAuthorTooLong},
		{"empty body", "Ada", " \n\t ", ErrBodyRequired},
		{"long body", "Ada", strings.Repeat("x", MaxBodyRunes+1), ErrBodyTooLong},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := store.Post(tc.author, tc.body)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Post error = %v, want %v", err, tc.want)
			}
		})
	}
	if store.Count() != 0 {
		t.Errorf("invalid posts were stored: %d", store.Count())
	}

	// Exactly at the limits is accepted.
	author := strings.Repeat("é", MaxAuthorRunes)
	body := strings.Repeat("é", MaxBodyRunes)
	msg, err := store.Post(author, body)
	if err != nil {
		t.Fatalf("Post at limits: %v", err)
	}
	if utf8.RuneCountInString(msg.Author) != MaxAuthorRunes || utf8.RuneCountInString(msg.Body) != MaxBodyRunes {
		t.Errorf("limits changed: author=%d body=%d", utf8.RuneCountInString(msg.Author), utf8.RuneCountInString(msg.Body))
	}
}

func TestPostStripsControlCharacters(t *testing.T) {
	store := NewMemory()
	msg, err := store.Post("A\x1b[31mda\x07", "hi\x1b[2Jthere\x00 \u200b friend")
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if strings.ContainsAny(msg.Author, "\x1b\x07") {
		t.Errorf("author kept ESC/BEL: %q", msg.Author)
	}
	if strings.ContainsAny(msg.Body, "\x1b\x00") {
		t.Errorf("body kept control characters: %q", msg.Body)
	}
	if msg.Author != "A[31mda" {
		t.Errorf("author = %q", msg.Author)
	}
}

func TestMaxMessagesKeepsNewest(t *testing.T) {
	store := NewMemory()
	store.max = 3
	for i := 0; i < 5; i++ {
		if _, err := store.Post("Ada", "note "+string(rune('0'+i))); err != nil {
			t.Fatalf("Post %d: %v", i, err)
		}
	}
	got := store.List()
	if len(got) != 3 {
		t.Fatalf("List = %d, want 3", len(got))
	}
	for i, want := range []string{"note 4", "note 3", "note 2"} {
		if got[i].Body != want {
			t.Errorf("got[%d] = %q, want %q", i, got[i].Body, want)
		}
	}
}

func TestCorruptFileReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("expected an error for a corrupt board file")
	}
}

func TestEmptyFileStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if store.Count() != 0 {
		t.Errorf("Count = %d, want 0", store.Count())
	}
}

func TestConcurrentPostsAreSerialized(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.max = 1000

	const writers = 24
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := store.Post("guest", "message from writer"); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Post: %v", err)
	}

	if got := store.Count(); got != writers {
		t.Fatalf("Count = %d, want %d", got, writers)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := reopened.Count(); got != writers {
		t.Fatalf("persisted Count = %d, want %d", got, writers)
	}
	seen := map[string]bool{}
	for _, msg := range reopened.List() {
		if seen[msg.ID] {
			t.Errorf("duplicate ID %q", msg.ID)
		}
		seen[msg.ID] = true
	}
}

func TestPrefillAuthor(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"guest", "guest"},
		{"  ", "guest"},
		{"a-very-long-username-that-exceeds-the-limit", "a-very-long-username-tha"},
		{"de\x1bz", "dez"},
	}
	for _, tc := range tests {
		if got := PrefillAuthor(tc.in); got != tc.want {
			t.Errorf("PrefillAuthor(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
