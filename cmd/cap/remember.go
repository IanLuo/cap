package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/IanLuo/cap/internal/memory"
)

// rememberJSON is one written row: enough for the caller to cite it later.
type rememberJSON struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Scope string `json:"scope"`
}

// recallRow is one hit as an agent reads it: kind, title, text, and whether a
// later row superseded it.
type recallRow struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Closed bool   `json:"superseded"`
}

type recallJSON struct {
	Project string      `json:"project"`
	Scope   string      `json:"scope"`
	Query   string      `json:"query"`
	Rows    []recallRow `json:"rows"`
}

// rememberCmd writes one working-history row. The doc's rules are checked by
// the store, so a row recall cannot find is refused here, not discovered
// later. A plain `cap remember <words>` never reaches this: with no project
// or kind it is the keeper's own remember.
func rememberCmd(o options, stdout, stderr io.Writer) int {
	text := strings.Join(strings.Fields(o.text), " ")
	if o.project == "" || o.kind == "" || text == "" {
		fmt.Fprint(stderr, "cap: remember needs --project, --kind and the text\n")
		return 2
	}
	store, err := memory.Open(o.db)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	defer store.Close()

	id, err := store.Remember(o.project, o.kind, o.title, text)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	scope := memory.Scope(o.project)
	if o.json {
		return writeJSON(stdout, stderr, rememberJSON{ID: id, Kind: o.kind, Scope: scope})
	}
	fmt.Fprintf(stdout, "remembered %d in %s\n", id, scope)
	return 0
}

// recallCmd reads a project's rows back by word. No hit is an answer, not an
// error: the caller is told there is no memory rather than left guessing.
func recallCmd(o options, stdout, stderr io.Writer) int {
	query := strings.Join(strings.Fields(o.text), " ")
	if o.project == "" || query == "" {
		fmt.Fprint(stderr, "cap: recall needs --project and the words to search\n")
		return 2
	}
	store, err := memory.Open(o.db)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	defer store.Close()

	rows, err := store.Recall(o.project, query, o.k)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	scope := memory.Scope(o.project)
	if o.json {
		out := recallJSON{Project: o.project, Scope: scope, Query: query, Rows: make([]recallRow, 0, len(rows))}
		for _, r := range rows {
			out.Rows = append(out.Rows, recallRow{ID: r.ID, Kind: r.Kind, Title: r.Title, Text: r.Text, Closed: r.Closed})
		}
		return writeJSON(stdout, stderr, out)
	}
	if len(rows) == 0 {
		fmt.Fprintf(stdout, "no memory in %s for %q\n", scope, query)
		return 0
	}
	for _, r := range rows {
		mark := ""
		if r.Closed {
			mark = " · superseded"
		}
		fmt.Fprintf(stdout, "%d  %s%s  %s\n    %s\n", r.ID, r.Kind, mark, r.Title, r.Text)
	}
	return 0
}
