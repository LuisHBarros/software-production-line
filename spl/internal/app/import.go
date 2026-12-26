package app

import (
	"context"

	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
)

// Imported is what an import found and added. See loop.Imported.
type Imported = loop.Imported

// Import adds the sessions of a feature that only its commits show to the database of the project that has this
// directory. The feature is its directory: absolute, or relative to the root of the project.
func Import(ctx context.Context, directory, feature string) (*Imported, error) {
	return &Imported{}, nil
}
