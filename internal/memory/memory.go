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
	// KindSpokenNote is the kind of a memory a person told cap in a turn.
	// Rows other tools wrote, under other kinds, are still answers: cap reads
	// the whole file.
	KindSpokenNote = "note"

	// The working-history kinds, declared in .agents/specs/usage.md. Adding
	// one is a declaration in that doc, then a line here; a kind that falls
	// out of use is retired in the doc, never deleted, so its old rows still
	// read.
	KindSession  = "cap.session"
	KindNote     = "cap.note"
	KindDecision = "cap.decision"
	KindJudgment = "cap.judgment"
	KindRule     = "cap.rule"
	KindTodo     = "cap.todo"
	KindQuestion = "cap.question"

	// Origin is the provenance stamped on rows cap writes.
	Origin = "cap"

	// DefaultScope is where a spoken memory lands when nobody names a scope.
	// A question is not limited to it.
	DefaultScope = "cap"
)

// MemoryKinds is the registry of working-history kinds.
var MemoryKinds = []string{
	KindSession, KindNote, KindDecision, KindJudgment, KindRule, KindTodo, KindQuestion,
}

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
		Kind:   KindSpokenNote,
		Scope:  scope,
		Title:  title,
		Text:   text,
		Origin: Origin,
	})
	if err != nil {
		return Item{}, fmt.Errorf("put: %w", err)
	}
	return Item{ID: id, Kind: KindSpokenNote, Scope: scope, Title: title, Text: text}, nil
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
	return !machineKind(m.Kind)
}

// machineKind reports a row whose text is a program's record, not a person's
// fact. Recall hides these; a keeper answer never says one back.
func machineKind(kind string) bool {
	switch kind {
	case "cap.act", "cap.action", "cap.claim", "cap.cursor", "cap.round",
		// Board-era dispatch recipes. Saying them back would answer a person
		// with a launcher command from the shared file.
		"knowledge":
		return true
	default:
		return false
	}
}

// Scope is one project's working-history scope. A keeper note lands in the
// plain configured scope (default cap); a working-history row lives under
// cap:<project>.
func Scope(project string) string { return "cap:" + project }

// IsMemoryKind reports whether kind is in the working-history registry.
func IsMemoryKind(kind string) bool {
	for _, k := range MemoryKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// ValidateMemory returns the reason a working-history row is refused, or ""
// when it is fine. The rules are usage.md's: a declared kind, one project,
// text, and an aliases clause with at least one word — a row without one is
// the row recall misses.
func ValidateMemory(project, kind, text string) string {
	if strings.TrimSpace(project) == "" {
		return "no project"
	}
	if strings.ContainsAny(project, ": \t\n") {
		return fmt.Sprintf("project must be one word with no colon, got %q", project)
	}
	if !IsMemoryKind(kind) {
		return fmt.Sprintf("kind %q is not declared in .agents/specs/usage.md", kind)
	}
	if strings.TrimSpace(text) == "" {
		return "empty text"
	}
	if !hasAlias(text) {
		return "no aliases: the text ends with `aliases: a, b, c`"
	}
	return ""
}

// hasAlias reports whether the text carries an aliases clause with at least
// one word. Position does not matter to the index, which covers the whole
// text.
func hasAlias(text string) bool {
	i := strings.LastIndex(strings.ToLower(text), "aliases:")
	if i < 0 {
		return false
	}
	for _, part := range strings.Split(text[i+len("aliases:"):], ",") {
		if strings.Trim(part, " .\t\n") != "" {
			return true
		}
	}
	return false
}

// Remember writes one working-history row: usage.md's rules are enforced here
// so a row recall cannot find is refused at the write, not discovered later.
func (s *Store) Remember(project, kind, title, text string) (int64, error) {
	if why := ValidateMemory(project, kind, text); why != "" {
		return 0, fmt.Errorf("remember: %s", why)
	}
	text = strings.TrimSpace(text)
	if strings.TrimSpace(title) == "" {
		title = firstSentence(text)
	}
	id, err := s.db.Put(&memstore.Memory{
		Kind: kind, Scope: Scope(project), Title: title, Text: text, Origin: Origin,
	})
	if err != nil {
		return 0, fmt.Errorf("remember: %w", err)
	}
	return id, nil
}

// Recall reads a project's rows back by word. The search widens before it
// filters: a lexical query returns the store's best k overall, so asking for
// k*10 and keeping the project's rows avoids an empty answer on a busy store.
// A closed row comes back because its superseded mark is part of the answer;
// a machine record does not.
func (s *Store) Recall(project, query string, k int) ([]Item, error) {
	if strings.TrimSpace(project) == "" {
		return nil, fmt.Errorf("recall: no project")
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("recall: no words to search")
	}
	if k < 1 {
		k = 5
	}
	mems, err := s.db.Search(query, k*10)
	if err != nil {
		return nil, fmt.Errorf("recall: %w", err)
	}
	scope := Scope(project)
	out := make([]Item, 0, k)
	for _, m := range mems {
		if m.Scope != scope || machineKind(m.Kind) || strings.TrimSpace(m.Text) == "" {
			continue
		}
		out = append(out, itemFrom(m))
		if len(out) == k {
			break
		}
	}
	return out, nil
}

// firstSentence is the default title: the text's first sentence, twelve words
// at most. A missing title is accepted, not rejected.
func firstSentence(text string) string {
	if i := strings.Index(text, ". "); i > 0 {
		text = text[:i]
	}
	words := strings.Fields(text)
	if len(words) > 12 {
		words = words[:12]
	}
	return strings.Join(words, " ")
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
