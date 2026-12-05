// Package keeper is the conversation. One turn either stores a statement, answers
// a question from the store, or does neither. The split is Classify, which does
// not call a model, so the same words do the same thing with or without a key.
// The model, when one is configured, only phrases an answer over memories the
// store already returned. It is not called to invent a fact, and a failure
// falls back to those memories printed as they are stored.
package keeper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/IanLuo/cap/internal/llm"
	"github.com/IanLuo/cap/internal/memory"
)

const (
	// dedupeWindow is how many search hits a repeat statement is compared
	// against. The store has no exact-text lookup. Matching the folded text
	// inside this window is what stops a second identical row; past the
	// window, a busy file of the same words could hide the original and a
	// second row would be written. Fifty is a person's working set, not a
	// guarantee.
	dedupeWindow = 50

	// historyTurns is how much of this process's conversation is repeated to
	// the model. It is not stored.
	historyTurns = 6
)

// Store is the memory seam. *memory.Store is the implementation.
type Store interface {
	Put(scope, title, text string) (memory.Item, error)
	Search(query string, k int) ([]memory.Item, error)
	Recent(scope string, k int) ([]memory.Item, error)
}

// Exchange is one earlier turn still in this process. Items are the memories
// that turn stored or found. A follow-up with no words of its own ("where is
// it?") borrows their words so the search has something to look up. A turn
// that names its own subject does not.
type Exchange struct {
	User   string
	Answer string
	Items  []memory.Item
}

// Outcome is what one turn did. ModelError is set when a model was asked and
// failed; Answer is still the store's own text in that case.
type Outcome struct {
	Intent     Intent
	Answer     string
	Item       memory.Item
	Items      []memory.Item
	Saved      bool
	Known      bool
	ModelError error
}

// Keeper talks one turn at a time. A nil Model means answers are the memories
// themselves. Scope is where new rows are written. K is how many memories an
// answer may use; zero means 5.
type Keeper struct {
	Store Store
	Model llm.Completer
	Scope string
	K     int
}

// Turn handles one utterance. force is IntentAuto unless a command already
// decided. prior is the earlier turns of this process, oldest first; it may
// be nil. A store error is returned and nothing is claimed. A model error is
// not: the answer falls back to the memories.
func (k *Keeper) Turn(ctx context.Context, text string, force Intent, prior []Exchange) (Outcome, error) {
	if k.Store == nil {
		return Outcome{}, errors.New("no store")
	}
	text = tidy(text)
	intent := force
	if intent == IntentAuto {
		intent = Classify(text)
	}
	switch intent {
	case IntentChat:
		return Outcome{Intent: IntentChat, Answer: chatAnswer}, nil
	case IntentRemember:
		return k.remember(text)
	case IntentAsk:
		return k.ask(ctx, text, prior)
	default:
		return Outcome{}, fmt.Errorf("unknown intent %v", force)
	}
}

// Recent lists what this scope holds, newest first.
func (k *Keeper) Recent() (string, []memory.Item, error) {
	if k.Store == nil {
		return "", nil, errors.New("no store")
	}
	items, err := k.Store.Recent(k.Scope, k.limit())
	if err != nil {
		return "", nil, fmt.Errorf("recent: %w", err)
	}
	return formatRecent(k.Scope, items), items, nil
}

func (k *Keeper) remember(text string) (Outcome, error) {
	body, _ := stripRemember(text)
	body = tidy(body)
	// "remember that" with nothing after it is the instruction, not a fact.
	// The leftover pronoun is not worth a row.
	if emptyFact(body) {
		return Outcome{Intent: IntentRemember, Answer: askWhat}, nil
	}
	hits, err := k.Store.Search(body, dedupeWindow)
	if err != nil {
		return Outcome{}, fmt.Errorf("remember: %w", err)
	}
	for _, h := range hits {
		if strings.EqualFold(tidy(h.Text), body) {
			return Outcome{
				Intent: IntentRemember,
				Answer: formatKnown(h),
				Item:   h,
				Items:  []memory.Item{h},
				Known:  true,
			}, nil
		}
	}
	item, err := k.Store.Put(k.Scope, titleOf(body), body)
	if err != nil {
		return Outcome{}, fmt.Errorf("remember: %w", err)
	}
	return Outcome{
		Intent: IntentRemember,
		Answer: formatSaved(item),
		Item:   item,
		Items:  []memory.Item{item},
		Saved:  true,
	}, nil
}

