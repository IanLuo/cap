<!-- specs:locked:d231594 2026-12-06 type=spec -->

## Link contract
- **upstream** (this doc relies on): .agents/specs/spec.md
- **referrers** (must cite this when they change): AGENTS.md, README.md

# cap usage

Type: spec · Owner: cap · Area: what a stored row is, and how a sentence or a session becomes one · Contract date: 2026-12-06

## Problem & who breaks

- **A fact lives in the conversation.** A later session asks again, and the answer is reconstructed from whatever context survived. Keeper writes fix that for a spoken fact.
- **A round's decisions exist only in the conversation.** Compaction thins them. Three from 2026-11-27: the cursor scope split was re-asked after it was settled; the reap removal took three turns to pin; the watcher spec was re-locked because its text had drifted from the code.
- **Who breaks:** the user, in the next session, when the agent re-opens a call they already made.
- **The transcript is not a fallback:** compaction replaces early turns with a summary, and the detail is gone mid-answer.

## Non-negotiable outcome

- **A fact told once is in the answer to a later question** that uses its words, in one turn, from a fresh process.
- **Given a project name and a question in its own words,** a fresh session with blank context and no transcript finds the round's decision — choice, alternative, why — in one search.
- **Fail, without argument:** a paraphrase needs a second query, or the answer has to be re-derived from code, a diff or a transcript.

## Scope in / out + primary flow

**In**

- **Talking.** `cap` with no arguments reads a line at a time. `cap <words>`, `cap ask <words>`, and `cap remember <words>` are one turn.
- **A keeper write.** A statement is stored as one memstore row: kind `note`, origin `cap`, scope `cap` or `$CAP_SCOPE` or `--scope`.
- **Working history.** `cap remember --project P --kind K <words>` writes one declared row in `cap:<P>`. `cap recall --project P <words>` reads that project's rows back by word.
- **The two remembers are one verb.** With no `--project` and no `--kind`, `cap remember <words>` keeps the keeper meaning above. A project or kind makes it a working-history write, which then needs both.
- **Seven kinds, written by the session, each with aliases.** They are declared in Data requirements.
- **Recall by project plus words,** from the rows themselves.
- **Supersede on change.** A row that replaces an older one closes it; nothing is edited.

**Out**

- **A second database.** Kept out by one importer, `internal/memory`, and no other persistence.
- **Transcripts and chat logs.** The store holds the conclusion, never the conversation.
- **Tick-written or board-written memories.** The board watcher stays out of this doc. cap writes no board row here.
- **Editing a row.** memstore content is immutable. Closing the old row is `memstore close`.
- **Semantic or embedding recall, for now.** memstore has the library path; the CLI never wires it. The trigger to revisit is under Assumptions.
- **Multi-user or remote sync.** One local SQLite file, one reader, no server.

**Primary flow — a keeper turn**

1. Tidy whitespace and straighten a curly apostrophe.
2. Classify, unless `ask` or `remember` already forced the side. A question, a one- or two-word lookup, or a greeting writes nothing.
3. A statement: strip one leading remember-phrase, and if the same folded text is already in the top 50 search hits, say so and write nothing. Otherwise append one note.
4. A question: strip a leading request frame (`help me find…`, `look up…`, `I wonder…`) when present, drop the other question-shaped words, search the whole file, and keep only rows that cover every remaining content word — so `help me find the gate code` searches `gate code`, while `when is the show?` still searches `show`. No rows: say there is no memory. Rows and a model: phrase them. Rows and no model, or a model error: print the rows.

**Primary flow — working history**

1. A round ends — a commit, a locked doc, or a decision the user made.
2. The session writes 1–8 rows to `cap:<project>`, each with a declared kind, at least one alias, and 1–3 sentences.
3. A row that replaces an older one closes it with `superseded-by`. Nothing is edited.
4. A later session recalls that project before it answers anything about the past.
5. On disagreement the newest row wins, and a locked doc beats any memory.

## Acceptance criteria

**Keeper**

