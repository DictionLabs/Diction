package core

import (
	"os"
	"testing"
)

func TestParseOggOpusDurationMs_RealFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/tone_2500ms.ogg")
	if err != nil {
		t.Fatal(err)
	}
	got := ParseOggOpusDurationMs(data)
	if got < 2480 || got > 2520 {
		t.Fatalf("duration = %d ms, want ~2500", got)
	}
	if via := ParseAudioDurationMs(data); via != got {
		t.Fatalf("ParseAudioDurationMs = %d, want %d", via, got)
	}
}

func TestParseOggOpusDurationMs_TruncatedTailAndGarbage(t *testing.T) {
	data, _ := os.ReadFile("testdata/tone_2500ms.ogg")
	if got := ParseOggOpusDurationMs(data[:len(data)-5]); got <= 0 || got > 2520 {
		t.Fatalf("truncated tail = %d, want earlier page duration", got)
	}
	for _, b := range [][]byte{nil, []byte("OggS"), []byte("not audio at all, not audio at all")} {
		if got := ParseOggOpusDurationMs(b); got != 0 {
			t.Fatalf("garbage = %d, want 0", got)
		}
	}
}

func TestParseAudioDurationMs_WAVUnchanged(t *testing.T) {
	var buf = make([]byte, 0, 44+32000)
	w := &sliceWriter{&buf}
	_ = WriteWAVHeader(w, 32000)
	buf = append(buf, make([]byte, 32000)...)
	if got := ParseAudioDurationMs(buf); got != 1000 {
		t.Fatalf("wav = %d, want 1000", got)
	}
}

type sliceWriter struct{ b *[]byte }

func (s *sliceWriter) Write(p []byte) (int, error) { *s.b = append(*s.b, p...); return len(p), nil }
