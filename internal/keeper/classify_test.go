package keeper

import "testing"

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
		{"hi there", IntentAsk},

		{"the deploy key lives in 1Password", IntentRemember},
		{"I prefer dark mode", IntentRemember},
		{"have a copy in the safe", IntentRemember},
		{"remember that the gate code is 4412", IntentRemember},
		{"note: the meeting is at noon", IntentRemember},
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

func TestStripRememberKeepsTheFact(t *testing.T) {
	cases := map[string]string{
		"remember that the key is red":                "the key is red",
		"Remember that the key is red.":               "the key is red.",
		"please remember that the build uses nix":     "the build uses nix",
		"note: the meeting is at noon":                "the meeting is at noon",
		"note:the meeting is at noon":                 "the meeting is at noon",
		"don't forget the spare key is in the drawer": "the spare key is in the drawer",
		"save the key is in the drawer":               "the key is in the drawer",
		"the key is in the drawer":                    "the key is in the drawer",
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
}
