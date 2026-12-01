package vocabjudge

import (
	"encoding/json"
	"strings"
)

type rawVerdict struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Word    string `json:"word"`
	Reason  string `json:"reason"`
}

// ParseVerdicts returns one verdict per sent pair, never raw model text; errors become undecided.
func ParseVerdicts(raw string, sent []Pair) []Verdict {
	byID := make(map[string]rawVerdict, len(sent))
	for _, rv := range decodeRaw(raw) {
		if _, dup := byID[rv.ID]; !dup {
			byID[rv.ID] = rv
		}
	}
	out := make([]Verdict, len(sent))
	for i, p := range sent {
		out[i] = checkVerdict(p, byID[p.ID])
	}
	return out
}

func checkVerdict(p Pair, rv rawVerdict) Verdict {
	undecided := Verdict{ID: p.ID, Verdict: VerdictUndecided}
	switch rv.Verdict {
	case VerdictAccept:
		word := Normalize(rv.Word)
		if !acceptReasons[rv.Reason] || word == "" || len(word) > MaxTokenBytes ||
			FoldKey(word) != FoldKey(Normalize(p.Typed)) {
			return undecided
		}
		return Verdict{ID: p.ID, Verdict: VerdictAccept, Word: word, Reason: rv.Reason}
	case VerdictReject:
		if !rejectReasons[rv.Reason] {
			return undecided
		}
		return Verdict{ID: p.ID, Verdict: VerdictReject, Reason: rv.Reason}
	}
	return undecided
}

func decodeRaw(raw string) []rawVerdict {
	s := stripFence(strings.TrimSpace(raw))
	var obj struct {
		Verdicts []rawVerdict `json:"verdicts"`
	}
	if json.Unmarshal([]byte(s), &obj) == nil {
		return obj.Verdicts
	}
	var arr []rawVerdict
	if json.Unmarshal([]byte(s), &arr) == nil {
		return arr
	}
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		if json.Unmarshal([]byte(s[i:j+1]), &obj) == nil {
			return obj.Verdicts
		}
	}
	return nil
}

func stripFence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if nl := strings.Index(s, "\n"); nl >= 0 {
		s = s[nl+1:]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}
