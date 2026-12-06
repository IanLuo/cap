package memory

import (
	"path/filepath"
	"testing"

	"github.com/IanLuo/memstore"
)

func TestPutStampsANoteFromCap(t *testing.T) {
	s := open(t)
	item, err := s.Put("cap", "deploy key", "the deploy key lives in 1Password")
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := s.db.Get(item.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Kind != KindSpokenNote || got.Origin != Origin || got.Scope != "cap" {
		t.Fatalf("row = kind %q origin %q scope %q", got.Kind, got.Origin, got.Scope)
	}
	if got.Text != "the deploy key lives in 1Password" || got.Title != "deploy key" {
		t.Fatalf("row text %q title %q", got.Text, got.Title)
	}
}

func TestSearchFindsAStemAndSkipsClosedAndMachineRows(t *testing.T) {
	s := open(t)
	if _, err := s.Put("cap", "deploy key", "the deploy key lives in 1Password"); err != nil {
		t.Fatalf("put: %v", err)
	}
	closed, err := s.db.Put(&memstore.Memory{
		Kind: "note", Scope: "cap", Title: "old", Text: "the deploy key lives in a drawer", Origin: "cap",
	})
	if err != nil {
		t.Fatalf("put closed: %v", err)
	}
	if err := s.db.CloseMemory(closed, nil); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := s.db.Put(&memstore.Memory{
		Kind: "cap.act", Scope: "cap:cap", Title: "launch", Text: "deploy key launched from the board", Origin: "cap",
	}); err != nil {
		t.Fatalf("put act: %v", err)
	}
	if _, err := s.db.Put(&memstore.Memory{
		Kind: "decision", Scope: "work", Title: "editor", Text: "Ian uses helix for the deploy notes", Origin: "native",
	}); err != nil {
		t.Fatalf("put decision: %v", err)
	}
	if _, err := s.db.Put(&memstore.Memory{
		Kind: "knowledge", Scope: "cap:cap", Title: "dispatch",
		Text: "cap.dispatch: fs dispatch --project {project} --task {task}", Origin: "native",
	}); err != nil {
		t.Fatalf("put knowledge: %v", err)
	}

	hits, err := s.Search("deploy key live", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("hits = %d, want the note and the decision: %+v", len(hits), hits)
	}
	for _, h := range hits {
		if h.Kind == "cap.act" || h.Kind == "knowledge" || h.Closed || h.Text == "the deploy key lives in a drawer" {
			t.Fatalf("search returned a row it should leave out: %+v", h)
		}
	}
}

func TestSearchEmptyQueryMatchesNothing(t *testing.T) {
	s := open(t)
	if _, err := s.Put("cap", "t", "a fact about keys"); err != nil {
		t.Fatalf("put: %v", err)
	}
	hits, err := s.Search("   ", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("hits = %+v, want none", hits)
	}
}

func TestPutRefusesEmpty(t *testing.T) {
	s := open(t)
	if _, err := s.Put("cap", "t", "  "); err == nil {
		t.Fatal("put accepted empty text")
	}
	if _, err := s.Put("cap", "  ", "a fact"); err == nil {
		t.Fatal("put accepted an empty title")
	}
}

func TestDefaultPathUsesEnv(t *testing.T) {
	want := filepath.Join(t.TempDir(), "memory.db")
	t.Setenv("MEMSTORE_DB", want)
	p, err := DefaultPath()
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if p != want {
		t.Fatalf("path = %q, want %q", p, want)
	}
}

func TestRecentIsNewestInScope(t *testing.T) {
	s := open(t)
	if _, err := s.Put("cap", "first", "the first fact about gates"); err != nil {
		t.Fatal(err)
	}
	second, err := s.Put("cap", "second", "the second fact about gates")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put("other", "elsewhere", "the first fact belongs elsewhere"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Recent("cap", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("recent = %+v, want only the newest cap row", got)
	}
}

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
