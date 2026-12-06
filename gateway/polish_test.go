package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/DictionLabs/Diction/gateway/core/textpolish"
)

// polishLLM is an OpenAI-compatible upstream that records the prompt it got.
type polishLLM struct {
	srv          *httptest.Server
	reply        string
	status       int
	system, user string
}

func newPolishLLM(t *testing.T, reply string) *polishLLM {
	t.Helper()
	u := &polishLLM{reply: reply, status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		_ = json.Unmarshal(b, &req)
		if len(req.Messages) == 2 {
			u.system, u.user = req.Messages[0].Content, req.Messages[1].Content
		}
		if u.status != http.StatusOK {
			w.WriteHeader(u.status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{
			"message": map[string]string{"content": u.reply}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func polishEnv(t *testing.T, llmURL string, extra map[string]string) map[string]string {
	env := map[string]string{
		"TEXT_ROUTES_OPEN": "true", "DICTION_KEY_PATH": t.TempDir() + "/key", "DICTION_GATEWAY_AUTH": "optional",
		"LLM_BASE_URL": llmURL, "LLM_MODEL": "m", "LLM_PROMPT_POLISH": "",
	}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

type polishReply struct {
	Text   string `json:"text"`
	Mode   string `json:"mode"`
	Status string `json:"status"`
}

func polishCall(t *testing.T, env map[string]string, text, ctxJSON string) (int, polishReply) {
	t.Helper()
	for k, v := range env {
		t.Setenv(k, v)
	}
	mux, _, err := buildMux()
	if err != nil {
		t.Fatalf("buildMux: %v", err)
	}
	body, _ := json.Marshal(map[string]string{"text": text, "context": ctxJSON})
	req := httptest.NewRequest(http.MethodPost, "/v1/text/process?intent=polish", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var out polishReply
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestPolish_Outcomes(t *testing.T) {
	cases := []struct {
		name, input, reply string
		status             int
		want               polishReply
	}{
		{"changed", "i realy think so", "I really think so.", 200, polishReply{"I really think so.", "polish", "ok"}},
		{"unchanged", "This is fine.", "This is fine.", 200, polishReply{"This is fine.", "polish", "unchanged"}},
		{"guard tripped", "ok", strings.Repeat("spam ", 100), 200, polishReply{"ok", "polish", "failed"}},
		{"upstream error is 200 failed", "helo", "", 500, polishReply{"helo", "polish", "failed"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := newPolishLLM(t, tc.reply)
			u.status = tc.status
			code, got := polishCall(t, polishEnv(t, u.srv.URL, nil), tc.input, "")
			if code != http.StatusOK || got != tc.want {
				t.Errorf("code=%d got %+v, want 200 %+v", code, got, tc.want)
			}
		})
	}
}

func TestPolish_PromptAndContext(t *testing.T) {
	u := newPolishLLM(t, "Hi, Tom.")
	ctx := `{"instruction":"Rewrite formally","language":"en","before":"Well ","after":" bye",` +
		`"customWords":["Vsetín",{"word":"Kubernetes","variants":["cooper netties"]}],"tone":"pirate"}`
	polishCall(t, polishEnv(t, u.srv.URL, nil), "hi tom", ctx)
	if u.system != textpolish.SystemPrompt {
		t.Errorf("default wrapper not used: %.80q", u.system)
	}
	for _, want := range []string{"<instruction>Rewrite formally</instruction>", "<language>en</language>",
		"<custom_words>\nVsetín\nKubernetes\n</custom_words>", "<before>Well </before>", "<text>hi tom</text>", "<after> bye</after>"} {
		if !strings.Contains(u.user, want) {
			t.Errorf("user message missing %q:\n%s", want, u.user)
		}
	}
	if strings.Contains(u.user, "pirate") || strings.Contains(u.user, "cooper") {
		t.Errorf("tone or variants leaked into Fix Text:\n%s", u.user)
	}
	polishCall(t, polishEnv(t, u.srv.URL, nil), "helo", "")
	if !strings.Contains(u.user, "<instruction>"+textpolish.DefaultInstruction+"</instruction>") {
		t.Errorf("no instruction must mean the Default:\n%s", u.user)
	}
}

func TestPolish_PromptOverrideInlineAndFile(t *testing.T) {
	u := newPolishLLM(t, "Hello.")
	polishCall(t, polishEnv(t, u.srv.URL, map[string]string{"LLM_PROMPT_POLISH": "custom inline polish prompt"}), "helo", "")
	if u.system != "custom inline polish prompt" {
		t.Fatalf("inline prompt not used: %.60q", u.system)
	}
	path := t.TempDir() + "/polish.txt"
	if err := os.WriteFile(path, []byte("polish prompt from file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	polishCall(t, polishEnv(t, u.srv.URL, map[string]string{"LLM_PROMPT_POLISH": path}), "helo", "")
	if u.system != "polish prompt from file" {
		t.Fatalf("file prompt not used: %.60q", u.system)
	}
}

func TestPolish_ReachAndAdvertised(t *testing.T) {
	u := newPolishLLM(t, "Hello.")
	if !buildMuxCaps(t, polishEnv(t, u.srv.URL, nil))["text_polish"] {
		t.Error("text_polish not advertised with an LLM and open routes")
	}
	noLLM := polishEnv(t, "", map[string]string{"LLM_MODEL": ""})
	if code, _ := polishCall(t, noLLM, "helo", ""); code != http.StatusServiceUnavailable {
		t.Errorf("no LLM: code %d, want 503", code)
	}
	if buildMuxCaps(t, noLLM)["text_polish"] {
		t.Error("text_polish advertised without an LLM")
	}
	closed := polishEnv(t, u.srv.URL, map[string]string{"TEXT_ROUTES_OPEN": "false"})
	if code, _ := polishCall(t, closed, "helo", ""); code != http.StatusForbidden {
		t.Errorf("closed routes: code %d, want 403", code)
	}
	if buildMuxCaps(t, closed)["text_polish"] {
		t.Error("text_polish advertised on closed routes")
	}
}

func TestPolish_AudioIntentStaysCleanup(t *testing.T) {
	u := newPolishLLM(t, "Hello there.")
	llm := llmConfig{Enabled: true, BaseURL: u.srv.URL, Model: "m", Prompt: DefaultPromptCleanup, PromptPolish: textpolish.SystemPrompt}
	_, mode, err := llm.postProcessor()(t.Context(), "hello there", "", polishIntent)
	if err != nil || mode != "transcribe" || u.system == textpolish.SystemPrompt {
		t.Errorf("audio intent=polish: mode=%q err=%v fixTextPrompt=%v, want Clean up", mode, err, u.system == textpolish.SystemPrompt)
	}
}
