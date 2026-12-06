package keeper

import (
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		in   string
		want Intent
	}{
		{"", IntentChat},
		{"   ", IntentChat},
		{"hello", IntentChat},
		{"thanks!", IntentChat},
		{"thank you", IntentChat},
		{"help", IntentChat},
		{"ok", IntentChat},

		{"where does the deploy key live?", IntentAsk},
		{"where does the deploy key live", IntentAsk},
		{"what's my editor?", IntentAsk},
		{"Is the gate code 4412", IntentAsk},
		{"do I prefer dark mode", IntentAsk},
		{"have I left the key", IntentAsk},
		{"tell me about the deploy key", IntentAsk},
		{"remind me about the gate", IntentAsk},
		{"deploy key", IntentAsk},
		{"hi there", IntentChat},
		{"hi there friend", IntentChat},
		{"help me find the deploy key", IntentAsk},
		{"please look up the deploy key", IntentAsk},
		{"I wonder where the key is", IntentAsk},
		{"look up the spare key location", IntentAsk},
		{"deploy key path", IntentAsk},
		{"deploy key", IntentAsk},

		{"the deploy key lives in 1Password", IntentRemember},
		{"I prefer dark mode", IntentRemember},
		{"have a copy in the safe", IntentRemember},
		{"remember that the gate code is 4412", IntentRemember},
		{"note: the meeting is at noon", IntentRemember},
		{"note the time of the meeting today", IntentRemember},
		{"save the whales for next year", IntentRemember},
		{"don't forget the spare key is in the drawer", IntentRemember},
		{"please remember that the build uses nix", IntentRemember},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			if got := Classify(c.in); got != c.want {
				t.Fatalf("Classify(%q) = %s, want %s", c.in, got, c.want)
			}
		})
	}
}

func TestAskContentWordsStripLeadingRequestOnly(t *testing.T) {
	cases := map[string]string{
		"help me find the gate code":      "gate code",
		"look up the gate code":           "gate code",
		"I wonder where the gate code is": "gate code",
		"when is the show?":               "show",
		"where is the check book?":        "check book",
		"the gate code":                   "gate code",
	}
	for in, want := range cases {
		got := strings.Join(askContentWords(in), " ")
		if got != want {
			t.Errorf("askContentWords(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStripRememberKeepsTheFact(t *testing.T) {
	cases := map[string]string{
		"remember that the key is red":                "the key is red",
		"Remember that the key is red.":               "the key is red.",
		"please remember that the build uses nix":     "the build uses nix",
		"note: the meeting is at noon":                "the meeting is at noon",
		"note:the meeting is at noon":                 "the meeting is at noon",
		"don't forget the spare key is in the drawer": "the spare key is in the drawer",
		"save: the key is in the drawer":              "the key is in the drawer",
		"the key is in the drawer":                    "the key is in the drawer",
		"note the time of the meeting":                "note the time of the meeting",
		"save the whales for later":                   "save the whales for later",
	}
	for in, want := range cases {
		got, _ := stripRemember(in)
		if got != want {
			t.Errorf("strip(%q) = %q, want %q", in, got, want)
		}
	}
	if _, ok := stripRemember("the key is in the drawer"); ok {
		t.Fatal("a plain statement was read as a remember-phrase")
	}
	if _, ok := stripRemember("note the time of the meeting"); ok {
		t.Fatal("bare note was stripped; only note: / note that should strip")
	}
	if _, ok := stripRemember("save the whales for later"); ok {
		t.Fatal("bare save was stripped; only save: / save that should strip")
	}
}
