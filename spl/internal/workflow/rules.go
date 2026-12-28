package workflow

import (
	"regexp"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// next asks the rules in the order of the stages. The first one with an answer decides.
func (f *facts) next() NextAction {
	for _, rule := range []func() (NextAction, bool){
		f.requirements, f.planning, f.openTask, f.review, f.fixes, f.verification, f.learning,
	} {
		if !f.ok() {
			return NextAction{}
		}
		if action, ok := rule(); ok {
			return action
		}
	}
	return NextAction{Stage: Nothing, Reason: f.name("REVIEW.md") + ": every finding is settled, and nothing is left"}
}

// is an answer of a rule.
func is(stage, task, reason string) (NextAction, bool) {
	return NextAction{Stage: stage, Task: task, Reason: reason}, true
}

// decide asks a person for a decision in a file.
func decide(where artifacts.Source, of, reason string) (NextAction, bool) {
	return NextAction{Stage: Decide, Reason: reason, File: where.File, Of: of}, true
}

// goOn leaves the answer to the next rule.
func goOn() (NextAction, bool) { return NextAction{}, false }

// component says that only a component was reviewed, which has no plan and no tasks. Its other
// findings become a new request.
func (f *facts) component() bool { return !f.planned() && f.Requirements == nil && f.Review != nil }

func (f *facts) planned() bool { return f.Plan != nil || len(f.Tasks) > 0 }

func (f *facts) noPlan() string { return f.name("PLAN.md") + ": there is no plan" }

// requirements has the rules for stage 0. Without a REQUIREMENTS.md they are only in the chat until there
// is a plan, so nothing tells if they are approved. With one it comes before the plan, also if that is
// there already: whoever opens the requirements again wants another plan.
func (f *facts) requirements() (NextAction, bool) {
	if f.Requirements == nil {
		if f.planned() || f.component() {
			return goOn()
		}
		return is(Requirements, "", f.noPlan())
	}
	status := f.Requirements.Status
	switch {
	case status.Text == approved:
		return goOn()
	case status.Text == rejected:
		return is(Requirements, "", isRejected(status))
	case len(f.Requirements.Criteria) == 0: // the file has only the request
		return is(Requirements, "", at(status.Source, "the Status is %s, and there are no acceptance criteria",
			orMissing(status.Text)))
	}
	if commit := f.sentBack(requirementsName); commit != "" {
		return is(Requirements, "", at(status.Source, "changes were requested in %.7s", commit))
	}
	return decide(status.Source, theStatus, notApproved(status))
}

// sentBack is the commit in which a person asked for changes to the first of these files, if there is no new version since
// then, and otherwise empty. All of them belong to one decision.
func (f *facts) sentBack(names ...string) string {
	var files []string
	for _, name := range names {
		if !f.isCommitted(f.name(name)) {
			return ""
		}
		file, _ := f.inProject(f.name(name))
		files = append(files, file)
	}
	last, there, err := f.repository.Last(files...)
	f.keep(err)
	if !there || !slices.Contains(artifacts.RequestedIn(last.Message), files[0]) {
		return ""
	}
	return last.SHA
}

// planning has the rules for stage 1 and the approval of the plan.
func (f *facts) planning() (NextAction, bool) {
	switch {
	case f.component():
		return goOn()
	case !f.planned():
		return is(Plan, "", f.noPlan())
	case f.Plan == nil:
		return is(Plan, "", f.name("PLAN.md")+": there are tasks, but no plan")
	case len(f.Tasks) == 0:
		return is(Plan, "", f.name("TASKS.md")+": there are no tasks")
	case f.Plan.Status.Text == rejected:
		return is(Plan, "", isRejected(f.Plan.Status))
	case f.Plan.Status.Text == approved:
		return goOn()
	}
	if commit := f.sentBack(planName, tasksName); commit != "" {
		return is(Plan, "", at(f.Plan.Status.Source, "changes were requested in %.7s", commit))
	}
	return decide(f.Plan.Status.Source, theStatus, notApproved(f.Plan.Status))
}

// openTask has the rule for stages 2 and 3. Until the last T task is done, the loop takes the open
// tasks as they stand in the file, also a fix.
func (f *facts) openTask() (NextAction, bool) {
	if !slices.ContainsFunc(f.Tasks, func(task artifacts.Task) bool { return !task.Done && !isFix(task) }) {
		return goOn()
	}
	return f.work(f.Tasks[slices.IndexFunc(f.Tasks, isOpen)])
}

func isOpen(task artifacts.Task) bool { return !task.Done }
func isDone(task artifacts.Task) bool { return task.Done }
func isFix(task artifacts.Task) bool  { return strings.HasPrefix(task.ID, "FIX-") }

// work is the stage that the loop runs for an open task.
func (f *facts) work(task artifacts.Task) (NextAction, bool) {
	if isFix(task) {
		return is(FixExecution, task.ID, at(task.Source, "%s is open", task.ID))
	}
	if attempt := f.attempt(task.ID); len(attempt) > 0 {
		return is(Build, task.ID, at(task.Source, "%s is open, and its tests are in %.7s", task.ID, attempt[0].SHA))
	}
	return is(Test, task.ID, at(task.Source, "%s is open", task.ID))
}

// review has the rules for stage 4 and the decisions after it.
func (f *facts) review() (NextAction, bool) {
	if f.Review == nil {
		return is(Review, "", f.name("REVIEW.md")+": every task is done, and there is no review")
	}
	for _, finding := range f.Review.Findings {
		if decision := finding.Decision; !slices.Contains([]string{approved, rejected, deferred}, decision.Text) {
			return decide(decision.Source, finding.ID, at(decision.Source, "the Decision of %s is %s", finding.ID, orMissing(decision.Text)))
		}
	}
	return goOn()
}

// toFix has the approved findings that need a correction. The others lead to a learning.
func (f *facts) toFix() []artifacts.Finding {
	var found []artifacts.Finding
	if f.component() {
		return nil
	}
	for _, finding := range f.Review.Findings {
		if finding.Decision.Text == approved && finding.LeadsTo.Text != "learning" {
			found = append(found, finding)
		}
	}
	return found
}

// fixes has the rules for stages 5 and 6, and the approval of the fix tasks between them.
func (f *facts) fixes() (NextAction, bool) {
	planned := map[string]bool{}
	for _, task := range f.Tasks {
		if isFix(task) {
			for _, reference := range references(task, "Finding", findingID) {
				planned[reference.id] = true
			}
		}
	}
	for _, finding := range f.toFix() {
		if !planned[finding.ID] {
			return is(FixPlanning, "", at(finding.Decision.Source, "%s is APPROVED and has no fix task", finding.ID))
		}
	}
	committed := f.tasksIn("HEAD")
	for _, task := range f.Tasks {
		if isFix(task) && !hasTask(committed, task.ID, func(artifacts.Task) bool { return true }) {
			next, ok := decide(task.Source, task.ID, at(task.Source, "%s is not committed. Committing it approves it", task.ID))
			next.Task = task.ID
			return next, ok
		}
	}
	if open := slices.IndexFunc(f.Tasks, isOpen); open >= 0 {
		return f.work(f.Tasks[open])
	}
	return goOn()
}

func hasTask(tasks []artifacts.Task, id string, condition func(artifacts.Task) bool) bool {
	return slices.ContainsFunc(tasks, func(task artifacts.Task) bool { return task.ID == id && condition(task) })
}

var (
	findingID = regexp.MustCompile(`^R-[0-9]+$`)
	taskID    = regexp.MustCompile(`^(T|FIX-)[0-9]+$`)
	between   = regexp.MustCompile(`[^A-Za-z0-9-]+`)
)

// reference is an ID in a field of a task.
type reference struct {
	artifacts.Source
	id string
}

// references has the IDs in a field, by the rules of ids in scripts/lib.sh.
func references(task artifacts.Task, name string, id *regexp.Regexp) []reference {
	var found []reference
	for _, field := range task.Fields {
		if field.Name != name {
			continue
		}
		for _, line := range field.Lines {
			for _, word := range between.Split(line.Text, -1) {
				if id.MatchString(word) {
					found = append(found, reference{line.Source, word})
				}
			}
		}
	}
	return found
}

// verification has the rules for stage 7 and the way back from it. Without a finding that needed a
// fix there is nothing to verify.
func (f *facts) verification() (NextAction, bool) {
	toFix := f.toFix()
	if len(toFix) == 0 {
		return goOn()
	}
	if f.Verification == nil {
		return is(Verification, "", f.name("VERIFICATION.md")+": the fixes are done, and nobody verified them")
	}
	for _, finding := range toFix {
		if !slices.ContainsFunc(f.Verification.Findings, func(v artifacts.Verified) bool { return v.ID == finding.ID }) {
			return is(Verification, "", at(finding.Decision.Source,
				"%s is APPROVED and has no section in VERIFICATION.md", finding.ID))
		}
	}
	if action, ok := f.outdated(); ok {
		return action, true
	}
	recommendation := f.Verification.Recommendation
	unresolved, needsFix := f.withStatus("UNRESOLVED", "PARTIALLY_RESOLVED")
	blocked, unclear := f.withStatus("BLOCKED")
	switch {
	case unclear && !needsFix:
		return is(Verification, "", at(blocked.Status.Source,
			"%s is BLOCKED. Provide what is missing first", blocked.ID))
	case recommendation.Text == "REQUEST_CHANGES":
		return is(FixPlanning, "", at(recommendation.Source, "the recommendation is REQUEST_CHANGES"))
	case needsFix:
		return is(FixPlanning, "", at(unresolved.Status.Source, "%s is %s", unresolved.ID, unresolved.Status.Text))
	case recommendation.Text == "APPROVE":
		return goOn()
	}
	return is(Verification, "", at(recommendation.Source,
		"the recommendation is neither APPROVE nor REQUEST_CHANGES"))
}

// outdated says that the verification did not see the last fix. That can also be one that was
// reverted and done again: then its box was ticked before, and a later commit ticks it once more.
func (f *facts) outdated() (NextAction, bool) {
	commit := f.Verification.VerifiedCommit
	if !f.exists(commit.Text) {
		return is(Verification, "", at(commit.Source, "the verified commit is not in this repository"))
	}
	again := f.tickedSince(commit.Text)
	verified, committed := f.tasksIn(commit.Text), f.tasksIn("HEAD")
	for _, task := range f.Tasks {
		if !isFix(task) {
			continue
		}
		if again[task.ID] || !hasTask(verified, task.ID, isDone) || !hasTask(committed, task.ID, isDone) {
			return is(Verification, "", at(task.Source, "%s was finished after the verified commit", task.ID))
		}
	}
	return goOn()
}

// tickedSince has the tasks whose box was ticked by a commit after this one.
func (f *facts) tickedSince(commit string) map[string]bool {
	since, err := f.repository.Since(commit, ":(literal)"+f.name("TASKS.md"))
	f.keep(err)
	found := map[string]bool{}
	for _, later := range since {
		// Where a shallow clone starts, every file looks new.
		hasParent, err := f.repository.Exists(later.SHA + "^")
		f.keep(err)
		if !hasParent {
			continue
		}
		// A merge has two parents. It brings a box that one of them has, and does not tick it.
		before := append(f.tasksIn(later.SHA+"^"), f.tasksIn(later.SHA+"^2")...)
		for _, task := range f.tasksIn(later.SHA) {
			if task.Done && !hasTask(before, task.ID, isDone) {
				found[task.ID] = true
			}
		}
	}
	return found
}

// withStatus is the first finding that the verification gave one of these.
func (f *facts) withStatus(statuses ...string) (finding artifacts.Verified, ok bool) {
	for _, verified := range f.Verification.Findings {
		if slices.Contains(statuses, verified.Status.Text) {
			return verified, true
		}
	}
	return artifacts.Verified{}, false
}

// learning has the rules for stages 8 and 9. All features share the learnings.
func (f *facts) learning() (NextAction, bool) {
	cited := map[string]bool{}
	for _, citation := range f.Cited {
		cited[citation.Finding] = true
	}
	name := f.feature[strings.LastIndex(f.feature, "/")+1:]
	for _, finding := range f.Review.Findings {
		if finding.Decision.Text == approved && !f.invalid(finding.ID) && !cited[name+"/"+finding.ID] {
			return is(Learn, "", at(finding.Decision.Source, "%s is APPROVED and not in %s", finding.ID, f.learnings))
		}
	}
	for _, learning := range f.Learnings {
		if !slices.Contains([]string{approved, rejected, deferred, enforced}, learning.Status.Text) {
			return decide(learning.Status.Source, learning.ID, at(learning.Status.Source,
				"the Status of %s is %s", learning.ID, orMissing(learning.Status.Text)))
		}
	}
	for _, learning := range f.Learnings {
		if learning.Status.Text == approved && !applied(learning) {
			return is(ApplyLearning, "", at(learning.Status.Source, "%s is APPROVED and not applied", learning.ID))
		}
	}
	return goOn()
}

// invalid says that the verification found that the problem never was one.
func (f *facts) invalid(finding string) bool {
	return f.Verification != nil && slices.ContainsFunc(f.Verification.Findings, func(v artifacts.Verified) bool {
		return v.ID == finding && v.Status.Text == "INVALID"
	})
}

// applied says that a learning names its commit. Stage 9 leaves an instruction that nothing checks
// APPROVED. What is no commit is read as in artifacts.sh.
func applied(learning artifacts.Learning) bool {
	commit := strings.ReplaceAll(learning.Enforcement.Text, "`", "")
	return commit != "" && !strings.EqualFold(commit, "none") && !strings.HasPrefix(commit, "<")
}
