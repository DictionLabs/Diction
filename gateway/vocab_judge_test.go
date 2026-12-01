package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const judgeReqBody = `{"pairs":[{"id":"p0","heard":"set in","typed":"Vsetín","count":2}]}`

// judgeLLM is an OpenAI-compatible upstream that records the request it got.
type judgeLLM struct {
	srv    *httptest.Server
	system string
	status int
}

func newJudgeLLM(t *testing.T) *judgeLLM {
	t.Helper()
	u := &judgeLLM{status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		_ = json.Unmarshal(b, &req)
		if len(req.Messages) > 0 {
			u.system = req.Messages[0].Content
		}
		if u.status != http.StatusOK {
			w.WriteHeader(u.status)
			_, _ = w.Write([]byte("upstream echo: " + string(b)))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{
			"message": map[string]string{"content": `{"verdicts":[{"id":"p0","verdict":"accept","word":"Vsetín","reason":"place"}]}`}}}})
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func judgeEnv(t *testing.T, llmURL string, extra map[string]string) map[string]string {
	env := map[string]string{
		"TEXT_ROUTES_OPEN": "true", "DICTION_KEY_PATH": t.TempDir() + "/key", "DICTION_GATEWAY_AUTH": "optional",
		"LLM_BASE_URL": llmURL, "LLM_MODEL": "m", "DICTION_VOCAB_JUDGE": "", "LLM_PROMPT_VOCAB_JUDGE": "",
	}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

func judgeCall(t *testing.T, env map[string]string, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	mux, _, err := buildMux()
	if err != nil {
		t.Fatalf("buildMux: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/vocabulary/judge", strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestVocabJudge_NoLLMIs503AndNotAdvertised(t *testing.T) {
	env := judgeEnv(t, "", map[string]string{"LLM_MODEL": ""})
	if rec := judgeCall(t, env, judgeReqBody, nil); rec.Code != http.StatusServiceUnavailable ||
		!strings.Contains(rec.Body.String(), "llm_not_configured") {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if buildMuxCaps(t, env)["vocabulary_judge"] {
		t.Fatal("vocabulary_judge advertised without an LLM")
	}
}

func TestVocabJudge_ClosedRoutesWithoutPairingKeyIs403(t *testing.T) {
	u := newJudgeLLM(t)
	env := judgeEnv(t, u.srv.URL, map[string]string{"TEXT_ROUTES_OPEN": "false"})
	if rec := judgeCall(t, env, judgeReqBody, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("status %d", rec.Code)
	}
	if buildMuxCaps(t, env)["vocabulary_judge"] {
		t.Fatal("advertised on closed routes")
	}
}

func TestVocabJudge_OpenRoutesJudgeAndAdvertise(t *testing.T) {
	u := newJudgeLLM(t)
	env := judgeEnv(t, u.srv.URL, nil)
	rec := judgeCall(t, env, judgeReqBody, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"word":"Vsetín"`) {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if !buildMuxCaps(t, env)["vocabulary_judge"] {
		t.Fatal("vocabulary_judge not advertised")
	}
}

func TestVocabJudge_E2EHeaderIs400(t *testing.T) {
	u := newJudgeLLM(t)
	rec := judgeCall(t, judgeEnv(t, u.srv.URL, nil), judgeReqBody, map[string]string{"X-Diction-E2E": "1"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestVocabJudge_KillSwitch(t *testing.T) {
	u := newJudgeLLM(t)
	env := judgeEnv(t, u.srv.URL, map[string]string{"DICTION_VOCAB_JUDGE": "0"})
	if rec := judgeCall(t, env, judgeReqBody, nil); rec.Code != http.StatusServiceUnavailable ||
		!strings.Contains(rec.Body.String(), "judge_off") {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if buildMuxCaps(t, env)["vocabulary_judge"] {
		t.Fatal("advertised with the kill switch on")
	}
}

func TestVocabJudge_PromptOverrideInlineAndFile(t *testing.T) {
	u := newJudgeLLM(t)
	judgeCall(t, judgeEnv(t, u.srv.URL, map[string]string{"LLM_PROMPT_VOCAB_JUDGE": "custom inline judge prompt"}), judgeReqBody, nil)
	if u.system != "custom inline judge prompt" {
		t.Fatalf("inline prompt not used: %.60q", u.system)
	}
	path := t.TempDir() + "/judge.txt"
	if err := os.WriteFile(path, []byte("prompt from file"), 0o600); err != nil {
		t.Fatal(err)
	}
	judgeCall(t, judgeEnv(t, u.srv.URL, map[string]string{"LLM_PROMPT_VOCAB_JUDGE": path}), judgeReqBody, nil)
	if !strings.Contains(u.system, "prompt from file") {
		t.Fatalf("file prompt not used: %.60q", u.system)
	}
	judgeCall(t, judgeEnv(t, u.srv.URL, nil), judgeReqBody, nil)
	if !strings.HasPrefix(u.system, "You decide whether a spelling fix") {
		t.Fatalf("default prompt not used: %.60q", u.system)
	}
}

func TestVocabJudge_CanaryNeverLogged(t *testing.T) {
	const canary = "Zxqcanaryword"
	u := newJudgeLLM(t)
	u.status = http.StatusBadRequest // the upstream echoes the request, canary included
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	body := `{"pairs":[{"id":"p0","heard":"zzzz yyy","typed":"` + canary + `","count":1}]}`
	rec := judgeCall(t, judgeEnv(t, u.srv.URL, nil), body, nil)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d", rec.Code)
	}
	if strings.Contains(logs.String(), canary) || strings.Contains(rec.Body.String(), canary) {
		t.Fatalf("canary leaked: %s", logs.String())
	}
}
