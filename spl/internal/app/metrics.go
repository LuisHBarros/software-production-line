package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/LuisHBarros/software-production-line/spl/internal/metrics"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

type (
	// Metrics has the figures about the attempts of a project. See metrics.Metrics.
	Metrics = metrics.Metrics
	// MetricsFilter says which attempts count. See metrics.Filter.
	MetricsFilter = metrics.Filter
	// Choices are the values that a filter can have. See metrics.Choices.
	Choices = metrics.Choices
	// Outcomes counts the attempts by how they ended. See metrics.Outcomes.
	Outcomes = metrics.Outcomes
	// FirstPass says how many tasks needed no second attempt. See metrics.FirstPass.
	FirstPass = metrics.FirstPass
	// Durations is about how long the attempts took. See metrics.Durations.
	Durations = metrics.Durations
	// Cost is about what the attempts cost. See metrics.Cost.
	Cost = metrics.Cost
	// Amount is the sum of the costs from one source. See metrics.Amount.
	Amount = metrics.Amount
)

// ReadMetrics has the figures about the attempts that the filter lets through, in the project that has this
// directory. The feature is its directory: absolute, or relative to the root of the project. It can be gone. An
// error says why the database cannot be read.
func ReadMetrics(ctx context.Context, directory string, filter MetricsFilter) (*Metrics, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	if filter.Feature != nil && *filter.Feature != "" {
		filter.Feature = new(recordedAs(root, *filter.Feature))
	}
	db, err := store.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	found, err := metrics.Read(ctx, db, filter)
	if err != nil {
		return nil, fmt.Errorf("the database %s: %w", db.Path(), err)
	}
	return found, nil
}

// ExportMetrics reads the same figures and exports them. See Export.
func ExportMetrics(ctx context.Context, directory string, filter MetricsFilter, format string) ([]byte, error) {
	found, err := ReadMetrics(ctx, directory, filter)
	if err != nil {
		return nil, err
	}
	return Export(found, format)
}

// Export has the figures, and what they are about, in this format: json or csv. See metrics.Export. It hides the
// secrets that are known now, also in what was stored before.
func Export(found *Metrics, format string) ([]byte, error) {
	return found.Export(metrics.Format(format), redact.New(os.Environ()).Text)
}

// recordedAs is how the database names a feature, also if its directory is gone.
func recordedAs(root, feature string) string {
	if name, err := inside(root, feature); err == nil {
		return name
	}
	if name, err := filepath.Rel(root, feature); err == nil && filepath.IsAbs(feature) {
		return name
	}
	return filepath.Clean(feature)
}
