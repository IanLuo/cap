package watcher

import (
	"context"
	"testing"
	"time"

	"github.com/IanLuo/cap/internal/state"
)

// seedCursor writes the previous cursor a tick compares against.
func seedCursor(t *testing.T, s *state.MemStore, at time.Time, tasks ...state.CursorTask) {
	t.Helper()
	text, err := state.Encode(state.Cursor{At: at, Tasks: tasks})
	if err != nil {
		t.Fatalf("encode cursor: %v", err)
	}
	if _, err := s.Put(state.KindCursor, state.CursorScope, "board cursor", text); err != nil {
		t.Fatalf("seed cursor: %v", err)
	}
}

// The tick is report-only: a round that left the board is reported, and
// nothing is reaped, nudged, closed, asked, announced or recorded. Watcher has
// no reaper and no agent seam, so the absence of an action is also structural.
func TestTheTickReportsAClosedRoundAndTakesNoAction(t *testing.T) {
	b := &fakeBoard{} // the board is empty: the round is over
	s, _ := newStorePath(t)
	c := newClock("2026-11-07T12:00:00Z")
	seedCursor(t, s, c.Now(), state.CursorTask{
		Task: "t-1", Project: "alpha", Kind: "dev", State: "claimed",
		Session: "fs", Pane: "w1:p1",
	})

	tr := &captureTrace{}
	w := testWatcher(b, s, c)
	w.Trace = tr
	report, err := w.Tick(context.Background())
	if err != nil {
		t.Fatalf("tick: %v", err)
	}

	if !report.Changed || len(report.Changes) != 1 || report.Changes[0].Reason != "no longer open" {
		t.Fatalf("report = %+v, want one closed task", report)
	}
	for _, scope := range []string{state.Scope("alpha"), state.BoardScope} {
		for _, kind := range []string{state.KindAct, state.KindAction, state.KindQuestion, state.KindRound} {
			if n := countOpen(t, s, scope, kind); n != 0 {
				t.Fatalf("tick wrote %s in %s: the tick takes no action", kind, scope)
			}
		}
	}
	if n := countOpen(t, s, state.CursorScope, state.KindCursor); n != 1 {
		t.Fatalf("open cursors = %d, want one", n)
	}
	for _, e := range tr.events {
		if e["kind"] == "action" {
			t.Fatalf("tier-1 event traced: %v", e)
		}
	}
	if b.calls != 1 {
		t.Fatalf("fs status calls = %d, want 1", b.calls)
	}
}
