package app

import (
	"context"

	"github.com/LuisHBarros/software-production-line/spl/internal/metrics"
)

type (
	// Metrics has the figures about the attempts of a project. See metrics.Metrics.
	Metrics = metrics.Metrics
	// MetricsFilter says which attempts count. See metrics.Filter.
	MetricsFilter = metrics.Filter
)

// ReadMetrics has the figures about the attempts that the filter lets through, in the project that has this
// directory. The feature is its directory: absolute, or relative to the root of the project. It can be gone. An
// error says why the database cannot be read.
func ReadMetrics(ctx context.Context, directory string, filter MetricsFilter) (*Metrics, error) {
	return nil, nil
}
