<!-- specs:locked:348db4b 2026-11-28 type=spec -->

## Link contract
- **upstream** (this doc relies on): none
- **referrers** (must cite this when they change): .agents/specs/

# Spec — cap: the coordinator's watcher and advisor
Type: spec · Owner: cap · Lock state: the marker above, nowhere else

## Problem & who breaks

- **Who:** the user as coordinator of agent work, and every task on the fs board that nobody acts on.
- **Break — nothing watches the board.** fs records tasks, holders, leases and reports. Acting on them requires a person to look. Evidence at the time of writing: 27 tasks, 7 open, 0 claimed; one dev task at `dev-done` for 72 hours with a dead lease, and three unheld review tasks in one project.
- **Break — the coordinator's context is the runtime.** Every dispatch, every status check and every hand-off is typed in one session. Parallel work costs attention, not seconds.
- **Cost of doing nothing:** the number of agents that can run stays capped by one person's attention, and a task nobody looks at stays open indefinitely.

## Non-negotiable outcome

- **Every act cap takes ends in a recorded verdict that a stranger can read from the store. Work starts only on the user's instruction; the tick only reports.**
- Falsifiable, both halves: a tick starts no work and takes no action — it writes at most one `cap.cursor` and no other record; an instruction on one task launches one command and leaves one `cap.act` record naming the command, the knowledge record used, the time and the observed result.

## Scope in / out + primary flow

**In**

- **A watcher.** A deterministic process on a 30 s clock. One `fs status`, a comparison against the last known board, and a report of what changed plus the task(s) cap would work on next.
- **A recommendation.** Task, project, kind, why it holds its rank, the command that would run, and any earlier failure. One line each.
- **An instruction.** The user names a task. cap resolves the command from knowledge, launches it detached, returns, and records one `cap.act`.
- **A confirmation.** A later tick that sees a holder updates the record. A dispatch that did not take is reported, not retried.
- **An ask.** Knowledge missing or ambiguous produces one `cap.question` and no command. cap never guesses.
- **A report-only clock.** Each tick reads the board, compares it with the last cursor and reports what changed plus what is next. It reaps nothing, closes nothing, nudges nothing, answers nothing and posts nothing: no cleanup action, no record but the cursor, no notification. Acting on a change is the user's.
- **A supervisor and an operator interface.** `cap watch` runs under launchd with KeepAlive. `cap status`, `cap start`, `cap stop` and `cap logs` let an agent see and control the watcher, each with `--json`. `cap status` and `cap logs` may read the trace; no decision does. None of them launches a task command.
- **One claimant holds the write verbs.** `cap act`, `cap start` and `cap stop` run only for the session that holds the one open `cap.claim`. Any other session is refused, and the refusal names the holder. An unclaimed or stale cap is claimed only with an explicit `--confirm`. The 30 s clock, `tick`, `logs` and `status` are outside the claim. The claim also names the holder's pane, self-declared like the session id; it is a record for an operator.
- **Two forms, one boundary.** The watcher is a standalone no-AI process. An on-demand coding-agent interface reads its report and discusses choices. The agent never runs on a clock; the watcher never calls a model.

**Out — and what keeps it out**

- **Not a worker.** No code, no check run, no judgement. *Kept out by:* no working directory, no credentials, no diff is ever read.
- **Not a dispatcher of work.** No task is dispatched and no agent is started without a named instruction; a command to start work still comes from knowledge. *Kept out by:* the tick path has no dispatch and no knowledge lookup for work. It reports and ranks.
- **Not an fs writer.** No task, no report, no fs claim, no review task. *Kept out by:* fs refuses every task write without a held claim, and cap never claims there.
- **Not autonomous over work.** The tick takes no action at all: it reports the change and ranks what is next. *Kept out by:* the clock path has no reaper, no agent seam and no launcher; every pane is human-owned; a blocked agent is never answered.
- **Not a store.** No database, no queue, no copy of the evidence. *Kept out by:* four kinds of state record in memstore and a local trace log.
- **Not a supervisor of workers.** launchd supervises cap; cap supervises nothing but its own clock. It keeps no worker alive, prompts none and reaps none. *Kept out by:* no prompt, no reap, no retry, no transcript read, no fs task write.
- **Not a scheduler with priorities.** No backlog, no memory between ticks except the cursor. *Kept out by:* a fixed rank and one act per instruction.
- **Not an author.** No task cards, no specs, no tools, no knowledge edits. *Kept out by:* the ask.
- **Not a reviewer.** The user and the agent judge the board; fs's `done` gate judges the work.

