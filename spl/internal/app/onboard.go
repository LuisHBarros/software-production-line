package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// Discovery is the stage that writes PROJECT.md, for a RouteQuestion.
const Discovery = route.Discovery

// Onboarding is how far a project is before its first feature.
type Onboarding struct {
	File    string // PROJECT.md from the root of the project, or empty as long as there is none
	Decided bool   // a person has approved it, and it is as in the last commit
	// Outdated says why the loop does not go by that one any more, because the project has changed. It is empty if it does.
	Outdated string
	// Before is what a person has to know before a session writes the file.
	Before []string
}

// ReadOnboarding looks at the project that has this directory. It is an error if nobody could approve its PROJECT.md now, so
// that no session writes one for nothing.
func ReadOnboarding(ctx context.Context, directory string) (Onboarding, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return Onboarding{}, err
	}
	repository := gitx.Repository{Root: root}
	if there, err := repository.Exists("HEAD"); err != nil || !there {
		return Onboarding{}, cmp.Or(err, errors.New("there is no commit yet, and PROJECT.md names the one that it is about. Make one first"))
	}
	if locked, err := repository.Locked(); err != nil || locked {
		return Onboarding{}, cmp.Or(err, session.ErrBusy)
	}
	// An agent can have committed that file with an approval, or other files with it.
	if _, err := nothingUnseen(ctx, root); err != nil {
		return Onboarding{}, err
	}
	file, _ := sharedFiles(root)
	if (&workflow.Service{Root: root}).HasDecidedProject() {
		return Onboarding{File: file, Decided: true}, nil
	}
	var names []string
	if file != "" {
		names = []string{file}
	}
	isIt := func(name string) bool { return name == file || file == "" && path.Base(name) == projectName }
	if err := takesADecision(repository, cmp.Or(file, projectName), names, isIt); err != nil {
		return Onboarding{}, err
	}
	return Onboarding{File: file}, nil
}

// StartDiscovery starts the session that writes PROJECT.md, with the route that PreviewRoute shows for it. A person follows
// it like a turn of a conversation. spl is the path of a program that does RunSession.
func StartDiscovery(ctx context.Context, directory, spl string) (*Turn, error) {
	started, err := StartStage(ctx, directory, StageStart{RouteQuestion: RouteQuestion{Stage: Discovery}, Spl: spl})
	if err != nil {
		return nil, err
	}
	return &Turn{session: started, stage: Discovery}, nil
}

// Setting is a line of PROJECT.md. The value is empty if it is missing.
type Setting struct{ Name, Value string }

// approvedFirst are the settings that a person has to look at before all others, because sessions run these commands
// without asking, and may not change these files.
var approvedFirst = []string{"Check", "Test report", "Allowed commands", "Test paths", "Gate paths"}

// aboutTheProject puts those settings first, and names the scripts that this decision leaves out of Git.
func (q *Question) aboutTheProject() error {
	for _, name := range approvedFirst {
		value, _ := project.SettingIn(q.Files[0].Text, name)
		q.Settings = append(q.Settings, Setting{name, value})
	}
	loose, err := q.looseScripts()
	if err == nil && len(loose) > 0 {
		q.Note = fmt.Sprintf("Your approval commits only %s. The loop also runs %s, and starts only once that is in Git too. "+
			"spl commits no scripts: read what they do now, and commit them yourself afterwards",
			q.Files[0].Name, strings.Join(loose, " and "))
	}
	return err
}

// leftToCommit says what the person still has to do after the approval of PROJECT.md, or nothing.
func (q *Question) leftToCommit() string {
	loose, err := q.looseScripts()
	switch {
	case err != nil:
		return "spl cannot say if the scripts of the project are in Git: " + err.Error()
	case len(loose) > 0:
		return "the loop also runs " + strings.Join(loose, " and ") + ". spl commits no scripts: read them, and commit them yourself"
	}
	return ""
}

func (q *Question) looseScripts() ([]string, error) {
	service := workflow.Service{Root: q.root}
	return service.LooseScripts()
}
