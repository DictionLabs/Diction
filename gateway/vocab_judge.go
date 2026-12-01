package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/DictionLabs/Diction/gateway/core"
	"github.com/DictionLabs/Diction/gateway/core/vocabjudge"
)

// vocabJudgeEnabled is false when DICTION_VOCAB_JUDGE=0 (the kill switch).
func vocabJudgeEnabled() bool {
	return core.EnvBoolOrDefault("DICTION_VOCAB_JUDGE", true)
}

// vocabJudgeCompleter runs one judge call on the operator's LLM; only the status code leaves on error.
func (c llmConfig) vocabJudgeCompleter() vocabjudge.Completer {
	return func(ctx context.Context, system, user string, maxTokens int) (string, error) {
		out, err := c.callLLM(ctx, system, user, maxTokens)
		var se *llmStatusError
		if errors.As(err, &se) {
			return "", fmt.Errorf("llm api error %d", se.Status)
		}
		return out, err
	}
}

// vocabJudgeHandler serves POST /v1/vocabulary/judge; without an LLM it answers 503 llm_not_configured.
func vocabJudgeHandler(llm llmConfig) http.HandlerFunc {
	return vocabjudge.Handler(vocabjudge.HandlerConfig{
		Enabled:  func() bool { return llm.Enabled },
		Off:      func() bool { return !vocabJudgeEnabled() },
		Complete: llm.vocabJudgeCompleter(),
		System:   llm.PromptVocabJudge,
	})
}
