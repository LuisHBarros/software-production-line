package gitx

import "errors"

// Repository answers questions about the commits of a worktree, and changes nothing there.
type Repository struct {
	Root string // of the worktree
}

// Entry is a commit with its message.
type Entry struct {
	Commit
	Message string
}

// Exists says if there is a commit with this name.
func (r Repository) Exists(commit string) (bool, error) {
	return false, errors.New("not implemented")
}

// Contains says if HEAD is this commit or has it in its history.
func (r Repository) Contains(commit string) (bool, error) {
	return false, errors.New("not implemented")
}

// File is the text of a file in a commit, and false if the commit does not have it.
func (r Repository) File(commit, path string) (string, bool, error) {
	return "", false, errors.New("not implemented")
}

// Changed has the files that differ between a commit and HEAD. The places are pathspecs.
func (r Repository) Changed(since string, places []string) ([]string, error) {
	return nil, errors.New("not implemented")
}

// Since has the commits that HEAD has and this commit does not, the newest first.
func (r Repository) Since(commit string) ([]Entry, error) {
	return nil, errors.New("not implemented")
}

// Line has the commits of the branch itself since the base branch, the newest first. The loop looks
// for an interrupted task only there, and so not in the commits of a branch that was merged.
func (r Repository) Line(base string) ([]Entry, error) {
	return nil, errors.New("not implemented")
}

// Directory is the Git directory of the worktree, where the loop keeps its files.
func (r Repository) Directory() (string, error) {
	return "", errors.New("not implemented")
}

// Recorded has the values of the state file of a loop, like "task" and "stage". It has none if there
// is no such file. Of a key that is there more than once it has the last value.
func Recorded(file string) (map[string]string, error) {
	return nil, errors.New("not implemented")
}
