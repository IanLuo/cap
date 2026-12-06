<!-- specs:locked:d231594 2026-12-06 type=spec -->

## Link contract
- **upstream** (this doc relies on): none
- **referrers** (must cite this when they change): .agents/specs/usage.md, AGENTS.md, README.md

# Spec — cap: a memory keeper you talk to

Type: spec · Owner: cap · Contract date: 2026-12-05

This document is the contract. It replaces the previous one. The program stores what a person says and answers from memstore.

## Problem & who breaks

- **Who:** one person, talking to a machine that should still know the fact tomorrow.
- **Break — the fact lives in the conversation.** A later session asks again, and the answer is reconstructed from whatever context survived.
- **Break — a second store.** A keeper that keeps its own file drifts from the memstore file everything else already uses.
- **Cost of doing nothing:** the fact has to be said again, or it is written somewhere the next question does not look.

## Non-negotiable outcome

- **Told a fact, cap stores it in memstore. Asked about it, cap says it back from that file.**
- Falsifiable: a fresh process, the same file, the question in different words, and the fact is in the answer. With no API key the answer is the stored text. With a key the answer is phrased from those rows, and an empty search does not become a guessed fact.

## Scope in / out + primary flow

**In**

- **Talking.** `cap` with no arguments reads a line at a time. `cap <words>`, `cap ask <words>`, and `cap remember <words>` are one turn.
- **A decision that does not need a model.** A statement is stored. A question is answered. One or two words are a lookup. A greeting stores nothing. The rules are `Classify`, and they are the same with or without a key.
- **memstore as the file.** Reads and writes go through the memstore library. Search is the store's lexical search. A question looks at every scope. A keeper write lands in the configured scope, default `cap`, as kind `note`, origin `cap`.
- **Working history.** `cap remember --project P --kind K <words>` writes one declared kind in `cap:P`, and `cap recall --project P <words>` reads it back. usage.md is that contract. `cap remember <words>` with no project or kind keeps the keeper meaning above.
- **A pluggable phraser.** When a key is set, cap posts the question and the retrieved rows to an OpenAI-compatible chat endpoint. The default root is `https://api.x.ai/v1` and the default model is `grok-4.7`. Another endpoint is `CAP_API_BASE`, `CAP_API_KEY`, and `CAP_MODEL`.
- **A retrieval answer.** No key, `--no-model`, an empty completion, or a failed call: print the rows. The call is not retried.

**Out**

- **A second database.** Kept out by one importer, `internal/memory`, and no other persistence.
- **A model that decides what is true.** Kept out by searching first. The model sees only the rows that came back, and it is not called when none did. Remembering does not call it.
- **Editing a row.** Kept out by memstore: content is immutable. cap does not close, forget, or update. A changed fact is a new row. Closing the old one is memstore's `close`.
- **A stored transcript.** Kept out by writing a row only for a statement. A few prior turns sit in the process so a follow-up with no words of its own can search.
- **A network call with no key.** Kept out by building no client.

**Primary flow**

1. Read one utterance. Tidy whitespace.
2. Classify it, unless `ask` or `remember` already forced the side.
3. A statement: strip a leading remember-phrase, and if the same folded text is already in the top search hits, say so and write nothing. Otherwise append one note.
4. A question: drop the question-shaped words, search, and answer from the hits. No hits: say there is no memory. Hits and a model: ask the model to phrase them. Hits and no model, or a model error: print the hits.
5. A greeting: reply, write nothing.

## Acceptance criteria

