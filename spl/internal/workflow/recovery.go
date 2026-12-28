package workflow

import "context"

// Ended is how a run of the loop, or a stage without it, ended.
type Ended struct {
	Feature string // its directory from the root, and empty without one
	Task    string // of the session that it ended with, or empty
	Stage   string // the same. Without a task and a stage nothing had started yet
	Loop    bool   // it was the loop

	Outcome string // DONE, LIMIT, FAILED, CANCELLED or USAGE. Anything else means that nobody knows it
	Reason  string // of a failure, in the words of the loop or of spl
	Cause   string // why the agent says that its session failed, as in agents.Cause, or empty
}

// Recovery says what a person can do after that, one step after the other.
func (s *Service) Recovery(ctx context.Context, ended Ended) []string { return nil }
