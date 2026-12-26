package app

import "time"

// Dollars is a cost in billionths of a dollar as the screen shows it: in cents, or below one dollar with four
// decimals. A cost that is not zero never looks like it.
func Dollars(nano int64) string { return "" }

// Percent is a rate from 0 to 1 as the screen shows it, with one decimal if that is not 0.
func Percent(rate float64) string { return "" }

// Took is a duration as the screen shows it, in the two units that say the most.
func Took(duration time.Duration) string { return "" }
