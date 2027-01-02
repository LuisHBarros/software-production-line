package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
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

// ReadOnboarding looks at the project that has this directory. It is an error if PROJECT.md needs an approval and nobody
// could give it now, so that no session writes one for nothing.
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
	now, err := onboardingOf(root)
	if err != nil || now.Decided && now.Outdated == "" {
		return now, err
	}
	if err := now.canBeApproved(repository); err != nil {
		return Onboarding{}, err
	}
	if now.NeedsSession() {
		now.Before, err = now.before(repository)
	}
	return now, err
}

func onboardingOf(root string) (now Onboarding, err error) {
	now.File, _ = sharedFiles(root)
	service := workflow.Service{Root: root}
	if now.Decided = service.HasDecidedProject(); now.Decided {
		if now.Outdated, err = service.Outdated(); err != nil {
			return Onboarding{}, fmt.Errorf("spl cannot say if PROJECT.md is outdated: %w", err)
		}
	}
	return now, nil
}

// NeedsSession says if an agent has to write the file first. A version that waits for its approval needs none, and comes
// before a refresh, because the agent would write over it.
func (o Onboarding) NeedsSession() bool { return o.File == "" || o.Outdated != "" }

// canBeApproved is an error if nobody could approve the file now.
func (o Onboarding) canBeApproved(repository gitx.Repository) error {
	var names []string
	if o.File != "" {
		names = []string{o.File}
	}
	isIt := func(name string) bool { return name == o.File || o.File == "" && path.Base(name) == projectName }
	return takesADecision(repository, cmp.Or(o.File, projectName), names, isIt)
}

// before names the sessions at which a killed loop has not looked yet, and what a refresh does not see.
func (o Onboarding) before(repository gitx.Repository) (said []string, err error) {
	killed, err := nothingWaits(repository.Root, cmp.Or(o.File, projectName))
	if err != nil {
		return nil, err
	}
	for _, one := range killed {
		said = append(said, one.Note)
	}
	if o.File == "" {
		return said, nil
	}
	files, err := repository.Loose()
	if err == nil && len(files) > 0 {
		said = append(said, "PROJECT.md will be about the last commit, and these changes are not committed: "+workflow.Few(files))
	}
	return said, err
}

// takesItBack is how a person gets a PROJECT.md back that they approved. The commits still have it.
func takesItBack(file string) string {
	return "git restore --staged --worktree " + file + " brings back the version that you approved"
}

// Refused says what a person does after a session that spl does not accept, if this was so before it. The session has to be
// over.
func (o Onboarding) Refused(ctx context.Context, directory string) error {
	const why, rest = "the session is not accepted, so there is nothing to approve", "before you start spl init again"
	now, err := ReadOnboarding(ctx, directory)
	switch {
	case err != nil: // what it committed is not in git status
		return fmt.Errorf("%s: %w", why, err)
	case now.Decided:
		return fmt.Errorf("%s. %s is still as you approved it. Look at git status for anything else that the session left, %s", why, o.File, rest)
	case o.Decided:
		return fmt.Errorf("%s. %s. Look at git status for anything else that the session left, %s", why, takesItBack(o.File), rest)
	}
	return fmt.Errorf("%s. Look at git status, and delete what it left %s", why, rest)
}

// aboutTheApproved shows what is not as in the version that the person approved, if the last commit has one.
func (q *Question) aboutTheApproved() error {
	before, err := q.approvedProject()
	if err != nil || before == "" || len(q.Since) > 0 { // that already shows what changed since a session began
		return err
	}
	hunks, err := diffs.CompareTexts(q.root, q.Files[0].Name, before, q.Files[0].Text)
	if err == nil && len(hunks) > 0 {
		q.Since = append(q.Since, SinceSession{q.Files[0].Name + " since you approved it", newHunks(hunks)})
	}
	return err
}

// approvedProject is the PROJECT.md of the last commit if it is approved, and empty for every other question.
func (q *Question) approvedProject() (string, error) {
	if q.What != projectName {
		return "", nil
	}
	before, _, err := q.committed()
	if status, _ := project.SettingIn(before, wholeFile); status != Approved {
		return "", err
	}
	return before, err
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
