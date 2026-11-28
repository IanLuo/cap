<!-- specs:locked:ee4e4fa 2026-11-28 type=spec -->

## Link contract
- **upstream** (this doc relies on): spec.md
- **referrers** (must cite this when they change): AGENTS.md, ../../../skills/skills/cap/SKILL.md

# cap usage
Type: spec · Owner: cap · Area: how a session records and recalls its working history · Lock state: the marker above, nowhere else.

## Problem & who breaks

- A round's decisions exist only in the conversation, and compaction thins them. Three from 2026-11-27: the cursor scope split was re-asked after it was settled; the reap removal took three turns to pin; the watcher spec was re-locked because its text had drifted from the code.
- Who breaks: the user, in the next session, when the agent re-opens a call they already made.
- What exists holds none of it. `cap.round` (16 rows) records that a round ended — project, task, verdict, commit. `cap.act` records a launch. No row holds a choice, an alternative or a reason.
- The transcript is not a fallback: compaction replaces early turns with a summary, and the detail is gone mid-answer.

## Non-negotiable outcome

- Given a project name and a question in its own words, a fresh session with blank context and no transcript finds the round's decision — choice, alternative, why — in one search.
- Fail, without argument: a paraphrase needs a second query, or the answer has to be re-derived from code, a diff or a transcript.

## Scope in / out + primary flow

- Out: transcripts and chat logs. The store holds the conclusion, never the conversation.
- Out: tick-written memories. The tick has no model; it can only copy board state the board already holds, and a writer that cannot judge writes noise.
- Out, for now: semantic or embedding recall. memstore has the library path; the CLI never wires it. The trigger to revisit is under Assumptions.
- Out: multi-user or remote sync. One local SQLite file, one reader, no server.
- In: seven kinds, written by the session, each with aliases.
- In: the write and the read are cap's own commands, which refuse a row that breaks these rules — a habit alone validates nothing.
- In: recall by scope plus words, from the rows themselves.
- In: supersede on change, and one digest per round.
- Flow, the one path:
  1. A round ends — a commit, a locked doc, or a decision the user made.
  2. The session writes 1–8 rows to `cap:<project>`, each with a declared kind, at least one alias, and 1–3 sentences.
  3. A row that replaces an older one closes it with `superseded-by`. Nothing is edited.
  4. A later session searches or lists that scope before it answers anything about the past.
  5. On disagreement the newest row wins, and a locked doc beats any memory.

## Acceptance criteria

- Given a project with rows, a query in wording absent from the row's text hits it through the aliases, within `-k 5`, in one query.
- Given a superseded row, the result names it superseded and points at the newer id.
- Given a round that ended, at least one row in `cap:<project>` carries a kind this doc declares.
- Given a row whose kind is not declared, recall still shows it grouped under that kind. An unknown kind is never dropped.
- Given a memory that contradicts a locked doc, the reply follows the doc and says the memory is stale.
- Given a project with no rows, recall says there is no memory and does not guess.
- Given a row with no scope, no aliases, empty text, or an undeclared kind, the write is refused.

## KPIs & failure signal

- Hit rate: at least 8 of 10 questions about a past round answered from a row, not from re-reading code.
- No re-litigation: a decision that has a row is not asked again unless new evidence moved it.
- Failure signal: rows older than 30 days with no search hit. That says the kinds are too many or the aliases are wrong — the bet failed, not one kind.

## Non-functional requirements

- Recall: under 3 s, one search, from a blank session.
- Volume: at most 8 rows written per round.
- No secret, credential or transcript text in any row. A credential is a pointer, never content.
- Growth: under 5 MB a year added to the store file.
- Each number survives 10×: at 30 s or 10 searches recall stops happening; at 80 rows a round the store becomes a transcript by another name; one secret in the file is unrecoverable because `forget` is a soft hide; 50 MB a year outgrows the rows that carry meaning.

## Assumptions & dependencies

