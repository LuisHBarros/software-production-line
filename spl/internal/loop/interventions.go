package loop

import (
	"fmt"
	"maps"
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
// for the same feature. A stage outside the loop starts no loop again, and the other way round.
func restartOf(run store.Run, runs []store.Run) *store.Run {
	var last *store.Run
	for i, one := range runs {
		if one.ID < run.ID && one.Feature == run.Feature && one.Kind == run.Kind && related(one, run) && startsSessions(one) &&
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
	root     string
	base     string // the base branch
	files    []string
	features string // the directory that has those of the features, or empty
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
	files := []string{found.Dir + "/PROJECT.md"}
	for _, name := range ofAFeature {
		files = append(files, feature+"/"+name)
	}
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
	places := &places{root: root, base: base, files: slices.Compact(files)}
	if features, err := found.Setting("Features"); err == nil {
		places.features = strings.TrimPrefix(filepath.Clean(features), root+"/")
	}
	return places
}

// of says where to look and which files count there: those of the feature, of every other one, because a run of
// one feature can come after a decision about another, and those for all of them.
func (p places) of(runs []store.Run) (where []string, counts func(file string) bool) {
	files := map[string]bool{}
	for _, file := range p.files {
		files[file] = true
	}
	for _, run := range runs { // a feature can be anywhere
		for _, name := range ofAFeature {
			files[run.Feature+"/"+name] = true
		}
	}
	where = slices.Collect(maps.Keys(files))
	if p.features != "" {
		where = append(where, p.features)
	}
	return where, func(file string) bool {
		return files[file] || p.features != "" && isOfAFeature(file) && filepath.Dir(filepath.Dir(file)) == p.features
	}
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
	decided := h.decided(old)
	var found []store.Intervention
	for _, one := range slices.Backward(h.order) {
		if sets := decided[one]; sets != nil {
			found = append(found, h.decisions(one, sets)...)
		} else if first != nil && one.isBetweenRuns(*first) && !old.has(one) {
			found = append(found, h.manual(one))
		}
	}
	return found, nil
}

// isOfAPerson says if the run starts with a commit that seems to be a person's. The loop does not take one with
// a trailer for that, whatever the trailer says.
func (c *commit) isOfAPerson() bool { return c.inHead && !c.made && c.Trailer == "" }

// isBetweenRuns says if it is a manual commit. A decision is none, also if the database has it already.
func (c *commit) isBetweenRuns(first store.Run) bool {
	return c.isOfAPerson() && (len(c.sets) == 0 || c.unsure) && c.onLine && !c.before &&
		!c.Committed.Before(first.StartedAt.Truncate(time.Second))
}

// doubt is in the evidence of a commit that nobody can tell from one of a session.
const doubt = "a session whose end nobody saw can have made it"

func (h *history) manual(one *commit) store.Intervention {
	evidence := fmt.Sprintf("%.10s has no trailer of a session: %s", one.SHA, one.Subject)
	if one.unsure {
		evidence = fmt.Sprintf("%.10s has no trailer, but %s: %s", one.SHA, doubt, one.Subject)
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