**Primary flow**

1. Every 30 s: one `fs status` over every project. No harness read.
2. Compare with `cap.cursor`. A task is *changed* when its hold state, its lease, or its newest report differs from the last snapshot. No change: nothing is written and nothing is reported.
3. Report the changes, then the task(s) cap would work on next, by rank.
4. That is the whole tick. No reap, no prompt, no notification, no `cap.round`, no `cap.question`, no `cap.action`: only the cursor is written, and only on a change.
5. The user names a task. cap searches memstore for kind `knowledge` describing how to dispatch that kind of work in that project.
6. A command is found: launch it detached in the task's project, write one `cap.act`, return. No command, or two candidates: write one `cap.question`, launch nothing.
7. The next tick reports whether a holder appeared and updates the record. No auto-retry.
8. cap holds nothing in fs: no task claim, no lease, no pane it owns. Its only claim is `cap.claim`, which names the session allowed to run its write verbs. It reads no pane: every pane is human-owned.

## Acceptance criteria

- **AC1 · One read, no dispatch on a tick.** Given two projects with open tasks, when a tick runs, then exactly one `fs status` call was made, no command from knowledge was launched, and no fs task state was written. The tick takes no other action; AC14 governs it.
- **AC2 · One record per event.** Given a changed board, when a tick runs, then at most one open `cap.cursor` exists, replaced only on change. Given one instruction, then exactly one `cap.act` exists for it.
- **AC3 · A stranger reconstructs the act.** Given the task id, a reader combines the fs row (holder, lease, last report) with the `cap.act` record (command, agent kind, knowledge id, time, observed result) and knows what happened. Neither source repeats the other.
- **AC4 · Confirmed means held.** Given a launch, when a later tick shows a holder, then the record is confirmed. When no holder appears, then the record stays unconfirmed and the report names it. cap never marks a task failed.
- **AC4a · A recipe is scoped to the projects it names.** Given a knowledge record with `cap.project:`, then it matches only tasks whose project is listed. Given no `cap.project:` marker, it matches every project. A task whose project no record names gets one `cap.question` and no command.
- **AC4b · A review inherits its parent's path.** Given a task with no `project_path` and a `parent_dev` in the same project, then cap launches it in the parent dev task's `project_path`. Given neither, then cap asks and launches nothing.
- **AC5 · Missing knowledge asks.** Given no knowledge record names a command for the act, when the user instructs the task, then one `cap.question` is written, no command is launched, fs is unchanged, and a second instruction for the same gap opens no second question.
- **AC6 · cap writes nothing in fs.** Given any tick or act, then fs holds no new task, report, claim or review task from cap, and cap never appears as a holder. A command cap runs may start an agent through fs; the `fs.launch` row it leaves is fs's own record of a process fs started, not a write by cap. The smallest refusal: any attempt by cap to write there.
- **AC7 · The rank holds.** Given one unheld review and one unheld dev task, the recommendation names the review first. Given dev tasks only, the oldest. A task with an unconfirmed act younger than 90 s is not recommended again. A review whose newest review report is `fail` or `blocked` is not recommended while its parent dev task has no `dev-done` newer than that verdict; with a newer `dev-done`, the review is recommended again. Given no `parent_dev`, the review is recommended.
- **AC8 · The instruction gate.** Given an instruction for a task launched less than 90 s ago, then nothing is launched, and the refusal names the earlier launch.
- **AC9 · Zero tokens on the clock.** Given a day of ticks, then no model call was made by the watcher, and the report is text.
- **AC10 · Fail closed.** Given an unreadable board or store, then the tick exits non-zero, names the cause, and launches nothing.
- **AC11 · The watcher is supervised.** Given the module is enabled, when `cap watch` exits, then launchd restarts it, and only one watcher runs.
- **AC12 · The interface controls only the watcher.** Given `cap status`, `cap start`, `cap stop`, or `cap logs`, then no task command runs, fs is unchanged, no knowledge is edited, and start and stop act on cap's own label alone.
- **AC13 · Every verb is machine-readable.** Given `--json`, then the verb prints JSON on stdout — one object per call, one per tick for `watch` — and exits 0 on success, 1 on failure, 2 on usage.
- **AC14 · The tick reports and takes no action.** Given any tick — a round that just closed, a review whose newest word is `fail` or `blocked`, a blocked or stalled agent, a pane fs launched that is still open, a claim with a pane — then cap reads the board once and writes at most one `cap.cursor`. It calls no `fs reap`, sends no pane prompt, nudge or notification, closes no pane, and writes no `cap.action`, `cap.round` or `cap.question`. The report names what changed and ranks what is next. Every pane is human-owned: cap never closes, prompts, claims or reaps one, and it never reads an agent's status.
- **AC19 · One claimant holds cap.** Given `cap act`, `cap start` or `cap stop`, then it runs only when the caller's session holds an open `cap.claim` whose 120 s lease is live; otherwise it exits non-zero, launches no command, touches no label, and the refusal names the holder and its expiry. Given no open claim, or a claim whose lease has lapsed, then `cap claim --session S [--pane P] --confirm` writes one claim whose records the pane when one is given; without `--confirm` nothing is written and the refusal names the state and any earlier holder. Given a live claim by another session, then no claim is written. The holder's `claim`, `act`, `start` and `stop` renew the lease. Given `cap status`, then it names the live holder, its pane and its expiry or, when no claim is live, the last one; it never takes the claim. `tick`, `watch` and `logs` never need a claim.

