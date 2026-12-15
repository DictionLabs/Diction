package core

import (
	"context"
	"testing"
)

func TestDictationTapNilIsNoOp(t *testing.T) {
	tap := DictationTapFrom(context.Background())
	if tap != nil {
		t.Fatal("no tap in a plain context")
	}
	tap.AddAudio(CodecPCMRaw, []byte{1})
	tap.SetRaw("m", "en", "raw", 1)
	tap.SetFinal("final", "", "", []byte("{}"))
	tap.SetEnhanced("enh", "cleanup", false, []byte("{}"))
}

func TestDictationTapCollects(t *testing.T) {
	tap := &DictationTap{}
	ctx := WithDictationTap(context.Background(), tap)
	got := DictationTapFrom(ctx)
	got.AddAudio(CodecOggOpus, []byte("Ogg"))
	got.AddAudio("", []byte("S"))
	got.SetRaw("parakeet", "cs", "ahoj", 900)
	got.SetFinal("ahoj", "", "", []byte(`{"text":"ahoj"}`))
	got.SetEnhanced("", "", true, []byte(`{"type":"enhanced","status":"failed"}`))
	audio, codec, v := tap.Snapshot()
	if string(audio) != "OggS" || codec != CodecOggOpus {
		t.Fatalf("audio=%q codec=%s", audio, codec)
	}
	if v.FinalText != "ahoj" || !v.FinalSet || len(v.SentFrames) != 2 || v.DurationMs != 900 || v.Model != "parakeet" {
		t.Fatalf("view=%+v", v)
	}
	got.SetEnhanced("Ahoj.", "cleanup", false, []byte(`{"type":"enhanced","text":"Ahoj."}`))
	if _, _, v = tap.Snapshot(); v.FinalText != "Ahoj." || v.Mode != "cleanup" || len(v.SentFrames) != 3 {
		t.Fatalf("enhanced view=%+v", v)
	}
}

func TestStreamDoneFrameReportsMicToTap(t *testing.T) {
	tap := &DictationTap{}
	s := &streamSession{tap: tap, phase: readContextSeen}
	if !s.handleText([]byte(`{"action":"done","mic":"airpods","vp":"10u"}`)) {
		t.Fatal("done frame must end the read loop")
	}
	if _, _, v := tap.Snapshot(); v.Mic != "airpods" || v.VP != "10u" {
		t.Fatalf("view=%+v", v)
	}
	// Without a tap (every other request) the same frame is just "done".
	if !(&streamSession{phase: readContextSeen}).handleText([]byte(`{"action":"done","mic":"x"}`)) {
		t.Fatal("done without tap")
	}
}