- **AC1 · Tell, then ask.** Given a statement and a later question that shares its words, the answer contains the stored text. Proven by `TestTellThenAsk` and `TestCLITellThenAsk`.
- **AC2 · A miss invents nothing.** Given a question no row covers, the answer says there is no memory, no row is written, and the model is not called. Every content word must be covered after a leading request frame is stripped: `where is the zircon key?` does not answer with a different key; `where does the deploy key live?` does not answer from a row that only shares `live` and `key`; `help me find the gate code` still finds a stored gate-code fact; and `when is the show?` still finds a fact whose subject is `show`. Proven by `TestNoMemoryDoesNotInvent`, `TestASharedWordIsNotEnough`, `TestMajorityOfStemsIsNotEnough`, `TestRequestShapedQuestionsFindStoredFacts`, `TestRequestWordAsSubjectIsSearchable`, `TestRequestWordAsSubjectDoesNotWiden`, and `TestPronounWithNoHistoryIsAMiss`.
- **AC3 · A greeting is not a memory.** Given `hello`, no row is written. Proven by `TestGreetingStoresNothing`.
- **AC4 · No key means the stored text.** Given no key, the answer cites the row (`note #<id>`) and no client is built. `--no-model` does the same when a key is present. Proven by `TestTellThenAsk`, `TestNoModelBuildsNoClient`, `TestCLINoModelDoesNotComplain`.
- **AC5 · The model phrases, and only phrases.** Given hits and a model, the reply is the model's text and the request contains the memory and the question. Given a model error, the reply is the stored text and the turn still succeeds. Given a statement, the model is not called. Proven by `TestModelPhrasesHits`, `TestModelErrorFallsBack`, `TestModelIsNotCalledWhenRemembering`.
- **AC6 · The key stays out of the store and the error.** The request sends it as the `Authorization` header and not in the body. An error does not contain it. A redirect is refused. Proven by `TestClientSendsOpenAIChatCompletion`, `TestClientOmitsTheKeyFromErrors`, `TestClientRefusesARedirect`.
- **AC7 · One row for one fact.** Given the same fact twice, including once under a remember-phrase, one row exists and the second reply names the first id. Proven by `TestDuplicateStatement`.
- **AC8 · Scope limits writes, not questions.** A question returns a row from another scope. A write lands in the keeper's scope. Proven by `TestQuestionSearchesEveryScope`, `TestWritesLandInTheKeeperScope`, `TestCLIScopeFromEnv`.
- **AC9 · Retired rows are not answers.** A closed row is not returned. A machine row of kind `cap.act`, `cap.action`, `cap.claim`, `cap.cursor`, `cap.round`, or `knowledge` is not returned. Another kind, such as `decision`, is. Proven by `TestSearchFindsAStemAndSkipsClosedAndMachineRows`.
- **AC10 · Fail closed.** An unreadable store, or a key with a base that is not an http URL, exits non-zero, writes nothing, and does not create the store file. Proven by `TestUnreadableStoreFailsClosed`, `TestCLIBadStore`, `TestCLIBadModelConfigFailsBeforeAWrite`.
- **AC11 · The instruction is not the fact.** `note: the meeting is at noon` is stored as `the meeting is at noon`. Bare `note the time…` keeps the word `note`. `remember that` with nothing after it stores nothing. Proven by `TestRememberPrefixStripped`, `TestBareNoteIsNotStripped`, `TestEmptyRememberAsksWhat`.
- **AC12 · Short lines and requests are lookups.** Three words or fewer ask. A request verb (`help me…`, `look up…`, `I wonder…`) asks. `cap ask` on a longer line also asks and writes nothing. Proven by `TestClassify`, `TestRequestShapedLinesAsk`, `TestCLIAskForcesALookup`.
- **AC13 · Working history is its own verb.** Given `cap remember` with no `--project` and no `--kind`, one keeper note is written in the keeper's scope. Given `--project` and `--kind`, one declared working-history row is written in `cap:<project>`, and `cap recall --project` finds it by word. The rules and kinds are usage.md. Proven by `TestRememberWithoutFlagsStaysKeeper`, `TestRememberAndRecallThroughTheCLI`, and `TestRememberRefusesIncompleteWorkingRows`.

## KPIs & failure signal

- **Good:** a fact told once is in the answer to a later question that uses its words, in one turn, from a fresh process.
- **Clean:** a turn that asks writes nothing. A turn that greets writes nothing. A repeated fact writes nothing.
- **Off-switch:** questions come back with the wrong row, or with a fact that was never stored. The remedy is the classifier or the search words, not a second store and not a model that answers from its own weights.

## Non-functional requirements

- **N1 · Offline.** With no key, cap opens a local file and makes no network call.
- **N2 · One file.** The file is memstore's, mode as memstore sets it. cap adds no schema.
- **N3 · The clock is the turn.** There is no background loop. A model call gives up after 30 seconds.
- **N4 · The key is not durable.** It is read from the environment for the process and held for the request. It is not logged on purpose, and errors run it through redaction.
- **N5 · Fail closed.** Store failure and a broken endpoint configuration exit 1 with no success line. There is no second path that writes somewhere else.

## Assumptions & dependencies

