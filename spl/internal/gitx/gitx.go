// Package gitx runs the Git of the machine.
package gitx

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// othersCanWrite are the permissions with which somebody else could replace a program.
const othersCanWrite fs.FileMode = 0o022

// Command is git with these arguments in a directory. It does not run the first git in PATH, as
// exec.Command would, but the first one that only its owner can replace.
func Command(directory string, args ...string) (*exec.Cmd, error) {
	git, err := find(os.Getenv("PATH"))
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(git, args...)
	cmd.Dir = directory
	return cmd, nil
}

func find(path string) (string, error) {
	for _, directory := range filepath.SplitList(path) {
		// A relative one, also an empty one, depends on where spl was started.
		if !filepath.IsAbs(directory) {
			continue
		}
		parent, err := os.Stat(directory)
		if err != nil || parent.Mode()&othersCanWrite != 0 {
			continue
		}
		git := filepath.Join(directory, "git")
		file, err := os.Stat(git)
		if err != nil || !file.Mode().IsRegular() || file.Mode()&0o111 == 0 ||
			file.Mode()&othersCanWrite != 0 {
			continue
		}
		return git, nil
	}
	return "", errors.New("no git in a directory of PATH that only its owner can write to")
}
