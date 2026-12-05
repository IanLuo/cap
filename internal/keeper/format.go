package keeper

import (
	"fmt"
	"strings"

	"github.com/IanLuo/cap/internal/memory"
)

const (
	noneAnswer = "I don't have a memory about that."
	chatAnswer = "I'm cap. Tell me something to remember, or ask what I know."
	askWhat    = "What should I remember?"

	// answerRunes caps one memory inside an answer. The stored text is whole;
	// the reply does not paste a book back into the terminal.
	answerRunes = 2000
)

func formatSaved(it memory.Item) string {
	return fmt.Sprintf("Remembered #%d: %s", it.ID, it.Text)
}

func formatKnown(it memory.Item) string {
	return fmt.Sprintf("I already have that as #%d.", it.ID)
}

func formatAsk(items []memory.Item) string {
	if len(items) == 0 {
		return noneAnswer
	}
	if len(items) == 1 {
		return fmt.Sprintf("%s\n(%s #%d)", clip(items[0].Text, answerRunes), items[0].Kind, items[0].ID)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "I have %d memories.\n", len(items))
	for i, it := range items {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%d. %s\n   (%s #%d)", i+1, clip(it.Text, answerRunes), it.Kind, it.ID)
	}
	return b.String()
}

func formatRecent(scope string, items []memory.Item) string {
	if len(items) == 0 {
		if scope == "" {
			return "Nothing remembered yet."
		}
		return fmt.Sprintf("Nothing in scope %s yet.", scope)
	}
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "#%d  %s  %s", it.ID, it.Kind, oneLine(it))
	}
	return b.String()
}

func oneLine(it memory.Item) string {
	s := it.Title
	if s == "" {
		s = it.Text
	}
	return clip(strings.Join(strings.Fields(s), " "), 80)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
