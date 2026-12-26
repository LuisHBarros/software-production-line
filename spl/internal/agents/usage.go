package agents

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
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

// ReadUsage reads one line. A name that is there twice is an error, because nobody knows which value is right.
func ReadUsage(line []byte) (usage Usage, err error) {
	err = json.Unmarshal(line, &usage)
	return usage, err
}

// Cost is the cost in billionths of a dollar. It is false if the line has no cost that can be right.
func (u Usage) Cost() (int64, bool) {
	if u.CostUSD.Kind() != jsontext.KindNumber {
		return 0, false
	}
	return NanoUSD(string(u.CostUSD))
}

// appendTo adds the line to a file in one step, so that a reader or another session never sees a part of it.
func (u Usage) appendTo(path string) error {
	line, err := json.Marshal(u)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(append(line, '\n'))
	return errors.Join(err, file.Close())
}

// decimalNumber is a number as JSON writes it: the sign, the digits before and after the point, and the exponent.
var decimalNumber = regexp.MustCompile(`^(-?)([0-9]+)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]+))?$`)

// NanoUSD is a decimal number of US dollars in billionths, rounded once and half up. It is false if the text
// is no such number, is negative or does not fit.
func NanoUSD(decimal string) (int64, bool) {
	parts := decimalNumber.FindStringSubmatch(decimal)
	if parts == nil {
		return 0, false
	}
	digits := strings.TrimLeft(parts[2]+parts[3], "0")
	if digits == "" {
		return 0, true
	}
	if parts[1] != "" {
		return 0, false
	}
	exponent, err := strconv.ParseInt(cmp.Or(parts[4], "0"), 10, 32)
	if err != nil { // more than 32 bits
		return 0, strings.HasPrefix(parts[4], "-")
	}
	// How many digits come before the point if the unit is a billionth.
	return round(digits, len(digits)-len(parts[3])+int(exponent)+9)
}

// round is the number with this many of the digits before its point.
func round(digits string, whole int) (int64, bool) {
	const most = 19 // digits of an int64
	if whole < 0 {
		return 0, true
	}
	if whole > most {
		return 0, false
	}
	up := whole < len(digits) && digits[whole] >= '5'
	if missing := whole - len(digits); missing > 0 {
		digits += strings.Repeat("0", missing)
	}
	number, err := strconv.ParseInt("0"+digits[:whole], 10, 64)
	if err != nil || up && number == math.MaxInt64 {
		return 0, false
	}
	if up {
		number++
	}
	return number, true
}
