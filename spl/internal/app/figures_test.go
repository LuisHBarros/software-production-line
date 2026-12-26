package app_test

import (
	"math"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

func TestDollars(t *testing.T) {
	for nano, want := range map[int64]string{
		0:              "$0",
		1:              "<$0.0001",
		49_999:         "<$0.0001",
		50_000:         "$0.0001",
		123_456_789:    "$0.1235",
		999_949_999:    "$0.9999",
		999_950_000:    "$1.00",
		1_000_000_000:  "$1.00",
		1_004_999_999:  "$1.00",
		1_005_000_000:  "$1.01",
		1_995_000_000:  "$2.00",
		12_345_678_901: "$12.35",
		math.MaxInt64:  "$9223372036.85",
	} {
		if got := app.Dollars(nano); got != want {
			t.Errorf("%d billionths are %s, want %s", nano, got, want)
		}
	}
}

func TestPercent(t *testing.T) {
	for rate, want := range map[float64]string{0: "0%", 1: "100%", 0.5: "50%", 2.0 / 3: "66.7%", 0.995: "99.5%", 0.001: "0.1%"} {
		if got := app.Percent(rate); got != want {
			t.Errorf("%v is %s, want %s", rate, got, want)
		}
	}
}

func TestTook(t *testing.T) {
	for took, want := range map[string]string{
		"0s": "0s", "1ns": "<1ms", "500us": "1ms", "850.4ms": "850ms", "999.6ms": "1s", "42s": "42s", "42.46s": "42.5s",
		"59.94s": "59.9s", "59.96s": "1m 00s", "3m20.4s": "3m 20s", "59m59.6s": "1h 00m", "2h5m29s": "2h 05m", "100h30s": "100h 01m",
	} {
		duration, err := time.ParseDuration(took)
		if err != nil {
			t.Fatal(err)
		}
		if got := app.Took(duration); got != want {
			t.Errorf("%s is shown as %q, want %q", took, got, want)
		}
	}
}
