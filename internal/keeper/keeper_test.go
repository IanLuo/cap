package keeper_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IanLuo/cap/internal/keeper"
	"github.com/IanLuo/cap/internal/llm"
	"github.com/IanLuo/cap/internal/memory"
)

func TestTellThenAsk(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	saved, err := k.Turn(ctx, "the deploy key lives in 1Password", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatalf("remember: %v", err)
	}
	if !saved.Saved || saved.Intent != keeper.IntentRemember {
		t.Fatalf("outcome = %+v", saved)
	}
	if !strings.Contains(saved.Answer, "1Password") || !strings.Contains(saved.Answer, "Remembered #") {
		t.Fatalf("answer = %q", saved.Answer)
	}

	got, err := k.Turn(ctx, "where does the deploy key live?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if got.Intent != keeper.IntentAsk {
		t.Fatalf("intent = %s", got.Intent)
	}
	if !strings.Contains(got.Answer, "the deploy key lives in 1Password") {
		t.Fatalf("answer = %q", got.Answer)
	}
	if !strings.Contains(got.Answer, "note #") {
		t.Fatalf("answer = %q, want the citation", got.Answer)
	}
}

func TestASharedWordIsNotEnough(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	if _, err := k.Turn(ctx, "the deploy key lives in 1Password", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	got, err := k.Turn(ctx, "where is the zircon key?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answer != "I don't have a memory about that." {
		t.Fatalf("answer = %q", got.Answer)
	}
	if strings.Contains(got.Answer, "1Password") {
		t.Fatalf("an unrelated key was offered: %q", got.Answer)
	}
}

func TestMajorityOfStemsIsNotEnough(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	if _, err := k.Turn(ctx, "I live near the spare key always", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	got, err := k.Turn(ctx, "where does the deploy key live?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answer != "I don't have a memory about that." {
		t.Fatalf("answer = %q; live+key alone must not answer a deploy-key question", got.Answer)
	}
}

func TestRequestShapedLinesAsk(t *testing.T) {
	k, store := newKeeper(t, "")
	got, err := k.Turn(context.Background(), "help me find the deploy key", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Intent != keeper.IntentAsk || got.Saved {
		t.Fatalf("outcome = %+v", got)
	}
	items, err := store.Recent("", 10)
	if err != nil || len(items) != 0 {
		t.Fatalf("items = %+v err %v", items, err)
	}
}

func TestRequestShapedQuestionsFindStoredFacts(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	if _, err := k.Turn(ctx, "the gate code is 4412", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		"help me find the gate code",
		"look up the gate code",
		"show me the gate code",
		"find the gate code",
		"search for the gate code",
		"I wonder where the gate code is",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			got, err := k.Turn(ctx, q, keeper.IntentAuto, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Intent != keeper.IntentAsk {
				t.Fatalf("intent = %s, want ask", got.Intent)
			}
			if !strings.Contains(got.Answer, "4412") {
				t.Fatalf("answer = %q; the request verb hid the stored fact", got.Answer)
			}
		})
	}
}

func TestRequestWordAsSubjectIsSearchable(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	if _, err := k.Turn(ctx, "the show is at eight pm tonight", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	got, err := k.Turn(ctx, "when is the show?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Answer, "the show is at eight pm tonight") {
		t.Fatalf("answer = %q; show as a subject was dropped from the query", got.Answer)
	}
}

func TestRequestWordAsSubjectDoesNotWiden(t *testing.T) {
	k, store := newKeeper(t, "")
	ctx := context.Background()
	if _, err := store.Put("cap", "club", "the book club meets on tuesday"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put("cap", "check", "the check book is in the drawer"); err != nil {
		t.Fatal(err)
	}
	got, err := k.Turn(ctx, "where is the check book?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Answer, "the check book is in the drawer") {
		t.Fatalf("answer = %q; expected the check-book row", got.Answer)
	}
	if strings.Contains(got.Answer, "book club") {
		t.Fatalf("answer = %q; dropping check widened the query to both book rows", got.Answer)
	}
}

func TestBareNoteIsNotStripped(t *testing.T) {
	k, _ := newKeeper(t, "")
	got, err := k.Turn(context.Background(), "note the time of the meeting today", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Saved || got.Item.Text != "note the time of the meeting today" {
		t.Fatalf("stored %q saved %v", got.Item.Text, got.Saved)
	}
}

func TestModelDoesNotReceivePriorTurns(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	saved, err := k.Turn(ctx, "the secret token is hunter2 forever", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	model := &scripted{reply: "The deploy key is in 1Password."}
	k.Model = model
	if _, err := k.Turn(ctx, "the deploy key lives in 1Password vault", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	prior := []keeper.Exchange{{User: "the secret token is hunter2 forever", Answer: saved.Answer, Items: saved.Items}}
	if _, err := k.Turn(ctx, "where does the deploy key live?", keeper.IntentAuto, prior); err != nil {
		t.Fatal(err)
	}
	for _, m := range model.last {
		if strings.Contains(m.Content, "hunter2") {
			t.Fatalf("prior secret reached the model: %+v", model.last)
		}
	}
}

func TestNoMemoryDoesNotInvent(t *testing.T) {
	k, store := newKeeper(t, "")
	model := &scripted{reply: "The zircon key is under the mat."}
	k.Model = model
	got, err := k.Turn(context.Background(), "where is the zircon key?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answer != "I don't have a memory about that." {
		t.Fatalf("answer = %q", got.Answer)
	}
	if model.calls != 0 {
		t.Fatalf("model calls = %d, want 0", model.calls)
	}
	items, err := store.Recent("", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("a miss wrote rows: %+v", items)
	}
}

func TestGreetingStoresNothing(t *testing.T) {
	k, store := newKeeper(t, "")
	got, err := k.Turn(context.Background(), "hello", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Intent != keeper.IntentChat || got.Saved {
		t.Fatalf("outcome = %+v", got)
	}
	items, err := store.Recent("", 10)
	if err != nil || len(items) != 0 {
		t.Fatalf("items = %+v err %v", items, err)
	}
}

func TestDuplicateStatement(t *testing.T) {
	k, store := newKeeper(t, "")
	ctx := context.Background()
	first, err := k.Turn(ctx, "the gate code is 4412", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := k.Turn(ctx, "Remember that the gate code is 4412", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Saved || !second.Known || first.Item.ID != second.Item.ID {
		t.Fatalf("first = %+v\nsecond = %+v", first, second)
	}
	items, err := store.Recent("cap", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("rows = %d, want 1", len(items))
	}
}

func TestRememberPrefixStripped(t *testing.T) {
	k, _ := newKeeper(t, "")
	got, err := k.Turn(context.Background(), "note: the meeting is at noon", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Item.Text != "the meeting is at noon" {
		t.Fatalf("stored %q", got.Item.Text)
	}
	if strings.Contains(got.Item.Text, "note:") {
		t.Fatalf("the instruction was stored: %q", got.Item.Text)
	}
}

func TestQuestionSearchesEveryScope(t *testing.T) {
	k, store := newKeeper(t, "cap")
	if _, err := store.Put("work", "editor", "Ian uses helix"); err != nil {
		t.Fatal(err)
	}
	got, err := k.Turn(context.Background(), "what editor does Ian use?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Answer, "Ian uses helix") {
		t.Fatalf("answer = %q", got.Answer)
	}
}

func TestWritesLandInTheKeeperScope(t *testing.T) {
	k, store := newKeeper(t, "workshop")
	if _, err := k.Turn(context.Background(), "the spare key is in the drawer", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	capRows, err := store.Recent("cap", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(capRows) != 0 {
		t.Fatalf("default scope received the row: %+v", capRows)
	}
	rows, err := store.Recent("workshop", 10)
	if err != nil || len(rows) != 1 || rows[0].Text != "the spare key is in the drawer" {
		t.Fatalf("workshop rows = %+v err %v", rows, err)
	}
}

func TestPronounWithNoHistoryIsAMiss(t *testing.T) {
	k, _ := newKeeper(t, "")
	got, err := k.Turn(context.Background(), "where is it?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answer != "I don't have a memory about that." {
		t.Fatalf("answer = %q", got.Answer)
	}
}

func TestFollowUpBorrowsTheLastMemory(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	saved, err := k.Turn(ctx, "the deploy key lives in 1Password", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	prior := []keeper.Exchange{{User: "the deploy key lives in 1Password", Answer: saved.Answer, Items: saved.Items}}
	got, err := k.Turn(ctx, "where is it?", keeper.IntentAuto, prior)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Answer, "1Password") {
		t.Fatalf("answer = %q", got.Answer)
	}
}

func TestTitleIsTheFirstTwelveWords(t *testing.T) {
	k, _ := newKeeper(t, "")
	text := "one two three four five six seven eight nine ten eleven twelve thirteen"
	got, err := k.Turn(context.Background(), text, keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(strings.Fields(got.Item.Title)); n != 12 {
		t.Fatalf("title = %q (%d words)", got.Item.Title, n)
	}
	if got.Item.Text != text {
		t.Fatalf("text was rewritten: %q", got.Item.Text)
	}
}

func TestModelPhrasesHits(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	if _, err := k.Turn(ctx, "the deploy key lives in 1Password", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	model := &scripted{reply: "The deploy key is in 1Password."}
	k.Model = model
	got, err := k.Turn(ctx, "where does the deploy key live?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Answer != "The deploy key is in 1Password." {
		t.Fatalf("answer = %q", got.Answer)
	}
	if model.calls != 1 {
		t.Fatalf("calls = %d", model.calls)
	}
	var user string
	for _, m := range model.last {
		if m.Role == "user" {
			user = m.Content
		}
	}
	if !strings.Contains(user, "the deploy key lives in 1Password") || !strings.Contains(user, "where does the deploy key live?") {
		t.Fatalf("model was not shown the memory and the question:\n%s", user)
	}
	if model.last[0].Role != "system" || !strings.Contains(model.last[0].Content, "only the memories") {
		t.Fatalf("system = %+v", model.last[0])
	}
}

func TestModelErrorFallsBack(t *testing.T) {
	k, _ := newKeeper(t, "")
	ctx := context.Background()
	if _, err := k.Turn(ctx, "the deploy key lives in 1Password", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	k.Model = &scripted{err: errors.New("connection refused")}
	got, err := k.Turn(ctx, "where does the deploy key live?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatalf("model failure failed the turn: %v", err)
	}
	if got.ModelError == nil || !strings.Contains(got.Answer, "the deploy key lives in 1Password") {
		t.Fatalf("outcome = %+v", got)
	}
}

func TestModelIsNotCalledWhenRemembering(t *testing.T) {
	k, _ := newKeeper(t, "")
	model := &scripted{reply: "nope"}
	k.Model = model
	got, err := k.Turn(context.Background(), "the spare key is in the drawer", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Saved || model.calls != 0 {
		t.Fatalf("saved %v calls %d", got.Saved, model.calls)
	}
}

func TestTwoHitsAreListed(t *testing.T) {
	k, store := newKeeper(t, "")
	if _, err := store.Put("cap", "one", "alpha lives in one place"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put("cap", "two", "alpha lives in another place"); err != nil {
		t.Fatal(err)
	}
	got, err := k.Turn(context.Background(), "where does alpha live?", keeper.IntentAuto, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Answer, "I have 2 memories.") {
		t.Fatalf("answer = %q", got.Answer)
	}
	if !strings.Contains(got.Answer, "one place") || !strings.Contains(got.Answer, "another place") {
		t.Fatalf("answer = %q", got.Answer)
	}
}

func TestUnreadableStoreFailsClosed(t *testing.T) {
	k, store := newKeeper(t, "")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Turn(context.Background(), "the gate code is 4412", keeper.IntentAuto, nil); err == nil {
		t.Fatal("a closed store remembered something")
	}
}

func TestRecentListsTheScope(t *testing.T) {
	k, _ := newKeeper(t, "cap")
	if _, err := k.Turn(context.Background(), "the spare key is in the drawer", keeper.IntentAuto, nil); err != nil {
		t.Fatal(err)
	}
	text, items, err := k.Recent()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || !strings.Contains(text, "spare key") {
		t.Fatalf("recent = %q items %+v", text, items)
	}
}

func TestEmptyRememberAsksWhat(t *testing.T) {
	k, store := newKeeper(t, "")
	got, err := k.Turn(context.Background(), "remember that", keeper.IntentRemember, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Saved || got.Answer != "What should I remember?" {
		t.Fatalf("outcome = %+v", got)
	}
	items, _ := store.Recent("", 10)
	if len(items) != 0 {
		t.Fatalf("wrote %+v", items)
	}
}

type scripted struct {
	reply string
	err   error
	calls int
	last  []llm.Message
}

func (s *scripted) Complete(_ context.Context, m []llm.Message) (string, error) {
	s.calls++
	s.last = m
	if s.err != nil {
		return "", s.err
	}
	return s.reply, nil
}

func newKeeper(t *testing.T, scope string) (*keeper.Keeper, *memory.Store) {
	t.Helper()
	if scope == "" {
		scope = "cap"
	}
	s, err := memory.Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return &keeper.Keeper{Store: s, Scope: scope, K: 5}, s
}
