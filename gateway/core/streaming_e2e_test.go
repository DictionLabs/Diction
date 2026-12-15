package core

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The stream answer is sealed like HTTP when the client sends X-Diction-E2E on the upgrade.

func testE2EKey(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testE2EPub(k *ecdh.PrivateKey) string {
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())
}

// testOpen opens one {"ct","pk"} envelope with the client's private key.
func testOpen(t *testing.T, k *ecdh.PrivateKey, ct, pk string) string {
	t.Helper()
	pkBytes, err := base64.RawURLEncoding.DecodeString(pk)
	if err != nil {
		t.Fatalf("pk base64: %v", err)
	}
	serverPub, err := ecdh.X25519().NewPublicKey(pkBytes)
	if err != nil {
		t.Fatalf("pk: %v", err)
	}
	shared, err := k.ECDH(serverPub)
	if err != nil {
		t.Fatal(err)
	}
	ctBytes, err := base64.RawURLEncoding.DecodeString(ct)
	if err != nil {
		t.Fatalf("ct base64: %v", err)
	}
	return string(testAESGCMDecrypt(t, hkdfSHA256(shared, []byte("diction-transcript-v1")), ctBytes))
}

// testOpenFrame renders a frame for the golden log, with sealed ct/pk replaced and text opened.
func testOpenFrame(t *testing.T, k *ecdh.PrivateKey, data []byte) string {
	t.Helper()
	var f struct {
		Text *string `json:"text"`
		E2E  *struct {
			CT string `json:"ct"`
			PK string `json:"pk"`
		} `json:"e2e"`
	}
	if err := json.Unmarshal(data, &f); err != nil || f.E2E == nil {
		return string(data)
	}
	if f.Text != nil && *f.Text != "" {
		t.Errorf("sealed frame carries plaintext text: %s", data)
	}
	opened := testOpen(t, k, f.E2E.CT, f.E2E.PK)
	s := strings.Replace(string(data), f.E2E.CT, "CT", 1)
	s = strings.Replace(s, f.E2E.PK, "PK", 1)
	return fmt.Sprintf("%s opened=%q", s, opened)
}

func streamE2EScenarios(t *testing.T) []sgScenario {
	key := testE2EKey(t)
	pcm := func(c sgClient) { c.audio(3200); c.done() }
	mk := func(name, query string, inline, post sgPostFn,
		hook func(context.Context, *http.Request, string, string, string) (string, bool),
	) sgScenario {
		return sgScenario{name: name, query: "language=en&" + query, backends: sgTwoBackends(goldOK("raw text"), goldOK("fb")),
			inline: inline, post: post, intentHook: hook, client: pcm, e2eKey: key}
	}
	ok := sgPP("clean text", "transcribe", nil)
	fail := sgPP("", "", errors.New("llm down"))
	switchOff := func(*testing.T) func() {
		prev := streamE2EEnabled
		streamE2EEnabled = false
		return func() { streamE2EEnabled = prev }
	}
	off := mk("e2e_kill_switch_off_plaintext", "enhance=true", ok, nil, nil)
	off.pre = switchOff
	empty := sgScenario{name: "e2e_empty_result_unsealed", query: "language=en", backends: sgOKBackend(""), client: pcm, e2eKey: key}
	return []sgScenario{
		{name: "e2e_result", query: "language=en", backends: sgOKBackend("hello world"), client: pcm, e2eKey: key},
		empty,
		mk("e2e_enhance_ok", "enhance=true", ok, nil, nil),
		mk("e2e_enhance_error_raw_sealed", "enhance=true", fail, nil, nil),
		mk("e2e_edit_failed_unsealed", "enhance=true&intent=edit", fail, nil, nil),
		mk("e2e_auto_edit_intent_plain_result_sealed", "enhance=true", sgPP("edited", "edit", nil), nil, sgAutoIntent("edit", true)),
		mk("e2e_split_ok", "enhance=true&split_enhance=true", ok, nil, nil),
		mk("e2e_split_post_delivery", "enhance=true&split_enhance=true", sgPP("inline", "m", nil), sgPP("post", "m", nil), nil),
		mk("e2e_split_enhance_failed", "enhance=true&split_enhance=true", fail, nil, nil),
		off,
	}
}

const streamE2EGoldenPath = "testdata/streaming_e2e_golden.txt"

