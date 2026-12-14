package transcript

import (
	"strings"
	"unicode"
)

// Bounds for TextExceedsSpeech, measured 2026-12-03 on kept clips and Speech Commands v0.02.
const (
	speechGateSlackLetters  = 10
	speechGateLettersPerSec = 30
)

// TextExceedsSpeech: more letters than slack plus per-second rate; no speech keeps one short word.
func TextExceedsSpeech(text string, speechMs int) bool {
	letters := 0
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			letters++
		}
	}
	if letters == 0 {
		return false
	}
	if speechMs <= 0 {
		return len(strings.Fields(text)) > 1 || letters > speechGateSlackLetters
	}
	return letters > speechGateSlackLetters+speechGateLettersPerSec*speechMs/1000
}
