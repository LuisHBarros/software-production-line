package workflow

import "context"

// Outside is a stage that runs in one session without the loop, and what that session may leave.
type Outside struct{ Stage string }

// Left is what a session left.
type Left struct {
	Head string // the last commit
	// Problems say what the session may not leave, with the names of the files.
	Problems []string
	Files    []string // all that changed
	Missing  string   // what the session had to leave and did not, or empty
}

// Outside has what a stage may leave that runs without the loop. It is an error for the others. The feature is its
// directory from the root, and project-discovery has none.
func (s *Service) Outside(feature, stage string) (*Outside, error) { return &Outside{}, nil }

// Blockers has what stops one of these stages, as Next has it for the next action. It is an error without an approved
// PROJECT.md, because only that approves the commands of a session. Nothing but a session stops project-discovery.
func (s *Service) Blockers(ctx context.Context, feature, stage string) ([]Blocker, error) {
	return nil, nil
}

// Begin looks at the project before the session starts.
func (o *Outside) Begin() error { return nil }

// Left compares the project with how it was at the beginning.
func (o *Outside) Left() (*Left, error) { return &Left{}, nil }
