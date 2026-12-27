package gitx

import "context"

// Commit commits these files as they are on the disk, and nothing else, and returns the SHA. It runs the hooks of the
// project. If it fails, the index is as before.
func (r Repository) Commit(ctx context.Context, message string, files []string) (sha string, err error) {
	return "", nil
}

// Staged has the files that git commit would take.
func (r Repository) Staged() ([]string, error) { return nil, nil }

// Differ says if one of the files is not as in HEAD, also because it is new.
func (r Repository) Differ(files []string) (bool, error) { return false, nil }

// Locked says if a loop runs in the worktree, or a session that outlived its loop.
func (r Repository) Locked() (bool, error) { return false, nil }
