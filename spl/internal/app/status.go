package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// Status is where a project stands. Its JSON is what spl status --json prints.
type Status struct {
	Project string `json:"project"` // the name in the title of PROJECT.md, or the one of the directory
	Branch  string `json:"branch"`  // empty if HEAD is on no branch
	Feature string `json:"feature"` // its directory, relative to the root, or empty if there is none
	Next    *Next  `json:"next"`    // nil if a person has to choose the feature first
	// Features are the directories to choose from. It is empty if Next is there.
	Features []string `json:"features"`
}

// Next is what comes next for the feature. See workflow.NextAction.
type Next struct {
	Stage    string    `json:"stage"` // "2-test" or "decide", for example, and empty if nothing is left
	Task     string    `json:"task"`  // T03 or FIX-001, and empty if the stage has no task
	Reason   string    `json:"reason"`
	Blockers []Blocker `json:"blockers"`
	// What a person decides next, for ReadQuestion. Both are empty if it is something else.
	File string `json:"-"`
	Of   string `json:"-"`
}

// IsConversation says if an agent works this out with a person. See OpenConversation.
func (n *Next) IsConversation() bool {
	return n.Stage == workflow.Requirements || n.Stage == workflow.Plan
}

// Blocker is something that stops the next action.
type Blocker struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

// ReadStatus reads the status of the project that has this directory. The feature is its directory:
// absolute, or relative to the root of the project, as for ralph.sh. If it is empty, the branch says
// which one it is.
func ReadStatus(ctx context.Context, directory, feature string) (*Status, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := git(directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	branch, err := branchOf(root)
	if err != nil {
		return nil, err
	}
	found, _ := project.Find(root) // without one, the next action says so
	name, approved, err := about(found)
	if err != nil {
		return nil, err
	}
	status := &Status{Project: name, Branch: branch, Features: []string{}}
	if name == "" {
		status.Project = filepath.Base(root)
	}
	// Before the approval the next action is the same for every feature, and there may be none.
	if approved && feature == "" {
		if feature, status.Features, err = choose(root, found, branch); err != nil {
			return nil, err
		}
		if feature == "" {
			return status, nil
		}
	}
	if feature != "" {
		if status.Feature, err = inside(root, feature); err != nil {
			return nil, err
		}
	}
	if status.Next, err = next(ctx, root, status.Feature); err != nil {
		return nil, err
	}
	return status, nil
}

// about has the name of a project, if its PROJECT.md has one, and says if a person approved that
// file.
func about(found *project.Project) (name string, approved bool, err error) {
	if found == nil {
		return "", false, nil
	}
	_, text, err := found.Text()
	if err != nil {
		return "", false, err
	}
	status, _ := project.SettingIn(text, "Status")
	return titleOf(text), status == "APPROVED", nil
}

// git is the line that Git prints.
func git(directory string, args ...string) (string, error) {
	cmd, err := gitx.Command(directory, args...)
	if err != nil {
		return "", err
	}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
	}
	return strings.TrimSuffix(string(out), "\n"), err
}

// branchOf is empty if HEAD is on no branch. The short name of Git is longer if there is a tag with
// the same name.
func branchOf(root string) (string, error) {
	name, err := git(root, "symbolic-ref", "-q", "HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimPrefix(name, "refs/heads/"), err
}

// titleOf is the name in the title of a PROJECT.md, as templates/PROJECT.md has it.
func titleOf(text string) string {
	for line := range strings.Lines(text) {
		if name, ok := strings.CutPrefix(line, "# Project — "); ok {
			name = strings.TrimSpace(strings.ReplaceAll(name, "`", ""))
			if strings.HasPrefix(name, "<") {
				return ""
			}
			return name
		}
	}
	return ""
}

// choose has the feature that the last part of the branch names, or otherwise every feature.
func choose(root string, found *project.Project, branch string) (feature string, features []string, err error) {
	setting, err := found.Setting("Features")
	if err != nil {
		return "", nil, err
	}
	features = []string{}
	entries, err := os.ReadDir(filepath.Join(root, setting))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	for _, entry := range entries {
		directory := path.Join(setting, entry.Name())
		if _, err := inside(root, directory); err != nil {
			continue // a file, or a link that leads out of the project
		}
		if branch != "" && entry.Name() == path.Base(branch) {
			return directory, []string{}, nil
		}
		if hasArtifact(filepath.Join(root, directory)) {
			features = append(features, directory)
		}
	}
	return "", features, nil
}

// hasArtifact tells a feature from the other directories beside it. A component that was reviewed by
// itself has only a review.
func hasArtifact(directory string) bool {
	for _, name := range []string{"REQUIREMENTS.md", "PLAN.md", "TASKS.md", "REVIEW.md"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err == nil {
			return true
		}
	}
	return false
}

// inside is the path of a feature from the root, as Git knows it: without links, and clean.
func inside(root, feature string) (string, error) {
	missing := fmt.Errorf("there is no directory %s (path from the root of the repository)", feature)
	if !filepath.IsAbs(feature) {
		feature = filepath.Join(root, feature)
	}
	// Git resolved the links in the root already.
	directory, err := filepath.EvalSymlinks(feature)
	if err != nil {
		return "", missing
	}
	info, err := os.Stat(directory)
	if err != nil || !info.IsDir() {
		return "", missing
	}
	name, err := filepath.Rel(root, directory)
	if err != nil || name == "." || !filepath.IsLocal(name) {
		return "", missing
	}
	return name, nil
}

func next(ctx context.Context, root, feature string) (*Next, error) {
	service := workflow.Service{Root: root}
	action, err := service.Next(ctx, feature)
	if err != nil {
		return nil, err
	}
	blockers := []Blocker{}
	for _, blocker := range action.Blockers {
		blockers = append(blockers, Blocker{Kind: string(blocker.Kind), Reason: blocker.Reason})
	}
	// Without the database nobody knows it, and the rest is still right.
	if left, err := unseen(ctx, root, feature); err == nil && left {
		blockers = append(blockers, Blocker{Kind: unseenKind, Reason: "the last commit is of a session about the requirements or the " +
			"plan, which may not commit. " + lookAtIt})
	}
	return &Next{Stage: action.Stage, Task: action.Task, Reason: action.Reason, Blockers: blockers, File: action.File, Of: action.Of}, nil
}
