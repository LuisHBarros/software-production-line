package agents_test

import (
	"math"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
)

func TestACostIsExact(t *testing.T) {
	const unknown = -1
	for decimal, want := range map[string]int64{
		"0": 0, "0.0": 0, "-0.0": 0, "0e99": 0, "0E-99999999999999999999": 0,
		"1": 1e9, "0.1": 1e8, "12.5": 125e8, "0.000000001": 1, "00.5": 5e8,
		// Rounded once, half up, on the text.
		"0.0000000005": 1, "0.00000000049999999999999999999999": 0, "0.12345678949999999": 123456789,
		"0.1234567895": 123456790, "0.9999999999": 1e9, "0.30000000000000004": 3e8,
		"1.0000000005": 1e9 + 1, "2.0000000014999999999999999999999999999999": 2e9 + 1,
		// JavaScript prints small numbers with an exponent.
		"1e-7": 100, "1.5E-7": 150, "4.9e-10": 0, "5e-10": 1, "2.5e+1": 25e9, "1e2": 1e11, "123.456e-3": 123456000,
		"1e-99999999999999999999": 0, "0.00000000000000000001e20": 1e9, "1e-400": 0,
		"9223372036.854775807": math.MaxInt64, "9223372036.8547758074": math.MaxInt64,
		"9223372036.8547758075": unknown, "9223372036.854775808": unknown, "1e10": unknown, "1e999999999": unknown,
		"1e99999999999999999999": unknown, "1" + strings.Repeat("0", 400): unknown,
		"0." + strings.Repeat("0", 5000) + "1": 0,
		"-1":                                   unknown, "-1e-30": unknown, "": unknown, "null": unknown, "NaN": unknown, "Infinity": unknown,
		"0x10": unknown, "1_000": unknown, "1.": unknown, ".5": unknown, "+1": unknown, "1e": unknown, " 1": unknown,
		"1,5": unknown, "$1": unknown, `"1"`: unknown,
	} {
		got, ok := agents.NanoUSD(decimal)
		if ok != (want != unknown) || ok && got != want {
			t.Errorf("%.40s dollars are %d, %v, want %d", decimal, got, ok, want)
		}
	}
}

// Ten times 0.1 is 1, which it is not with floats.
func TestCostsAddUpExactly(t *testing.T) {
	var total int64
	for range 10 {
		cost, _ := agents.NanoUSD("0.1")
		total += cost
	}
	if total != 1e9 {
		t.Errorf("the total is %d", total)
	}
}

func TestALineIsReadStrictly(t *testing.T) {
	const good = `{"task":"T01","stage":"2-test","tool":"claude","model":null,"tokens_in":7,"tokens_out":null,` +
		`"cost_usd":1.50e-7,"cost_source":"estimated"}`
	usage, err := agents.ReadUsage([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "the task", usage.Task, "T01")
	expect(t, "the stage", usage.Stage, "2-test")
	expect(t, "the tool", usage.Tool, "claude")
	expect(t, "the model", usage.Model, "")
	expect(t, "the source", usage.CostSource, "estimated")
	if usage.TokensIn == nil || *usage.TokensIn != 7 || usage.TokensOut != nil || string(usage.CostUSD) != "1.50e-7" {
		t.Errorf("the line is read as %+v", usage)
	}
	for name, line := range map[string]string{
		"nothing": "", "a part": good[:len(good)-1], "two on one line": good + good, "no object": `[1]`, "words": "tokens: 7",
		"a name twice":     strings.Replace(good, `"tokens_in":7`, `"tokens_in":7,"tokens_in":8`, 1),
		"a text as tokens": strings.Replace(good, `:7`, `:"7"`, 1),
		"half a token":     strings.Replace(good, `:7`, `:7.5`, 1),
		"too many tokens":  strings.Replace(good, `:7`, `:99999999999999999999`, 1),
	} {
		if usage, err := agents.ReadUsage([]byte(line)); err == nil {
			t.Errorf("%s is read as %+v", name, usage)
		}
	}
}