- Given a statement and a later question that shares its words, the answer contains the stored text. Proven by `TestTellThenAsk` and `TestCLITellThenAsk`.
- Given a question no row covers, the answer says there is no memory, no row is written, and the model is not called. Proven by `TestNoMemoryDoesNotInvent`.
- Given `cap remember <words>` with no `--project` and no `--kind`, exactly one keeper note is written in the keeper's scope, not a working-history row. Proven by `TestRememberWithoutFlagsStaysKeeper`.
- Given a statement, the model is not called. Proven by `TestModelIsNotCalledWhenRemembering`.

**Working history**

- Given a project with rows, a query in wording absent from the row's text hits it through the aliases, within `-k 5`, in one query. Proven by `TestRecallFindsAParaphraseByAliasAndStaysInProject`.
- Given a superseded row, recall returns it marked superseded. Proven by `TestRecallHidesMachineRecordsAndKeepsSupersededOnes`.
- Given a round that ended, at least one row in `cap:<project>` carries a kind this doc declares.
- Given a row whose kind is not declared, recall still shows it under that kind. An unknown kind already in the file is never dropped.
- Given a memory that contradicts a locked doc, the reply follows the doc and says the memory is stale.
- Given a project with no rows, recall says there is no memory and does not guess. Proven by `TestRememberAndRecallThroughTheCLI`.
- Given a row with no project, no aliases, empty text, or an undeclared kind, the write is refused. Proven by `TestRememberRefusesRowsRecallCouldNotFind` and `TestRememberRefusesIncompleteWorkingRows`.
- Given a machine record (`cap.act`, `cap.action`, `cap.claim`, `cap.cursor`, `cap.round`, or `knowledge`), recall does not return it. Proven by `TestRecallHidesMachineRecordsAndKeepsSupersededOnes`.

## KPIs & failure signal

- **Keeper good:** a fact told once is in the answer to a later question that uses its words, in one turn, from a fresh process.
- **Keeper clean:** a question writes nothing. A greeting writes nothing. A repeated fact writes nothing.
- **Hit rate:** at least 8 of 10 questions about a past round answered from a row, not from re-reading code.
- **No re-litigation:** a decision that has a row is not asked again unless new evidence moved it.
- **Failure signal:** rows older than 30 days with no search hit. That says the kinds are too many or the aliases are wrong — the bet failed, not one kind. For the keeper, the signal is a question answered with the wrong row or with a fact that was never stored.

## Non-functional requirements

- **Offline keeper.** With no key, cap opens a local file and makes no network call.
- **Recall:** under 3 s, one search, from a blank session.
- **Volume:** at most 8 working-history rows written per round.
- **No secret, credential or transcript text in any row.** A credential is a pointer, never content.
- **Growth:** under 5 MB a year added to the store file. Each number above survives 10×: at 30 s or 10 searches recall stops happening; at 80 rows a round the store becomes a transcript by another name; one secret in the file is unrecoverable because `forget` is a soft hide.
- **Fail closed.** An unreadable store exits non-zero, writes nothing, and does not create the store file.

## Assumptions & dependencies

- **memstore is the store.** Invalidated if it gains a compact verb of different semantics, or is replaced.
- **Search is lexical** — FTS5 over stems, where any word matches — and made wording-tolerant by aliases. Invalidated if semantic recall lands; then the one-search rule still holds, and the numbers above gain a model call per write and per search.
- **The session writes; the tick never does.** Invalidated if the tick gains a model.
- **The user reads the reply, not the store.** Invalidated if recall moves into a UI, which needs a surface section here.
- **The model phrases, and only phrases.** It sees only the current question and the rows search returned. Invalidated if the model is asked to invent or classify.
- **Trigger to wire the embedder into the memstore CLI:** two recall misses that aliases could not fix.
- **Dependency:** memstore CLI verbs `put`, `search`, `recent`, `close`, `link`, `forget`, `stats`, and the `superseded-by` edge that `close` writes.

## Data requirements

**A keeper note** is one memstore row:

| field | value |
|---|---|
| kind | `note` |
| origin | `cap` |
| scope | `cap`, or `$CAP_SCOPE`, or `--scope` |
| title | the first twelve words of the text, cut at eighty characters |
| text | the fact, with whitespace collapsed and a leading remember-phrase removed |

The text is stored as the person said it, after those steps. cap adds no aliases clause, no project prefix, and no summary.

