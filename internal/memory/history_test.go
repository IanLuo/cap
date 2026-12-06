package memory

import (
	"strings"
	"testing"

	"github.com/IanLuo/memstore"
)

func TestRememberKeepsTheDocsShape(t *testing.T) {
	s := open(t)
	id, err := s.Remember("cap", KindDecision,
		"",
		"Cursor moved to its own scope so one tick reads few rows. aliases: cursor bucket, cap:cursor")
	if err != nil {
		t.Fatalf("remember: %v", err)
	}
	if id == 0 {
		t.Fatal("remember returned no id")
	}
	rows, err := s.Recent(Scope("cap"), 10)
	if err != nil {
		t.Fatalf("recent: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	r := rows[0]
	if r.Kind != KindDecision || r.Scope != "cap:cap" {
		t.Fatalf("row = %+v, want a cap.decision in cap:cap", r)
	}
	if r.Title != "Cursor moved to its own scope so one tick reads few rows" {
		t.Fatalf("title = %q; the first sentence is the default", r.Title)
	}
	if !strings.HasSuffix(r.Text, "cap:cursor") {
		t.Fatalf("text = %q; the aliases clause is stored as written", r.Text)
	}
}

func TestRememberRefusesRowsRecallCouldNotFind(t *testing.T) {
	s := open(t)
	cases := []struct{ name, project, kind, text string }{
		{"no project", "", KindNote, "a fact. aliases: thing"},
		{"colon in project", "cap:x", KindNote, "a fact. aliases: thing"},
		{"underscore kind", "cap", "cap_decision", "a choice. aliases: choice"},
		{"empty kind", "cap", "", "a choice. aliases: choice"},
		{"empty text", "cap", KindNote, "  "},
		{"no alias clause", "cap", KindNote, "a fact with no aliases"},
		{"empty alias list", "cap", KindNote, "a fact. aliases: , ,"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.Remember(c.project, c.kind, "", c.text); err == nil {
				t.Fatal("remember accepted a row the doc refuses")
			}
		})
	}
}

func TestRecallFindsAParaphraseByAliasAndStaysInProject(t *testing.T) {
	s := open(t)
	if _, err := s.Remember("cap", KindDecision, "cursor scope",
		"Cursor moved to its own scope so one tick reads few rows. aliases: cursor bucket, cap:cursor"); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if _, err := s.Remember("other", KindDecision, "unrelated",
		"A different project's choice about buckets. aliases: bucket"); err != nil {
		t.Fatalf("remember: %v", err)
	}

	rows, err := s.Recall("cap", "bucket", 5)
	if err != nil {
		t.Fatalf("recall: %v", err)
	}
	if len(rows) != 1 || rows[0].Scope != "cap:cap" {
		t.Fatalf("rows = %+v; want the one cap row, found through its alias", rows)
	}
	if rows, err := s.Recall("cap", "shard", 5); err != nil || len(rows) != 0 {
		t.Fatalf("rows = %+v, err = %v; a word nobody wrote returns nothing", rows, err)
	}
	if _, err := s.Recall("", "bucket", 5); err == nil {
		t.Fatal("recall accepted no project")
	}
	if _, err := s.Recall("cap", " ", 5); err == nil {
		t.Fatal("recall accepted no words")
	}
}

func TestRecallHidesMachineRecordsAndKeepsSupersededOnes(t *testing.T) {
	s := open(t)
	old, err := s.Remember("cap", KindDecision, "first",
		"Reap the pane when the round is over. aliases: reap pane")
	if err != nil {
		t.Fatalf("remember: %v", err)
	}
	if _, err := s.db.Put(&memstore.Memory{
		Kind: "cap.act", Scope: Scope("cap"), Title: "launch",
		Text: `{"task":"t-1","command":"reap"}`, Origin: Origin,
	}); err != nil {
		t.Fatalf("put act: %v", err)
	}
	if _, err := s.db.Put(&memstore.Memory{
		Kind: "knowledge", Scope: Scope("cap"), Title: "dispatch",
		Text: "cap.dispatch: fs dispatch --project {project} --task {task} reap", Origin: "native",
	}); err != nil {
		t.Fatalf("put knowledge: %v", err)
	}
	newer, err := s.Remember("cap", KindDecision, "second",
		"cap reaps nothing now; the round is the only trigger. aliases: reap replacement")
	if err != nil {
		t.Fatalf("remember: %v", err)
	}
	if err := s.db.CloseMemory(old, &newer); err != nil {
		t.Fatalf("close: %v", err)
	}

	rows, err := s.Recall("cap", "reap", 5)
	if err != nil {
		t.Fatalf("recall: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v; want the pair, and no cap.act row", rows)
	}
	var sawClosed bool
	for _, r := range rows {
		if r.Kind == "cap.act" || r.Kind == "knowledge" {
			t.Fatalf("recall returned a machine record: %+v", r)
		}
		if r.ID == old {
			sawClosed = r.Closed
		}
	}
	if !sawClosed {
		t.Fatal("the superseded row came back without its closed mark")
	}
}
