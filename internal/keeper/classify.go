package keeper

import (
	"strings"
	"unicode"
)

// Intent is what one utterance asks cap to do.
type Intent int

const (
	// IntentAuto means the words decide. The commands that force a side pass
	// one of the others.
	IntentAuto Intent = iota
	IntentAsk
	IntentRemember
	IntentChat
)

func (i Intent) String() string {
	switch i {
	case IntentAsk:
		return "ask"
	case IntentRemember:
		return "remember"
	case IntentChat:
		return "chat"
	default:
		return "auto"
	}
}

// Classify decides what an utterance is.
//
// A trailing question mark, a leading question word, or "tell me" / "remind
// me" is a question. A leading "remember", "note", "save", or "don't forget"
// is a memory, as is any other sentence of three or more words. One or two
// words are a lookup: storing "deploy key" would keep a fragment, and searching
// it is the useful reading. A greeting, thanks, or help, and nothing else, is
// chat: it is not worth a row.
func Classify(text string) Intent {
	text = tidy(text)
	if text == "" {
		return IntentChat
	}
	folded := strings.ToLower(text)
	bare := strings.Trim(folded, "?.!")
	if chatPhrases[bare] {
		return IntentChat
	}
	if strings.HasSuffix(folded, "?") {
		return IntentAsk
	}
	fields := strings.Fields(folded)
	first := strings.Trim(fields[0], "?.!")
	if questionWords[first] {
		return IntentAsk
	}
	if (first == "have" || first == "has") && len(fields) > 1 && subjectPronouns[strings.Trim(fields[1], "?.!")] {
		return IntentAsk
	}
	if strings.HasPrefix(folded, "tell me ") || strings.HasPrefix(folded, "remind me ") {
		return IntentAsk
	}
	if _, ok := stripRemember(text); ok {
		return IntentRemember
	}
	if len(fields) <= 2 {
		return IntentAsk
	}
	return IntentRemember
}

// stripRemember removes one leading remember-phrase and reports whether it
// found one. The remainder is what gets stored. "remember that the key is
// red" keeps "the key is red", not the instruction.
func stripRemember(text string) (string, bool) {
	raw := tidy(text)
	folded := strings.ToLower(raw)
	for _, p := range rememberPrefixes {
		if strings.HasPrefix(folded, p) {
			return tidy(raw[len(p):]), true
		}
	}
	return raw, false
}

// emptyFact reports a remainder that is only the remember-phrase's own
// pronoun: "remember that" leaves "that", and that is not a memory.
func emptyFact(body string) bool {
	switch strings.ToLower(strings.Trim(body, ".!?")) {
	case "", "that", "this", "it", "to":
		return true
	default:
		return false
	}
}

// tidy collapses whitespace and straightens apostrophes, so "remember   that"
// and a curly apostrophe classify the same way as the plain form.
func tidy(s string) string {
	s = strings.ReplaceAll(s, "\u2019", "'")
	s = strings.ReplaceAll(s, "\u2018", "'")
	return strings.Join(strings.Fields(s), " ")
}

// covers reports whether text holds word. A token that starts with the other
// counts too, so "live" meets "lives" and "use" meets "uses".
func covers(text, word string) bool {
	word = strings.ToLower(word)
	if len(word) == 0 {
		return false
	}
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		low := strings.ToLower(tok)
		if low == word {
			return true
		}
		if len(word) >= 3 && len(low) >= 3 && (strings.HasPrefix(low, word) || strings.HasPrefix(word, low)) {
			return true
		}
	}
	return false
}

// contentWords is the utterance with the question-shaped words taken out, so
// a search for "where does the deploy key live" looks up "deploy key live".
// The store ORs the remaining words and stems them.
func contentWords(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		low := strings.ToLower(tok)
		if stopwords[low] || seen[low] {
			continue
		}
		seen[low] = true
		out = append(out, low)
	}
	return out
}

// rememberPrefixes are matched longest first. Each is ASCII, so its byte
// length is the cut point in the original tidied string.
var rememberPrefixes = []string{
	"please remember that ",
	"please remember ",
	"do not forget that ",
	"do not forget ",
	"don't forget that ",
	"don't forget ",
	"keep in mind that ",
	"keep in mind ",
	"remember that ",
	"remember to ",
	"remember: ",
	"remember:",
	"remember ",
	"note that ",
	"note: ",
	"note:",
	"note ",
	"save this: ",
	"save this:",
	"save that ",
	"save: ",
	"save:",
	"save ",
}

var chatPhrases = map[string]bool{
	"hi": true, "hello": true, "hey": true, "hiya": true, "yo": true,
	"thanks": true, "thank you": true, "thx": true,
	"bye": true, "goodbye": true,
	"help": true,
	"ok":   true, "okay": true,
	"yes": true, "no": true, "nope": true, "yep": true, "sure": true, "cool": true,
}

var questionWords = map[string]bool{
	"what": true, "what's": true, "whats": true,
	"where": true, "where's": true, "wheres": true,
	"when": true, "when's": true, "whens": true,
	"who": true, "who's": true, "whos": true, "whom": true, "whose": true,
	"why": true, "how": true, "how's": true, "hows": true, "which": true,
	"do": true, "does": true, "did": true,
	"is": true, "isn't": true, "isnt": true,
	"are": true, "aren't": true, "arent": true,
	"was": true, "were": true, "am": true,
	"can": true, "can't": true, "cant": true,
	"could": true, "couldn't": true, "couldnt": true,
	"should": true, "shouldn't": true, "shouldnt": true,
	"would": true, "wouldn't": true, "wouldnt": true,
	"will": true, "won't": true, "wont": true,
}

var subjectPronouns = map[string]bool{
	"i": true, "you": true, "we": true, "they": true, "he": true, "she": true, "it": true,
}

var stopwords = map[string]bool{
	"a": true, "an": true, "the": true,
	"is": true, "are": true, "was": true, "were": true, "be": true, "been": true, "being": true, "am": true,
	"do": true, "does": true, "did": true, "doing": true,
	"what": true, "whats": true, "where": true, "wheres": true,
	"when": true, "whens": true, "who": true, "whos": true, "whom": true, "whose": true,
	"why": true, "how": true, "hows": true, "which": true,
	"i": true, "me": true, "my": true, "mine": true,
	"we": true, "our": true, "ours": true,
	"you": true, "your": true, "yours": true,
	"it": true, "its": true, "that": true, "this": true, "those": true, "these": true,
	"to": true, "of": true, "in": true, "on": true, "for": true, "at": true, "by": true,
	"from": true, "with": true, "about": true, "into": true, "over": true,
	"and": true, "or": true, "but": true, "if": true, "then": true,
	"please": true, "tell": true, "remind": true,
	"can": true, "could": true, "should": true, "would": true, "will": true,
	"have": true, "has": true, "had": true,
	"not": true, "no": true, "there": true, "here": true,
}
