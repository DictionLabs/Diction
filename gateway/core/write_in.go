package core

import (
	"encoding/json"
	"regexp"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Write in (v17): the language a dictation's Clean up writes its text in, chosen per app in the
// iOS app (context key "writeIn"). Absent = same as spoken, exactly as before the key existed.
// Only Clean up reads it; edit intents, Fix Text and summaries never do.

const writeInContextKey = "writeIn"

var writeInPattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8})?$`)

// Whisper codes the CLDR display tables do not name.
var writeInNames = map[string]string{
	"jw":  "Javanese",
	"haw": "Hawaiian",
	"yue": "Cantonese",
}

// NormalizeWriteIn returns the language code a Write in value asks for, or "" for same as
// spoken: empty, "auto", "spoken" and anything that is not a plain language code (it is
// interpolated into the prompt, so free text never passes).
func NormalizeWriteIn(v string) string {
	v = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(v, "_", "-")))
	if v == "" || IsAutoDetect(v) || v == "spoken" || !writeInPattern.MatchString(v) {
		return ""
	}
	return v
}

// WriteInLanguage returns the normalised Write in code of a cleanup context JSON ("" = none).
func WriteInLanguage(contextJSON string) string {
	if contextJSON == "" || !strings.Contains(contextJSON, writeInContextKey) {
		return ""
	}
	var obj struct {
		WriteIn string `json:"writeIn"`
	}
	if json.Unmarshal([]byte(contextJSON), &obj) != nil {
		return ""
	}
	return NormalizeWriteIn(obj.WriteIn)
}

// WriteInName is the English name the prompt uses for a Write in code ("cs" → "Czech",
// "zh-hant" → "Traditional Chinese"); the code itself when no name is known.
func WriteInName(code string) string {
	if code == "" {
		return ""
	}
	if n, ok := writeInNames[code]; ok {
		return n
	}
	tag, err := language.Parse(code)
	if err != nil {
		return code
	}
	if n := display.English.Tags().Name(tag); n != "" && !strings.EqualFold(n, code) {
		return n
	}
	return code
}

// Byte band for a Write in output against its raw. Translation changes every word, so the
// word-based guards cannot judge it; UTF-8 bytes stay within this band across scripts (measured
// shapes: zh→en ≈ 1–1.7×, en→zh ≈ 0.6×, th/hi→en ≈ 0.5×, en→hi ≈ 1.6×).
const (
	writeInMinPercent = 25
	writeInMaxPercent = 300
	writeInShortRaw   = 20
)

// WriteInAcceptable is the guard for a Clean up that was asked to write in another language:
// non-empty, and for a raw over 20 bytes within 25 %–300 % of its UTF-8 length. It replaces the
// word-overlap and word-keep guards only when Write in is set.
func WriteInAcceptable(raw, out string) bool {
	if strings.TrimSpace(out) == "" {
		return false
	}
	if len(raw) <= writeInShortRaw {
		return true
	}
	return len(out)*100 >= len(raw)*writeInMinPercent && len(out)*100 <= len(raw)*writeInMaxPercent
}

// EnhancedAcceptableFor is EnhancedAcceptable unless the context asks for Write in, then
// WriteInAcceptable.
func EnhancedAcceptableFor(raw, enhanced, contextJSON string) bool {
	if WriteInLanguage(contextJSON) != "" {
		return WriteInAcceptable(raw, enhanced)
	}
	return EnhancedAcceptable(raw, enhanced)
}