- memstore is the store. Invalidated if it gains a compact verb of different semantics, or is replaced.
- Search is lexical — FTS5 over stems, where any word matches — and made wording-tolerant by aliases. Invalidated if semantic recall lands; then R2's one search still holds, and the numbers above gain a model call per write and per search.
- The session writes; the tick never does. Invalidated if the tick gains a model.
- The user reads the reply, not the store. Invalidated if recall moves into a UI, which needs a surface section here.
- Trigger to wire the embedder into the memstore CLI: two recall misses that aliases could not fix.
- Dependency: memstore CLI verbs `put`, `search`, `recent`, `close`, `link`, `forget`, `stats`, and the `superseded-by` edge that `close` writes.

## Data requirements

- Fields: kind, scope `cap:<project>`, title (12 words or fewer), text (1–3 sentences, ending with its aliases), optional `ref` (a path or doc) and `parent` (the row it extends).
- `cap.session` — what a sitting did: task, outcome, commit. Lifetime: fixed.
- `cap.note` — a fact: a measurement, a state, a path. Lifetime: dated, may age.
- `cap.decision` — the choice, the alternative, and why. Lifetime: superseded by a later decision.
- `cap.judgment` — an appraisal, and what would change it. Lifetime: revisable.
- `cap.rule` — how to act: `must` or `prefer`, its why, and the session that taught it. Lifetime: until retired.
- `cap.todo` — agreed, not done. Lifetime: closes when done.
- `cap.question` — still open, deliberately. Lifetime: closes when answered.
- A new kind is a one-line declaration in this list, never code. A kind that falls out of use is retired here, not deleted, so its old rows still read.
- An alias is a word a future query would use and the text does not: the abbreviation, the other name, the verb. It is the text's last clause, written `aliases: a, b, c`. Example: text "cursor row moved to its own scope so one tick reads few rows. aliases: cursor bucket, cap:cursor, scope split".
- Aliases live in the text, never in `extra`: memstore's index covers `title` and `text` only, so an alias in `extra` is invisible to search. Verified 2026-11-28: a query on an alias in the text hits; a synonym nobody wrote returns an empty list.
- Rejected: no scope, empty text, a text with no alias clause, a kind not declared here.
- Defaulted: no title — the first sentence answers.
- Pointers are columns (`ref`, `parent`, `supersedes`), never a kind.
- What survives a crash: every row already written. A round's digest is written before any other side effect, as `cap.round` does today.

## Rollback & recovery

- Supersede only: a wrong row is replaced by a written one, then `close <old> <new>`, which writes `superseded-by`. Nothing is edited.
- A failed write is reported in the reply and not retried. The round still closes.
- A secret that reached a row: `forget` only on the user's word, and the reply says the bytes stay — `forget` is a soft hide, and 2,067 hidden cursor rows left 14 MB on disk.
- Why not delete: memstore content is immutable by design, and a correction that can be read back is worth more than a gap.
- Reverted means the newest row for a decision is the one in force; older rows stay readable as its history.

## Security & compliance

- No secret, credential or personal data in a row; a credential is a pointer to where it lives.
- No transcript text.
- One local SQLite file; no network, no server, no sync.
- Provenance is kind, scope and date — enough to judge a row, not to identify a person.
- N/A: no regulated data, one user, a local file.

## Verification plan

- Wording hit — a blank session, the project name and a paraphrase; count queries to the answer: one.
- Supersede — read a corrected pair back: the newer id, and the old marked superseded.
- Registry — a check over one scope's rows against the kinds declared here; an undeclared kind must still list.
- Doc wins — replay a known conflict: the reply follows the doc and calls the memory stale.
- Empty scope — a project with no rows: "no memory", no guess.
- Refused write — a row with no aliases, no scope, empty text, or an undeclared kind: refused.
- Numbers — `memstore stats` before and after a round: row count and byte delta recorded.
- This spec — `review-task` against it whenever a kind or a rule here changes.