func TestStreamE2E_GoldenBehaviour(t *testing.T) {
	var sb strings.Builder
	for _, sc := range streamE2EScenarios(t) {
		sb.WriteString("=== " + sc.name + "\n")
		sb.WriteString(runStreamScenario(t, sc, currentStreamingHandler))
	}
	got := sb.String()
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(streamE2EGoldenPath, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(streamE2EGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Fatalf("golden mismatch at line %d:\n got: %s\nwant: %s", i+1, gl[i], wl[i])
			}
		}
		t.Fatalf("golden length mismatch: got %d lines, want %d", len(gl), len(wl))
	}
}

// dialE2E runs one PCM session with the given X-Diction-E2E value and returns every text frame.
func dialE2E(t *testing.T, url, header string, frames int) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{HTTPHeader: http.Header{"X-Diction-E2E": []string{header}}}
	conn, _, err := websocket.Dial(ctx, url, opts)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()
	var (
		got []string
		mu  sync.Mutex
	)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			typ, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText {
				mu.Lock()
				got = append(got, string(data))
				mu.Unlock()
			}
		}
	}()
	for i := 0; i < frames; i++ {
		if err := conn.Write(ctx, websocket.MessageBinary, make([]byte, 3200)); err != nil {
			t.Fatalf("write audio: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"action":"done"}`)); err != nil {
		t.Fatalf("write done: %v", err)
	}
	<-readDone
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), got...)
}

func TestStreamE2E_InterimsSealed(t *testing.T) {
	installFakePreview(t, 0)
	srv, _ := startStreamingServer(t, "final words", http.StatusOK)
	key := testE2EKey(t)

	frames := dialE2E(t, wsURL(srv, "language=cs&preview=cloud"), testE2EPub(key), 5)
	if len(frames) < 2 {
		t.Fatalf("want interims + result, got %q", frames)
	}
	for i, f := range frames {
		if strings.Contains(f, "final words") || strings.Contains(f, `"i1"`) {
			t.Fatalf("frame %d carries plaintext: %s", i, f)
		}
		var fr struct {
			Type string                   `json:"type"`
			Text string                   `json:"text"`
			E2E  *struct{ CT, PK string } `json:"e2e"`
		}
		if err := json.Unmarshal([]byte(f), &fr); err != nil || fr.E2E == nil || fr.Text != "" {
			t.Fatalf("frame %d not sealed: %s", i, f)
		}
		opened := testOpen(t, key, fr.E2E.CT, fr.E2E.PK)
		last := i == len(frames)-1
		switch {
		case last && (fr.Type != "" || opened != "final words"):
			t.Fatalf("result frame type=%q opened %q", fr.Type, opened)
		case !last && (fr.Type != "interim" || !strings.HasPrefix(opened, "i")):
			t.Fatalf("interim frame %d type=%q opened %q", i, fr.Type, opened)
		}
	}
}

func TestStreamE2E_BadClientKey_PlaintextAndReported(t *testing.T) {
	srv, _ := startStreamingServer(t, "final words", http.StatusOK)
	var (
		mu    sync.Mutex
		kinds []string
	)
	prev := OnError
	OnError = func(_ context.Context, e ErrorEvent) {
		mu.Lock()
		kinds = append(kinds, e.Kind+"@"+e.Endpoint)
		mu.Unlock()
	}
	t.Cleanup(func() { waitHandlers(t); OnError = prev })

	frames := dialE2E(t, wsURL(srv, "language=cs"), "not-a-key", 2)
	if len(frames) != 1 || frames[0] != `{"text":"final words"}` {
		t.Fatalf("frames %q, want the plaintext result (as HTTP does on encrypt failure)", frames)
	}
	waitHandlers(t)
	mu.Lock()
	defer mu.Unlock()
	if len(kinds) != 1 || kinds[0] != "e2e_encrypt@"+routeAudioStream {
		t.Fatalf("OnError kinds %q, want one e2e_encrypt on the stream route", kinds)
	}
}

func TestStreamE2E_NoHeader_ByteIdentical(t *testing.T) {
	srv, _ := startStreamingServer(t, "final words", http.StatusOK)
	frames := runPreviewSession(t, srv, "language=cs", 2)
	if len(frames) != 1 || frames[0] != `{"text":"final words"}` {
		t.Fatalf("frames %q", frames)
	}
}
