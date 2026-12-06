package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/DictionLabs/Diction/gateway/core/textpolish"
)

// polishIntent is Fix Text on /v1/text/process (core/textpolish, shared with the cloud build).
const polishIntent = textpolish.Intent

// polishInput reads the Fix Text context; tone and profile are ignored (a tone rewrites wording).
func polishInput(text, contextJSON string) textpolish.Input {
	in := textpolish.Input{Text: text}
	var tc transcriptionContext
	if contextJSON != "" {
		_ = json.Unmarshal([]byte(contextJSON), &tc) // best effort, like every other intent
	}
	in.Instruction, in.Language, in.Before, in.After = tc.Instruction, tc.Language, tc.Before, tc.After
	for _, w := range tc.CustomWords {
		in.CustomWords = append(in.CustomWords, w.Word)
	}
	return in
}

// polish runs one Fix Text call; the Outcome's text is always safe to write into the field.
func (c llmConfig) polish(ctx context.Context, text, contextJSON string) textpolish.Outcome {
	in := polishInput(text, contextJSON)
	raw, err := c.processWithPrompt(ctx, c.PromptPolish, textpolish.UserContent(in))
	if err != nil {
		log.Printf("text_polish failed: %v", err)
		return textpolish.Failed(in.Text, textpolish.ReasonLLM)
	}
	out := textpolish.Accept(in, raw)
	log.Printf("text_polish status=%s reason=%s chars=%d->%d", out.Status, out.Reason, len(in.Text), len(out.Text))
	return out
}

// writePolish answers a Fix Text request: always 200 with a status, never a 500.
func writePolish(w http.ResponseWriter, out textpolish.Outcome) {
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]string{keyText: out.Text, keyMode: textpolish.Mode, keyStatus: string(out.Status)})
}
