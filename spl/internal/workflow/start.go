package workflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// Beginning is what a new feature starts from.
type Beginning struct {
	Branch   string // the one of now, and empty if HEAD is on none
	Base     string // the setting Base branch
	Features string // the setting Features
	// Blockers stop a person from starting one, in the same words as those of the next action. A feature starts from the
	// base branch, so that one is no blocker here.
	Blockers []Blocker
}

// Beginning looks at the project before there is a branch with this name for a new feature. The name is empty as long as
// nobody knows it. It is an error without an approved PROJECT.md, because its settings name the branches and the place of
// the features.
func (s *Service) Beginning(ctx context.Context, branch string) (*Beginning, error) {
	found, err := project.Find(s.Root)
	if err != nil {
		return nil, err
	}
	f, err := s.facts(found)
	if err != nil {
		return nil, err
	}
	if status := f.setting(theStatus); status.Text != approved {
		return nil, errors.New(notApproved(status))
	}
	f.base = f.required("Base branch").Text
	begin := &Beginning{Base: f.base, Features: f.required("Features").Text}
	f.keep(ctx.Err())
	if f.ok() {
		f.git, err = gitx.Read(s.Root, f.base, begin.Features)
		f.keep(err)
	}
	if !f.ok() {
		return nil, f.err
	}
	begin.Branch = f.git.Branch
	begin.Blockers = f.beginning(branch)
	return begin, f.err
}

func (f *facts) beginning(branch string) (found []Blocker) {
	add := func(kind BlockerKind, reason string) { found = append(found, Blocker{kind, reason}) }
	if f.git.Locked {
		add(Locked, f.running())
		return found
	}
	if f.git.Branch == "" {
		add(Detached, detached)
	}
	for _, name := range []string{f.git.Branch, branch} {
		if name != "" {
			f.protectedToo(name, add)
		}
	}
	if branch == f.base {
		add(Protected, at(f.setting("Base branch").Source, "%s is the base branch", branch))
	}
	uncommitted := f.looseScripts()
	if !f.isCommitted(f.projectFile) {
		uncommitted = append([]string{f.projectFile}, uncommitted...)
	}
	for _, name := range uncommitted {
		add(Uncommitted, name+": not as in the last commit. Commit it first")
	}
	f.changes(uncommitted, add)
	return found
}

// LooseScripts are the files of the project that Check and Test report run and that are not as in the last commit. The
// loop does not start before a person has committed them. The PROJECT.md does not have to be approved yet.
func (s *Service) LooseScripts() ([]string, error) {
	found, err := project.Find(s.Root)
	if err != nil {
		return nil, err
	}
	f, err := s.facts(found)
	if err != nil {
		return nil, err
	}
	return f.looseScripts(), f.err
}

// scripts are the files that command_files in scripts/loop/checks.sh finds, without those that only a link or PATH leads to.
func (f *facts) scripts() []string {
	var found []string
	for _, name := range append(f.filesIn("Check"), f.filesIn("Test report")...) {
		if !slices.Contains(found, name) {
			found = append(found, name)
		}
	}
	return found
}

// looseScripts are the ones that are not as in the last commit.
func (f *facts) looseScripts() []string {
	var found []string
	for _, name := range f.scripts() {
		loose, err := f.repository.Differ([]string{name})
		if f.keep(err); loose {
			found = append(found, name)
		}
	}
	return found
}

// filesIn are the files of the project in the command of a setting.
func (f *facts) filesIn(setting string) []string {
	words := strings.Fields(f.setting(setting).Text)
	if len(words) > 0 && !strings.Contains(words[0], "/") {
		words = words[1:] // PATH says which program that is
	}
	var files []string
	for _, word := range words {
		name, ok := f.inProject(word)
		if info, err := os.Stat(filepath.Join(f.repository.Root, name)); ok && err == nil && info.Mode().IsRegular() {
			files = append(files, name)
		}
	}
	return files
}

// Outdated says why the loop refuses an approved PROJECT.md until it is refreshed, or nothing if a refresh would change
// nothing for it. It is an error if the file does not say what it is about.
func (s *Service) Outdated() (string, error) {
	found, err := project.Find(s.Root)
	if err != nil {
		return "", err
	}
	f, err := s.facts(found)
	if err != nil {
		return "", err
	}
	return f.changedSources(), f.err
}
