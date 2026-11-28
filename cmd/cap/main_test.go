package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fs")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("write fake fs: %v", err)
	}
	return path
}

// fakeHerdr answers one empty pane list, so a tick test never reads the user's
// real harness.
func fakeHerdr(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "herdr")
	if err := os.WriteFile(path, []byte("#!/bin/sh\ncat <<'JSON'\n{\"result\":{\"panes\":[]}}\nJSON\n"), 0o755); err != nil {
		t.Fatalf("write fake herdr: %v", err)
	}
	return path
}

func TestTickCommandReportsBoardChanges(t *testing.T) {
	t.Setenv("MEMSTORE_DB", filepath.Join(t.TempDir(), "memory.db"))
	t.Setenv("CAP_TRACE", filepath.Join(t.TempDir(), "trace.log"))
	t.Setenv("CAP_HERDR_BIN", fakeHerdr(t))
	t.Setenv("CAP_FS_BIN", writeScript(t, `cat <<'JSON'
{"ok":true,"data":{"projects":[{"project":"p","tasks":[{"task":"t-1","kind":"dev","state":"open","goal":"g","checks":["c"]}]}]}}
JSON`))

	var out, errOut bytes.Buffer
	if code := run([]string{"tick"}, &out, &errOut); code != 0 {
		t.Fatalf("tick exit = %d, stderr %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "changes:") || !strings.Contains(out.String(), "t-1") {
		t.Fatalf("tick report = %q, want the new task named", out.String())
	}
}

func TestTickCommandFailsClosedOnAnUnreadableBoard(t *testing.T) {
	t.Setenv("MEMSTORE_DB", filepath.Join(t.TempDir(), "memory.db"))
	t.Setenv("CAP_TRACE", filepath.Join(t.TempDir(), "trace.log"))
	t.Setenv("CAP_FS_BIN", writeScript(t, `echo "store unavailable" >&2; exit 1`))

	var out, errOut bytes.Buffer
	if code := run([]string{"tick"}, &out, &errOut); code != 1 {
		t.Fatalf("tick exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "cap:") {
		t.Fatalf("stderr = %q, want the cause named", errOut.String())
	}
	if out.String() != "" {
		t.Fatalf("failed tick wrote a report: %q", out.String())
	}
}

func TestUsageRefusesAnUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"dispatch"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown command exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "usage: cap") {
		t.Fatalf("stderr = %q, want usage", errOut.String())
	}
}

func TestRememberAndRecallThroughTheCLI(t *testing.T) {
	t.Setenv("MEMSTORE_DB", filepath.Join(t.TempDir(), "memory.db"))
	var stdout, stderr bytes.Buffer

	code := run([]string{"remember", "--json", "--project", "cap", "--kind", "cap.decision",
		"Cursor moved to its own scope so one tick reads few rows. aliases: cursor bucket"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("remember = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"scope":"cap:cap"`) {
		t.Fatalf("remember output = %q; want the row's scope", stdout.String())
	}

	stdout.Reset()
	code = run([]string{"recall", "--json", "--project", "cap", "bucket"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("recall = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"kind":"cap.decision"`) {
		t.Fatalf("recall output = %q; want the row found through its alias", stdout.String())
	}

	stdout.Reset()
	code = run([]string{"recall", "--project", "cap", "nothingmatchesthis"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "no memory") {
		t.Fatalf("empty recall = %d %q; want a plain no-memory answer", code, stdout.String())
	}

	stdout.Reset()
	code = run([]string{"remember", "--project", "cap", "--kind", "cap.decision", "no alias here"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "no aliases") {
		t.Fatalf("aliasless remember = %d %q; want the refusal", code, stderr.String())
	}
}
