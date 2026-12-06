package textpolish

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Status is the wire "status" of a Fix Text response.
type Status string

const (
	StatusOK        Status = "ok"        // the text changed; "text" holds the result
	StatusUnchanged Status = "unchanged" // the model returned the same text; "text" is the input
	StatusFailed    Status = "failed"    // LLM error or a tripped guard; "text" is the input
)

// Failure reasons (log only, never on the wire).
const (
	ReasonEmpty         = "empty"
	ReasonTooLong       = "too_long"
	ReasonTooShort      = "too_short"
	ReasonBrokenText    = "broken_text"
	ReasonContextCopied = "context_copied"
	ReasonLLM           = "llm_error"
)

// Outcome is the result of one Fix Text run; Text is always safe to write into the field.
type Outcome struct {
	Status Status
	Text   string
	Reason string
}

// Failed is the outcome for an input whose run could not produce a usable result.
func Failed(input, reason string) Outcome {
	return Outcome{Status: StatusFailed, Text: input, Reason: reason}
}

// minContextCopyRunes: a <before>/<after> this long found in the output was copied.
const minContextCopyRunes = 12

// Accept turns the raw reply into an Outcome; a tripped guard is "failed", never "unchanged".
func Accept(in Input, raw string) Outcome {
	input := strings.TrimSpace(in.Text)
	out := clean(raw, input)
	switch {
	case out == "":
		return Failed(in.Text, ReasonEmpty)
	case !lengthOK(input, out):
		return Failed(in.Text, ReasonTooLong)
	case strings.TrimSpace(in.Instruction) == "" && droppedContent(input, out):
		return Failed(in.Text, ReasonTooShort)
	case strings.ContainsRune(out, utf8.RuneError) && !strings.ContainsRune(input, utf8.RuneError):
		return Failed(in.Text, ReasonBrokenText)
	case copiedContext(input, out, in.Before) || copiedContext(input, out, in.After) ||
		copiedBeforeTail(input, out, in.Before) || copiedAfterHead(input, out, in.After):
		return Failed(in.Text, ReasonContextCopied)
	case norm.NFC.String(out) == norm.NFC.String(input):
		return Outcome{Status: StatusUnchanged, Text: in.Text}
	}
	return Outcome{Status: StatusOK, Text: out}
}

// clean trims the reply and strips a code fence, <text> tags or quotes the input itself lacks.
func clean(raw, input string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(input, "```") {
		s = stripFence(s)
	}
	if t, ok := strings.CutPrefix(s, "<text>"); ok {
		if t, ok = strings.CutSuffix(t, "</text>"); ok {
			s = strings.TrimSpace(t)
		}
	}
	s = unescapeTags(s)
	if strings.ContainsAny(firstRune(input), quoteMarks) {
		return s // the input is quoted itself, maybe in another style: keep the reply's quotes
	}
	for _, q := range quotePairs {
		if len(s) >= len(q[0])+len(q[1]) && strings.HasPrefix(s, q[0]) && strings.HasSuffix(s, q[1]) {
			inner := s[len(q[0]) : len(s)-len(q[1])]
			if !strings.Contains(inner, q[0]) && !strings.Contains(inner, q[1]) {
				s = strings.TrimSpace(inner)
			}
			break
		}
	}
	return s
}

// quotePairs are the wrapping quotes a model adds; quoteMarks is every mark in them.
var quotePairs = [][2]string{{`"`, `"`}, {"“", "”"}, {"'", "'"}, {"„", "“"}, {"«", "»"}}

const quoteMarks = `"“”'„«»`

func firstRune(s string) string {
	_, n := utf8.DecodeRuneInString(s)
	return s[:n]
}

func stripFence(s string) string {
	if !strings.HasPrefix(s, "```") || !strings.HasSuffix(s, "```") || len(s) < 6 {
		return s
	}
	body := s[3 : len(s)-3]
	if nl := strings.IndexByte(body, '\n'); nl >= 0 && isFenceTag(body[:nl]) {
		body = body[nl+1:] // drop an empty line or a language tag such as ```text
	}
	return strings.TrimSpace(body)
}

// isFenceTag: an empty opening line or a short lowercase identifier (text, go, c++, objective-c).
func isFenceTag(line string) bool {
	line = strings.TrimRight(line, " \t\r")
	if len(line) > 20 {
		return false
	}
	for i, r := range line {
		letter := r >= 'a' && r <= 'z'
		tail := i > 0 && (r >= '0' && r <= '9' || strings.ContainsRune("+#._-", r))
		if !letter && !tail {
			return false
		}
	}
	return true
}

// lengthOK is the runaway guard: at most 5× the input, or input + 200 runes for short inputs.
func lengthOK(input, out string) bool {
	in := utf8.RuneCountInString(input)
	return utf8.RuneCountInString(out) <= max(5*in, in+200)
}

// minDroppedCheckRunes: below this a fix may legitimately halve the text ("ok ok ok" → "OK").
const minDroppedCheckRunes = 20

// droppedContent: under the Default, a reply under half the input answered the text, not fixed it.
func droppedContent(input, out string) bool {
	in := utf8.RuneCountInString(input)
	return in >= minDroppedCheckRunes && utf8.RuneCountInString(out)*2 < in
}

// copiedBeforeTail: the reply, unlike the input, starts with the last 12+ runes of <before>.
func copiedBeforeTail(input, out, before string) bool {
	b, o := foldRunes(strings.TrimSpace(before)), foldRunes(out)
	for k := minContextCopyRunes; k <= len(b) && k <= len(o); k++ {
		if slices.Equal(o[:k], b[len(b)-k:]) {
			return !hasRunePrefix(foldRunes(input), b[len(b)-k:])
		}
	}
	return false
}

// copiedAfterHead: the reply, unlike the input, ends with the first 12+ runes of <after>.
func copiedAfterHead(input, out, after string) bool {
	a, o := foldRunes(strings.TrimSpace(after)), foldRunes(out)
	for k := minContextCopyRunes; k <= len(a) && k <= len(o); k++ {
		if slices.Equal(o[len(o)-k:], a[:k]) {
			return !hasRuneSuffix(foldRunes(input), a[:k])
		}
	}
	return false
}

// foldRunes lowercases rune by rune, so a recapitalised copy still matches.
func foldRunes(s string) []rune {
	r := []rune(norm.NFC.String(s))
	for i := range r {
		r[i] = unicode.ToLower(r[i])
	}
	return r
}

func hasRunePrefix(s, p []rune) bool { return len(s) >= len(p) && slices.Equal(s[:len(p)], p) }
func hasRuneSuffix(s, p []rune) bool { return len(s) >= len(p) && slices.Equal(s[len(s)-len(p):], p) }

// copiedContext reports a read-only surrounding pasted into the output (it would appear twice).
func copiedContext(input, out, context string) bool {
	c := strings.TrimSpace(context)
	return utf8.RuneCountInString(c) >= minContextCopyRunes && strings.Contains(out, c) && !strings.Contains(input, c)
}
