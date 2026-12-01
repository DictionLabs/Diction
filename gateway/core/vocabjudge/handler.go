package vocabjudge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

type HandlerConfig struct {
	Enabled  func() bool // an LLM is configured
	Off      func() bool // DICTION_VOCAB_JUDGE=0
	Complete Completer
	System   string
	// OnStats and OnError receive counts and sanitised errors only.
	OnStats func(r *http.Request, s Stats)
	OnError func(r *http.Request, err error, s Stats)
}

// Handler serves POST /v1/vocabulary/judge for both builds; it stores nothing and logs only counts.
func Handler(cfg HandlerConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("vocab_judge panic recovered")
				writeError(w, serverErrorStatus, "server_error")
			}
		}()
		if code, status := precheck(cfg, r); code != "" {
			writeError(w, status, code)
			return
		}
		req, code, status := readRequest(w, r)
		if code != "" {
			writeError(w, status, code)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), LLMTimeout)
		defer cancel()
		resp, stats, err := Judge(ctx, cfg.Complete, cfg.System, req)
		if err != nil {
			log.Printf("vocab_judge pairs=%d sent=%d failed ms=%d", stats.Pairs, stats.Sent, stats.Duration.Milliseconds())
			if cfg.OnError != nil {
				cfg.OnError(r, err, stats)
			}
			writeError(w, http.StatusBadGateway, "llm_failed")
			return
		}
		log.Printf("vocab_judge pairs=%d sent=%d accepted=%d rejected=%d undecided=%d ms=%d",
			stats.Pairs, stats.Sent, stats.Accepted, stats.Rejected, stats.Undecided, stats.Duration.Milliseconds())
		if cfg.OnStats != nil {
			cfg.OnStats(r, stats)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}
}

func precheck(cfg HandlerConfig, r *http.Request) (code string, status int) {
	switch {
	case r.Method != http.MethodPost:
		return "method_not_allowed", http.StatusMethodNotAllowed
	case cfg.Off != nil && cfg.Off():
		return "judge_off", http.StatusServiceUnavailable
	case cfg.Enabled != nil && !cfg.Enabled():
		return "llm_not_configured", http.StatusServiceUnavailable
	case r.Header.Get("X-Diction-E2E") != "":
		return "e2e_unsupported", http.StatusBadRequest
	}
	return "", 0
}

func readRequest(w http.ResponseWriter, r *http.Request) (Request, string, int) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return Request{}, "body_too_large", http.StatusRequestEntityTooLarge
		}
		return Request{}, "invalid_body", http.StatusBadRequest
	}
	req, err := DecodeRequest(bytes.NewReader(body))
	if errors.Is(err, ErrTooManyPairs) {
		return Request{}, "too_many_pairs", http.StatusBadRequest
	}
	if err != nil {
		return Request{}, "invalid_body", http.StatusBadRequest
	}
	return req, "", 0
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
