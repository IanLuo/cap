package watcher

import (
	"context"
	"testing"

	"github.com/IanLuo/cap/internal/board"
	"github.com/IanLuo/cap/internal/state"
)

// A long history in the board bucket must not hide the cursor or make an
// unchanged tick rewrite it. The cursor has its own scope, so the history it
// used to share no longer drains its window.
func TestOpenCursorSurvivesLongClosedHistory(t *testing.T) {
	b := &fakeBoard{tasks: []board.Task{tickTask("t-1", "p", "dev", "open")}}
	s, _ := newStorePath(t)
	c := newClock("2026-11-08T12:00:00Z")
	w := testWatcher(b, s, c)
	if _, err := w.Tick(context.Background()); err != nil {
		t.Fatalf("first tick: %v", err)
	}
	open := openCursorID(t, s)

	// 300 closed board rows, far more than the cursor's window: if the cursor
	// read ever follows the board bucket again, the open cursor is lost.
	for i := 0; i < 300; i++ {
		id, err := s.Put(state.KindAction, state.BoardScope, "history", `{"class":"reap"}`)
		if err != nil {
			t.Fatalf("put history %d: %v", i, err)
		}
		if err := s.Close(id); err != nil {
			t.Fatalf("close history %d: %v", i, err)
		}
	}

	before := countOpen(t, s, state.CursorScope, state.KindCursor)
	if _, err := w.Tick(context.Background()); err != nil {
		t.Fatalf("unchanged tick: %v", err)
	}
	if got := openCursorID(t, s); got != open {
		t.Fatalf("open cursor %d was replaced by %d after an unchanged tick", open, got)
	}
	if after := countOpen(t, s, state.CursorScope, state.KindCursor); after != before {
		t.Fatalf("open cursors %d -> %d on an unchanged board", before, after)
	}
}

// One tick writes one open cursor in cap:cursor and no cursor in the board
// bucket, so the tick never lists its own history twice.
func TestCursorStaysOutOfTheBoardBucket(t *testing.T) {
	b := &fakeBoard{tasks: []board.Task{tickTask("t-1", "p", "dev", "open")}}
	s, _ := newStorePath(t)
	c := newClock("2026-11-08T12:00:00Z")
	w := testWatcher(b, s, c)
	if _, err := w.Tick(context.Background()); err != nil {
		t.Fatalf("first tick: %v", err)
	}
	if n := countOpen(t, s, state.CursorScope, state.KindCursor); n != 1 {
		t.Fatalf("open cursors in %s = %d, want 1", state.CursorScope, n)
	}
	if n := countOpen(t, s, state.BoardScope, state.KindCursor); n != 0 {
		t.Fatalf("open cursors in %s = %d, want 0", state.BoardScope, n)
	}
}
