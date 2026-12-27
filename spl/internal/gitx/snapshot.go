package gitx

// Snapshot is what a session can change in a worktree, as it was at one moment.
type Snapshot struct {
	Branch string // as in State
	Head   string // the SHA
}

// Snapshot looks at the worktree, and changes nothing there. It also has the files with these names, from the root, if
// Git ignores them.
func (r Repository) Snapshot(names ...string) (*Snapshot, error) { return &Snapshot{}, nil }

// Changes are what is not as it was in a snapshot.
type Changes struct {
	Commits   []string // the SHA of those that are new, the oldest first
	Committed []string // the files that differ between the last commit of then and the one of now
	Loose     []string // the files with another change that is not in a commit. Both lists are sorted
	Head      string   // the last commit now
	Branch    bool     // HEAD is on another one
	Rewritten bool     // a commit is gone, and then nobody can say which ones are new
	Settings  bool     // Git can behave in another way
}

// Files are all files that are not as they were.
func (c *Changes) Files() []string { return nil }

// ChangesSince compares the worktree with a snapshot of it.
func (r Repository) ChangesSince(before *Snapshot) (*Changes, error) { return &Changes{}, nil }