**A working-history row** is one memstore row:

- **Fields:** kind, scope `cap:<project>`, title (12 words or fewer), text (1–3 sentences, ending with its aliases), optional `ref` (a path or doc) and `parent` (the row it extends).
- `cap.session` — what a sitting did: task, outcome, commit. Lifetime: fixed.
- `cap.note` — a fact: a measurement, a state, a path. Lifetime: dated, may age.
- `cap.decision` — the choice, the alternative, and why. Lifetime: superseded by a later decision.
- `cap.judgment` — an appraisal, and what would change it. Lifetime: revisable.
- `cap.rule` — how to act: `must` or `prefer`, its why, and the session that taught it. Lifetime: until retired.
- `cap.todo` — agreed, not done. Lifetime: closes when done.
- `cap.question` — still open, deliberately. Lifetime: closes when answered.
- **A new kind** is a one-line declaration in this list, never code. A kind that falls out of use is retired here, not deleted, so its old rows still read.
- **An alias** is a word a future query would use and the text does not: the abbreviation, the other name, the verb. It is the text's last clause, written `aliases: a, b, c`. Example: "cursor row moved to its own scope so one tick reads few rows. aliases: cursor bucket, cap:cursor, scope split".
- **Aliases live in the text, never in `extra`:** memstore's index covers `title` and `text` only, so an alias in `extra` is invisible to search. Verified 2026-11-28: a query on an alias in the text hits; a synonym nobody wrote returns an empty list.
- **Rejected:** no project, a project with a colon or space, empty text, a text with no alias clause, a kind not declared here.
- **Defaulted:** no title — the first sentence answers.
- **Pointers** are columns (`ref`, `parent`, `supersedes`), never a kind.

A recall returns rows from one project only, best first, up to `-k` (default 5). It searches the whole file and then keeps the project's rows, so another project's row cannot fill the window. A closed row comes back with its superseded mark; a machine record does not.

## Rollback & recovery

- **A wrong keeper fact:** say the corrected fact. It is a new row. The old row still matches until it is closed with memstore's `close`.
- **A wrong working-history row:** supersede only. A written row replaces it, then `close <old> <new>`, which writes `superseded-by`. Nothing is edited.
- **A failed write** is reported in the reply and not retried.
- **A secret that reached a row:** `forget` only on the user's word, and the reply says the bytes stay — `forget` is a soft hide, and 2,067 hidden cursor rows left 14 MB on disk.
- **Why not delete:** memstore content is immutable by design, and a correction that can be read back is worth more than a gap.
- **Reverted** means the newest row for a decision is the one in force; older rows stay readable as its history.

## Security & compliance

- No secret, credential or personal data in a row; a credential is a pointer to where it lives.
- No transcript text.
- One local SQLite file; no network, no server, no sync on the working-history path.
- The keeper's API key is an environment variable, sent only as the `Authorization` header. It is not written to the store, and a redirect is refused.
- Provenance is kind, scope and date — enough to judge a row, not to identify a person.
- N/A: no regulated data, one user, a local file.

## Verification plan

| requirement | proven by |
|---|---|
| keeper tell then ask | `TestTellThenAsk`, `TestCLITellThenAsk` |
| keeper miss invents nothing | `TestNoMemoryDoesNotInvent`, `TestASharedWordIsNotEnough` |
| plain remember stays a keeper note | `TestRememberWithoutFlagsStaysKeeper` |
| working row keeps the doc's shape | `TestRememberKeepsTheDocsShape`, `TestRememberAndRecallThroughTheCLI` |
| refused working row | `TestRememberRefusesRowsRecallCouldNotFind`, `TestRememberRefusesIncompleteWorkingRows` |
| recall by alias, one project | `TestRecallFindsAParaphraseByAliasAndStaysInProject` |
| superseded and machine rows | `TestRecallHidesMachineRecordsAndKeepsSupersededOnes` |
| empty project, no guess | `TestRememberAndRecallThroughTheCLI` |
| whole gate | `gofmt -l cmd internal` is empty; `go build ./...`; `go vet ./...`; `go test ./... -count=1` |

Run from a `nix develop` shell, or any Go 1.27 with the vendored tree.