| # | assumption | falsified by | then |
|---|---|---|---|
| A1 | memstore's `Put`, `Search`, and `Recent` are the storage API, and search is lexical (stemmed, any shared word). | the library drops or renames them, or search starts requiring an embedder. | follow the library. cap does not grow its own index. |
| A2 | The person states facts and asks questions in the shapes `Classify` names. | a shape they use is stored when they meant to ask, or the reverse. | change `Classify` and its tests. Do not move the decision into the model. |
| A3 | Phrasing is an OpenAI chat-completions response: `choices[0].message.content` as text. | the default host drops that shape. | point `CAP_API_BASE` at a host that still speaks it, or change the client. The retrieval path keeps working. |
| A4 | One person, one local file. | a second writer needs a server. | that is memstore's problem. cap does not add one. |

## Data requirements

The row shape is usage.md. A keeper row is kind `note` in the keeper's scope. A working-history row is a declared kind in `cap:<project>`, with the seven kinds and the alias rule that usage.md defines. What this spec adds: a turn's reply is text on stdout, or one JSON object with `--json` (`intent`, `answer`, and the memories used). Exit 0 answers, exit 1 cannot use the store or the endpoint configuration, exit 2 is usage.

A follow-up that has no content words borrows words from the memories the previous turn of this process stored or found. The borrowed list is capped at twelve words. The process keeps six turns. None of that is written.

Dedupe compares the folded text with the top 50 search hits. It is not a unique index. Past that window a file already full of the same words can hide the original, and a second row can be written.

## Rollback & recovery

- **Stop using it.** The file remains a memstore file. Rows cap wrote are ordinary notes. Nothing else was changed.
- **A wrong fact.** Say the corrected fact. It is a new row. The old row still matches until it is closed with memstore's `close`. cap will then stop saying the closed one.
- **A secret in a row.** cap stores it like any other fact. Removing it is memstore's `forget`, which hides the row and leaves the bytes.

## Security & compliance

- The store is a local file. cap opens whatever path it was given, or memstore's default.
- The API key is an environment variable. The client posts it as a bearer token to the configured host and refuses redirects.
- cap does not redact what a person says. A secret told to cap is in the file.
- One user, one machine, no telemetry. The only network call is the optional completion.

## Verification plan

| requirement | proven by |
|---|---|
| AC1 tell then ask | `go test ./internal/keeper/ -run TestTellThenAsk` and `./cmd/cap/ -run TestCLITellThenAsk` |
| AC2 a miss invents nothing | `TestNoMemoryDoesNotInvent`, `TestASharedWordIsNotEnough`, `TestMajorityOfStemsIsNotEnough`, `TestRequestShapedQuestionsFindStoredFacts`, `TestRequestWordAsSubjectIsSearchable`, `TestRequestWordAsSubjectDoesNotWiden`, `TestPronounWithNoHistoryIsAMiss` |
| AC3 a greeting stores nothing | `TestGreetingStoresNothing` |
| AC4 no key means the stored text | `TestTellThenAsk`, `TestNoModelBuildsNoClient`, `TestCLINoModelDoesNotComplain` |
| AC5 the model only phrases | `TestModelPhrasesHits`, `TestModelErrorFallsBack`, `TestModelIsNotCalledWhenRemembering` |
| AC6 the key stays out | `TestClientSendsOpenAIChatCompletion`, `TestClientOmitsTheKeyFromErrors`, `TestClientRefusesARedirect` |
| AC7 one row for one fact | `TestDuplicateStatement` |
| AC8 scope | `TestQuestionSearchesEveryScope`, `TestWritesLandInTheKeeperScope` |
| AC9 retired rows | `TestSearchFindsAStemAndSkipsClosedAndMachineRows` |
| AC10 fail closed | `TestUnreadableStoreFailsClosed`, `TestCLIBadStore`, `TestCLIBadModelConfigFailsBeforeAWrite` |
| AC11 the instruction is not the fact | `TestRememberPrefixStripped`, `TestBareNoteIsNotStripped`, `TestEmptyRememberAsksWhat` |
| AC12 short lines and requests are lookups | `TestClassify`, `TestRequestShapedLinesAsk`, `TestCLIAskForcesALookup` |
| AC13 working history is its own verb | `TestRememberWithoutFlagsStaysKeeper`, `TestRememberAndRecallThroughTheCLI`, `TestRememberRefusesIncompleteWorkingRows` |
| format, vet, tests | `gofmt -l cmd internal` is empty; `go vet ./...`; `go test ./... -count=1` |

Run from a `nix develop` shell, or any Go 1.27 with the vendored tree.
