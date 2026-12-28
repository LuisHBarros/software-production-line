package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// StageStart is a stage that a person starts without the loop: 4, 5, 7, 8, 9 or project-discovery. It has no task.
type StageStart struct {
	RouteQuestion
	Spl string // the path of a program that does RunSession, which an adapter starts
}

// StartStage starts one of these stages in a fresh session, with the route that PreviewRoute shows and the text that the
// loop would send. After the session it checks what is left, so the last event says if the stage is accepted, and the
// database has the session as an attempt. Nothing starts while the project has something that blocks the stage.
func StartStage(ctx context.Context, directory string, start StageStart) (*session.Session, error) {
	secrets := redact.New(os.Environ())
	stage, err := outsideStage(ctx, directory, start, secrets)
	if err != nil {
		return nil, withoutSecrets(err, secrets)
	}
	return sessions.Start(stage)
}

// withoutSecrets keeps what a caller can ask for.
func withoutSecrets(err error, secrets *redact.Secrets) error {
	if errors.Is(err, session.ErrBusy) {
		return err
	}
	return errors.New(secrets.Text(err.Error()))
}

func outsideStage(ctx context.Context, directory string, start StageStart, secrets *redact.Secrets) (stage session.Stage, err error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return stage, err
	}
	framework, err := FrameworkDir()
	if err != nil {
		return stage, err
	}
	if start.Task != "" {
		return stage, fmt.Errorf("%s has no task", start.Stage)
	}
	if start.Feature, err = featureOf(root, start.RouteQuestion); err != nil {
		return stage, err
	}
	service := workflow.Service{Root: root}
	outside, err := service.Outside(start.Feature, start.Stage)
	if err != nil {
		return stage, err
	}
	if err := isFree(ctx, service, start.RouteQuestion); err != nil {
		return stage, err
	}
	if _, err := nothingUnseen(ctx, root); err != nil { // the stage would go on from it
		return stage, err
	}
	timeout, err := stageTimeout(root)
	if err != nil {
		return stage, err
	}
	question := SessionStart{RouteQuestion: start.RouteQuestion, Spl: start.Spl}
	if question.Message, err = sessionText(ctx, framework, root, start.RouteQuestion); err != nil {
		return stage, err
	}
	stage, first, err := stageOf(ctx, directory, question, secrets)
	if err != nil {
		return stage, err
	}
	stage.Timeout = timeout.Duration
	stage.Watcher = newStageWatcher(outside, timeout, framework, start.RouteQuestion, root, first, secrets)
	return stage, nil
}

// newStageWatcher is the watcher of a session with this route.
func newStageWatcher(outside *workflow.Outside, timeout limit, framework string, question RouteQuestion, root string, first Route,
	secrets *redact.Secrets) *stageWatcher {
	asked := withArguments(first, question.Args)
	return &stageWatcher{outside: outside, secrets: secrets, timeout: timeout, framework: framework, about: loop.AboutStage{
		Root: root, Feature: question.Feature, Framework: framework, Adapter: first.Tool, Args: question.Args,
		Route: loop.SessionRoute{Stage: outside.Stage, Tool: agents.Tool(first.Tool), Model: asked.Model, Effort: asked.Effort,
			Rule: first.Rule},
		Terminal: term.IsTerminal(int(os.Stdin.Fd()))}}
}

// isFree is an error if something blocks the stage.
func isFree(ctx context.Context, service workflow.Service, question RouteQuestion) error {
	blockers, err := service.Blockers(ctx, question.Feature, question.Stage)
	if err != nil {
		return err
	}
	var reasons []string
	for _, blocker := range blockers {
		if blocker.Kind == workflow.Locked {
			return session.ErrBusy
		}
		reasons = append(reasons, blocker.Reason)
	}
	if len(reasons) > 0 {
		return fmt.Errorf("%s cannot start: %s", question.Stage, strings.Join(reasons, "; "))
	}
	return nil
}

// directWrite tells stages 0 and 4 to write their results themselves. Their prompts say what that means.
const directWrite = "\n---\n\nThis session is in direct-write mode.\n"

