package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// NewFeature is a feature that a person can start now.
type NewFeature struct {
	From     string // the branch of now. The feature gets all of its commits
	Base     string // the base branch
	Features string // the directory of all features, from the root of the project

	root string
}

// MadeFeature is a feature that has only its branch, which is the one of now, and its empty directory.
type MadeFeature struct {
	Branch    string
	Directory string // from the root of the project
}

// featureBranches comes before the name of a feature in the name of its branch.
const featureBranches = "feature/"

// aSlug is the form of the name of a feature. It is the last part of a branch, a directory and a part of a trailer.
var aSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// PlanFeature says where a new feature would start in the project that has this directory. It is an error if something
// stops that, and changes nothing.
func PlanFeature(ctx context.Context, directory string) (*NewFeature, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	return planFeature(ctx, root, "")
}

func planFeature(ctx context.Context, root, branch string) (*NewFeature, error) {
	if _, err := project.Find(root); err != nil {
		return nil, fmt.Errorf("%w. spl init does that", err)
	}
	begin, err := (&workflow.Service{Root: root}).Beginning(ctx, branch)
	if err != nil {
		return nil, err
	}
	if err := reasonsOf(begin.Blockers); err != nil {
		return nil, fmt.Errorf("no new feature can start: %w", err)
	}
	if _, err := nothingUnseen(ctx, root); err != nil { // the new branch would have that commit too
		return nil, err
	}
	return &NewFeature{From: begin.Branch, Base: begin.Base, Features: path.Clean(begin.Features), root: root}, nil
}

// reasonsOf is an error with what the blockers say, or nil without one.
func reasonsOf(blockers []workflow.Blocker) error {
	var reasons []string
	for _, blocker := range blockers {
		if blocker.Kind == workflow.Locked {
			return session.ErrBusy
		}
		reasons = append(reasons, blocker.Reason)
	}
	if len(reasons) == 0 {
		return nil
	}
	return errors.New(strings.Join(reasons, "; "))
}

// Named is what a feature with this name gets.
func (n *NewFeature) Named(slug string) MadeFeature {
	return MadeFeature{Branch: featureBranches + slug, Directory: path.Join(n.Features, slug)}
}

// Make makes the branch and the directory. It looks at the project again before that. If it fails, there is neither.
func (n *NewFeature) Make(ctx context.Context, slug string) (*MadeFeature, error) {
	if !aSlug.MatchString(slug) {
		return nil, fmt.Errorf("%q is no name for a feature: use small letters, digits and single hyphens between them, like split-a-bill", slug)
	}
	now, err := planFeature(ctx, n.root, featureBranches+slug)
	if err != nil {
		return nil, err
	}
	made := now.Named(slug)
	if made.Directory, err = withoutLinks(n.root, made.Directory); err != nil {
		return nil, err
	}
	repository := gitx.Repository{Root: n.root}
	// Or the person writes a request that spl cannot commit after that.
	if err := repository.CanCommit([]string{path.Join(made.Directory, requirementsName)}); err != nil {
		return nil, err
	}
	elsewhere, err := repository.OnlyElsewhere(made.Branch)
	if err != nil {
		return nil, err
	}
	if len(elsewhere) > 0 {
		return nil, fmt.Errorf("there is %s already, from somebody else or from another clone. Choose another name, or go on with it: "+
			"git switch --track %s", strings.Join(elsewhere, " and "), elsewhere[0])
	}
	isNew, err := makeDirectory(n.root, made.Directory)
	if err != nil {
		return nil, err
	}
	if err := repository.StartBranch(ctx, made.Branch); err != nil {
		if isNew {
			err = errors.Join(err, os.Remove(filepath.Join(n.root, made.Directory)))
		}
		return nil, err
	}
	return &made, nil
}

// makeDirectory makes a directory of the project for a feature. One that is there already and has nothing in it is as
// good, because Git does not know it.
func makeDirectory(root, name string) (isNew bool, err error) {
	directory := filepath.Join(root, name)
	if entries, err := os.ReadDir(directory); err == nil && len(entries) == 0 {
		return false, nil
	}
	if _, err := os.Lstat(directory); err == nil {
		return false, fmt.Errorf("there is %s already. Choose another name, or go to the branch of that feature", name)
	}
	if err := os.MkdirAll(filepath.Dir(directory), 0o755); err != nil {
		return false, err
	}
	return true, os.Mkdir(directory, 0o755)
}

// withoutLinks is a path of the project as Git names it, whose end does not have to be there yet. It is an error if the
// path, or a link on its way, leads out of the project.
func withoutLinks(root, name string) (string, error) {
	outside := fmt.Errorf("%s is outside of the project", name)
	if !filepath.IsLocal(name) {
		return "", outside
	}
	for there, rest := name, ""; ; there, rest = path.Dir(there), path.Join(path.Base(there), rest) {
		found, err := filepath.EvalSymlinks(filepath.Join(root, there))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if found, err = filepath.Rel(root, found); err != nil || !filepath.IsLocal(found) {
			return "", outside
		}
		return path.Join(found, rest), nil
	}
}
