<!-- specs:contract:2026-12-05 type=spec -->

## Link contract

- **upstream** (this doc relies on): spec.md
- **referrers** (must cite this when they change): AGENTS.md, README.md

# cap usage

Type: spec · Owner: cap · Area: what a spoken memory is, and how a sentence becomes one · Contract date: 2026-12-05

## The row

A memory cap writes is one memstore row:

| field | value |
|---|---|
| kind | `note` |
| origin | `cap` |
| scope | `cap`, or `$CAP_SCOPE`, or `--scope` |
| title | the first twelve words of the text, cut at eighty characters |
| text | the fact, with whitespace collapsed and a leading remember-phrase removed |

cap writes no other kind. It reads every kind. A `decision` put with the memstore CLI is an answer to a question that shares its words.

These kinds are machine records from earlier cap, and search does not say them back: `cap.act`, `cap.action`, `cap.claim`, `cap.cursor`, `cap.round`. A closed row is not said back either. Both stay in the file.

## How a sentence becomes a row

1. Collapse whitespace. Straighten a curly apostrophe.
2. If the line is a question, a one- or two-word lookup, or a greeting, write nothing. The rules are in spec.md.
3. If it starts with a remember-phrase, drop the phrase. The phrases are `remember`, `please remember`, `note`, `save`, `don't forget`, `do not forget`, and `keep in mind`, each with the `that` / `to` / `:` forms the code lists.
4. If nothing is left but `that`, `this`, `it`, or `to`, write nothing and ask what to remember.
5. If the top 50 search hits already contain the same text, ignoring case, write nothing and name that row.
6. Otherwise append the note. The reply is `Remembered #<id>: <text>`.

The text is stored as the person said it, after those steps. cap does not add an aliases clause, a project prefix, or a summary.

## How a question becomes an answer

1. Take out the question-shaped words (`where`, `does`, `the`, and the rest of the stop list in `Classify`'s file).
2. If nothing remains, and the previous turn of this process had memories, borrow up to twelve words from those. If nothing remains and there is no previous memory, there is no search.
3. Search the whole file. The store matches any shared stem, then cap keeps a row only when it covers the question's words: all of them when there are one or two, a majority when there are more. `live` covers `lives`. Keep up to `-k` rows (default 5), best first.
4. No rows: `I don't have a memory about that.`
5. Rows, and no model: print the text and `(<kind> #<id>)`. Several rows are numbered.
6. Rows, and a model: the model is given the question and those rows and told to use no other facts. Its text is the reply. If it fails, step 5 is the reply.

## What is refused

- Empty text, from the store and from cap.
- A remember-phrase with no fact after it.
- A second copy of a fact already in the dedupe window.
- A write when the file cannot be opened or the put fails. The reply is an error, not `Remembered`.

## What cap does not do to a row

cap does not update, close, or forget. A correction is a new sentence, which is a new row. Retiring the old row is `memstore close`. Hiding a secret that was stored is `memstore forget`, and the bytes remain, which is memstore's rule.

A secret is stored like any other sentence. cap does not detect one.
