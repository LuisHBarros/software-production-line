package app

import "context"

// NewFeature is a feature that a person can start now.
type NewFeature struct {
	From     string
	Base     string
	Features string
}

// MadeFeature is a feature that has only its branch and its empty directory.
type MadeFeature struct {
	Branch    string
	Directory string
}

// PlanFeature says where a new feature would start in the project that has this directory.
func PlanFeature(ctx context.Context, directory string) (*NewFeature, error) {
	return &NewFeature{}, nil
}

// Make makes the branch and the directory.
func (n *NewFeature) Make(ctx context.Context, slug string) (*MadeFeature, error) {
	return &MadeFeature{}, nil
}
