package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// Discovery is the stage that writes PROJECT.md, for a RouteQuestion.
const Discovery = route.Discovery

// Onboarding is how far a project is before its first feature.
type Onboarding struct {
	File    string // PROJECT.md from the root of the project, or empty as long as there is none
	Decided bool   // a person has approved it, and it is as in the last commit
}

// ReadOnboarding looks at the project that has this directory.
func ReadOnboarding(ctx context.Context, directory string) (Onboarding, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return Onboarding{}, err
	}
	if there, err := (gitx.Repository{Root: root}).Exists("HEAD"); err != nil || !there {
		return Onboarding{}, cmp.Or(err, errors.New("there is no commit yet, and PROJECT.md names the one that it is about. Make one first"))
	}
	file, _ := sharedFiles(root)
	service := workflow.Service{Root: root}
	return Onboarding{File: file, Decided: service.HasDecidedProject()}, nil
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