AC15–AC18 and AC20–AC22 described tier 1 and were retired with it. Their numbers are not reused.

## KPIs & failure signal

- **Good:** every actable task appears in a recommendation within two ticks (≤60 s); at least 70% of recommendations are acted on; the age of the oldest actable task falls week over week.
- **Clean:** cap writes no record but the cursor and the acts it was told to run; it touches no pane and no project. A pane's fate is the user's or fs's.
- **Actable:** a task cap could act on now. A review whose newest review report is `fail` or `blocked`, with no newer `dev-done` on its parent dev task, is not actable.
- **Measured from what exists:** fs rows give actable-since and held-at; the watcher's trace log gives recommendations and instructions. No telemetry, no counters in the store.
- **Off-switch: fewer than 30% of recommendations are acted on for two weeks.** Then the rank is wrong or the board is not the bottleneck, and cap is adding attention rather than saving it. The remedy is the rank or the knowledge, never more recommendations.
- **Second signal:** an actable task older than a week that cap has recommended and the user rejected twice — the rank and the user disagree about what matters.

## Non-functional requirements

- **N1 · Clock, not a wait.** A tick every 30 s; a tick returns in milliseconds; an actable change is reported within 60 s.
- **N2 · The clock costs no tokens.** The watcher's path has no model client. Tokens exist only in the on-demand agent conversation, and cap's part of it is bounded: resolve a command, run it, record it.
- **N3 · One board read, no reading of work.** One `fs status` per tick. cap reads no pane and no harness, and never reads a pane's text, a diff, or a transcript.
- **N4 · Bounded state.** One open record per task and per gap; the cursor is written only when the board changes. Ten times worse would turn memstore into a tick log and degrade every other project that shares the file.
- **N5 · Fail closed.** Unreadable board, store, or command means no act, no act record, and a non-zero exit naming the cause. The board is the tick's only input.
- **N6 · One watcher at a time, by convention.** launchd holds one `cap watch`; a start on a loaded agent does not add a second. A second watcher is otherwise safe but redundant; no lock is kept, and fs's claim is what arbitrates a duplicated launch.

## Assumptions & dependencies