// sessionText is what the script of the framework prints for the stage. Its paths are complete, because CDPATH could lead
// a relative one somewhere else.
func sessionText(ctx context.Context, framework, root string, question RouteQuestion) (string, error) {
	feature := "-"
	if question.Feature != "" {
		feature = filepath.Join(root, question.Feature)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(framework, "scripts", "session-text.sh"), feature, "-", question.Stage)
	cmd.Dir = root
	cmd.WaitDelay = time.Second
	var text, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &text, &problem
	if err := cmd.Run(); err != nil {
		if said := strings.TrimSpace(problem.String()); said != "" {
			return "", errors.New(said)
		}
		return "", fmt.Errorf("session-text.sh: %w", errors.Join(context.Cause(ctx), err))
	}
	if question.Stage == workflow.Review || question.Stage == workflow.Requirements {
		text.WriteString(directWrite)
	}
	return text.String(), nil
}

// limit is a setting like 60m, and what it means.
type limit struct {
	text string
	time.Duration
}

// inUnits is the form of a limit, as scripts/loop/start.sh takes it.
var inUnits = regexp.MustCompile(`^([1-9][0-9]*)([smhd]?)$`)

// units has the ones of a limit. Without one it is in seconds.
var units = map[string]time.Duration{"": time.Second, "s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}

// stageTimeout is the setting Stage timeout. Without one, or without a PROJECT.md, it is the default of the loop.
func stageTimeout(root string) (limit, error) {
	const key = "Stage timeout"
	usual := limit{"60m", time.Hour}
	found, err := project.Find(root)
	if err != nil {
		return usual, nil
	}
	file, text, err := found.Text()
	if err != nil {
		return usual, err
	}
	value, _ := project.SettingIn(text, key)
	if value == "" {
		return usual, nil
	}
	parts := inUnits.FindStringSubmatch(value)
	if parts == nil {
		return usual, fmt.Errorf("%s: the setting %s must be like 60m", file, key)
	}
	unit := units[parts[2]]
	number, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || number > int64(math.MaxInt64/unit) {
		return limit{value, math.MaxInt64}, nil // more than 200 years
	}
	return limit{value, time.Duration(number) * unit}, nil
}

// stageWatcher checks and records one session of a stage.
type stageWatcher struct {
	outside   *workflow.Outside
	secrets   *redact.Secrets
	timeout   limit
	framework string
	about     loop.AboutStage
	recorder  *loop.StageRecorder // or nil
	missed    error               // why there is none
	lines     []loop.Line         // what is said at the start
	left      *workflow.Left      // what the session left, once it is over. It is nil if nobody can say it
}

// Begin looks at the project. A session that cannot be recorded runs all the same, as in the loop.
func (w *stageWatcher) Begin() (variables []string, err error) {
	if err := w.outside.Begin(); err != nil {
		return nil, err
	}
	stage := w.outside.Stage
	w.lines = []loop.Line{{Kind: loop.Session, Stage: stage, Text: "== " + stage}}
	if settings := canPush(w.about.Root); len(settings) > 0 {
		w.lines = append(w.lines, loop.Line{Kind: loop.Warning, Stage: stage,
			Text: "with these Git settings a session can push: " + strings.Join(settings, ", ")})
	}
	if w.recorder, w.missed = loop.NewStageRecorder(w.about); w.missed != nil {
		return nil, nil
	}
	return w.recorder.Variables(), nil
}

// canPush has the kinds of settings that let a session push. Git takes the longest URL that fits, so the one that blocks a
// push has no effect with them. Their full names can have a URL with a password.
func canPush(root string) []string {
	var found []string
	for shown, name := range map[string]string{"url.*.pushInsteadOf": `^url\..*\.pushinsteadof$`, "remote.*.pushurl": `^remote\..*\.pushurl$`} {
		if _, err := git(root, "config", "--name-only", "--get-regexp", name); err == nil {
			found = append(found, shown)
		}
	}
	slices.Sort(found)
	return found
}

func (w *stageWatcher) Started(at time.Time, err error) []loop.Line {
	switch {
	case w.recorder == nil:
	case err != nil:
		w.recorder.Remove()
	default:
		w.recorder.Started(at)
		for _, line := range w.lines {
			w.recorder.Says(line, at)
		}
	}
	return w.lines
}

func (w *stageWatcher) Hears(event session.Event) {
	if w.recorder != nil && event.Printed != nil {
		w.recorder.Prints(*event.Printed)
	}
}

// End accepts the session, or says why not.
func (w *stageWatcher) End(end session.End) ([]loop.Line, session.End) {
	head := ""
	left, err := w.outside.Left()
	if err == nil {
		head, w.left = left.Head, left
		if end == (session.End{}) && len(left.Problems) == 0 && left.Missing == "" && w.outside.IsWhole(left) {
			left.Problems = w.invalid()
		}
	}
	outcome, reason := w.judge(end, left, err)
	reason = w.secrets.Text(reason)
	line := loop.Line{Kind: loop.Result, Stage: w.outside.Stage, Outcome: store.RunDone, Text: "DONE: " + w.outside.Stage}
	if outcome != store.Accepted {
		end.Failed = errors.New(reason)
		line.Outcome, line.Reason, line.Text = store.RunFailed, reason, "FAILED "+w.outside.Stage+": "+reason
	}
	if outcome == store.Cancelled {
		line.Outcome = store.RunCancelled
	}
	// The commits of a stage 9 that is accepted are its result.
	commits := outcome == store.Accepted && w.outside.Stage == workflow.ApplyLearning
	if w.recorder != nil && err == nil && !commits && !movedIn(left).isNothing() {
		w.recorder.Says(loop.Line{Kind: movedKind, Text: movedIn(left).text()}, time.Now())
	}
	if end.Missed = w.missed; w.recorder != nil {
		end.Missed = w.recorder.Ended(outcome, line, head, end.Code, time.Now())
	}
	return []loop.Line{line}, end
}

// judge has the outcome of the session, and the reason if it is not accepted. What it may not leave is always named, also
// if it was stopped.
func (w *stageWatcher) judge(end session.End, left *workflow.Left, err error) (store.AttemptOutcome, string) {
	outcome, why := store.Failed, ""
	switch {
	case end.TimedOut:
		outcome, why = store.TimedOut, "the session took longer than "+w.timeout.text
	case end.Stopped:
		outcome, why = store.Cancelled, "interrupted"
	case end.Code != 0:
		why = fmt.Sprintf("the session failed (exit %d)", end.Code)
	}
	var reasons []string
	if why != "" {
		reasons = append(reasons, why)
	}
	if end.Problem != nil {
		reasons = append(reasons, end.Problem.Error())
	}
	switch {
	case err != nil:
		reasons = append(reasons, fmt.Sprintf("spl cannot say what it changed: %v", err))
	case len(left.Problems) > 0:
		reasons = append(reasons, left.Problems...)
	case why != "" && len(left.Files) > 0:
		reasons = append(reasons, "it leaves changes in "+strings.Join(left.Files, ", "))
	case why == "" && left.Missing != "":
		reasons = append(reasons, left.Missing)
	}
	if len(reasons) == 0 {
		return store.Accepted, ""
	}
	return outcome, strings.Join(reasons, "; ")
}

// aboutFile is a problem of scripts/artifacts.sh in a file.
var aboutFile = regexp.MustCompile(`^(.+?):[0-9]+: `)

// invalid has what scripts/artifacts.sh finds in the files that the stage writes. What it finds in others was there
// before, and what is about no file kept it from looking.
func (w *stageWatcher) invalid() []string {
	err := checkArtifacts(context.Background(), w.framework, w.about.Root, w.about.Feature)
	if err == nil {
		return nil
	}
	var found []string
	for line := range strings.Lines(err.Error()) {
		line = strings.TrimSpace(line)
		parts := aboutFile.FindStringSubmatch(line)
		if parts == nil || w.outside.Writes(filepath.Clean(strings.TrimPrefix(parts[1], w.about.Root+"/"))) {
			found = append(found, line)
		}
	}
	return found
}
