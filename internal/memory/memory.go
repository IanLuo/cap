// Package memory is the only package that talks to memstore. cap keeps no
// database of its own: a memory is one memstore row, and an answer is a search
// over that same file.
package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/IanLuo/memstore"
)

const (
	// KindNote is the kind of a memory a person told cap. Rows other tools
	// wrote, under other kinds, are still answers: cap reads the whole file.
	KindNote = "note"

	// Origin is the provenance stamped on rows cap writes.
	Origin = "cap"

	// DefaultScope is where a spoken memory lands when nobody names a scope.
	// A question is not limited to it.
	DefaultScope = "cap"
)

// Item is one memory as cap says it back. Closed rows are history and are not
// returned: a closed row was retired in the store, and saying it would answer
// with the fact that was replaced.
type Item struct {
	ID     int64
	Kind   string
	Scope  string
	Title  string
	Text   string
	Closed bool
}

// Store is the open memstore file.
type Store struct {
	db *memstore.Store
}

// Open opens the shared memory file: path if given, else $MEMSTORE_DB, else
// memstore's own home default. The parent directory is created by memstore.
func Open(path string) (*Store, error) {
	if path == "" {
		p, err := DefaultPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	db, err := memstore.Open(path)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// DefaultPath is memstore's rule: $MEMSTORE_DB, or ~/.memstore/memory.db.
func DefaultPath() (string, error) {
	if p := os.Getenv("MEMSTORE_DB"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no memstore path: MEMSTORE_DB is unset and the home directory is unknown: %w", err)
	}
	return filepath.Join(home, ".memstore", "memory.db"), nil
}

// Path is the file this store was opened on.
func (s *Store) Path() string { return s.db.Path() }

// Close closes the file.
func (s *Store) Close() error { return s.db.Close() }

// Put appends one note and returns it. Text and title are required. Content is
// immutable in the store: a correction is a new row, not an edit.
func (s *Store) Put(scope, title, text string) (Item, error) {
	text = strings.TrimSpace(text)
	title = strings.TrimSpace(title)
	if text == "" {
		return Item{}, fmt.Errorf("put: empty text")
	}
	if title == "" {
		return Item{}, fmt.Errorf("put: empty title")
	}
	id, err := s.db.Put(&memstore.Memory{
		Kind:   KindNote,
		Scope:  scope,
		Title:  title,
		Text:   text,
		Origin: Origin,
	})
	if err != nil {
		return Item{}, fmt.Errorf("put: %w", err)
	}
	return Item{ID: id, Kind: KindNote, Scope: scope, Title: title, Text: text}, nil
}

// Search returns up to k speakable memories matching query, best first. No
// match is an empty slice, not an error. An empty query matches nothing.
func (s *Store) Search(query string, k int) ([]Item, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	want := limit(k)
	// Fetch past the window so a filtered row does not eat a slot the caller
	// asked for. The store ranks the wider list; we keep the first want rows
	// that are still sayable.
	mems, err := s.db.Search(query, want*5)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	return take(mems, want), nil
}

// Recent returns up to k speakable memories in scope, newest first. An empty
// scope is the whole file, which is memstore's own reading of an empty scope.
func (s *Store) Recent(scope string, k int) ([]Item, error) {
	want := limit(k)
	mems, err := s.db.Recent(scope, want*5)
	if err != nil {
		return nil, fmt.Errorf("recent: %w", err)
	}
	return take(mems, want), nil
}

func limit(k int) int {
	if k < 1 {
		return 5
	}
	return k
}

func take(mems []memstore.Memory, n int) []Item {
	out := make([]Item, 0, n)
	for _, m := range mems {
		if !speakable(m) {
			continue
		}
		out = append(out, itemFrom(m))
		if len(out) == n {
			break
		}
	}
	return out
}

// speakable reports whether a row is something cap may say. Closed rows are
// retired. The dotted kinds are machine records from earlier cap: their text
// is JSON for a program, and saying it would answer a person with a log line.
// They stay in the file. cap does not write them and does not read them back.
func speakable(m memstore.Memory) bool {
	if m.Status == "closed" || strings.TrimSpace(m.Text) == "" {
		return false
	}
	switch m.Kind {
	case "cap.act", "cap.action", "cap.claim", "cap.cursor", "cap.round",
		// Board-era dispatch recipes. Saying them back would answer a person
		// with a launcher command from the shared file.
		"knowledge":
		return false
	default:
		return true
	}
}

func itemFrom(m memstore.Memory) Item {
	return Item{
		ID:     m.Id,
		Kind:   m.Kind,
		Scope:  m.Scope,
		Title:  m.Title,
		Text:   m.Text,
		Closed: m.Status == "closed",
	}
}
