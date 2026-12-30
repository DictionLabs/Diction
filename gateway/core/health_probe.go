package core

import (
	"context"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	healthPollEvery    = 120 * time.Second
	healthRecheckEvery = 5 * time.Second
	healthProbeTimeout = 5 * time.Second

	// A request about to be refused waits this long for a probe, and probes at most once per gap.
	demandProbeWait = 2 * time.Second
	demandProbeGap  = time.Second
)

// healthProbes keeps the latest probe of each backend; only one runs at a time.
type healthProbes struct {
	mu     sync.Mutex
	latest map[string]*healthProbeCall
}

// healthProbeCall is one probe; ok and finished may be read once done is closed.
type healthProbeCall struct {
	done     chan struct{}
	ok       bool
	finished time.Time
}

func (c *healthProbeCall) running() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

// probeBackend joins the running probe of b, reuses one that failed within gap, or starts one.
func (g *Gateway) probeBackend(b *Backend, gap time.Duration) *healthProbeCall {
	p := &g.probes
	p.mu.Lock()
	defer p.mu.Unlock()
	if last := p.latest[b.Name]; last != nil && (last.running() || (!last.ok && time.Since(last.finished) < gap)) {
		return last
	}
	c := &healthProbeCall{done: make(chan struct{})}
	if p.latest == nil {
		p.latest = make(map[string]*healthProbeCall)
	}
	p.latest[b.Name] = c
	go func() {
		defer close(c.done)
		wasDown := g.health.down(b.Name)
		c.ok = answersHealth(b.URL)
		c.finished = time.Now()
		g.health.probe(b.Name, c.ok)
		if c.ok && wasDown {
			log.Printf("health: %s answers its health check again", b.Name)
		}
	}()
	return c
}

func answersHealth(baseURL string) bool {
	client := &http.Client{Timeout: healthProbeTimeout}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// backendReady asks a down backend before refusing; a yes beats a demotion, as no other is left.
func (g *Gateway) backendReady(ctx context.Context, model string) bool {
	if g.healthy(model) {
		return true
	}
	b := g.findBackend(model)
	if b == nil || b.Disabled {
		return false
	}
	c := g.probeBackend(b, demandProbeGap)
	timer := time.NewTimer(demandProbeWait)
	defer timer.Stop()
	select {
	case <-c.done:
		return c.ok
	case <-timer.C:
	case <-ctx.Done():
	}
	return false
}

// checkBackends probes every backend, or in a quick round only the routed ones that are down.
func (g *Gateway) checkBackends(quick bool) {
	var calls []*healthProbeCall
	for i := range g.backends {
		b := &g.backends[i]
		if b.Disabled || b.SkipHealthCheck || (quick && !g.wantsQuickProbe(b)) {
			continue
		}
		calls = append(calls, g.probeBackend(b, 0))
	}
	for _, c := range calls {
		<-c.done
	}
}

func (g *Gateway) wantsQuickProbe(b *Backend) bool {
	routed := []string{
		g.defaultModel, g.fallbackModel, g.englishModel, g.parakeetModel, g.cohereModel, g.qwenModel,
	}
	return g.health.recheckable(b.Name, g.demotionTTL > 0) &&
		slices.ContainsFunc(routed, func(m string) bool { return m != "" && g.findBackend(m) == b })
}

func (g *Gateway) startHealthChecker() {
	g.checkBackends(false)
	go func() {
		lastFull := time.Now()
		ticker := time.NewTicker(healthRecheckEvery)
		defer ticker.Stop()
		for range ticker.C {
			quick := time.Since(lastFull) < healthPollEvery
			if !quick {
				lastFull = time.Now()
			}
			g.checkBackends(quick)
		}
	}()
}
