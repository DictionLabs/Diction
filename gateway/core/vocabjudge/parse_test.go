package vocabjudge

import "testing"

var sentTwo = []Pair{
	{ID: "p0", Heard: "set in", Typed: "Vsetín", Count: 1},
	{ID: "p1", Heard: "there", Typed: "their", Count: 1},
}

func verdictOf(vs []Verdict, id string) Verdict {
	for _, v := range vs {
		if v.ID == id {
			return v
		}
	}
	return Verdict{}
}

func TestParseVerdictsShapes(t *testing.T) {
	good := `{"verdicts":[{"id":"p0","verdict":"accept","word":"Vsetín","reason":"place"},{"id":"p1","verdict":"reject","reason":"common_word"}]}`
	for name, raw := range map[string]string{
		"plain":  good,
		"fenced": "```json\n" + good + "\n```",
		"array":  `[{"id":"p0","verdict":"accept","word":"Vsetín","reason":"place"},{"id":"p1","verdict":"reject","reason":"common_word"}]`,
		"prose":  "Here you go: " + good + " done",
	} {
		got := ParseVerdicts(raw, sentTwo)
		if len(got) != 2 || got[0].Verdict != VerdictAccept || got[0].Word != "Vsetín" || got[1].Verdict != VerdictReject {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestParseVerdictsGuards(t *testing.T) {
	cases := map[string]string{
		"letters changed":   `{"verdicts":[{"id":"p0","verdict":"accept","word":"Vsetin","reason":"place"}]}`,
		"bad enum":          `{"verdicts":[{"id":"p0","verdict":"maybe"}]}`,
		"accept no word":    `{"verdicts":[{"id":"p0","verdict":"accept","reason":"place"}]}`,
		"accept bad reason": `{"verdicts":[{"id":"p0","verdict":"accept","word":"Vsetín","reason":"common_word"}]}`,
		"reject bad reason": `{"verdicts":[{"id":"p0","verdict":"reject","reason":"name"}]}`,
		"giant word":        `{"verdicts":[{"id":"p0","verdict":"accept","word":"` + string(make([]byte, 0)) + `Vsetín aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","reason":"place"}]}`,
		"prose":             "I think Vsetín is a place",
		"empty":             "",
		"empty object":      "{}",
		"unknown id":        `{"verdicts":[{"id":"zz","verdict":"accept","word":"Vsetín","reason":"place"}]}`,
	}
	for name, raw := range cases {
		got := ParseVerdicts(raw, sentTwo[:1])
		if len(got) != 1 || got[0].Verdict != VerdictUndecided || got[0].Word != "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestParseVerdictsCaseOnlyAndDuplicates(t *testing.T) {
	sent := []Pair{{ID: "p0", Heard: "set in", Typed: "vsetín", Count: 1}}
	raw := `{"verdicts":[{"id":"p0","verdict":"accept","word":"Vsetín","reason":"place"},{"id":"p0","verdict":"reject","reason":"typo"}]}`
	got := ParseVerdicts(raw, sent)
	if got[0].Verdict != VerdictAccept || got[0].Word != "Vsetín" {
		t.Fatalf("first duplicate must win: %+v", got)
	}
	tr := []Pair{{ID: "p0", Heard: "ishtanbul", Typed: "istanbul", Count: 1}}
	got = ParseVerdicts(`{"verdicts":[{"id":"p0","verdict":"accept","word":"İstanbul","reason":"place"}]}`, tr)
	if got[0].Verdict != VerdictAccept || got[0].Word != "İstanbul" {
		t.Fatalf("Turkish capitalisation: %+v", got)
	}
}

func TestParseLengthAlwaysMatches(t *testing.T) {
	for _, raw := range []string{"", "{}", "[]", `{"verdicts":[]}`, "garbage"} {
		if n := len(ParseVerdicts(raw, sentTwo)); n != 2 {
			t.Errorf("%q: len %d", raw, n)
		}
	}
	if v := verdictOf(ParseVerdicts("", sentTwo), "p1"); v.Verdict != VerdictUndecided {
		t.Fatal("missing id must be undecided")
	}
}
