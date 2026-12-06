# cap

cap is a memory keeper you talk to. It stores what you tell it in [memstore](https://github.com/IanLuo/memstore) and answers questions from that same file. memstore stays the store: one SQLite file, offline, shared with anything else that already uses it. cap does not keep a second database.

```text
$ cap "the deploy key lives in 1Password"
Remembered #1: the deploy key lives in 1Password

$ cap "where does the deploy key live?"
the deploy key lives in 1Password
(note #1)
```

With no arguments, cap talks one line at a time. End with `/quit`, or Ctrl-D.

## Remembering and asking

cap decides from the words:

- A statement is stored. `the deploy key lives in 1Password`
- A question is answered from the store. A question mark, a leading question word, `tell me` / `remind me`, or a request (`help me…`, `look up…`, `I wonder…`).
- Three words or fewer are a lookup. `deploy key` / `deploy key path`
- `hello`, `thanks`, and `help` are conversation. Nothing is written.

`cap remember …` and `cap ask …` force the choice. A leading instructional phrase (`remember that…`, `note:…`, `don't forget…`, `save:…`) is taken off before the fact is stored. Bare `note the…` / `save the…` keep those words.

Saying the same fact again does not write a second row.

A question searches the whole file, so a row written by the memstore CLI is an answer too. A keeper row cap writes is kind `note`, origin `cap`, in scope `cap` unless you name another scope. `cap recent` lists that scope. A working-history row is a declared kind in `cap:<project>`, written by `cap remember --project P --kind K` and read by `cap recall --project P`; the kinds and their rules are in `.agents/specs/usage.md`.

cap drops the question-shaped words first (`where`, `does`, `the`) and searches with what remains. memstore matches any shared stem; cap then keeps a row only when that row covers every content word. `live` covers `lives`. A question that only shares some of its words with a row is a miss.

## Working history

`cap remember --project P --kind K <words>` writes one working-history row in `cap:<project>`, and `cap recall --project P <words>` reads it back by word. A plain `cap remember <words>` with no project or kind stays the keeper's note. Rows the old verbs wrote (`cap.decision`, `cap.note`, …) are searchable again. Board-era `knowledge` recipes and the old machine kinds are not said back. The home-manager `cap watch` module is removed with the watcher.

A follow-up with nothing to search for, such as `where is it?`, uses the memory the previous turn just touched. That history lives in the process. cap does not store the conversation.

## A model, when you want one

With `XAI_API_KEY` or `CAP_API_KEY` set, cap sends the question and the memories it found to an OpenAI-compatible chat endpoint and prints the reply. The default is xAI's Grok API.

| Variable | Meaning | Default |
|---|---|---|
| `XAI_API_KEY` | key, used when `CAP_API_KEY` is unset | |
| `CAP_API_KEY` | key for any compatible endpoint | |
| `CAP_API_BASE` | API root; the client posts to `{base}/chat/completions` | `https://api.x.ai/v1` |
| `CAP_MODEL` | model name | `grok-4.7` |
| `MEMSTORE_DB` | the store file | `~/.memstore/memory.db` |
| `CAP_SCOPE` | scope new memories are written to | `cap` |

The model is asked to use only those memories. If the search found nothing, the model is not called. If the call fails, cap prints the memories themselves. `--no-model` does that even when a key is set. `--model NAME` overrides `CAP_MODEL`.

The key stays in the environment. It is sent only as the `Authorization` header, and cap refuses a redirect so the key is not forwarded.

## Commands

```text
cap                         talk, one line at a time
cap <words>                 say one thing
cap ask <words>             look something up
cap remember <words>        store something
cap remember --project P --kind K <words>
                            write one working-history row
cap recall --project P <words>
                            read a project's working history back
cap recent                  list this scope
cap help

--db PATH    store file
--scope NAME where new memories are written
--project P  working history: whose rows remember writes and recall reads
--kind K     working history: a declared kind (.agents/specs/usage.md)
--title T    working history: the row's title
--k N        how many memories an answer or recall may return (default 5)
--json       one JSON object per turn
--model NAME
--no-model
```

In a session, `/recent`, `/help`, and `/quit` are commands. Anything else is something you said.

Exit 0 on an answer, 1 when the store or the model configuration cannot be used, 2 on usage. A model that fails mid-answer still exits 0: the reply came from the store.

## Build

Go is not on the host `PATH` in the usual setup. The flake supplies Go 1.27.

```bash
nix develop --command sh -c 'test -z "$(gofmt -l cmd internal)" && go build ./... && go vet ./... && go test ./... -count=1'

nix build .
./result/bin/cap help
```

Dependencies are vendored (`vendorHash = null` in the flake). After a `go.mod` change:

```bash
nix develop -c sh -c 'GOPROXY=off GOFLAGS=-mod=mod go mod vendor'
```

Tests use a temporary store. They do not open `~/.memstore/memory.db` and they do not need a key.
