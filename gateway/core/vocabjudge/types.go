// Package vocabjudge judges isolated misheard-form pairs for both builds; it never logs a word.
package vocabjudge

import "time"

const (
	MaxPairs      = 20
	MaxTokenBytes = 64
	MaxWords      = 3
	MinTokenRunes = 2
	MaxTokenRunes = 32
	MaxBodyBytes  = 16 << 10
	MaxCount      = 99
	LLMTimeout    = 15 * time.Second

	serverErrorStatus = 500
)

// Verdict values on the wire.
const (
	VerdictAccept    = "accept"
	VerdictReject    = "reject"
	VerdictUndecided = "undecided"
)

// Reason codes. Accept reasons and reject reasons are closed sets.
const (
	ReasonName   = "name"
	ReasonPlace  = "place"
	ReasonBrand  = "brand"
	ReasonTerm   = "term"
	ReasonCommon = "common_word"
	ReasonTypo   = "typo"
	ReasonReword = "rewording"
	ReasonSens   = "sensitive"
	ReasonInval  = "invalid"
	ReasonUnsure = "unsure"
)

var acceptReasons = map[string]bool{ReasonName: true, ReasonPlace: true, ReasonBrand: true, ReasonTerm: true}

var rejectReasons = map[string]bool{
	ReasonCommon: true, ReasonTypo: true, ReasonReword: true,
	ReasonSens: true, ReasonInval: true, ReasonUnsure: true,
}

type Pair struct {
	ID    string `json:"id"`
	Heard string `json:"heard"`
	Typed string `json:"typed"`
	Count int    `json:"count"`
}

type Request struct {
	Language string `json:"language,omitempty"`
	Pairs    []Pair `json:"pairs"`
}

type Verdict struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Word    string `json:"word,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type Response struct {
	Verdicts []Verdict `json:"verdicts"`
}

// Stats holds counts and sizes only, never text.
type Stats struct {
	Pairs      int
	Sent       int
	Accepted   int
	Rejected   int
	Undecided  int
	TokenBytes int
	Duration   time.Duration
}
