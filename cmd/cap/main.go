// Command cap is a memory keeper. You talk to it; it stores a statement in
// memstore and answers a question from what that file holds. With an API key
// it asks an OpenAI-compatible chat model to phrase the answer. Without one
// it prints the memories themselves.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/IanLuo/cap/internal/keeper"
	"github.com/IanLuo/cap/internal/llm"
	"github.com/IanLuo/cap/internal/memory"
)

// The compiler checks the real store against the seam the keeper talks to.
var _ keeper.Store = (*memory.Store)(nil)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Environ()))
}

const shortUsage = `usage: cap [<words>]
       cap ask <words>
       cap remember <words>
       cap remember --project P --kind K <words>
       cap recall --project P <words>
       cap recent
       cap help
`

const helpText = `cap is a memory keeper. You talk to it. A statement is stored in memstore,
and a question is answered from what that file holds.

  cap                         talk, one line at a time
  cap <words>                 say one thing
  cap ask <words>             look something up
  cap remember <words>        store something
  cap remember --project P --kind K <words>
                              write one working-history row
  cap recall --project P <words>
                              read a project's working history back
  cap recent                  list what this scope holds

A statement is stored. A question — a question mark, a leading question word,
or a request (help me…, look up…) — is answered from the store. Three words
or fewer are a lookup. hi, thanks, and help are neither, and nothing is written.

  --db PATH       store file (default $MEMSTORE_DB or ~/.memstore/memory.db)
  --scope NAME    where new memories are written (default cap, or $CAP_SCOPE)
  --project P     working history: whose rows remember writes and recall reads
  --kind K        working history: one of the seven kinds in .agents/specs/usage.md
  --title T       working history: the row's title; the first sentence is the default
  --k N           how many memories an answer, or recall, may return (default 5)
  --json          print one JSON object per turn
  --model NAME    model that phrases answers (default $CAP_MODEL or grok-4.7)
  --no-model      answer from the store even when a key is set

A working-history row ends with its aliases: 'aliases: a, b, c'. The store
refuses a row with no alias, no project, empty text, or an undeclared kind,
because that is the row recall cannot find. With no --project and no --kind,
"cap remember" writes an ordinary keeper note.

With $XAI_API_KEY or $CAP_API_KEY, answers are phrased by an OpenAI-compatible
chat endpoint ($CAP_API_BASE, default https://api.x.ai/v1). With no key, cap
prints the memories themselves. The key stays in the environment.

In a session, /recent lists the scope, /help prints this, and /quit ends it.
`

type options struct {
	db       string
	scope    string
	scopeSet bool
	model    string
	k        int
	json     bool
	noModel  bool
	help     bool
	verb     string
	text     string
	project  string
	kind     string
	title    string
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	o, err := parse(args)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n\n%s", err, shortUsage)
		return 2
	}
	if o.help || o.verb == "help" {
		fmt.Fprint(stdout, helpText)
		return 0
	}
	if (o.verb == "ask" || o.verb == "remember") && strings.TrimSpace(o.text) == "" {
		fmt.Fprintf(stderr, "cap: %s needs the words\n\n%s", o.verb, shortUsage)
		return 2
	}
	if (o.verb == "recent" || o.verb == "chat") && strings.TrimSpace(o.text) != "" {
		fmt.Fprintf(stderr, "cap: %s takes no text\n\n%s", o.verb, shortUsage)
		return 2
	}

	// Working history is its own path. A project or kind makes a remember a
	// declared row in cap:<project>; with neither, remember stays the keeper's
	// ordinary note. Neither verb needs the model, so a bad endpoint config
	// cannot stop them.
	if o.verb == "remember" && (o.project != "" || o.kind != "" || o.title != "") {
		return rememberCmd(o, stdout, stderr)
	}
	if o.verb == "recall" {
		return recallCmd(o, stdout, stderr)
	}

	// Validate the model config before opening the store. A bad base URL must
	// not create an empty memory file on the way to exit 1.
	model, modelName, err := buildModel(o, env)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}

	store, err := memory.Open(o.db)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	defer store.Close()

	k := &keeper.Keeper{
		Store: store,
		Model: model,
		Scope: scopeFrom(o, env),
		K:     o.k,
	}
	switch o.verb {
	case "recent":
		return recent(k, stdout, stderr, o.json)
	case "ask", "remember":
		return one(k, o.text, force(o.verb), stdout, stderr, o.json)
	case "chat":
		return session(k, store.Path(), stdin, stdout, stderr, o.json, isTerminal(stdin), modelName)
	default:
		if strings.TrimSpace(o.text) != "" {
			return one(k, o.text, keeper.IntentAuto, stdout, stderr, o.json)
		}
		return session(k, store.Path(), stdin, stdout, stderr, o.json, isTerminal(stdin), modelName)
	}
}

