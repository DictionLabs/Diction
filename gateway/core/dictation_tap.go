package core

import (
	"context"
	"sync"
)

// DictationTap collects a dictation's audio and texts for a host hook; nil tap = no-op methods.
type DictationTap struct {
	mu sync.Mutex

	audio      []byte
	audioCodec string

	Model      string
	Language   string
	RawText    string
	FinalText  string
	Mode       string
	Status     string
	DurationMs int64
	// SentFrames are the exact result frames written to the client, in order.
	SentFrames []string
	finalSet   bool
	// Mic / VP as the app reported them at the end (the stream's done frame).
	Mic string
	VP  string
}

type dictationTapKey struct{}

func WithDictationTap(ctx context.Context, t *DictationTap) context.Context {
	return context.WithValue(ctx, dictationTapKey{}, t)
}

func DictationTapFrom(ctx context.Context) *DictationTap {
	t, _ := ctx.Value(dictationTapKey{}).(*DictationTap)
	return t
}

func (t *DictationTap) AddAudio(codec string, b []byte) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.audioCodec == "" {
		t.audioCodec = codec
	}
	t.audio = append(t.audio, b...)
}

func (t *DictationTap) SetRaw(model, language, text string, durationMs int64) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Model, t.Language, t.RawText = model, language, text
	if durationMs > 0 {
		t.DurationMs = durationMs
	}
}

// SetFinal records the plaintext the client receives and the exact frame/body that carried it.
func (t *DictationTap) SetFinal(text, mode, status string, sent []byte) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.FinalText, t.Mode, t.Status, t.finalSet = text, mode, status, true
	if sent != nil {
		t.SentFrames = append(t.SentFrames, string(sent))
	}
}

// SetMic records the recording mic and voice processing the client reported at the end.
func (t *DictationTap) SetMic(mic, vp string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Mic, t.VP = mic, vp
}

// SetEnhanced records split enhance's second frame; a failed one leaves the raw text as final.
func (t *DictationTap) SetEnhanced(text, mode string, failed bool, sent []byte) {
	if t == nil {
		return
	}
	if !failed {
		t.SetFinal(text, mode, "", sent)
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.SentFrames = append(t.SentFrames, string(sent))
}

// Snapshot returns a copy safe to hand to another goroutine.
func (t *DictationTap) Snapshot() (audio []byte, codec string, c DictationTapView) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]byte(nil), t.audio...), t.audioCodec, DictationTapView{
		Model: t.Model, Language: t.Language, RawText: t.RawText, FinalText: t.FinalText,
		Mode: t.Mode, Status: t.Status, DurationMs: t.DurationMs, FinalSet: t.finalSet,
		SentFrames: append([]string(nil), t.SentFrames...),
		Mic:        t.Mic, VP: t.VP,
	}
}

type DictationTapView struct {
	Model      string
	Language   string
	RawText    string
	FinalText  string
	Mode       string
	Status     string
	DurationMs int64
	FinalSet   bool
	SentFrames []string
	Mic        string
	VP         string
}
