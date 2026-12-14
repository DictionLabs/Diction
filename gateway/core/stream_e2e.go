package core

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"log"
)

// streamE2EEnabled is the kill switch for sealing stream answers (DICTION_STREAM_E2E, default on).
var streamE2EEnabled = EnvBoolOrDefault("DICTION_STREAM_E2E", true)

// e2eEnvelope is the same {"ct","pk"} object HTTP's E2E response carries.
type e2eEnvelope struct {
	CT string `json:"ct"`
	PK string `json:"pk"`
}

// streamE2EKey is the client X25519 key from X-Diction-E2E, or "" when sealing is off or bad.
func streamE2EKey(ctx context.Context, header string) string {
	if !streamE2EEnabled || header == "" {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(header)
	if err == nil {
		_, err = ecdh.X25519().NewPublicKey(raw)
	}
	if err != nil {
		reportStreamE2EFailure(ctx, err, "X-Diction-E2E key invalid; stream answers in plain")
		return ""
	}
	return header
}

func reportStreamE2EFailure(ctx context.Context, err error, hint string) {
	log.Printf("ws e2e encrypt error: %v", err)
	reportError(ctx, ErrorEvent{
		Source:   errSourceE2E,
		Kind:     "e2e_encrypt",
		Endpoint: routeAudioStream,
		Hint:     hint,
	})
}

// sealText seals transcript text for a stream frame, falling back to plaintext over TLS on error.
func sealText(ctx context.Context, text, key string) (string, *e2eEnvelope) {
	if key == "" || text == "" {
		return text, nil
	}
	ct, pk, err := EncryptTranscript(text, key)
	if err != nil {
		reportStreamE2EFailure(ctx, err, "stream frame e2e encrypt failed; falling back to plain")
		return text, nil
	}
	return "", &e2eEnvelope{CT: ct, PK: pk}
}
