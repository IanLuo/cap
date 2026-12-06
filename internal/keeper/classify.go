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
// A trailing question mark, a leading question word, a request verb ("help
// me…", "look up…"), or "tell me" / "remind me" is a question. A leading
// instructional remember-phrase is a memory, as is any other sentence of four
// or more words. Three words or fewer are a lookup: storing "deploy key path"
// would keep a fragment. A greeting, alone or as the first word, is chat.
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
	if greetings[first] {
		return IntentChat
	}
	if questionWords[first] {
		return IntentAsk
	}
	if (first == "have" || first == "has") && len(fields) > 1 && subjectPronouns[strings.Trim(fields[1], "?.!")] {
		return IntentAsk
	}
	if strings.HasPrefix(folded, "tell me ") || strings.HasPrefix(folded, "remind me ") {
		return IntentAsk
	}
	if requestAsk(folded, fields) {
		return IntentAsk
	}
	if _, ok := stripRemember(text); ok {
		return IntentRemember
	}
	// Three words or fewer are a lookup. "deploy key path" is a fragment;
	// storing it would pollute search. A full sentence is usually longer.
	if len(fields) <= 3 {
		return IntentAsk
	}
	return IntentRemember
}

// requestAsk reports a line that is asking for help or a lookup without a
// question mark: "help me find…", "please look up…", "I wonder where…".
func requestAsk(folded string, fields []string) bool {
	if strings.HasPrefix(folded, "i wonder ") || strings.HasPrefix(folded, "i'm wondering ") ||
		strings.HasPrefix(folded, "im wondering ") {
		return true
	}
	first := strings.Trim(fields[0], "?.!")
	if first == "please" && len(fields) > 1 {
		first = strings.Trim(fields[1], "?.!")
	}
	return requestVerbs[first]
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
// Request verbs are not stopwords here: "when is the show?" must keep "show".
// Ask queries strip a leading request frame first via askContentWords.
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

// askContentWords is contentWords after a leading request frame is removed.
// "help me find the gate code" → "gate code". "when is the show?" keeps "show".
func askContentWords(text string) []string {
	return contentWords(stripRequestFrame(text))
}

// stripRequestFrame removes a leading please / request-verb / particle /
// second-verb sequence, and the "I wonder…" forms. It does not touch a
// request word that is the subject of a normal question.
func stripRequestFrame(text string) string {
	raw := tidy(text)
	folded := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(folded, "i'm wondering "):
		return tidy(raw[len("i'm wondering "):])
	case strings.HasPrefix(folded, "im wondering "):
		return tidy(raw[len("im wondering "):])
	case strings.HasPrefix(folded, "i wonder "):
		return tidy(raw[len("i wonder "):])
	}
	fields := strings.Fields(folded)
	if len(fields) == 0 {
		return raw
	}
	i := 0
	if fields[i] == "please" {
		i++
	}
	if i >= len(fields) || !requestVerbs[fields[i]] {
		return raw
	}
	i++
	if i < len(fields) && (fields[i] == "me" || fields[i] == "up" || fields[i] == "for") {
		i++
	}
	if i < len(fields) && requestVerbs[fields[i]] {
		i++
	}
	if i >= len(fields) {
		return ""
	}
	// Rebuild from the original tidied words so casing of the remainder is
	// irrelevant — contentWords folds anyway.
	rest := strings.Fields(raw)
	if i > len(rest) {
		i = len(rest)
	}
	return strings.Join(rest[i:], " ")
}

// rememberPrefixes are matched longest first. Each is ASCII, so its byte
// length is the cut point in the original tidied string. Bare "note " and
// "save " are not here: "note the time" and "save the whales" are ordinary
// sentences, not instructions. The colon and "that" forms stay.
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
	"save this: ",
	"save this:",
	"save that ",
	"save: ",
	"save:",
}

var chatPhrases = map[string]bool{
	"hi": true, "hello": true, "hey": true, "hiya": true, "yo": true,
	"thanks": true, "thank you": true, "thx": true,
	"bye": true, "goodbye": true,
	"help": true,
	"ok":   true, "okay": true,
	"yes": true, "no": true, "nope": true, "yep": true, "sure": true, "cool": true,
}

var greetings = map[string]bool{
	"hi": true, "hello": true, "hey": true, "hiya": true, "yo": true,
	"thanks": true, "thank": true, "thx": true,
	"bye": true, "goodbye": true,
}

var requestVerbs = map[string]bool{
	"help": true, "look": true, "find": true, "show": true, "search": true,
	"explain": true, "describe": true, "list": true, "check": true,
	"get": true, "give": true, "fetch": true, "lookup": true,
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
