package core

import (
	"encoding/json"
	"regexp"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Write in (v17): context key "writeIn" sets Clean up's output language; absent = as spoken.

const writeInContextKey = "writeIn"

var writeInPattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8})?$`)

// Whisper codes the CLDR display tables do not name.
var writeInNames = map[string]string{
	"jw":  "Javanese",
	"haw": "Hawaiian",
	"yue": "Cantonese",
}

// NormalizeWriteIn returns the Write in language code, or "" (spoken) for anything not a code.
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

// WriteInName is the English name of a Write in code ("cs" → "Czech"), else the code itself.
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

// Write in byte band vs the raw (measured: zh→en 1–1.7×, en→zh 0.6×, th/hi→en 0.5×, en→hi 1.6×).
const (
	writeInMinPercent = 25
	writeInMaxPercent = 300
	writeInShortRaw   = 20
)

// WriteInAcceptable: non-empty and, for a raw over 20 bytes, 25–300 % of its UTF-8 length.
func WriteInAcceptable(raw, out string) bool {
	if strings.TrimSpace(out) == "" {
		return false
	}
	if len(raw) <= writeInShortRaw {
		return true
	}
	return len(out)*100 >= len(raw)*writeInMinPercent && len(out)*100 <= len(raw)*writeInMaxPercent
}

// EnhancedAcceptableFor: WriteInAcceptable when the context has Write in, else EnhancedAcceptable.
func EnhancedAcceptableFor(raw, enhanced, contextJSON string) bool {
	if WriteInLanguage(contextJSON) != "" {
		return WriteInAcceptable(raw, enhanced)
	}
	return EnhancedAcceptable(raw, enhanced)
}
