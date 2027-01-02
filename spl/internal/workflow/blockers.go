package workflow

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
		return []Blocker{{Locked, f.running()}}
	}
	var found []Blocker
	add := func(kind BlockerKind, reason string) { found = append(found, Blocker{kind, reason}) }

	loop := slices.Contains([]string{Test, Build, FixExecution}, next.Stage)
	commits := loop || next.Stage == ApplyLearning
	if commits && f.git.Branch == "" {
		add(Detached, detached)
	}
	var missing []string
	if loop {
		missing = f.missing(next.Task, add)
	}
	if commits {
		f.protected(add)
	}
	if slices.Contains([]string{Requirements, Plan, Review, FixPlanning, Verification, Learn, ApplyLearning}, next.Stage) {
		missing = f.undecided(next.Stage, add)
	}
	if next.Stage == Decide {
		f.strays(next, add)
		f.waitsFor(next, add)
		return found
	}
	if commits {
		f.changes(missing, add)
	}
	if loop {
		f.sources(add)
	}
	f.stopped(next, loop, add)
	if loop {
		f.ready(next.Task, add)
	}
	return found
}

// blockedProject has what stops a decision about PROJECT.md. Nothing else can be known without an approved one.
func (f *facts) blockedProject(next NextAction) (found []Blocker) {
	locked, err := f.repository.Locked()
	f.keep(err)
	if locked {
		return []Blocker{{Locked, f.running()}}
	}
	f.waitsFor(next, func(kind BlockerKind, reason string) { found = append(found, Blocker{kind, reason}) })
	return found
}

const detached = "HEAD is on no branch. Go back to one first"

func (f *facts) running() string {
	return f.shown(f.loopFile("production-line.lock")) + ": a loop is running, or a session that outlived it"
}

type adder func(kind BlockerKind, reason string)

// protected is require_feature_branch in scripts/loop/start.sh.
func (f *facts) protected(add adder) {
	name := f.git.Branch
	if name == "" {
		return
	}
	if name == f.base {
		add(Protected, at(f.setting("Base branch").Source, "%s is the base branch", name))
		return
	}
	f.protectedToo(name, add)
}

// protectedToo is about the branches that nobody works on beside the base branch.
func (f *facts) protectedToo(name string, add adder) {
	protected := f.setting("Protected branches")
	for _, pattern := range project.Items(protected.Text) {
		if matches(pattern, name) {
			add(Protected, at(protected.Source, "%s is a protected branch", name))
			return
		}
	}
}

// missing has the artifacts and the scripts of the checks that are not in Git: require_committed.
func (f *facts) missing(task string, add adder) []string {
	names := []string{f.projectFile, f.name("PLAN.md"), f.name("TASKS.md")}
	if strings.HasPrefix(task, "FIX-") {
		names = append(names, f.name("REVIEW.md"))
	}
	scripts := f.scripts()
	var missing []string
	for i, name := range slices.Concat(names, scripts) {
		if !f.ok() {
			return nil
		}
		_, committed, err := f.repository.File("HEAD", name)
		f.keep(err)
		if !committed {
			reason := name + ": not committed"
			if i >= len(names) {
				reason += ". The loop runs it, so read it and commit it yourself"
			}
			add(Uncommitted, reason)
			missing = append(missing, name)
		}
	}
	return missing
}

// undecided has the files that a stage outside the loop goes by and that are not as in the last commit. A session that
// failed can have left them so, and only what is committed is decided.
func (f *facts) undecided(stage string, add adder) []string {
	names := []string{f.projectFile, f.name(requirementsName), f.name(planName)}
	switch stage {
	case Requirements: // it writes them
		names = names[:1]
	case Plan:
		names = names[:2]
	case Review:
		f.reviewed(add)
	case FixPlanning:
		names = append(names, f.name(reviewName))
	default:
		names = append(names, f.name(tasksName), f.name(reviewName))
	}
	if stage == ApplyLearning {
		names = append(names, f.learnings)
	}
	var found []string
	for _, name := range names {
		if !f.isCommitted(name) {
			add(Uncommitted, name+": not as in the last commit. Commit it, or take the change back")
			found = append(found, name)
		}
	}
	if stage == Learn && !f.sameDecisions(f.learnings) {
		add(Uncommitted, f.learnings+": it has decisions that are not in the last commit. Commit them, or take them back")
	}
	return found
}

