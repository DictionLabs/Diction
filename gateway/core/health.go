package core

import (
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type healthEntry struct {
	probeOK      bool
	probed       bool
	demotedUntil time.Time
	untilProbe   int
	probeEpoch   uint64
	reason       string
}

func (e healthEntry) healthy(now time.Time) bool {
	return e.probed && e.probeOK && e.untilProbe == 0 && !now.Before(e.demotedUntil)
}

type healthEventKind int

const (
	healthProbe healthEventKind = iota
	healthDemote
	healthUndo
)

type healthEvent struct {
	kind   healthEventKind
	ok     bool
	reason string
	ttl    time.Duration
	token  demotionToken
}

type demotionToken struct {
	until      time.Time
	untilProbe bool
	epoch      uint64
}

type healthState struct {
	mu      sync.RWMutex
	entries map[string]healthEntry
	now     func() time.Time
}

func newHealthState() *healthState {
	return &healthState{
		entries: make(map[string]healthEntry),
		now:     time.Now,
	}
}

func (h *healthState) observe(name string, ev healthEvent) demotionToken {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.entries[name]
	var tok demotionToken
	switch ev.kind {
	case healthProbe:
		e.probeOK = ev.ok
		e.probed = true
		e.untilProbe = 0
		e.probeEpoch++
	case healthDemote:
		e.reason = ev.reason
		if ev.ttl > 0 {
			if until := h.now().Add(ev.ttl); until.After(e.demotedUntil) {
				e.demotedUntil = until
			}
			e.untilProbe = 0
			tok = demotionToken{until: e.demotedUntil}
		} else {
			e.untilProbe++
			tok = demotionToken{untilProbe: true, epoch: e.probeEpoch}
		}
	case healthUndo:
		switch {
		case ev.token.untilProbe:
			if ev.token.epoch == e.probeEpoch && e.untilProbe > 0 {
				e.untilProbe--
			}
		case !ev.token.until.IsZero() && e.demotedUntil.Equal(ev.token.until):
			e.demotedUntil = time.Time{}
		}
	}
	h.entries[name] = e
	return tok
}

func (h *healthState) probe(name string, ok bool) {
	h.observe(name, healthEvent{kind: healthProbe, ok: ok})
}

func (h *healthState) demote(name, reason string, ttl time.Duration) demotionToken {
	return h.observe(name, healthEvent{kind: healthDemote, reason: reason, ttl: ttl})
}

func (h *healthState) undoDemotion(name string, tok demotionToken) {
	h.observe(name, healthEvent{kind: healthUndo, token: tok})
}

func (h *healthState) set(name string, ok bool) { h.probe(name, ok) }

func (h *healthState) get(name string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.entries[name].healthy(h.now())
}

// down reports a backend that was probed before and is not healthy now.
func (h *healthState) down(name string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	e := h.entries[name]
	return e.probed && !e.healthy(h.now())
}

// recheckable: down, and not in a demotion that must run its time (with TTL 0, any demotion).
func (h *healthState) recheckable(name string, timedDemotions bool) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	e := h.entries[name]
	return !e.probeOK || (e.untilProbe > 0 && timedDemotions)
}

func (g *Gateway) SetServiceHealth(name string, ok bool) {
	g.health.probe(name, ok)
}

func (g *Gateway) IsServiceHealthy(name string) bool {
	return g.healthy(name)
}

func (g *Gateway) healthy(name string) bool {
	if b := g.findBackend(name); b != nil {
		return b.SkipHealthCheck || g.health.get(b.Name)
	}
	return g.health.get(name)
}

const defaultSTTDemotionTTL = 120 * time.Second

func sttDemotionTTLFromEnv() time.Duration {
	v := strings.TrimSpace(os.Getenv("DICTION_STT_DEMOTION_TTL"))
	if v == "" {
		return defaultSTTDemotionTTL
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if d, err := time.ParseDuration(v); err == nil && d >= 0 {
		return d
	}
	log.Printf("DICTION_STT_DEMOTION_TTL=%s unparsable — using %v", strconv.Quote(v), defaultSTTDemotionTTL)
	return defaultSTTDemotionTTL
}

func (g *Gateway) demoteAfterFailure(name, reason string, hasAlternative bool) {
	if hasAlternative && g.demotionTTL > 0 {
		tok := g.health.demote(name, reason, g.demotionTTL)
		log.Printf("health: demoted %s (%s) until %s", name, reason, tok.until.Format(time.RFC3339))
		return
	}
	g.health.demote(name, reason, 0)
	log.Printf("health: demoted %s (%s) until next probe", name, reason)
}