| # | assumption | falsified by | then |
|---|---|---|---|
| A1 | fs starts agents (`dispatch`, `reap`); how to start one is knowledge, and cap runs the named command through its generic detached launcher. | knowledge names no command, or names two. | cap asks; it never falls back to a hard-coded launcher. |
| A2 | how to start a worker is knowledge, not code. Today it is herdr. | knowledge names no command, or names two. | cap asks; it never falls back to a hard-coded launcher. |
| A3 | memstore is the only store; cap owns no database. | cap needs state memstore cannot hold. | record it as state and name what is lost; no second store. |
| A4 | a locked spec doc is the contract, found by grep. | a task has no locked doc. | nothing: the doc is the user's input, not cap's. cap reads no doc and refuses only on an unreadable board, store, or command, or on missing or ambiguous knowledge. |
| A5 | a worker's health is what fs records: its holder, its lease and its reports. cap reads no harness. | cap needs a pane's agent state to report. | it does not: the board is the whole report; a human reads the panes. |
| A6 | a worker is prompted once and works; fs's 120 s lease is the worker's clock, not cap's. cap sends no prompt. | the worker blocks or asks. | the user answers; cap never polls or prompts a worker. |
| A7 | a merge is a worker's job, not the coordinator's. | no worker is free to merge. | the user merges and says so; cap records only what it launched. |
| A8 | builds are network-free; the flake builds a static binary. | a declared check needs the network. | the check fails and is reported once. |

## Data requirements

- **Inputs:** one `fs status` over every project; memstore rows filtered to kind `knowledge`; the task's `project_path`, or its parent dev task's when absent, for the launcher's working directory.
- **cap's state, kinds it owns, scope `cap:<project>`:**
  - `cap.act` — one open record per task: command, agent kind, knowledge id, launched-at, observed result.
  - `cap.question` — one open record per gap: what is missing, which task needs it, when.
  - `cap.cursor` — one open record: the last board snapshot (per open task: holder state, lease, newest report time, and its goal, so a task that leaves the board can still be named by goal). Written only when the board changes.
  - `cap.claim` — one open record in `cap:cap`: the session that holds cap's write verbs, its pane when the holder named one, and when its 120 s lease ends. Closed and rewritten on each holder write and on a confirmed takeover. The write verbs and `cap status` read it.
  - `cap.action` and `cap.round` are retired: closed history may still hold rows, and cap writes none.
- **The board has one source.** cap never reads `fs.*` rows through memstore; those rows are fs's own, and reading them beside knowledge is how a supervisor confuses a task with a fact.
- **The trace is a file, not a store.** One JSON line per tick and per act in cap's own log, rotated and deleted when large. It never gates a decision and cap never reads it.
- **Must survive:** the open `cap.act`, `cap.question` and `cap.claim` records, so a restart does not repeat an act or a question, and a restart does not free the claim of a session that still works. Nothing else.
- **Empty and edge:** a tick with no change writes nothing. A board with no actable task reports nothing. A task with no `project_path` uses its `parent_dev` task's path; with neither, it cannot be dispatched: cap writes one question naming it. A question closes when a knowledge record answers it. Every pane is human-owned: cap never closes, prompts or claims one, whatever its agent state, and a blocked agent is never answered.

## Rollback & recovery

- **Revert is cheap by construction:** cap writes nothing in fs and touches no pane, so stopping it leaves the board and every pane exactly as they were. Its records become inert history that nothing reads.
- **"Reverted" means:** no watcher runs, no command launches, no pane is touched, no question is raised, and no record is consulted. No migration, no cleanup.
- **The failure that would wreck it:** a broken command launched on every instruction. Each attempt leaves a pane and an agent that may burn tokens. The instruction gate and the absence of auto-retry are what bound it.
- **After a crash:** the watcher re-reads its open records. An act launched less than 90 s ago is not repeated; the gate survives because it is state, not memory.
- **An orphaned pane** — an agent that ended without fs closing its pane — is human-owned: cap never closes it, never prompts it and never claims it. A pane that never held an agent is the user's terminal, and an agent pane with no launch row stays visible to a human.
- **A bad knowledge record** is the other way this goes wrong. Its id is in every `cap.act` it caused, so the cause is one read away. The user corrects the record; cap never edits knowledge.
- **Fail closed:** an unreadable board or a refused store write ends the tick with an error and no act.