func force(verb string) keeper.Intent {
	switch verb {
	case "ask":
		return keeper.IntentAsk
	case "remember":
		return keeper.IntentRemember
	default:
		return keeper.IntentAuto
	}
}

func buildModel(o options, env []string) (llm.Completer, string, error) {
	if o.noModel {
		return nil, "", nil
	}
	cfg, ok := llm.ConfigFrom(env, o.model)
	if !ok {
		return nil, "", nil
	}
	c, err := llm.New(cfg, nil)
	if err != nil {
		return nil, "", err
	}
	return c, cfg.Model, nil
}

func scopeFrom(o options, env []string) string {
	if o.scopeSet {
		return o.scope
	}
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if ok && k == "CAP_SCOPE" {
			return v
		}
	}
	return memory.DefaultScope
}

func one(k *keeper.Keeper, text string, intent keeper.Intent, stdout, stderr io.Writer, asJSON bool) int {
	out, err := k.Turn(nil, text, intent, nil)
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	return writeOutcome(stdout, stderr, out, asJSON)
}

func recent(k *keeper.Keeper, stdout, stderr io.Writer, asJSON bool) int {
	text, items, err := k.Recent()
	if err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	if !asJSON {
		fmt.Fprintln(stdout, text)
		return 0
	}
	if items == nil {
		items = []memory.Item{}
	}
	return writeJSON(stdout, stderr, outcomeJSON{Intent: "recent", Answer: text, Memories: jsonItems(items)})
}

func session(k *keeper.Keeper, path string, stdin io.Reader, stdout, stderr io.Writer, asJSON, interactive bool, modelName string) int {
	if interactive {
		mode := "retrieval only"
		if modelName != "" {
			mode = modelName
		}
		fmt.Fprintf(stderr, "cap  %s  scope %s  %s\n", mode, scopeLabel(k.Scope), path)
	}
	in := bufio.NewReader(stdin)
	var prior []keeper.Exchange
	for {
		if interactive {
			fmt.Fprint(stderr, "> ")
		}
		line, err := in.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) != "" {
			if strings.HasPrefix(strings.TrimSpace(line), "/") {
				if stop, code := slash(k, strings.TrimSpace(line), stdout, stderr, asJSON); stop {
					return code
				}
			} else {
				out, terr := k.Turn(nil, line, keeper.IntentAuto, prior)
				if terr != nil {
					fmt.Fprintf(stderr, "cap: %v\n", terr)
					return 1
				}
				if code := writeOutcome(stdout, stderr, out, asJSON); code != 0 {
					return code
				}
				prior = append(prior, keeper.Exchange{User: line, Answer: out.Answer, Items: out.Items})
				if len(prior) > 6 {
					prior = prior[len(prior)-6:]
				}
			}
		}
		if err == io.EOF {
			return 0
		}
		if err != nil {
			fmt.Fprintf(stderr, "cap: %v\n", err)
			return 1
		}
	}
}

// slash handles a session command. stop is true when the session should end
// or the command failed; code is the exit code in that case.
func slash(k *keeper.Keeper, line string, stdout, stderr io.Writer, asJSON bool) (bool, int) {
	switch line {
	case "/quit", "/exit", "/q":
		return true, 0
	case "/help":
		fmt.Fprint(stdout, helpText)
		return false, 0
	case "/recent":
		if code := recent(k, stdout, stderr, asJSON); code != 0 {
			return true, code
		}
		return false, 0
	default:
		fmt.Fprintf(stderr, "cap: I don't know %s. /help lists the commands.\n", line)
		return false, 0
	}
}

