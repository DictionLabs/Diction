package core

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func uploadOverHTTP(t *testing.T, backendHandler http.HandlerFunc, expect bool) string {
	t.Helper()
	backend := httptest.NewServer(backendHandler)
	defer backend.Close()
	g := &Gateway{
		backends: []Backend{{Name: "solo", URL: backend.URL, Aliases: []string{"solo"}}},
		health:   newHealthState(), defaultModel: "solo", maxBodySize: 10 << 20,
	}
	srv := httptest.NewServer(g.TranscriptionHandler())
	defer srv.Close()

	body, contentType := buildMultipart(t, nil, "a.wav", strings.Repeat("a", 2<<20))
	req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if expect {
		req.Header.Set("Expect", "100-continue")
	}
	client := &http.Client{Transport: &http.Transport{ExpectContinueTimeout: time.Second}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", resp.StatusCode, out)
	}
	return string(out)
}

func TestTranscription_ExpectContinueGetsAnAnswer(t *testing.T) {
	var forwarded string
	out := uploadOverHTTP(t, func(w http.ResponseWriter, r *http.Request) {
		forwarded = r.Header.Get("Expect")
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = w.Write([]byte(`{"text":"hello"}`))
	}, true)
	if !strings.Contains(out, "hello") {
		t.Errorf("body %q", out)
	}
	if forwarded != "" {
		t.Errorf("Expect %q reached the backend; the gateway already answered it", forwarded)
	}
}

func TestTranscription_InterimBackendResponseIsNotTheAnswer(t *testing.T) {
	out := uploadOverHTTP(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusProcessing)
		_, _ = w.Write([]byte(`{"text":"hello"}`))
	}, false)
	if !strings.Contains(out, "hello") {
		t.Errorf("body %q", out)
	}
}
