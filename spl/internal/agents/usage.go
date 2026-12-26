package agents

import (
	"encoding/json/jsontext"
	"errors"
)

const (
	// FileVariable is the file that an adapter appends a line to for each session. Without it nobody asks.
	FileVariable = "PL_USAGE_FILE"
	// ReaderVariable is the path of spl, which an adapter needs to read what its agent prints.
	ReaderVariable = "PL_USAGE_READER"
)

// Usage is the line of a session in JSON. What nobody knows is nil, and null in the line, never 0.
type Usage struct {
	Task      *string `json:"task"`
	Stage     *string `json:"stage"`
	Tool      *string `json:"tool"`
	Model     *string `json:"model"`
	TokensIn  *int64  `json:"tokens_in"` // with those from a cache
	TokensOut *int64  `json:"tokens_out"`
	// CostUSD is the decimal as the tool prints it, because it must not become a float on the way.
	CostUSD    jsontext.Value `json:"cost_usd"`
	CostSource *string        `json:"cost_source"`
}

// ReadUsage reads one line.
func ReadUsage([]byte) (Usage, error) { return Usage{}, errors.New("not there yet") }

// NanoUSD is a decimal number of US dollars in billionths, rounded once and half up. It is false if the text
// is no such number, is negative or does not fit.
func NanoUSD(string) (int64, bool) { return 0, false }
