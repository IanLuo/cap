package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRememberAndRecallThroughTheCLI(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")

	code, out, errOut := capRun(t, db, []string{"remember", "--json", "--project", "cap", "--kind", "cap.decision",
		"Cursor moved to its own scope so one tick reads few rows. aliases: cursor bucket"}, "", nil)
	if code != 0 {
		t.Fatalf("remember = %d: %s", code, errOut)
	}
	var saved rememberJSON
	if err := json.Unmarshal([]byte(out), &saved); err != nil {
		t.Fatalf("remember json: %v\n%s", err, out)
	}
	if saved.ID == 0 || saved.Kind != "cap.decision" || saved.Scope != "cap:cap" {
		t.Fatalf("remember payload = %+v", saved)
	}

	code, out, errOut = capRun(t, db, []string{"recall", "--json", "--project", "cap", "bucket"}, "", nil)
	if code != 0 {
		t.Fatalf("recall = %d: %s", code, errOut)
	}
	var found recallJSON
	if err := json.Unmarshal([]byte(out), &found); err != nil {
		t.Fatalf("recall json: %v\n%s", err, out)
	}
	if found.Project != "cap" || found.Scope != "cap:cap" || found.Query != "bucket" {
		t.Fatalf("recall payload = %+v", found)
	}
	if len(found.Rows) != 1 || found.Rows[0].Kind != "cap.decision" || found.Rows[0].ID != saved.ID {
		t.Fatalf("rows = %+v; want the row found through its alias", found.Rows)
	}

	code, out, errOut = capRun(t, db, []string{"recall", "--project", "cap", "nothingmatchesthis"}, "", nil)
	if code != 0 || !strings.Contains(out, "no memory") {
		t.Fatalf("empty recall = %d %q %q; want a plain no-memory answer", code, out, errOut)
	}

	code, _, errOut = capRun(t, db, []string{"remember", "--project", "cap", "--kind", "cap.decision", "no alias here"}, "", nil)
	if code != 1 || !strings.Contains(errOut, "no aliases") {
		t.Fatalf("aliasless remember = %d %q; want the refusal", code, errOut)
	}
}

func TestRememberRefusesIncompleteWorkingRows(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	cases := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no project", []string{"remember", "--kind", "cap.note", "a fact. aliases: thing"}, 2, "--project"},
		{"no kind", []string{"remember", "--project", "cap", "a fact. aliases: thing"}, 2, "--kind"},
		{"undeclared kind", []string{"remember", "--project", "cap", "--kind", "cap.bogus", "a fact. aliases: thing"}, 1, "not declared"},
		{"empty text", []string{"remember", "--project", "cap", "--kind", "cap.note"}, 2, "needs the words"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, errOut := capRun(t, db, c.args, "", nil)
			if code != c.code || !strings.Contains(errOut, c.want) {
				t.Fatalf("exit = %d stderr = %q; want %d and %q", code, errOut, c.code, c.want)
			}
		})
	}
}

func TestRememberWithoutFlagsStaysKeeper(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	code, out, errOut := capRun(t, db, []string{"remember", "the gate code is 4412"}, "", nil)
	if code != 0 {
		t.Fatalf("remember = %d: %s", code, errOut)
	}
	if !strings.Contains(out, "Remembered #") || !strings.Contains(out, "4412") {
		t.Fatalf("stdout = %q; want the keeper's own remember", out)
	}

	code, out, errOut = capRun(t, db, []string{"--json", "recent"}, "", nil)
	if code != 0 {
		t.Fatalf("recent = %d: %s", code, errOut)
	}
	var recent outcomeJSON
	if err := json.Unmarshal([]byte(out), &recent); err != nil {
		t.Fatalf("recent json: %v\n%s", err, out)
	}
	if len(recent.Memories) != 1 || recent.Memories[0].Kind != "note" || recent.Memories[0].Scope != "cap" {
		t.Fatalf("memories = %+v; want one keeper note in cap", recent.Memories)
	}
}
