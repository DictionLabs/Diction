package vocabjudge

import (
	"context"
	"errors"
	"regexp"
	"time"
)

// ErrUnparsable means a non-empty batch produced no usable verdict at all.
var ErrUnparsable = errors.New("no parsable verdicts")

// Completer makes one LLM call; Judge reduces its error with SafeError.
type Completer func(ctx context.Context, system, user string, maxTokens int) (string, error)

// Judge prefilters, makes one LLM call for the survivors, parses strictly, merges in request order.
func Judge(ctx context.Context, complete Completer, system string, req Request) (Response, Stats, error) {
	start := time.Now()
	stats := Stats{Pairs: len(req.Pairs)}
	out := make([]Verdict, len(req.Pairs))
	var sent []Pair
	var sentIdx []int
	for i, p := range req.Pairs {
		stats.TokenBytes += len(p.Heard) + len(p.Typed)
		if reason, ok := Prefilter(p); !ok {
			out[i] = Verdict{ID: p.ID, Verdict: VerdictReject, Reason: reason}
			continue
		}
		sent = append(sent, Pair{ID: p.ID, Heard: Normalize(p.Heard), Typed: Normalize(p.Typed), Count: p.Count})
		sentIdx = append(sentIdx, i)
	}
	stats.Sent = len(sent)
	if len(sent) > 0 {
		verdicts, err := callModel(ctx, complete, system, req.Language, sent)
		if err != nil {
			stats.Duration = time.Since(start)
			return Response{}, stats, err
		}
		for k, v := range verdicts {
			out[sentIdx[k]] = v
		}
	}
	countVerdicts(&stats, out)
	stats.Duration = time.Since(start)
	return Response{Verdicts: out}, stats, nil
}

func countVerdicts(stats *Stats, out []Verdict) {
	for _, v := range out {
		switch v.Verdict {
		case VerdictAccept:
			stats.Accepted++
		case VerdictReject:
			stats.Rejected++
		default:
			stats.Undecided++
		}
	}
}

func callModel(ctx context.Context, complete Completer, system, lang string, sent []Pair) ([]Verdict, error) {
	raw, err := complete(ctx, system, UserMessage(lang, sent), 1200+60*len(sent))
	if err != nil {
		return nil, SafeError(err)
	}
	verdicts := ParseVerdicts(raw, sent)
	for _, v := range verdicts {
		if v.Verdict != VerdictUndecided {
			return verdicts, nil
		}
	}
	return nil, ErrUnparsable
}

var safeErrPattern = regexp.MustCompile(`llm api error \d{3}|parse response|empty llm response|rate_limit|context_length_exceeded`)

// SafeError reduces an error to a classifier phrase that can never carry a user word.
func SafeError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return context.Canceled
	}
	if m := safeErrPattern.FindString(err.Error()); m != "" {
		return errors.New(m)
	}
	return errors.New("llm request failed")
}
