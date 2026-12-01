package vocabjudge

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	ErrInvalidBody  = errors.New("invalid_body")
	ErrTooManyPairs = errors.New("too_many_pairs")

	idPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	langPattern = regexp.MustCompile(`^(auto|[a-z]{2,3}(-[A-Za-z0-9]{2,8})?)$`)
)

// Normalize is the shared normal form: NFC, trimmed, whitespace runs collapsed to one space.
func Normalize(s string) string {
	return strings.Join(strings.Fields(norm.NFC.String(s)), " ")
}

// FoldKey is the "same word, capitalisation aside" form: NFC, dotted/dotless I to i, lower-cased.
func FoldKey(s string) string {
	s = norm.NFC.String(s)
	s = strings.NewReplacer("İ", "i", "ı", "i").Replace(s)
	return strings.ToLower(s)
}

// DecodeRequest reads and validates a request body. Unknown fields are ignored.
func DecodeRequest(body io.Reader) (Request, error) {
	var req Request
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		return Request{}, ErrInvalidBody
	}
	if len(req.Pairs) == 0 {
		return Request{}, ErrInvalidBody
	}
	if len(req.Pairs) > MaxPairs {
		return Request{}, ErrTooManyPairs
	}
	seen := make(map[string]bool, len(req.Pairs))
	for i := range req.Pairs {
		p := &req.Pairs[i]
		if !idPattern.MatchString(p.ID) || seen[p.ID] {
			return Request{}, ErrInvalidBody
		}
		seen[p.ID] = true
		p.Count = min(max(p.Count, 1), MaxCount)
	}
	if !langPattern.MatchString(req.Language) {
		req.Language = ""
	}
	return req, nil
}

// Prefilter applies the token grammar; when ok is false, reason is ReasonSens or ReasonInval.
func Prefilter(p Pair) (reason string, ok bool) {
	if !cleanText(p.Heard) || !cleanText(p.Typed) {
		return ReasonInval, false
	}
	heard, typed := Normalize(p.Heard), Normalize(p.Typed)
	if heard == "" || typed == "" || heard == typed {
		return ReasonInval, false
	}
	sides := [][]string{strings.Split(heard, " "), strings.Split(typed, " ")}
	for _, toks := range sides {
		if len(strings.Join(toks, " ")) > MaxTokenBytes || len(toks) > MaxWords {
			return ReasonInval, false
		}
	}
	if anyToken(sides, sensitiveToken) {
		return ReasonSens, false
	}
	if anyToken(sides, func(t string) bool { return !validToken(t) }) {
		return ReasonInval, false
	}
	return "", true
}

func anyToken(sides [][]string, f func(string) bool) bool {
	for _, toks := range sides {
		for _, t := range toks {
			if f(t) {
				return true
			}
		}
	}
	return false
}

// cleanText rejects invalid UTF-8 and control, format (bidi, zero-width) or custom-area characters.
func cleanText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) {
			return false
		}
		if unicode.IsSpace(r) && r != ' ' {
			return false
		}
	}
	return true
}

func sensitiveToken(t string) bool {
	for _, r := range t {
		if unicode.IsNumber(r) || strings.ContainsRune("@/:.", r) {
			return true
		}
	}
	return false
}

func validToken(t string) bool {
	runes := []rune(t)
	if len(runes) < MinTokenRunes || len(runes) > MaxTokenRunes {
		return false
	}
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r) || unicode.IsMark(r):
		case r == '\'' || r == '’' || r == '-':
			if i == 0 || i == len(runes)-1 {
				return false
			}
		default:
			return false
		}
	}
	return unicode.IsLetter(runes[0])
}
