package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Dollars is a cost in billionths of a dollar as the screen shows it: in cents, or below one dollar with four
// decimals. A cost that is not zero never looks like it.
func Dollars(nano int64) string {
	const (
		dollar = 1_000_000_000
		cent   = dollar / 100
		small  = dollar / 10_000
	)
	if nano == 0 {
		return "$0"
	}
	if nano < small/2 {
		return "<$0.0001"
	}
	if nano < dollar-small/2 {
		return fmt.Sprintf("$0.%04d", (nano+small/2)/small)
	}
	whole, rest := nano/dollar, (nano%dollar+cent/2)/cent
	if rest == dollar/cent {
		whole, rest = whole+1, 0
	}
	return fmt.Sprintf("$%d.%02d", whole, rest)
}

// Percent is a rate from 0 to 1 as the screen shows it, with one decimal if that is not 0.
func Percent(rate float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(100*rate, 'f', 1, 64), ".0") + "%"
}

// Took is a duration as the screen shows it, in the two units that say the most.
func Took(duration time.Duration) string {
	if duration == 0 {
		return "0s"
	}
	if duration < time.Millisecond/2 {
		return "<1ms"
	}
	if rounded := duration.Round(time.Millisecond); rounded < time.Second {
		return fmt.Sprintf("%dms", rounded.Milliseconds())
	}
	if rounded := duration.Round(100 * time.Millisecond); rounded < time.Minute {
		return strconv.FormatFloat(rounded.Seconds(), 'f', -1, 64) + "s"
	}
	if rounded := duration.Round(time.Second); rounded < time.Hour {
		return fmt.Sprintf("%dm %02ds", rounded/time.Minute, rounded%time.Minute/time.Second)
	}
	rounded := duration.Round(time.Minute)
	return fmt.Sprintf("%dh %02dm", rounded/time.Hour, rounded%time.Hour/time.Minute)
}
