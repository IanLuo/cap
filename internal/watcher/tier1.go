package watcher

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/IanLuo/cap/internal/agents"
	"github.com/IanLuo/cap/internal/board"
	"github.com/IanLuo/cap/internal/state"
)

// Tier-1 action classes. An action triggers only on a transition between the
// previous cursor and this read, never on elapsed time alone.
const (
	ClassReap    = "reap"
	ClassClose   = "close"
	ClassNudge   = "nudge"
	ClassBlocked = "blocked"
	// ClassRound records a closed round: its durable cap.round row. The tick
	// sends no prompt for it; the human gets one notification.
	ClassRound = "round"

	// maxNudgesPerRound bounds prompts to one stalled agent in one fs round.
	maxNudgesPerRound = 2
)

// actionRecommended is the trace result for a reap cap did not take because the
// agent in its pane is still working. It is a decision, not an action: no row
// is written and no side effect runs. The trace names the task and the pane.
const actionRecommended = "recommended"

// tier1 reads the transitions between the previous cursor and this tick and
// takes at most one action per task and class inside the gate. It never
// dispatches, never closes a pane, and never answers a blocked agent. It
// records a closed round and posts one notification; it never prompts a pane
// with news.
// A close is fs's, and only fs's: an fs-launched pane is reaped through fs when
// its round is over and its agent is no longer working. A pane with no launch
// row is the user's own (see humanOwned). A side effect that fails is recorded
// and reported, not retried.
// paneBaseline says the previous cursor holds no pane snapshot, so no pane can
// have moved; the reap keys off the board change instead, and still runs.
// Without a previous cursor at all there is nothing to compare: the tick is the
// baseline, and its one act is a reap for every project that still has an fs
// pane open.
func (w *Watcher) tier1(ctx context.Context, old *state.Cursor, tasks []board.Task, panes []agents.Pane, rows []state.Row, changes []Change, paneBaseline bool) ([]state.Action, []string, error) {
	actions, err := state.Actions(rows)
	if err != nil {
		return nil, nil, err
	}
	e := &engine{w: w, ctx: ctx, now: w.now(), old: old, tasks: tasks, panes: panes, rows: rows, actions: actions, spoken: map[string]bool{}, reaped: map[string]bool{}}

	paneByID := make(map[string]agents.Pane, len(panes))
	for _, p := range panes {
		paneByID[p.ID] = p
	}
	launchByPane := map[string]board.Task{}
	for _, t := range tasks {
		if t.Process.Pane != "" {
			launchByPane[t.Process.Pane] = t
		}
	}
	e.launch = launchByPane
	if old == nil || paneBaseline {
		e.reapBaseline(paneByID)
	}
	if old == nil {
		e.postToasts()
		return e.taken, e.refused, e.err
	}

	oldPanes := map[string]state.CursorPane{}
	for _, p := range old.Panes {
		oldPanes[p.Pane] = p
	}

	var ids []string
	if !paneBaseline {
		ids = make([]string, 0, len(panes))
		for id := range paneByID {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	}
	for _, id := range ids {
		p := paneByID[id]
		prev, seen := oldPanes[id]
		transition := !seen || prev.Status != p.Status || prev.Agent != p.Agent

		if e.humanOwned(id) {
			// No fs launch row owns this pane: it is the user's own. cap
			// never closes it, never prompts it, never claims it. A blocked
			// one is announced, never answered.
			if p.Agent != "" && p.Status == "blocked" && transition {
				e.blockedOrphan(p)
			}
			continue
		}

		t, launched := e.launch[id]
		if !launched {
			// The launch row left with its task; fs still owns the close.
			continue
		}
		if p.Agent == "" {
			continue // fs closes its own panes; class 4 owns that
		}
		// fs keeps a working agent at its round's close. When that pane stops
		// working, the harness transition is the trigger to ask fs again: fs
		// closes an idle agent whose round is over. cap never closes the pane.
		if !e.spoken[t.Task] && transition && prev.Status == "working" && p.Status != "working" && roundOver(t) {
			e.reapOnceUngated(t.Project, "pane "+p.ID+" stopped working, round over on task "+t.Task)
		}
		switch p.Status {
		case "blocked":
			if transition {
				e.blocked(t, p)
			}
		case "idle":
			// fs reads a lapsed claim as an open task that still names its
			// session, so a holder plus a lapsed lease is the nudge case. A
			// done task's pane is fs's to reap, never a prompt.
			if t.State == "done" || t.Session == "" || t.LeaseLive {
				continue
			}
			leaseLapsed := false
			for _, o := range old.Tasks {
				if o.Task == t.Task && o.LeaseLive {
					leaseLapsed = true
				}
			}
			if transition || leaseLapsed {
				e.nudge(t, p)
			}
		}
	}

	e.announceClosed(changes)
	e.reapClosed(changes, paneByID)
	e.postToasts()
	if e.err != nil {
		return e.taken, e.refused, e.err
	}
	return e.taken, e.refused, nil
}

type engine struct {
	w       *Watcher
	ctx     context.Context
	now     time.Time
	old     *state.Cursor
	tasks   []board.Task
	panes   []agents.Pane
	rows    []state.Row
	actions []state.Action
	// launch maps a pane to the open fs task whose launch row owns it. A pane
	// absent from this map (and from the previous cursor) is human-owned.
	launch  map[string]board.Task
	taken   []state.Action
	refused []string
	err     error
	// orphanAsked is this tick's own answer to hasQuestion for the one
	// board-wide gap: rows were read at tick start and cannot see a question
	// written moments earlier in the same tick.
	orphanAsked bool
	// spoken holds every task cap nudged or announced this tick. The
	// harness-transition reap skips their panes: cap does not reap a pane it
	// just asked the human or the agent to answer.
	spoken map[string]bool
	// reaped holds every project this tick already asked fs to reap. Several
	// transitions can end one project's round; fs is asked once.
	reaped map[string]bool
	// toasts are the human notifications this tick posts. The tick sends no
	// prompt, so every event's notification stands.
	toasts []toast
}

// toast is one notification this tick posts.
type toast struct {
	title, body string
}

// reapOnce is the one reap cap takes for a project in a tick, whichever
// transition led to it. The 90 s gate still holds across ticks.
func (e *engine) reapOnce(project, why string) {
	e.reap(project, why, false)
}

// reapOnceUngated is the harness-transition reap, the one action AC15 exempts
// from the gate: the board's reap left a working agent in place, and this
// transition is the retry that finishes the round. The transition is its own
// bound: at most one attempt per pane moved out of working.
func (e *engine) reapOnceUngated(project, why string) {
	e.reap(project, why, true)
}

func (e *engine) reap(project, why string, ungated bool) {
	if e.w.Reap == nil || e.reaped[project] {
		return
	}
	e.reaped[project] = true
	a := state.Action{
		Class:   ClassReap,
		Target:  project,
		Project: project,
		Trigger: why,
	}
	run := func() error { return e.w.Reap.Reap(e.ctx, project) }
	if ungated {
		e.performUngated(a, run)
		return
	}
	e.perform(a, run)
}

// reapBaseline is the first observation's one act: one fs reap for every
// project that still has an fs launch row whose pane is open in the harness.
// The cursor cannot witness a round that ended while cap was not running, so
// the open pane is the evidence. Only launch rows are iterated: a pane no row
// owns is human-owned and is never named here (see humanOwned).
func (e *engine) reapBaseline(paneByID map[string]agents.Pane) {
	for _, t := range e.tasks {
		if t.Process.Pane == "" {
			continue
		}
		if _, open := paneByID[t.Process.Pane]; !open {
			continue
		}
		e.reapOnce(t.Project, "first read: task "+t.Task+", pane "+t.Process.Pane+" still open")
	}
}

// roundOver reports whether the board says the task's round has ended: the task
// is closed, or its session's newest review word is fail or blocked.
func roundOver(t board.Task) bool {
	if t.State == "done" {
		return true
	}
	return t.Agent.Role == "review" && (t.Agent.Reported == "fail" || t.Agent.Reported == "blocked")
}

// humanOwned reports whether no fs launch row owns the pane. Such a pane is the
// user's own: cap never closes it and never claims it. This is the one place
// the rule lives; every path that resolves a pane from the harness asks it
// first. The evidence of a launch row is the open task fs started there now, or
// the row the previous cursor kept for a task that has just left the board: its
// launch row goes with the round, but fs still owns the pane. The news paths
// are not pane resolutions: they address the claim's pane, which the holder
// declared, and the pane fs recorded as a task's caller, taken from that pane's
// own environment at dispatch. Both may be prompted; no other path resolves a
// pane without asking this rule first.
func (e *engine) humanOwned(paneID string) bool {
	if _, ok := e.launch[paneID]; ok {
		return false
	}
	if e.old != nil {
		for _, t := range e.old.Tasks {
			if t.Pane == paneID {
				return false
			}
		}
	}
	return true
}

// working reports whether the harness still shows an agent at work in the
// pane. A pane with no agent, or one whose agent is idle, blocked, done, gone
// or unknown, is not working: its round's pane may be reaped.
func working(p agents.Pane) bool {
	return p.Agent != "" && p.Status == "working"
}

// recommendReap records a reap cap did not take: the round is over but the
// agent is still working, so fs kept the pane. The line names the task and the
// pane and changes nothing; the harness transition out of working is the
// trigger to act on the next tick.
func (e *engine) recommendReap(project, task, pane, why string) {
	e.traceAction(state.Action{
		Class:   ClassReap,
		Target:  project,
		Project: project,
		Task:    task,
		Pane:    pane,
		Trigger: why,
	}, actionRecommended)
}

// announceClosed records a dev task that just left the board and posts one
// notification. fs completes a dev task only through a review that ran its
// declared checks, so the round is done and the review passed. The record is
// written first and survives the popup. The review task that closed the same
// round is neither recorded nor announced again.
func (e *engine) announceClosed(changes []Change) {
	oldByTask := map[string]state.CursorTask{}
	for _, t := range e.old.Tasks {
		oldByTask[t.Task] = t
	}
	byTask := make(map[string]board.Task, len(e.tasks))
	for _, t := range e.tasks {
		byTask[t.Task] = t
	}
	for _, c := range changes {
		if !strings.HasPrefix(c.Reason, "no longer open") {
			continue
		}
		o, ok := oldByTask[c.Task]
		if !ok || o.Kind != "dev" {
			continue
		}
		if e.announceRound(c, o, byTask[c.Task]) {
			continue // the round is already on record; it was announced then
		}
		e.toasts = append(e.toasts, toast{title: "cap: round closed", body: c.Project + " " + c.Task + " done, review passed"})
	}
}

// announceRound writes the closed round's durable record: its project and task,
// the session, the verdict and the commit. The record is the announcement; it
// survives the popup and a later session can find it. It reports whether the
// round was already on record, so a replay after a failed cursor write neither
// writes a second row nor notifies twice.
func (e *engine) announceRound(c Change, o state.CursorTask, t board.Task) (already bool) {
	rec := roundRecord(c, o, t, e.now)
	a := state.Action{
		Class:   ClassRound,
		Target:  c.Task,
		Project: c.Project,
		Task:    c.Task,
		Trigger: "round closed for task " + c.Task,
	}

	recorded, err := state.RoundRecorded(e.rows, c.Task)
	if err != nil {
		e.err = err
		e.tracePath(a, state.ActionFailed+": "+err.Error(), "toast", "cap.round read failed; the notification is the announcement")
		return false
	}
	if recorded {
		e.tracePath(a, state.ActionDone, "recorded", "cap.round already on record for this round")
		return true
	}
	text, err := state.Encode(rec)
	if err != nil {
		e.err = err
		e.tracePath(a, state.ActionFailed+": "+err.Error(), "toast", "cap.round encode failed; the notification is the announcement")
		return false
	}
	if _, err := e.w.Store.Put(state.KindRound, state.Scope(c.Project), "round closed "+c.Task, text); err != nil {
		e.err = fmt.Errorf("write cap.round: %w", err)
		e.tracePath(a, state.ActionFailed+": "+e.err.Error(), "toast", "cap.round write failed; the notification is the announcement")
		return false
	}
	e.tracePath(a, state.ActionDone, "toast", "the round is on record; the human gets one notification")
	return false
}

// roundRecord builds the durable row for a closed round: its project and task,
// the session that did the work, the review verdict, and the commit the newest
// dev-done report named. The goal is kept so a later session can find the row
// by what the work was.
func roundRecord(c Change, o state.CursorTask, t board.Task, now time.Time) state.Round {
	rec := state.Round{
		Project: c.Project,
		Task:    c.Task,
		Round:   t.Round,
		Goal:    t.Goal,
		Verdict: "pass", // a dev task leaves the board only after its review passed
		At:      now,
	}
	if rec.Goal == "" {
		rec.Goal = o.Goal
	}
	rec.Session = t.Session
	if rec.Session == "" {
		rec.Session = o.Session
	}
	rec.Commit = commitOf(t)
	if rec.Session == "" {
		rec.Session = evidenceSession(t)
	}
	return rec
}

// commitOf is the commit the dev task's newest dev-done report named, falling
// back to the newest report's digest. fs evidence is newest first.
func commitOf(t board.Task) string {
	any := ""
	for _, ev := range t.Evidence {
		if ev.Digest == "" {
			continue
		}
		if any == "" {
			any = ev.Digest
		}
		if ev.State == "dev-done" {
			return ev.Digest
		}
	}
	return any
}

// evidenceSession is the session that wrote the newest report. It is the
// fallback when the board no longer names a holder for the closed task.
func evidenceSession(t board.Task) string {
	for _, ev := range t.Evidence {
		if ev.Session != "" {
			return ev.Session
		}
	}
	return ""
}

// postToasts posts this tick's human notifications. The tick sends no prompt
// with news, so every notification stands.
func (e *engine) postToasts() {
	for _, n := range e.toasts {
		if err := e.w.Agents.Notify(e.ctx, n.title, n.body); err != nil {
			e.refused = append(e.refused, "notify "+n.title+": "+err.Error())
		}
	}
}

// reapClosed calls fs reap once per project whose round just ended and whose
// fs-launched pane no longer holds a working agent. fs decides which pane to
// close; cap never closes an fs pane. A close needs both: a launch row for a
// task whose round is over, and an agent that is no longer working. A lease
// lapse alone is not a round over. When the round is over and the agent still
// works, the tick records a recommendation in the trace and leaves the pane;
// the harness transition out of working is the trigger to reap it.
func (e *engine) reapClosed(changes []Change, paneByID map[string]agents.Pane) {
	if e.w.Reap == nil || e.old == nil {
		return
	}
	oldByTask := map[string]state.CursorTask{}
	for _, t := range e.old.Tasks {
		oldByTask[t.Task] = t
	}

	// A task that left the board carries its pane from the previous cursor.
	for _, c := range changes {
		if !strings.HasPrefix(c.Reason, "no longer open") {
			continue
		}
		o, ok := oldByTask[c.Task]
		if !ok || o.Pane == "" {
			continue
		}
		p, open := paneByID[o.Pane]
		if !open || e.humanOwned(o.Pane) {
			continue
		}
		if working(p) {
			e.recommendReap(c.Project, c.Task, o.Pane, "D1: round closed for task "+c.Task+", agent still working")
			continue
		}
		e.reapOnce(c.Project, "round closed for task "+c.Task+", pane "+o.Pane+" still open")
	}

	// A task still on the board whose round ended with a review verdict.
	for _, t := range e.tasks {
		if t.Process.Pane == "" {
			continue
		}
		p, open := paneByID[t.Process.Pane]
		if !open || e.humanOwned(t.Process.Pane) {
			continue
		}
		o, known := oldByTask[t.Task]
		if !known || !reviewVerdictEnded(o, t) {
			continue
		}
		if working(p) {
			e.recommendReap(t.Project, t.Task, t.Process.Pane, "D1: review verdict "+t.Agent.Reported+" on task "+t.Task+", agent still working")
		} else {
			e.reapOnce(t.Project, "review verdict "+t.Agent.Reported+" on task "+t.Task+", pane "+t.Process.Pane+" still open")
		}
	}
}

// reviewVerdictEnded reports whether the task's session has just said fail or
// blocked as a reviewer. Only the newest word counts: a verdict already in the
// previous cursor ended a round that has been reaped.
func reviewVerdictEnded(o state.CursorTask, t board.Task) bool {
	if t.Agent.Role != "review" || t.Agent.At == nil {
		return false
	}
	if t.Agent.Reported != "fail" && t.Agent.Reported != "blocked" {
		return false
	}
	return o.NewestReport == nil || t.Agent.At.After(*o.NewestReport)
}

func (e *engine) nudge(t board.Task, p agents.Pane) {
	a := state.Action{
		Class:   ClassNudge,
		Target:  t.Task,
		Project: t.Project,
		Task:    t.Task,
		Pane:    p.ID,
		Round:   t.Round,
		Trigger: "lapsed claim, agent idle",
	}
	if n := state.CountActionsInRound(append(e.actions, e.taken...), ClassNudge, a.Target, t.Round); n >= maxNudgesPerRound {
		e.refused = append(e.refused, fmt.Sprintf("nudge %s: round %d already nudged %d times", t.Task, t.Round, n))
		e.traceAction(a, actionRefused)
		return
	}
	text := nudgeText(t)
	// A pane cap just spoke to is not reaped in the same tick: fs closes an
	// idle agent whose lease lapsed, and the prod must get its chance to renew.
	e.spoken[a.Target] = true
	e.perform(a, func() error { return e.w.Agents.Prompt(e.ctx, p.ID, text) })
}

func nudgeText(t board.Task) string {
	checks := "none declared"
	if len(t.Checks) > 0 {
		checks = strings.Join(t.Checks, "; ")
	}
	return fmt.Sprintf("You are the worker for fs task %s in project %s. Goal: %s. Declared checks: %s. Your lease on the task has lapsed while the task is still claimed. Report progress now with: fs report --project %s --session %s --task %s --state progress --note \"cap: nudge\" and then continue the work. Do not call fs done.",
		t.Task, t.Project, t.Goal, checks, t.Project, t.Session, t.Task)
}

func (e *engine) blocked(t board.Task, p agents.Pane) {
	a := state.Action{
		Class:   ClassBlocked,
		Target:  t.Task,
		Project: t.Project,
		Task:    t.Task,
		Pane:    p.ID,
		Trigger: "blocked: agent is waiting on a prompt",
	}
	// Announcing a blocked agent must not be undone in the same tick: the
	// human answers, and the pane waits for that answer.
	e.spoken[t.Task] = true
	missing := a.Trigger
	if !e.hasQuestion(t.Task, missing) {
		if err := e.ask(t.Task, t.Project, state.Scope(t.Project), missing); err != nil {
			e.err = err
			e.traceAction(a, state.ActionFailed+": "+err.Error())
			return
		}
	}
	body := fmt.Sprintf("%s %s — %s (pane %s)", t.Project, t.Task, t.Goal, p.ID)
	e.toasts = append(e.toasts, toast{title: "cap: agent blocked", body: body})
	e.traceAction(a, state.ActionDone)
}

func (e *engine) blockedOrphan(p agents.Pane) {
	a := state.Action{
		Class:   ClassBlocked,
		Target:  p.ID,
		Pane:    p.ID,
		Trigger: "blocked: agent is waiting on a prompt",
	}
	missing := a.Trigger
	if !e.orphanAsked && !e.hasQuestion("", missing) {
		if err := e.ask("", "", state.BoardScope, missing); err != nil {
			e.err = err
			e.traceAction(a, state.ActionFailed+": "+err.Error())
			return
		}
		e.orphanAsked = true
	}
	body := fmt.Sprintf("unowned agent blocked in %s (pane %s)", p.CWD, p.ID)
	e.toasts = append(e.toasts, toast{title: "cap: agent blocked", body: body})
	e.traceAction(a, state.ActionDone)
}

func (e *engine) hasQuestion(task, missing string) bool {
	qs, err := state.Questions(e.rows, task)
	if err != nil {
		e.err = err
		return true
	}
	for _, q := range qs {
		if q.Missing == missing {
			return true
		}
	}
	return false
}

func (e *engine) ask(task, project, scope, missing string) error {
	text, err := state.Encode(state.Question{Task: task, Project: project, Missing: missing, At: e.now})
	if err != nil {
		return err
	}
	if _, err := e.w.Store.Put(state.KindQuestion, scope, "blocked agent", text); err != nil {
		return fmt.Errorf("write cap.question: %w", err)
	}
	return nil
}

// perform records the action before the side effect, runs it, then closes the
// attempt with its outcome. The row for an attempt is never rewritten.
func (e *engine) perform(a state.Action, run func() error) {
	if g := e.gated(a.Class, a.Target); g != nil {
		e.refused = append(e.refused, fmt.Sprintf("%s %s: earlier action at %s", a.Class, a.Target, g.At.UTC().Format(time.RFC3339)))
		e.traceAction(a, actionRefused)
		return
	}
	e.runAction(a, run)
}

// performUngated is perform without the 90 s gate. Its one caller has a bound
// of its own: the harness-transition reap runs at most once per transition
// (AC15).
func (e *engine) performUngated(a state.Action, run func() error) bool {
	return e.runAction(a, run)
}

// runAction records the attempt, runs the side effect, and closes the attempt
// with its outcome. It reports whether the side effect succeeded.
func (e *engine) runAction(a state.Action, run func() error) bool {
	a.At = e.now
	a.Outcome = state.ActionAttempted
	id, err := e.put(a)
	if err != nil {
		e.err = err
		e.traceAction(a, state.ActionFailed+": "+err.Error())
		return false
	}
	a.ID = id
	if run != nil {
		if err := run(); err != nil {
			e.finish(a, state.ActionFailed+": "+err.Error())
			e.refused = append(e.refused, a.Class+" "+a.Target+" failed: "+err.Error())
			e.traceAction(a, state.ActionFailed+": "+err.Error())
			return false
		}
	}
	e.finish(a, state.ActionDone)
	e.traceAction(a, state.ActionDone)
	return true
}

// actionRefused is the trace result for a decision the gate or a round bound
// stopped before any side effect.
const actionRefused = "refused"

// traceAction writes one line per tier-1 decision: its class, what it named,
// why, and what happened. The trace never gates a decision.
func (e *engine) traceAction(a state.Action, result string) {
	e.w.trace(e.actionLine(a, result))
}

// tracePath is traceAction with the path a closed-round announcement took — the
// dispatcher's pane ("caller"), an already written record ("recorded") or the
// human toast — and why it took it.
func (e *engine) tracePath(a state.Action, result, path, why string) {
	ev := e.actionLine(a, result)
	ev["path"] = path
	ev["why"] = why
	e.w.trace(ev)
}

func (e *engine) actionLine(a state.Action, result string) map[string]any {
	return map[string]any{
		"kind":    "action",
		"at":      e.now.UTC().Format(time.RFC3339Nano),
		"class":   a.Class,
		"target":  a.Target,
		"project": a.Project,
		"task":    a.Task,
		"pane":    a.Pane,
		"trigger": a.Trigger,
		"result":  result,
	}
}

func (e *engine) gated(class, target string) *state.Action {
	all := append(append([]state.Action{}, e.actions...), e.taken...)
	last := state.LatestAction(all, class, target)
	if last == nil || e.now.Sub(last.At) >= e.w.gate() {
		return nil
	}
	return last
}

func (e *engine) put(a state.Action) (int64, error) {
	text, err := state.Encode(a)
	if err != nil {
		return 0, err
	}
	id, err := e.w.Store.Put(state.KindAction, actionScope(a), actionTitle(a), text)
	if err != nil {
		return 0, fmt.Errorf("write cap.action: %w", err)
	}
	return id, nil
}

// finish closes the attempted row and writes the outcome as a new row.
func (e *engine) finish(a state.Action, outcome string) {
	if err := e.w.Store.Close(a.ID); err != nil {
		e.err = fmt.Errorf("close cap.action %d: %w", a.ID, err)
		return
	}
	done := a
	done.ID = 0
	done.Outcome = outcome
	id, err := e.put(done)
	if err != nil {
		e.err = err
		return
	}
	done.ID = id
	e.taken = append(e.taken, done)
}

func actionScope(a state.Action) string {
	if a.Project == "" {
		return state.BoardScope
	}
	return state.Scope(a.Project)
}

func actionTitle(a state.Action) string {
	return a.Class + " " + a.Target
}

// paneSnapshot carries the harness read into the cursor. The comparison fields
// are what a later tick needs to see a transition; the cursor needs no history
// of its own beyond At.
func paneSnapshot(panes []agents.Pane) []state.CursorPane {
	out := make([]state.CursorPane, 0, len(panes))
	for _, p := range panes {
		out = append(out, state.CursorPane{Pane: p.ID, Agent: p.Agent, Status: p.Status, CWD: p.CWD})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pane < out[j].Pane })
	return out
}

// samePanes reports whether two harness snapshots are identical.
func samePanes(old []state.CursorPane, next []state.CursorPane) bool {
	if len(old) != len(next) {
		return false
	}
	for i := range old {
		if old[i].Pane != next[i].Pane || old[i].Agent != next[i].Agent || old[i].Status != next[i].Status {
			return false
		}
	}
	return true
}
