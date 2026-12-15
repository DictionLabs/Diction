package core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const harveyLoop = "The world is a world of peace, and "
const harveyReal = "Heavy cream, New Line, Russet potatoes, New Line, Onions. New line Brisket? New line."

func harveyTranscript() string {
	return strings.Repeat(harveyLoop, 100) +
		strings.Repeat("of the world ", 300) +
		strings.Repeat("I've never heard of the people who are not in the public domain. ", 3) +
		harveyReal
}

func TestCollapsePhraseLoops_HarveyShape(t *testing.T) {
	in := harveyTranscript()
	if !hasRepeatedPhrase(in) {
		t.Fatal("an 8-word phrase repeated 100 times must be detected as a loop")
	}
	out := collapsePhraseLoops(in)
	if !strings.HasSuffix(out, harveyReal) {
		t.Errorf("the user's real words must survive intact, got tail %q", out[max(0, len(out)-120):])
	}
	if n := strings.Count(out, "world is a world of peace"); n != 1 {
		t.Errorf("loop phrase kept %d times, want 1", n)
	}
	if len(out) > 400 {
		t.Errorf("collapsed transcript still %d chars", len(out))
	}
}

func TestCollapsePhraseLoops_LeavesLegitimateRepetition(t *testing.T) {
	for _, s := range []string{
		"no, no, no, no, I said no",
		"eggs, milk, eggs, milk, bread, eggs, milk",
		"yes sir yes sir yes sir",
		"the world is a world of peace, and the world is a world of peace",
		"",
	} {
		if got := collapsePhraseLoops(s); got != s {
			t.Errorf("collapsePhraseLoops(%q) = %q, want unchanged", s, got)
		}
	}
}

func TestTranscriptionHandler_CollapsesMultiWordLoop(t *testing.T) {
	primary, primaryHits := countingBackend(t, http.StatusOK, harveyTranscript())
	fallback, _ := countingBackend(t, http.StatusOK, "unused")
	g := hallucinationGateway(t, primary.URL, fallback.URL)

	rr := postHallucinationRequest(t, g)

	if rr.Code != http.StatusOK {
		t.Fatalf("status %d, body %.200s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if primaryHits.Load() != 1 {
		t.Errorf("primary hits = %d, want 1 (collapse, not retry)", primaryHits.Load())
	}
	if !strings.Contains(body, "Russet potatoes") {
		t.Errorf("real words missing from %.300s", body)
	}
	if len(body) > 600 {
		t.Errorf("response still %d bytes; loop not collapsed", len(body))
	}
}

func TestStreaming_CollapsesMultiWordLoop(t *testing.T) {
	text := harveyTranscript()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseMultipartForm(50 << 20)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"text":%q}`, text)
	}))
	t.Cleanup(backend.Close)
	srv := liveGateway(t, backend.URL, LiveConfig{})
	frames := streamPCM(t, srv, "", pcmPattern(1500), 0)
	got := lastResultText(t, frames)
	if !strings.HasSuffix(got, harveyReal) || len(got) > 400 {
		t.Fatalf("final has %d chars, want the loop collapsed and the real words kept: %.200s", len(got), got)
	}
}