## Security & compliance

- **Secrets:** a record names an environment variable, never its value. No log line carries a token.
- **Destructive acts:** bounded. cap launches one command on an instruction and writes one record; a tick writes at most one cursor. It never closes a pane, never prompts one, never notifies, never reaps, never writes fs task state, merges nothing, confirms nothing.
- **Provenance:** the knowledge id is a field on the `cap.act` record. Nobody walks a link graph; the trace of what ran lives in cap's log.
- **The worker route:** a guard, by claim. Any agent may read `status`, `logs` and `tick`. Only the session holding the live `cap.claim` may run `act`, `start` or `stop`, and a takeover of an unclaimed or stale claim needs `--confirm`. The claim coordinates, it does not authenticate: a session id is self-declared, so the guard stops accidental parallel use, not a caller that lies.
- **Regulatory:** N/A — one user, one machine, local files, no telemetry, no network egress, no personal data.

## Verification plan

| requirement | proven by |
|---|---|
| AC1 one read, no dispatch on a tick | fake launcher and temp store: count `fs status` calls; no `fs dispatch`; no fs task write. |
| AC2 one record per event | row counts after a changed tick and after one instruction. |
| AC3 a stranger reconstructs | a fresh session reads one `cap.act` and the fs row and names command, knowledge id, outcome. |
| AC4 confirmed means held | fake launcher that claims late, then never: confirmed on a later tick, then reported unconfirmed. |
| AC4a recipe is project-scoped | two records, one scoped to a and one unscoped: a task in b matches only the unscoped one; a task in c with only the scoped record asks. |
| AC4b review inherits its path | a review with no path and a parent dev: launched in the parent's path; with neither: one question, no command. |
| AC5 missing knowledge asks | no knowledge: one question, no command, fs unchanged, no second question. |
| AC6 cap writes nothing in fs | `fs status` before and after: identical; no claim row from cap. |
| AC7 the rank holds | one review and one dev unheld: review first; dev only: oldest; unconfirmed act inside the gate: not recommended; a failed review with no newer parent `dev-done`: not recommended and the parent dev is; after a newer `dev-done`: the review is first. |
| AC8 the instruction gate | two instructions inside 90 s: one launch, the second refused with the earlier time. |
| AC9 zero tokens | the watcher path has no model client; a test asserts no call over a simulated day. |
| AC10 fail closed | an unreadable store: non-zero exit, no launch, no record. |
| AC11 watcher supervised | nix eval of the module: one agent, KeepAlive, ProgramArguments `cap watch`; fake launchctl in the CLI tests. |
| AC12 interface touches nothing | fake fs and a temp store: every verb run, no task command, no fs argv, no knowledge write. |
| AC13 JSON verbs | one JSON object per verb with `--json`; exit 0/1/2. |
| AC14 the tick reports and takes no action | fake board and temp store: a closed round, a failed review verdict, a blocked agent, an open fs-launched pane and a claim with a pane each yield a report naming the change and no `fs reap`, no prompt, no notification, no `cap.action`, `cap.round` or `cap.question`, and exactly one cursor. |
| AC19 one claimant holds cap | temp store: `act`, `start` and `stop` with no session, no claim, a foreign live claim, and a stale claim are each refused and name the holder; `claim` without `--confirm` writes nothing while unclaimed or stale, with it writes one, and a `--pane` is recorded and shown by `status`; a holder write renews the lease, and a second live session cannot take it. |
| N6 one watcher | fake launchctl: start on a loaded agent issues kickstart, not bootstrap; stop issues one bootout. |
| N1 clock | time a tick against a slow board fixture. |
| N3 no reading of work | the fake board records every call: one status read, no pane read, no harness read. |
| N4 bounded state | row count after ten unchanged ticks stays flat. |
| KPI precision | the trace log over two weeks answers the acted-on ratio. |
| independent check | one review task, in a session that did not write cap, reads this locked doc against the change and asks: can anything start work or touch a pane without an instruction. |
| manual, once | one tick on the real board with a real unheld task, observed in fs. |

Last reviewed: 2026-11-28 · cap