func (k *Keeper) ask(ctx context.Context, text string, prior []Exchange) (Outcome, error) {
	q := k.queryFor(text, prior)
	// Search wider than the reply window, then drop rows that do not cover
	// the question. The store ORs stems, so "zircon key" also hits every other
	// key; a row is said only when it covers the question's words.
	hits, err := k.Store.Search(q, k.limit()*3)
	if err != nil {
		return Outcome{}, fmt.Errorf("ask: %w", err)
	}
	hits = relevant(hits, strings.Fields(q))
	if len(hits) > k.limit() {
		hits = hits[:k.limit()]
	}
	out := Outcome{Intent: IntentAsk, Items: hits}
	if len(hits) == 0 {
		// Nothing was retrieved, so the model is not asked. There is no
		// grounded answer it could phrase, and calling it would be how an
		// invented fact gets into the reply.
		out.Answer = noneAnswer
		return out, nil
	}
	if k.Model == nil {
		out.Answer = formatAsk(hits)
		return out, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reply, err := k.Model.Complete(ctx, k.messages(text, hits, prior))
	if err != nil {
		out.Answer = formatAsk(hits)
		out.ModelError = err
		return out, nil
	}
	reply = strings.TrimSpace(reply)
	if reply == "" {
		out.Answer = formatAsk(hits)
		out.ModelError = errors.New("model returned an empty answer")
		return out, nil
	}
	out.Answer = reply
	return out, nil
}

// relevant keeps hits that cover the query words. One or two words must all
// be covered. More than that, a majority. "live" covers "lives".
func relevant(hits []memory.Item, words []string) []memory.Item {
	if len(words) == 0 || len(hits) == 0 {
		return hits
	}
	need := len(words)
	if len(words) > 2 {
		need = (len(words) + 1) / 2
	}
	var out []memory.Item
	for _, h := range hits {
		n := 0
		for _, w := range words {
			if covers(h.Text+" "+h.Title, w) {
				n++
			}
		}
		if n >= need {
			out = append(out, h)
		}
	}
	return out
}

// queryFor builds the store query. A follow-up with no words of its own
// ("where is it?") borrows words from the memories the previous turn just
// touched. A turn that names something keeps its own words. No words at all
// searches for nothing.
func (k *Keeper) queryFor(text string, prior []Exchange) string {
	words := contentWords(text)
	// Borrow only when this turn has no words of its own. "where is it?"
	// would otherwise have nothing to look up. A turn that names something
	// ("what about the backup") keeps its own words.
	if len(words) == 0 && len(prior) > 0 {
		last := prior[len(prior)-1]
		var extra []string
		for _, it := range last.Items {
			extra = append(extra, contentWords(it.Text)...)
			if len(extra) >= 12 {
				extra = extra[:12]
				break
			}
		}
		words = contentWords(strings.Join(extra, " "))
	}
	// No words left — "where is it?" with no earlier memory — is a miss, not
	// a search for the question-shaped words.
	return strings.Join(words, " ")
}

func (k *Keeper) messages(question string, hits []memory.Item, prior []Exchange) []llm.Message {
	msgs := []llm.Message{{
		Role: "system",
		Content: "You are cap, a memory keeper. Answer the question using only the memories in the latest user message. " +
			"If they do not contain the answer, say you do not have a memory about that. " +
			"Do not add facts of your own. Write a short answer in plain sentences. You may mention a memory's id.",
	}}
	hist := prior
	if len(hist) > historyTurns {
		hist = hist[len(hist)-historyTurns:]
	}
	for _, ex := range hist {
		if strings.TrimSpace(ex.User) == "" {
			continue
		}
		msgs = append(msgs, llm.Message{Role: "user", Content: ex.User})
		if strings.TrimSpace(ex.Answer) != "" {
			msgs = append(msgs, llm.Message{Role: "assistant", Content: ex.Answer})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Question: %s\n\nMemories:\n", question)
	for _, it := range hits {
		fmt.Fprintf(&b, "[#%d %s] %s\n", it.ID, it.Kind, clip(it.Text, answerRunes))
	}
	msgs = append(msgs, llm.Message{Role: "user", Content: b.String()})
	return msgs
}

func (k *Keeper) limit() int {
	if k.K < 1 {
		return 5
	}
	return k.K
}

// titleOf is the row's title: the first twelve words, cut at eighty runes.
// The text itself is unchanged. Twelve words is a heading, not a second copy.
func titleOf(text string) string {
	words := strings.Fields(text)
	if len(words) > 12 {
		words = words[:12]
	}
	title := strings.Join(words, " ")
	title = clip(title, 80)
	return strings.TrimRight(title, " .")
}
