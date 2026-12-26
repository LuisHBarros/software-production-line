package loop

import "github.com/LuisHBarros/software-production-line/spl/internal/store"

// usageFile gets a line from the adapter for each session of one run.
type usageFile struct{ path string }

func newUsageFile(string) (*usageFile, error) { return &usageFile{}, nil }

func (f *usageFile) remove() {}

// fill adds what the file says about an attempt.
func (f *usageFile) fill(*store.Attempt) {}