// reviewed says that stage 4 would have to leave its file as it is.
func (f *facts) reviewed(add adder) {
	if f.Review == nil {
		return
	}
	for _, finding := range f.Review.Findings {
		if slices.Contains([]string{approved, rejected, deferred}, finding.Decision.Text) {
			add(Decided, at(finding.Decision.Source, "%s is %s, and a new review would write over that. Give this file another name first",
				finding.ID, finding.Decision.Text))
			return
		}
	}
}

// inProject is a file as Git names it. What is outside of the project is in no commit.
func (f *facts) inProject(name string) (string, bool) {
	if !f.ok() {
		return "", false
	}
	root, err := filepath.Abs(f.repository.Root)
	f.keep(err)
	name, err = place(root, name)
	return name, err == nil
}

func (f *facts) isCommitted(name string) bool {
	name, ok := f.inProject(name)
	if !ok {
		return false
	}
	same, err := f.repository.AsCommitted(name)
	f.keep(err)
	return same
}

// sameDecisions says if a file has the decisions of the last commit. The rest of it can be a proposal.
func (f *facts) sameDecisions(file string) bool {
	name, committed, text := f.both(file)
	return name != "" && slices.Equal(valuesIn(name, committed), valuesIn(name, text))
}

// strays names the decisions beside the next one that no commit has.
func (f *facts) strays(next NextAction, add adder) {
	name, committed, text := f.both(next.File)
	if name == "" {
		return
	}
	if reason := Strays(name, committed, text, next.Of); reason != "" {
		add(Uncommitted, reason)
	}
}

// both has the text of a file in the last commit, and the one of now. The name is empty for what is outside of the project.
func (f *facts) both(file string) (name, committed, now string) {
	name, ok := f.inProject(file)
	if !ok {
		return "", "", ""
	}
	committed, _, err := f.repository.File("HEAD", name)
	f.keep(err)
	text, err := os.ReadFile(filepath.Join(f.repository.Root, name))
	if !errors.Is(err, fs.ErrNotExist) {
		f.keep(err)
	}
	return name, committed, string(text)
}

// changes is require_no_changes, without the files that are only added.
func (f *facts) changes(missing []string, add adder) {
	changed := slices.DeleteFunc(slices.Clone(f.git.Changed), func(file string) bool {
		return slices.Contains(missing, file)
	})
	if len(changed) > 0 {
		add(Changed, "uncommitted changes: "+strings.Join(changed, ", "))
	}
}

var commitName = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// exists says if this is the SHA of a commit. A branch or HEAD is none, because it would always be
// up to date.
func (f *facts) exists(sha string) bool {
	if !f.ok() || !commitName.MatchString(sha) {
		return false
	}
	exists, err := f.repository.Exists(sha)
	f.keep(err)
	return exists
}

// sources is require_current_sources.
func (f *facts) sources(add adder) {
	if reason := f.changedSources(); reason != "" {
		add(Sources, reason+". Refresh PROJECT.md with spl init")
	}
}

// changedSources says what has changed since PROJECT.md was written, and is empty if its sources are as they were then.
func (f *facts) changedSources() string {
	discovered, sources := f.required("Discovered at"), f.required("Sources")
	if !f.ok() {
		return ""
	}
	if !f.exists(discovered.Text) {
		return at(discovered.Source, "no commit of this repository")
	}
	changed, err := f.repository.Changed(discovered.Text, project.Items(sources.Text))
	f.keep(err)
	if len(changed) == 0 {
		return ""
	}
	return at(sources.Source, "changed since PROJECT.md was written: %s", strings.Join(changed, ", "))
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
