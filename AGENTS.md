# AGENTS.md — cap

## Intent

cap is a memory keeper you talk to. It uses memstore (one SQLite file) and does not replace it. A statement is stored. A question is answered from what the file holds. With an API key, an OpenAI-compatible chat model phrases that answer. Without one, cap prints the memories themselves.

## How to run / build / test

`go` is not on the host PATH. The flake supplies Go 1.27.

```bash
nix develop --command sh -c 'test -z "$(gofmt -l cmd internal)" && go build ./... && go vet ./... && go test ./... -count=1'

nix build .
./result/bin/cap "the deploy key lives in 1Password"
./result/bin/cap "where does the deploy key live?"
```

Tests open a temporary memstore file. They need no network and they never touch `~/.memstore/memory.db`.

`MEMSTORE_DB` names the store (default `~/.memstore/memory.db`). `CAP_SCOPE` names the scope new rows are written to (default `cap`). `XAI_API_KEY` or `CAP_API_KEY` turns on phrasing. `CAP_API_BASE` (default `https://api.x.ai/v1`) and `CAP_MODEL` (default `grok-4.7`) select the endpoint. `--no-model` leaves phrasing off.

## Hot invariants

- **memstore is the store.** `internal/memory` is the only package that imports it. cap keeps no second database and does not reimplement search.
- **The words decide, not the model.** `Classify` is a pure function. The same utterance remembers or asks with or without a key. `cap remember` and `cap ask` force it.
- **An answer comes from rows.** The model, when configured, only phrases memories `Search` already returned. An empty search does not call the model. A model error prints those memories and still exits 0.
- **A missing key is the normal offline path.** No key, no client, no network. The key is an environment variable, sent only as the `Authorization` header, never written to the store, and a redirect is refused.
- **Writes are notes.** A spoken memory is kind `note`, origin `cap`, in the configured scope. Content is immutable: a repeat of the same text (folded) is the existing row, and a changed fact is a new row. cap does not close, forget, or edit.
- **Working history has its own verbs.** `cap remember --project P --kind K` writes a declared kind in `cap:<P>` and requires an `aliases:` clause; `cap recall --project P` reads it back by word. usage.md declares the seven kinds. A plain `cap remember` with no project or kind stays the note path above.
- **Questions read the whole file.** Scope limits `cap recent` and new writes, not search. Closed rows, board-era `knowledge`, and the old machine kinds `cap.act`, `cap.action`, `cap.claim`, `cap.cursor`, and `cap.round`, are not said back. An answer covers every content word of the question.
- **The conversation is not stored.** A few prior turns stay in the process so `where is it?` can search. The model sees only the current question and the retrieved rows.
- **Fail closed.** An unreadable store, or a key whose API base is not a URL, exits 1, writes nothing, and does not create the store file. There is no fallback file and no retry.

## Architecture

```text
cmd/cap/           CLI: one-shot, a line session, flags, exit codes
internal/keeper/   one turn: classify, remember, ask, phrase
internal/memory/   the only memstore importer: put, search, recent, remember, recall
internal/llm/      OpenAI-compatible chat completions; absent without a key
vendor/            memstore and pure-Go sqlite, committed
```

The model interface is `llm.Completer`. The default client posts to `{CAP_API_BASE}/chat/completions`. Another host that speaks that shape is a base URL and a key, not a new package.

## Deeper docs

- `.agents/specs/spec.md` — what cap must do.
- `.agents/specs/usage.md` — what a stored row is, and how a sentence becomes one.
- `README.md` — how to talk to it.
