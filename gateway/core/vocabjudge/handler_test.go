package vocabjudge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const goodBody = `{"language":"cs","pairs":[{"id":"p0","heard":"set in","typed":"Vsetín","count":2}]}`

func baseCfg(reply string, err error) HandlerConfig {
	return HandlerConfig{
		Enabled: func() bool { return true },
		Off:     func() bool { return false },
		Complete: func(context.Context, string, string, int) (string, error) {
			return reply, err
		},
		System: "sys",
	}
}

func do(h http.HandlerFunc, method, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/v1/vocabulary/judge", strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func errCode(rec *httptest.ResponseRecorder) string {
	var m map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return m["error"]
}

const acceptReply = `{"verdicts":[{"id":"p0","verdict":"accept","word":"Vsetín","reason":"place"}]}`

func TestHandlerStatusCodes(t *testing.T) {
	ok := baseCfg(acceptReply, nil)
	off := baseCfg(acceptReply, nil)
	off.Off = func() bool { return true }
	noLLM := baseCfg(acceptReply, nil)
	noLLM.Enabled = func() bool { return false }
	many := make([]string, 21)
	for i := range many {
		many[i] = fmt.Sprintf(`{"id":"p%d","heard":"a","typed":"b"}`, i)
	}
	cases := []struct {
		name   string
		cfg    HandlerConfig
		method string
		body   string
		hdr    map[string]string
		status int
		code   string
	}{
		{"ok", ok, "POST", goodBody, nil, 200, ""},
		{"method", ok, "GET", "", nil, 405, "method_not_allowed"},
		{"off", off, "POST", goodBody, nil, 503, "judge_off"},
		{"no llm", noLLM, "POST", goodBody, nil, 503, "llm_not_configured"},
		{"e2e", ok, "POST", goodBody, map[string]string{"X-Diction-E2E": "1"}, 400, "e2e_unsupported"},
		{"invalid", ok, "POST", `{"pairs":[]}`, nil, 400, "invalid_body"},
		{"too many", ok, "POST", `{"pairs":[` + strings.Join(many, ",") + `]}`, nil, 400, "too_many_pairs"},
		{"too large", ok, "POST", `{"pairs":[],"pad":"` + strings.Repeat("x", MaxBodyBytes) + `"}`, nil, 413, "body_too_large"},
		{"llm error", baseCfg("", errors.New("boom")), "POST", goodBody, nil, 502, "llm_failed"},
		{"unparsable", baseCfg("no idea", nil), "POST", goodBody, nil, 502, "llm_failed"},
	}
	for _, c := range cases {
		rec := do(Handler(c.cfg), c.method, c.body, c.hdr)
		if rec.Code != c.status || errCode(rec) != c.code {
			t.Errorf("%s: status=%d code=%q body=%s", c.name, rec.Code, errCode(rec), rec.Body.String())
		}
	}
}

func TestHandlerSuccessShape(t *testing.T) {
	rec := do(Handler(baseCfg(acceptReply, nil)), "POST", goodBody, nil)
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatal("content type")
	}
	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || len(resp.Verdicts) != 1 ||
		resp.Verdicts[0] != (Verdict{ID: "p0", Verdict: "accept", Word: "Vsetín", Reason: "place"}) {
		t.Fatalf("%v %+v", err, resp)
	}
}

func TestHandlerCanaryNeverLogged(t *testing.T) {
	const canary = "Zxqcanaryword"
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	var seen []string
	body := fmt.Sprintf(`{"pairs":[{"id":"p0","heard":"zzzz yyy","typed":"%s","count":1}]}`, canary)
	okReply := fmt.Sprintf(`{"verdicts":[{"id":"p0","verdict":"accept","word":"%s","reason":"name"}]}`, canary)
	scenarios := map[string]HandlerConfig{
		"success":     baseCfg(okReply, nil),
		"unusable":    baseCfg("model said "+canary, nil),
		"llm error":   baseCfg("", errors.New("llm api error 400: "+canary)),
		"other error": baseCfg("", errors.New("dial tcp "+canary+": refused")),
		"panic":       {Enabled: func() bool { return true }, Complete: func(context.Context, string, string, int) (string, error) { panic(canary) }},
	}
	for name, cfg := range scenarios {
		cfg.OnStats = func(_ *http.Request, s Stats) { seen = append(seen, fmt.Sprintf("%+v", s)) }
		cfg.OnError = func(_ *http.Request, err error, _ Stats) { seen = append(seen, err.Error()) }
		rec := do(Handler(cfg), "POST", body, nil)
		seen = append(seen, rec.Body.String()) // errors must not echo words either
		if name != "success" && strings.Contains(rec.Body.String(), canary) {
			t.Errorf("%s: response echoes canary", name)
		}
	}
	if strings.Contains(logs.String(), canary) {
		t.Fatalf("canary in log: %s", logs.String())
	}
	for _, s := range seen {
		if strings.Contains(s, canary) && !strings.Contains(s, `"word"`) {
			t.Fatalf("canary in telemetry hook output: %s", s)
		}
	}
	if !strings.Contains(logs.String(), "vocab_judge pairs=1") {
		t.Fatalf("expected the counts log line, got %q", logs.String())
	}
}
