package state

import (
	"fmt"
	"strings"

	"github.com/IanLuo/memstore"
)

// The working-history kinds, declared in .agents/specs/usage.md. Adding one is
// a declaration in that doc, then a line here; a kind that falls out of use is
// retired in the doc, never deleted, so its old rows still read.
const (
	KindSession  = "cap.session"
	KindNote     = "cap.note"
	KindDecision = "cap.decision"
	KindJudgment = "cap.judgment"
	KindRule     = "cap.rule"
	KindTodo     = "cap.todo"
)

// MemoryKinds is the registry. cap.question is both a memory kind (an open
// unknown) and act's gap record: one kind, two writers, two layouts.
var MemoryKinds = []string{
	KindSession, KindNote, KindDecision, KindJudgment, KindRule, KindTodo, KindQuestion,
}

// internalKinds are cap's own machine records. Recall hides them: their text is
// JSON for a reader, not working history for a session.
var internalKinds = map[string]bool{
	KindAct:    true,
	KindAction: true,
	KindClaim:  true,
	KindCursor: true,
}

// IsMemoryKind reports whether kind is in the registry above.
func IsMemoryKind(kind string) bool {
	for _, k := range MemoryKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// ValidateMemory returns the reason a row is refused, or "" when it is fine.
// The rules are the doc's: a declared kind, one project, text, and an aliases
// clause with at least one word — a row without one is the row recall misses.
func ValidateMemory(project, kind, text string) string {
	if strings.TrimSpace(project) == "" {
		return "no project"
	}
	if strings.ContainsAny(project, ": \t\n") {
		return fmt.Sprintf("project must be one word with no colon, got %q", project)
	}
	if !IsMemoryKind(kind) {
		return fmt.Sprintf("kind %q is not declared in .agents/specs/usage.md", kind)
	}
	if strings.TrimSpace(text) == "" {
		return "empty text"
	}
	if !hasAlias(text) {
		return "no aliases: the text ends with `aliases: a, b, c`"
	}
	return ""
}

// hasAlias reports whether the text carries an aliases clause with at least one
// word. Position does not matter to the index, which covers the whole text.
func hasAlias(text string) bool {
	i := strings.LastIndex(strings.ToLower(text), "aliases:")
	if i < 0 {
		return false
	}
	for _, part := range strings.Split(text[i+len("aliases:"):], ",") {
		if strings.Trim(part, " .\t\n") != "" {
			return true
		}
	}
	return false
}

// Remember writes one working-history row: the doc's rules are enforced here so
// a row recall cannot find is refused at the write, not discovered later.
func (m *MemStore) Remember(project, kind, title, text string) (int64, error) {
	if why := ValidateMemory(project, kind, text); why != "" {
		return 0, fmt.Errorf("remember: %s", why)
	}
	text = strings.TrimSpace(text)
	if strings.TrimSpace(title) == "" {
		title = firstSentence(text)
	}
	return m.db.Put(&memstore.Memory{
		Kind: kind, Scope: Scope(project), Title: title, Text: text, Origin: "cap",
	})
}

// Recall reads rows back by word, within one project. The search widens before
// it filters: a lexical query returns the store's best k overall, so asking for
// k*10 and keeping the project's rows avoids an empty answer on a busy store.
func (m *MemStore) Recall(project, query string, k int) ([]Row, error) {
	if strings.TrimSpace(project) == "" {
		return nil, fmt.Errorf("recall: no project")
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("recall: no words to search")
	}
	if k < 1 {
		k = 5
	}
	mems, err := m.db.Search(query, k*10)
	if err != nil {
		return nil, fmt.Errorf("recall: %w", err)
	}
	scope := Scope(project)
	out := make([]Row, 0, k)
	for _, mem := range mems {
		if mem.Scope != scope || internalKinds[mem.Kind] {
			continue
		}
		out = append(out, row(mem))
		if len(out) == k {
			break
		}
	}
	return out, nil
}

// firstSentence is the default title: the text's first sentence, twelve words
// at most. The doc's empty-record rule: no title is accepted, not rejected.
func firstSentence(text string) string {
	if i := strings.Index(text, ". "); i > 0 {
		text = text[:i]
	}
	words := strings.Fields(text)
	if len(words) > 12 {
		words = words[:12]
	}
	return strings.Join(words, " ")
}
