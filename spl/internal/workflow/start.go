package workflow

import "context"

// Beginning is what a new feature starts from.
type Beginning struct {
	Branch   string
	Base     string
	Features string
	Blockers []Blocker
}

// Beginning looks at the project before there is a branch with this name for a new feature.
func (s *Service) Beginning(ctx context.Context, branch string) (*Beginning, error) {
	return &Beginning{}, nil
}

// LooseScripts are the files of the project that Check and Test report run and that are not as in the last commit.
func (s *Service) LooseScripts() ([]string, error) { return nil, nil }
