package transcript

import (
	"strings"
	"testing"
)

func TestTextExceedsSpeech(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		speechMs int
		want     bool
	}{
		{"mall noise 2026-12-03 124543", "I'm not sure if I'm going to be able to do that.", 576, true},
		{"no speech at all", "Thank you.", 0, true},
		{"lone quiet word with no speech found", "Stop.", 0, false},
		{"long word-free text with no speech found", "我不确定我能不能做到这件事情", 0, true},
		{"fast real dictation 125226", strings.Repeat("a", 77), 3936, false},
		{"one word in a short burst", "Yes.", 200, false},
		{"a name in a short burst", "Christina.", 150, false},
		{"thank you", "Thank you.", 350, false},
		{"real short dictation 124709", "I'm gonna send you lots.", 3036, false},
		{"real short dictation 092124", "He said, 'Half, I said half.", 1888, false},
		{"empty text", "", 0, false},
		{"punctuation only", "...", 0, false},
	}
	for _, c := range cases {
		if got := TextExceedsSpeech(c.text, c.speechMs); got != c.want {
			t.Errorf("%s: TextExceedsSpeech(%q, %d) = %v, want %v", c.name, c.text, c.speechMs, got, c.want)
		}
	}
}
