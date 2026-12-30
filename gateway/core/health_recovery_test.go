package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// bootingBackend answers /health with 503 until ready is set, and transcribes when ready.
func bootingBackend(t *testing.T) (srv *httptest.Server, ready *atomic.Bool, healthHits *atomic.Int32) {
	t.Helper()
	ready, healthHits = &atomic.Bool{}, &atomic.Int32{}
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			healthHits.Add(1)
		}
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"text":"hello"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, ready, healthHits
}

func recoveryGateway(b Backend) *Gateway {
	return &Gateway{
		backends: []Backend{b}, health: newHealthState(), defaultModel: b.Aliases[0],
		maxBodySize: 10 << 20, demotionTTL: defaultSTTDemotionTTL,
	}
}

func dialStatus(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, wsURL(srv, "language=en"), nil)
	if err == nil {
		_ = conn.CloseNow()
	}
	if resp == nil {
		t.Fatalf("dial: %v", err)
	}
	return resp.StatusCode
}

func TestStream_WorksAsSoonAsBackendIsReady(t *testing.T) {
	backend, ready, _ := bootingBackend(t)
	g := recoveryGateway(Backend{Name: "solo", URL: backend.URL, Aliases: []string{"solo"}})
	g.checkBackends(false)
	srv := httptest.NewServer(trackHandler(g.StreamingHandler()))
	defer srv.Close()

	if got := dialStatus(t, srv); got != http.StatusServiceUnavailable {
		t.Fatalf("backend still starting: got %d, want 503", got)
	}
	ready.Store(true)
	time.Sleep(demandProbeGap)
	res, err := streamPCMAndRead(t, srv)
	if err != nil || res["text"] != "hello" {
		t.Fatalf("first dictation after ready: %v, %v", res, err)
	}
	waitHandlers(t)
}

func TestStream_DefaultModelGivenAsAlias(t *testing.T) {
	backend, ready, hits := bootingBackend(t)
	ready.Store(true)
	g := recoveryGateway(Backend{Name: "solo", URL: backend.URL, Aliases: []string{"Nickname", "solo"}})
	g.checkBackends(false)
	if !g.healthy("nickname") {
		t.Error("an alias must share the health of its backend")
	}
	if !g.backendReady(context.Background(), "Nickname") || hits.Load() != 1 {
		t.Errorf("a healthy backend must not be probed again (%d probes)", hits.Load())
	}
}

func TestBackendReady_DeadBackendIsNotHammered(t *testing.T) {
	backend, _, hits := bootingBackend(t)
	g := recoveryGateway(Backend{Name: "solo", URL: backend.URL, Aliases: []string{"solo"}})
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if g.backendReady(context.Background(), "solo") {
				t.Error("a dead backend is not ready")
			}
		})
	}
	wg.Wait()
	if n := hits.Load(); n > 2 {
		t.Errorf("40 requests caused %d probes", n)
	}
}

func TestBackendReady_SilentBackendDoesNotHoldTheRequest(t *testing.T) {
	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer backend.Close()
	defer close(release)
	g := recoveryGateway(Backend{Name: "solo", URL: backend.URL, Aliases: []string{"solo"}})

	start := time.Now()
	if g.backendReady(context.Background(), "solo") {
		t.Error("no answer is not ready")
	}
	if d := time.Since(start); d > demandProbeWait+time.Second {
		t.Errorf("waited %v", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	if g.backendReady(ctx, "solo") || time.Since(start) > time.Second {
		t.Error("a client that left must not wait for the probe")
	}
}

func TestBackendReady_UnknownAndDisabled(t *testing.T) {
	backend, ready, hits := bootingBackend(t)
	ready.Store(true)
	g := recoveryGateway(Backend{Name: "off", URL: backend.URL, Aliases: []string{"off"}, Disabled: true})
	if g.backendReady(context.Background(), "off") || g.backendReady(context.Background(), "nobody") || hits.Load() != 0 {
		t.Errorf("disabled and unknown models are never ready (%d probes)", hits.Load())
	}
	g.health.probe("live-server", true)
	if !g.backendReady(context.Background(), "live-server") {
		t.Error("a service with its own checker keeps its own verdict")
	}
}

func TestCheckBackends_QuickRoundOnlyProbesRoutedBackendsThatAreDown(t *testing.T) {
	down, ready, downHits := bootingBackend(t)
	up, upHits := statusServer(t, http.StatusOK)
	spare, spareHits := statusServer(t, http.StatusServiceUnavailable)
	mk := func(name, url string) Backend { return Backend{Name: name, URL: url, Aliases: []string{name}} }
	g := &Gateway{
		backends: []Backend{mk("down", down.URL), mk("up", up.URL), mk("spare", spare.URL)},
		health:   newHealthState(), defaultModel: "up", fallbackModel: "down", demotionTTL: time.Minute,
	}
	g.checkBackends(false)
	g.checkBackends(true)
	if downHits.Load() != 2 || upHits.Load() != 1 || spareHits.Load() != 1 {
		t.Errorf("probes down/up/spare = %d/%d/%d, want 2/1/1", downHits.Load(), upHits.Load(), spareHits.Load())
	}
	ready.Store(true)
	g.checkBackends(true)
	if !g.healthy("down") {
		t.Error("the quick round must bring a recovered backend back")
	}
	g.demoteAfterFailure("up", "5xx", false)
	g.checkBackends(true)
	if !g.healthy("up") {
		t.Error("a demotion without an alternative ends at the next quick round")
	}
	g.demoteAfterFailure("up", "5xx", true)
	g.checkBackends(true)
	if g.healthy("up") || upHits.Load() != 2 {
		t.Error("a timed demotion must run its full time")
	}
	g.demotionTTL = 0
	g.health = newHealthState()
	g.checkBackends(false)
	g.demoteAfterFailure("up", "5xx", true)
	g.checkBackends(true)
	if g.healthy("up") {
		t.Error("with timed demotion off, a demotion lasts until the regular round")
	}
}

func TestHealthChecker_FindsLateBackendWithoutTraffic(t *testing.T) {
	backend, ready, _ := bootingBackend(t)
	g := recoveryGateway(Backend{Name: "solo", URL: backend.URL, Aliases: []string{"solo"}})
	g.startHealthChecker()
	ready.Store(true)
	deadline := time.Now().Add(healthRecheckEvery + 3*time.Second)
	for !g.healthy("solo") {
		if time.Now().After(deadline) {
			t.Fatal("still down after the quick recheck")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestStream_PlainRequestIs503WhileDownAnd426WhenUp(t *testing.T) {
	backend, ready, _ := bootingBackend(t)
	g := recoveryGateway(Backend{Name: "solo", URL: backend.URL, Aliases: []string{"solo"}})
	g.checkBackends(false)
	post := func() (int, string) {
		rr := httptest.NewRecorder()
		g.StreamingHandler()(rr, httptest.NewRequest(http.MethodPost, "/v1/audio/stream", nil))
		return rr.Code, rr.Body.String()
	}
	if code, body := post(); code != http.StatusServiceUnavailable || !strings.Contains(body, "backend unavailable") {
		t.Errorf("dead backend: got %d %q, want a clear 503", code, body)
	}
	ready.Store(true)
	time.Sleep(demandProbeGap)
	if code, _ := post(); code != http.StatusUpgradeRequired {
		t.Errorf("live backend, not a WebSocket request: got %d, want 426", code)
	}
}