func scopeLabel(scope string) string {
	if scope == "" {
		return "(none)"
	}
	return scope
}

func writeOutcome(stdout, stderr io.Writer, out keeper.Outcome, asJSON bool) int {
	if out.ModelError != nil {
		fmt.Fprintf(stderr, "cap: model: %v\nanswering from the store\n", out.ModelError)
	}
	if !asJSON {
		if _, err := fmt.Fprintln(stdout, out.Answer); err != nil {
			fmt.Fprintf(stderr, "cap: %v\n", err)
			return 1
		}
		return 0
	}
	payload := outcomeJSON{
		Intent:   out.Intent.String(),
		Answer:   out.Answer,
		Saved:    out.Saved,
		Known:    out.Known,
		Memories: jsonItems(out.Items),
	}
	if out.Item.ID != 0 {
		payload.ID = out.Item.ID
	}
	return writeJSON(stdout, stderr, payload)
}

type outcomeJSON struct {
	Intent   string     `json:"intent"`
	Answer   string     `json:"answer"`
	ID       int64      `json:"id,omitempty"`
	Saved    bool       `json:"saved,omitempty"`
	Known    bool       `json:"known,omitempty"`
	Memories []itemJSON `json:"memories,omitempty"`
}

type itemJSON struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Scope string `json:"scope"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

func jsonItems(items []memory.Item) []itemJSON {
	if len(items) == 0 {
		return nil
	}
	out := make([]itemJSON, 0, len(items))
	for _, it := range items {
		out = append(out, itemJSON{ID: it.ID, Kind: it.Kind, Scope: it.Scope, Title: it.Title, Text: it.Text})
	}
	return out
}

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "cap: %v\n", err)
		return 1
	}
	return 0
}

func parse(args []string) (options, error) {
	o := options{k: 5}
	var words []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		take := func(name string) (string, error) {
			if v, ok := strings.CutPrefix(a, name+"="); ok {
				return v, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s needs a value", name)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "--help" || a == "-h":
			o.help = true
		case a == "--json":
			o.json = true
		case a == "--no-model":
			o.noModel = true
		case a == "--db" || strings.HasPrefix(a, "--db="):
			v, err := take("--db")
			if err != nil {
				return o, err
			}
			if v == "" {
				return o, fmt.Errorf("--db needs a path")
			}
			o.db = v
		case a == "--scope" || strings.HasPrefix(a, "--scope="):
			v, err := take("--scope")
			if err != nil {
				return o, err
			}
			o.scope = v
			o.scopeSet = true
		case a == "--model" || strings.HasPrefix(a, "--model="):
			v, err := take("--model")
			if err != nil {
				return o, err
			}
			if v == "" {
				return o, fmt.Errorf("--model needs a name")
			}
			o.model = v
		case a == "--project" || strings.HasPrefix(a, "--project="):
			v, err := take("--project")
			if err != nil {
				return o, err
			}
			o.project = v
		case a == "--kind" || strings.HasPrefix(a, "--kind="):
			v, err := take("--kind")
			if err != nil {
				return o, err
			}
			o.kind = v
		case a == "--title" || strings.HasPrefix(a, "--title="):
			v, err := take("--title")
			if err != nil {
				return o, err
			}
			o.title = v
		case a == "--k" || strings.HasPrefix(a, "--k="):
			v, err := take("--k")
			if err != nil {
				return o, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return o, fmt.Errorf("--k wants a positive number, got %q", v)
			}
			o.k = n
		case strings.HasPrefix(a, "-"):
			return o, fmt.Errorf("unknown option %q", a)
		default:
			words = append(words, a)
		}
	}
	if o.help {
		return o, nil
	}
	if len(words) == 0 {
		return o, nil
	}
	switch words[0] {
	case "ask", "remember", "recall", "recent", "chat", "help":
		o.verb = words[0]
		o.text = strings.Join(words[1:], " ")
	default:
		o.text = strings.Join(words, " ")
	}
	return o, nil
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
