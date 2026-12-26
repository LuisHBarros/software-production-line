package gitx

import (
	"errors"
	"time"
)

// Past is a commit with what tells where it comes from.
type Past struct {
	Commit
	Parents   []string
	Author    string    // the address
	Authored  time.Time // it stays when the commit is written again, for example by a rebase
	Committed time.Time
	Subject   string
}

// Version is a file as a commit left it.
type Version struct {
	Path string
	Text string
	// Before has the file as it was in each parent, also if it had another name there. It is empty where
	// there was no such file.
	Before []string
}

var errNotImplemented = errors.New("not implemented")

// Past has the commits that one of the tips has and the base branch has not.
func (r Repository) Past(string, []string) ([]Past, error) { return nil, errNotImplemented }

// Versions has the files at these paths that the commits changed, by the SHA of the commit.
func (r Repository) Versions([]string, []string) (map[string][]Version, error) {
	return nil, errNotImplemented
}
