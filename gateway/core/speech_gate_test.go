package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

const mallNoiseText = "I'm not sure if I'm going to be able to do that."

func speechBackend(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func withCapturedNoSpeech(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	prev := OnNoSpeech
	OnNoSpeech = func(context.Context) { n.Add(1) }
	t.Cleanup(func() { OnNoSpeech = prev })
	return &n
}

func TestProxyToBackend_SpeechGate(t *testing.T) {
	cases := []struct {
		name, body, want string
		fired            int32
	}{
		{"invented text blanked", fmt.Sprintf(`{"text":%q,"speech_ms":576}`, mallNoiseText), "", 1},
		{"short real word kept", `{"text":"Yes.","speech_ms":220}`, "Yes.", 0},
		{"no speech_ms, nothing checked", fmt.Sprintf(`{"text":%q}`, mallNoiseText), mallNoiseText, 0},
		{"real sentence kept", `{"text":"I'm gonna send you lots.","speech_ms":3036}`, "I'm gonna send you lots.", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fired := withCapturedNoSpeech(t)
			backend := speechBackend(t, c.body)
			target, _ := url.Parse(backend.URL)
			ctx := withNoSpeechMark(context.Background())
			got, err := testGateway().proxyToBackend(ctx, target, audioPayload{data: make([]byte, 3200), filename: "audio.wav"},
				&Backend{Name: "cohere-transcribe"}, "en", "", "")
			if err != nil {
				t.Fatalf("proxyToBackend: %v", err)
			}
			if got != c.want {
				t.Errorf("text = %q, want %q", got, c.want)
			}
			if fired.Load() != c.fired || noSpeechBlanked(ctx) != (c.fired > 0) {
				t.Errorf("OnNoSpeech fired %d (mark %v), want %d", fired.Load(), noSpeechBlanked(ctx), c.fired)
			}
		})
	}
}

func TestProxyToBackend_SpeechGateOff(t *testing.T) {
	t.Setenv("DICTION_SPEECH_GATE", "false")
	backend := speechBackend(t, fmt.Sprintf(`{"text":%q,"speech_ms":0}`, mallNoiseText))
	target, _ := url.Parse(backend.URL)
	got, _ := testGateway().proxyToBackend(context.Background(), target, audioPayload{data: make([]byte, 3200), filename: "audio.wav"},
		&Backend{Name: "cohere-transcribe"}, "en", "", "")
	if got != mallNoiseText {
		t.Errorf("gate off: text = %q, want it untouched", got)
	}
}

func TestStreaming_SpeechGateBlanksInventedText(t *testing.T) {
	fired := withCapturedNoSpeech(t)
	backend := speechBackend(t, fmt.Sprintf(`{"text":%q,"speech_ms":160}`, mallNoiseText))
	srv := liveGateway(t, backend.URL, LiveConfig{})
	frames := streamPCM(t, srv, "", pcmPattern(0, 300, 1600), 0)
	if got := lastResultText(t, frames); got != "" {
		t.Fatalf("final = %q, want empty", got)
	}
	if fired.Load() != 1 {
		t.Errorf("OnNoSpeech fired %d times, want 1", fired.Load())
	}
}

func TestTranscriptionHandler_SpeechGateBlanksInventedText(t *testing.T) {
	fired := withCapturedNoSpeech(t)
	backend := speechBackend(t, fmt.Sprintf(`{"text":%q,"speech_ms":160}`, mallNoiseText))
	g := hallucinationGateway(t, backend.URL, backend.URL)
	body, ct := buildMultipart(t, map[string]string{"language": "en"}, "audio.wav", "RIFFfake-audio")
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	rr := httptest.NewRecorder()
	g.TranscriptionHandler()(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rr.Code)
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out.Text != "" {
		t.Fatalf("body %q, want empty text (err %v)", rr.Body.String(), err)
	}
	if fired.Load() != 1 {
		t.Errorf("OnNoSpeech fired %d times, want 1", fired.Load())
	}
}
