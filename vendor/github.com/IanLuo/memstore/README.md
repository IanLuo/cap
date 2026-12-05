# memstore

A portable memory store. One SQLite file holds every memory, so knowledge crosses
the session and the repo boundary.

The store is single user, local and offline. `serve` exposes a read-only view on
the loopback interface only; it never writes a memory and never listens on a
network address.

## Verbs

```
put -kind KIND [-scope S] [-title T] [-extra E] [-origin O] [-origin-id ID]
    [-ref R] [-fs-node N] [-ts RFC3339] [TEXT...]
                                                append a memory; TEXT from args or stdin
get ID                                          one memory, as JSON
search [-k N] QUERY...                          matching memories, as JSON, best first
close ID [REPLACED_BY]                          close a memory; optionally retired in favour of another
forget ID                                       hide a memory (soft delete; its bytes remain)
recent [-k N] [SCOPE...]                        newest memories first, as JSON
link FROM REL TO                                record an edge; the walk surfaces superseded-by / found-by
stats                                           the store's shape: counts, file bytes, ts bounds, live rows per scope
serve [-port N]                                 read-only web view on 127.0.0.1 (default port 8765)
```

The store is `$MEMSTORE_DB`, or `~/.memstore/memory.db` when that is unset.

```bash
memstore put -kind decision "search returns best first"
memstore search -k 5 "which result ranks best"   # shares the stem "best" — returns the row
memstore search -k 5 "how are results ordered"   # zero shared stems — prints []
```

The first search shares a stem with the memory and returns it. The second shares
none, and `search` is lexical — **no embedder exists anywhere in this project** —
so zero overlap returns `[]`. That is the limit below, not a failure.

## The view

```bash
memstore serve                 # http://127.0.0.1:8765
memstore serve -port 8790
```

Four views over the same file:

- **Projects & tasks** — recent records from `recent -k N [SCOPE]`. Shows the
  stored kind and status; it does not infer project health or task completion.
- **Agent retrieval** — exact results from `search -k N QUERY`, with their
  memstore order. This does not show whether an agent ran the query or received
  those memories. Prompt, context-window and provider-cache state are unavailable.
- **Memory search** — the same `search` operation to inspect memories directly.
- **Store status** — live values from `stats`, separated from static limits.

Open a record to read it with `get ID`. Every view uses the same public memstore
methods as a CLI caller. The server adds no query or database interface. It is
read-only: GET and HEAD, loopback `Host` only, no CORS, no external assets, and
`Cache-Control: no-store`. It never opens SQLite itself.

## Test

`go` is not on `PATH`; the flake supplies Go 1.27. From the repo root:

```bash
nix develop --command go test ./...
nix develop --command go build ./...
nix develop --command go vet ./...
nix develop --command gofmt -l cmd *.go web/*.go   # vendor/ is third-party; only gofmt walks it
```

The NFR benchmark is `nix develop --command go run ./cmd/bench`.

## Install

The flake publishes `packages.default`, built from the vendored tree.

```bash
nix profile install .#default
# or, without installing:
nix build .#default && ./result/bin/memstore
```

`devShells.default` stays available: `nix develop` enters a shell with `go` and `gopls`.

## Limits

These are not caveats to read past; they bound what the store can do.

- **Recall is lexical.** `search` is bm25 over a porter-stemmed index, OR-joined
  across the query's terms. `gate` reaches `gates`, and a query with one matching
  token of five still ranks the row. **No embedder exists anywhere in this
  project**, so a query that shares zero stems with a memory returns nothing.
  There is no search by meaning.
- **`forget` is one-way.** It sets `deleted_at`; no verb restores it. A mistaken
  `forget` needs raw SQL.
- **`schema_version` is 6.** `Open` upgrades an older file: a v2/v3 file has its
  FTS index rebuilt, v4 → 5 adds the unique index over `(origin, origin_id)`, and
  v5 → 6 adds `idx_memory_scope_recent`, which serves a scope listing's predicate
  and its sort order in one index. A v1 file is refused rather than read as 1970.
- **Content is immutable.** Only `status`, `deleted_at` and `tier` change after a
  `put`. A correction is a new row plus `close`, never an update.
- **One writer at a time.** One local file, no network service. `serve` is a
  read-only opener on loopback: it cannot write, and it shows candidate memories
  rather than what any agent was actually given.
