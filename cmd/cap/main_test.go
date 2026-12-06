package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLITellThenAsk(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	code, out, errOut := capRun(t, db, []string{"the deploy key lives in 1Password"}, "", nil)
	if code != 0 {
		t.Fatalf("remember code %d stderr %s", code, errOut)
	}
	if !strings.Contains(out, "Remembered #") || !strings.Contains(out, "1Password") {
		t.Fatalf("stdout = %q", out)
	}
	code, out, errOut = capRun(t, db, []string{"where does the deploy key live?"}, "", nil)
	if code != 0 {
		t.Fatalf("ask code %d stderr %s", code, errOut)
	}
	if !strings.Contains(out, "the deploy key lives in 1Password") || !strings.Contains(out, "note #") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestCLIScriptedSession(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	in := "the deploy key lives in 1Password\nwhere does the deploy key live?\n"
	code, out, errOut := capRun(t, db, nil, in, nil)
	if code != 0 {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
	if !strings.Contains(out, "Remembered #") || !strings.Contains(out, "the deploy key lives in 1Password") {
		t.Fatalf("stdout = %q", out)
	}
	if strings.Contains(errOut, ">") {
		t.Fatalf("a pipe got a prompt: %q", errOut)
	}
}

func TestCLIJSON(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	code, out, errOut := capRun(t, db, []string{"--json", "the deploy key lives in 1Password"}, "", nil)
	if code != 0 {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
	var got outcomeJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if got.Intent != "remember" || !got.Saved || got.ID == 0 || !strings.Contains(got.Answer, "1Password") {
		t.Fatalf("payload = %+v", got)
	}
	if len(got.Memories) != 1 || got.Memories[0].Scope != "cap" || got.Memories[0].Kind != "note" {
		t.Fatalf("memories = %+v", got.Memories)
	}
}

func TestCLIAskForcesALookup(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	// Three words would otherwise be stored. ask forces the lookup.
	code, out, errOut := capRun(t, db, []string{"ask", "deploy key lives"}, "", nil)
	if code != 0 {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
	if !strings.Contains(out, "I don't have a memory") {
		t.Fatalf("stdout = %q", out)
	}
	code, recent, errOut := capRun(t, db, []string{"recent"}, "", nil)
	if code != 0 {
		t.Fatalf("recent code %d stderr %s", code, errOut)
	}
	if !strings.Contains(recent, "Nothing in scope cap yet.") {
		t.Fatalf("recent = %q", recent)
	}
}

func TestCLIScopeFromEnv(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	env := []string{"CAP_SCOPE=workshop"}
	code, _, errOut := capRun(t, db, []string{"the spare key is in the drawer"}, "", env)
	if code != 0 {
		t.Fatalf("code %d stderr %s", code, errOut)
	}
	code, out, errOut := capRun(t, db, []string{"--json", "recent"}, "", env)
	if code != 0 {
		t.Fatalf("recent code %d stderr %s", code, errOut)
	}
	var got outcomeJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(got.Memories) != 1 || got.Memories[0].Scope != "workshop" {
		t.Fatalf("memories = %+v", got.Memories)
	}
}

func TestCLIHelpAndUsage(t *testing.T) {
	code, out, errOut := runOut(t, []string{"help"}, "", nil)
	if code != 0 || !strings.Contains(out, "memory keeper") {
		t.Fatalf("help code %d out %q err %q", code, out, errOut)
	}
	code, _, errOut = runOut(t, []string{"--nope"}, "", nil)
	if code != 2 || !strings.Contains(errOut, "unknown option") {
		t.Fatalf("usage code %d err %q", code, errOut)
	}
	code, _, errOut = runOut(t, []string{"ask"}, "", nil)
	if code != 2 || !strings.Contains(errOut, "needs the words") {
		t.Fatalf("ask code %d err %q", code, errOut)
	}
	code, _, errOut = runOut(t, []string{"--k", "0"}, "", nil)
	if code != 2 {
		t.Fatalf("k code %d err %q", code, errOut)
	}
}

func TestCLIBadStore(t *testing.T) {
	code, _, errOut := runOut(t, []string{"--db", t.TempDir(), "the gate code is 4412"}, "", nil)
	if code != 1 || errOut == "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestCLIBadModelConfigFailsBeforeAWrite(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	var out, errb bytes.Buffer
	code := run([]string{"--db", db, "the gate code is 4412"}, strings.NewReader(""), &out, &errb,
		[]string{"XAI_API_KEY=secret", "CAP_API_BASE=not-a-url"})
	if code != 1 {
		t.Fatalf("code %d stderr %s stdout %s", code, errb.String(), out.String())
	}
	if strings.Contains(out.String(), "Remembered") {
		t.Fatal("a bad model config still stored the fact")
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("store file was created before the model config failed: err %v", err)
	}
}

func TestNoModelBuildsNoClient(t *testing.T) {
	c, name, err := buildModel(options{noModel: true}, []string{"XAI_API_KEY=secret"})
	if err != nil || c != nil || name != "" {
		t.Fatalf("client %v name %q err %v", c, name, err)
	}
	c, name, err = buildModel(options{}, []string{"XAI_API_KEY=secret"})
	if err != nil || c == nil || name != "grok-4.7" {
		t.Fatalf("client %v name %q err %v", c, name, err)
	}
}

func TestCLINoModelDoesNotComplain(t *testing.T) {
	db := filepath.Join(t.TempDir(), "memory.db")
	env := []string{"XAI_API_KEY=secret", "CAP_API_BASE=http://127.0.0.1:1"}
	if _, _, errOut := capRun(t, db, []string{"the deploy key lives in 1Password"}, "", env); errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	_, out, errOut := capRun(t, db, []string{"where does the deploy key live?"}, "", env)
	if strings.Contains(errOut, "model") {
		t.Fatalf("stderr = %q", errOut)
	}
	if !strings.Contains(out, "1Password") {
		t.Fatalf("stdout = %q", out)
	}
}

func capRun(t *testing.T, db string, args []string, in string, env []string) (int, string, string) {
	t.Helper()
	full := append([]string{"--db", db, "--no-model"}, args...)
	return runOut(t, full, in, env)
}

func runOut(t *testing.T, args []string, in string, env []string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(in), &out, &errb, env)
	return code, out.String(), errb.String()
}
