package gitx

import "errors"

// State is what Git, and the files of the loop in the Git directory, say about a worktree.
type State struct {
	Branch    string   // without refs/heads/, and empty if HEAD is detached
	Head      string   // the SHA
	Changed   []string // tracked files that are not as in the last commit. The loop refuses to start
	Untracked []string // new files that Git does not ignore
	MergeBase string   // of HEAD and the base branch, and empty if they have no history in common
	Commits   []Commit // those that are not in the base branch, the newest first
	Locked    bool     // a loop runs in this worktree, or a session that outlived its loop
	Session   string   // the file about a session that the loop has not accepted, or empty
}

// Commit is a commit and what its trailer Production-Line says.
type Commit struct {
	SHA     string
	Trailer string // as it is in the message, and empty without one

	// The parts of <feature>/<task> <step>. All are empty if the trailer has another form.
	Feature string // the last part of the directory of the feature
	Task    string // T01 or FIX-001
	Step    string // test, build or fix
}

// Read reads the state of the worktree with this root, and changes nothing there. The base is the
// setting Base branch, and the feature is its directory, relative to the root.
func Read(root, base, feature string) (*State, error) {
	return nil, errors.New("not implemented")
}
