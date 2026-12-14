package core

import (
	"context"
	"log"
	"sync/atomic"
	"unicode/utf8"

	"github.com/DictionLabs/Diction/gateway/core/transcript"
)

// OnNoSpeech is called once per backend result the speech gate blanks.
var OnNoSpeech func(ctx context.Context)

type noSpeechKey struct{}

func withNoSpeechMark(ctx context.Context) context.Context {
	return context.WithValue(ctx, noSpeechKey{}, new(atomic.Bool))
}

func noSpeechBlanked(ctx context.Context) bool {
	m, _ := ctx.Value(noSpeechKey{}).(*atomic.Bool)
	return m != nil && m.Load()
}

// blankWithoutSpeech drops a transcript the VAD's speech_ms cannot hold (DICTION_SPEECH_GATE).
func blankWithoutSpeech(ctx context.Context, backend, text string, speechMs *int) bool {
	if speechMs == nil || text == "" || !EnvBoolOrDefault("DICTION_SPEECH_GATE", true) ||
		!transcript.TextExceedsSpeech(text, *speechMs) {
		return false
	}
	log.Printf("stt: %d chars from %d ms of speech (backend=%s); no speech, empty result",
		utf8.RuneCountInString(text), *speechMs, backend)
	if m, _ := ctx.Value(noSpeechKey{}).(*atomic.Bool); m != nil {
		m.Store(true)
	}
	if OnNoSpeech != nil {
		OnNoSpeech(ctx)
	}
	return true
}
