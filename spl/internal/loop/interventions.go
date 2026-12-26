package loop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// refused is the result of a loop that did not start because another one, or its session, runs in the
// worktree. In scripts/, lock_worktree prints it.
const refused = name + "FAILED before the first session: another loop or its session is still running"

// restartOf is the failed run that this one starts again, or nil. That is the last one that ended before it
// for the same feature.
func restartOf(run store.Run, runs []store.Run) *store.Run {
	var last *store.Run
	for i, one := range runs {
		if one.ID < run.ID && one.Feature == run.Feature && related(one, run) && startsSessions(one) &&
			one.EndedAt != nil && !one.EndedAt.After(run.StartedAt) && (last == nil || !one.EndedAt.Before(*last.EndedAt)) {
			last = &runs[i]
		}
	}
	if last == nil || !hasOutcome(*last, store.RunFailed) {
		return nil
	}
	return last
}

// related says if one run can go on with what another one left: in the same worktree, or on the same branch
// somewhere else.
func related(a, b store.Run) bool {
	return a.Worktree == b.Worktree || a.Branch != "" && a.Branch == b.Branch
}

// startsSessions is false for a run that cannot have made a commit.
func startsSessions(run store.Run) bool {
	return run.Kind != store.Import && !hasOutcome(run, store.RunUsage)
}

func hasOutcome(run store.Run, outcome store.RunOutcome) bool {
	return run.Outcome != nil && *run.Outcome == outcome
}

// where says if somebody can have pressed the keys. A program can also have a terminal.
func where(terminal bool) string {
	if terminal {
		return "spl ran in a terminal"
	}
	return "spl did not run in a terminal"
}

// restart is about the failed run, so that two loops that start after it at the same time count once.
func restart(run, failed store.Run, terminal bool) store.Intervention {
	return store.Intervention{Feature: run.Feature, At: run.StartedAt, Kind: store.Restart, Source: store.Inferred,
		Evidence: fmt.Sprintf("run %d started after run %d had FAILED, and %s", run.ID, failed.ID, where(terminal)),
		Ref:      strconv.FormatInt(failed.ID, 10)}
}

func cancel(run store.Run, terminal bool) store.Intervention {
	return store.Intervention{Feature: run.Feature, At: *run.EndedAt, Kind: store.Cancel, Source: store.Inferred,
		Evidence: fmt.Sprintf("run %d was interrupted, and %s", run.ID, where(terminal)), Ref: strconv.FormatInt(run.ID, 10)}
}

// places are where the project keeps the decisions of a person, as they were before the loop started.
type places struct {
	root  string
	base  string // the base branch
	files []string
}

// placesOf is nil if the project cannot say it. Then the loop does not start either.
func placesOf(root, feature string) *places {
	found, err := project.Find(root)
	if err != nil {
		return nil
	}
	base, err := found.Setting("Base branch")
	if err != nil {
		return nil
	}
	files := []string{found.Dir + "/PROJECT.md", feature + "/PLAN.md", feature + "/REVIEW.md"}
	if os.Getenv("PRODUCTION_LINE_DIR") == "" {
		files = append(files, ".production-line/PROJECT.md", "docs/PROJECT.md") // it can have been in the other one
	}
	if learnings, err := found.Setting("Learnings"); err == nil {
		files = append(files, learnings)
	}
	for i, file := range files {
		files[i] = strings.TrimPrefix(filepath.Clean(file), root+"/")
	}
	slices.Sort(files)
	return &places{root: root, base: base, files: slices.Compact(files)}
}

// inCommits finds what persons did in the commits before a run: decisions, and other commits between two
// runs. It finds the same again in every run, so nothing is lost if one of them cannot store it.
func (p places) inCommits(what earlier) ([]store.Intervention, error) {
	h, err := p.read(what)
	if err != nil {
		return nil, err
	}
	first := h.sort()
	old, err := h.old(gitx.Repository{Root: p.root})
	if err != nil {
		return nil, err
	}
	var found []store.Intervention
	for _, one := range slices.Backward(h.order) {
		// The loop does not take a commit with a trailer for one of a person, whatever the trailer says.
		if !one.inHead || one.made || one.Trailer != "" || old.has(one) {
			continue
		}
		switch {
		case len(one.sets) > 0 && !one.unsure:
			found = append(found, h.decision(one))
		case one.onLine && !one.before && first != nil && !one.Committed.Before(first.StartedAt.Truncate(time.Second)):
			found = append(found, h.manual(one))
		}
	}
	return found, nil
}

func (h *history) decision(one *commit) store.Intervention {
	var values []string
	for _, set := range one.sets {
		values = append(values, fmt.Sprintf("%s:%d %s %s", set.File, set.Line, set.Of, set.Value))
	}
	return h.about(one, store.Decision, store.Explicit,
		fmt.Sprintf("%.10s has no trailer of a session and sets %s", one.SHA, strings.Join(values, ", ")))
}

func (h *history) manual(one *commit) store.Intervention {
	evidence := fmt.Sprintf("%.10s has no trailer of a session: %s", one.SHA, one.Subject)
	if one.unsure {
		evidence = fmt.Sprintf("%.10s has no trailer, but a session whose end nobody saw can have made it: %s", one.SHA, one.Subject)
	}
	return h.about(one, store.ManualCommit, store.Inferred, evidence)
}

func (h *history) about(one *commit, kind store.InterventionKind, source store.InterventionSource, evidence string) store.Intervention {
	at := one.Authored
	if at.Year() < 1 || at.Year() > 9999 || at.IsZero() {
		at = h.run.StartedAt // Git takes any time, and the database does not
	}
	return store.Intervention{Feature: h.run.Feature, At: at, Kind: kind, Source: source, Evidence: evidence,
		Ref: one.SHA, SHA: &one.SHA}
}

// onlyNew leaves out what the database has got in the meantime.
func onlyNew(_, found []store.Intervention) []store.Intervention { return found }
