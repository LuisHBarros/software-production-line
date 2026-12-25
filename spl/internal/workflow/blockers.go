package workflow

import (
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// blockers has what stops an action. The conditions of the loop come in the order in which it asks
// for them.
func (f *facts) blockers(next NextAction) []Blocker {
	if !f.ok() {
		return nil
	}
	if f.git.Locked {
		return []Blocker{{Locked, f.shown(f.loopFile("production-line.lock")) + ": a loop is running, or a session that outlived it"}}
	}
	var found []Blocker
	add := func(kind BlockerKind, reason string) { found = append(found, Blocker{kind, reason}) }

	loop := slices.Contains([]string{Test, Build, FixExecution}, next.Stage)
	if loop || next.Stage == ApplyLearning {
		f.branch(add)
	}
	if loop {
		f.files(next.Task, add)
		f.sources(add)
	}
	f.stopped(next, loop, add)
	if loop {
		f.ready(next.Task, add)
	}
	return found
}

type adder func(kind BlockerKind, reason string)

// branch is require_branch and require_feature_branch in scripts/loop/start.sh.
func (f *facts) branch(add adder) {
	name := f.git.Branch
	if name == "" {
		add(Detached, "HEAD is on no branch. Go back to one first")
		return
	}
	if name == f.base {
		add(Protected, at(f.setting("Base branch").Source, "%s is the base branch", name))
		return
	}
	protected := f.setting("Protected branches")
	for _, pattern := range project.Items(protected.Text) {
		if matches(pattern, name) {
			add(Protected, at(protected.Source, "%s is a protected branch", name))
			return
		}
	}
}

// files is require_committed and require_no_changes.
func (f *facts) files(task string, add adder) {
	names := []string{f.projectFile, f.name("PLAN.md"), f.name("TASKS.md")}
	if strings.HasPrefix(task, "FIX-") {
		names = append(names, f.name("REVIEW.md"))
	}
	var missing []string
	for _, name := range names {
		if !f.ok() {
			return
		}
		_, committed, err := f.repository.File("HEAD", name)
		f.keep(err)
		if !committed {
			add(Uncommitted, name+": not committed")
			missing = append(missing, name)
		}
	}
	changed := slices.DeleteFunc(slices.Clone(f.git.Changed), func(file string) bool {
		return slices.Contains(missing, file)
	})
	if len(changed) > 0 {
		add(Changed, "uncommitted changes: "+strings.Join(changed, ", "))
	}
}

var commitName = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// sources is require_current_sources.
func (f *facts) sources(add adder) {
	discovered, sources := f.required("Discovered at"), f.required("Sources")
	if !f.ok() {
		return
	}
	exists, err := f.repository.Exists(discovered.Text)
	f.keep(err)
	// Not a branch, which would always be up to date.
	if !exists || !commitName.MatchString(discovered.Text) {
		add(Sources, at(discovered.Source,
			"no commit of this repository. Refresh PROJECT.md with project-discovery"))
		return
	}
	changed, err := f.repository.Changed(discovered.Text, project.Items(sources.Text))
	f.keep(err)
	if len(changed) > 0 {
		add(Sources, at(sources.Source, "changed since PROJECT.md was written: %s. "+
			"Refresh it with project-discovery", strings.Join(changed, ", ")))
	}
}

// decision is the one of the finding that a fix is for. It is missing if the review has no such
// finding.
func (f *facts) decision(wanted reference) artifacts.Value {
	if f.Review != nil {
		for _, finding := range f.Review.Findings {
			if finding.ID == wanted.id {
				return finding.Decision
			}
		}
	}
	return artifacts.Value{Source: wanted.Source}
}

// ready is require_ready.
func (f *facts) ready(id string, add adder) {
	task := f.Tasks[slices.IndexFunc(f.Tasks, func(task artifacts.Task) bool { return task.ID == id })]
	for _, other := range references(task, "Depends on", taskID) {
		if !hasTask(f.Tasks, other.id, func(task artifacts.Task) bool { return task.Done }) {
			add(Dependency, at(other.Source, "%s depends on %s, which is open", id, other.id))
		}
	}
	if !isFix(task) {
		return
	}
	for _, wanted := range references(task, "Finding", findingID) {
		if decision := f.decision(wanted); decision.Text != approved {
			add(Finding, at(decision.Source, "%s is for %s, which is %s", id, wanted.id, orMissing(decision.Text)))
		}
	}
}
