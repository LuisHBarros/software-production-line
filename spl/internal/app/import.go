package app

import (
	"context"

	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
)

// Imported is what an import found and added. See loop.Imported.
type Imported = loop.Imported

// Import adds the sessions of a feature, and the decisions of persons, that only the commits show to the database of the
// project that has this directory. The feature is its directory: absolute, or relative to the root of the project. It returns also how the
// database names the feature.
func Import(ctx context.Context, directory, feature string) (name string, found *Imported, err error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return "", nil, err
	}
	if name, err = inside(root, feature); err != nil {
		return "", nil, err
	}
	found, err = loop.Import(ctx, root, name)
	return name, found, err
}
