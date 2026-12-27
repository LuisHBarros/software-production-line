package loop

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// earlier is what is known when a run starts.
type earlier struct {
	run   store.Run
	runs  []store.Run          // those before it, of every feature
	known []store.Intervention // those that the database has, of every feature
	left  map[string]string    // the state file of the loop, about a session that no loop has accepted
	hide  func(string) string  // takes the secrets out, as in the texts that the database has
}

// commit is a commit that is not in the base branch.
type commit struct {
	gitx.Past
	parents []*commit
	sets    []artifacts.Decision // what none of its parents had
	unsets  []artifacts.Decision // what its parent had and it has not

	inHead bool // the run starts with it
	onLine bool // it is one of the branch itself, and did not come with a merge
	before bool // it was there when the first run of the feature started
	made   bool // while a run was going on, so its session made it
	unsure bool // after a run whose end nobody saw, so its session can have made it
	seen   int  // the last walk that came here
}

// history has the commits that matter, by their SHA.
type history struct {
	earlier
	commits map[string]*commit
	order   []*commit       // each one before its parents
	missing map[string]bool // the ends of earlier runs that Git has removed
	walks   int
}

// read asks Git for the commits before the run, and for those that the earlier runs and interventions name,
// because somebody can have changed the history since.
func (p places) read(what earlier) (*history, error) {
	repository := gitx.Repository{Root: p.root}
	named := what.named()
	past, err := repository.Past(p.base, named)
	if err != nil {
		return nil, err
	}
	h := newHistory(what, past)
	others := slices.DeleteFunc(named, func(sha string) bool { return sha == "" || h.commits[sha] != nil })
	if h.missing, err = repository.Missing(others); err != nil { // the rest is in the base branch
		return nil, err
	}
	var names []string
	for _, one := range past {
		// Of the first commit, also in a clone without the older ones, nobody can say what it changed.
		if len(one.Parents) > 0 {
			names = append(names, one.SHA)
		}
	}
	where, counts := p.of(what.runs)
	versions, err := repository.Versions(names, where, counts)
	for name, changed := range versions {
		for _, version := range changed {
			one := h.commits[name]
			one.sets, one.unsets = append(one.sets, setBy(one, version)...), append(one.unsets, unsetBy(version)...)
		}
	}
	if err != nil {
		return nil, err
	}
	for _, one := range h.order {
		requests, err := requestsIn(repository, one, counts)
		if err != nil {
			return nil, err
		}
		one.sets = append(one.sets, requests...)
	}
	return h, nil
}

// requestsIn has the requests for changes in a commit. The status is PROPOSED after one, and often also before it, so
// only the message says it.
func requestsIn(repository gitx.Repository, one *commit, counts func(file string) bool) ([]artifacts.Decision, error) {
	if len(one.Parents) > 1 { // its message can be a copy of one that it brings
		return nil, nil
	}
	var found []artifacts.Decision
	for _, file := range artifacts.RequestedIn(one.Message) {
		if !counts(file) || filepath.Base(file) == "REVIEW.md" {
			continue
		}
		texts, err := repository.Texts([]string{one.SHA}, file)
		if err != nil {
			return nil, err
		}
		status, err := artifacts.DecisionIn(file, texts[one.SHA], "Status")
		if err == nil && status.Value == "PROPOSED" && !isIn(found, status) {
			found = append(found, status)
		}
	}
	return found, nil
}

// named has the commits that are known by their SHA.
func (e earlier) named() []string {
	names := []string{e.run.StartSHA, e.left["before"], e.left["ended"]}
	for _, run := range e.runs {
		names = append(names, run.StartSHA)
		if run.EndSHA != nil {
			names = append(names, *run.EndSHA)
		}
	}
	for _, one := range e.known {
		if one.SHA != nil {
			names = append(names, *one.SHA)
		}
	}
	return names
}

func newHistory(what earlier, past []gitx.Past) *history {
	h := &history{earlier: what, commits: map[string]*commit{}}
	for _, one := range past {
		added := &commit{Past: one}
		h.commits[one.SHA], h.order = added, append(h.order, added)
	}
	for _, one := range h.order {
		for _, parent := range one.Parents {
			if known := h.commits[parent]; known != nil {
				one.parents = append(one.parents, known)
			}
		}
	}
	return h
}

// decisionsIn has the decisions in the text of a file. In a TASKS.md that is every fix task, because it is approved once
// it is in Git.
func decisionsIn(file, text string) []artifacts.Decision {
	if filepath.Base(file) != tasksFile {
		return artifacts.Decisions(file, text)
	}
	var found []artifacts.Decision
	for _, task := range artifacts.TasksIn(file, text) {
		if strings.HasPrefix(task.ID, "FIX-") {
			found = append(found, artifacts.Decision{Source: task.Source, Of: task.ID, Value: "APPROVED"})
		}
	}
	return found
}

// setBy has the decisions in a file that it had in no parent of the commit. Of fix tasks, only the message says that a
// person approved them in spl, and the one of a merge can be a copy.
func setBy(one *commit, version gitx.Version) []artifacts.Decision {
	if filepath.Base(version.Path) == tasksFile &&
		(len(one.Parents) > 1 || !slices.Contains(artifacts.FixesApprovedIn(one.Message), version.Path)) {
		return nil
	}
	found := decisionsIn(version.Path, version.Text)
	for _, text := range version.Before {
		before := decisionsIn(version.Path, text)
		found = slices.DeleteFunc(found, func(one artifacts.Decision) bool { return isIn(before, one) })
	}
	return found
}

// unsetBy has the decisions that a commit took out of a file. A merge takes out nothing itself.
func unsetBy(version gitx.Version) []artifacts.Decision {
	if len(version.Before) != 1 {
		return nil
	}
	after := decisionsIn(version.Path, version.Text)
	return slices.DeleteFunc(decisionsIn(version.Path, version.Before[0]), func(one artifacts.Decision) bool { return isIn(after, one) })
}

// isIn compares without the line, which moves.
func isIn(decisions []artifacts.Decision, one artifacts.Decision) bool {
	return slices.ContainsFunc(decisions, func(other artifacts.Decision) bool {
		return other.File == one.File && other.Of == one.Of && other.Value == one.Value
	})
}

// sort finds out where each commit comes from, and returns the first run of the feature, or nil.
func (h *history) sort() (first *store.Run) {
	start := h.commits[h.run.StartSHA]
	h.walk("", h.run.StartSHA, func(one *commit) { one.inHead = true })
	for one := start; one != nil; one = h.firstParent(one) {
		one.onLine = true
	}
	for i, run := range h.runs {
		if run.ID >= h.run.ID || !startsSessions(run) {
			continue
		}
		if first == nil && run.Feature == h.run.Feature {
			first = &h.runs[i]
			h.marksBefore(run)
		}
		h.marksMade(run)
		if run.Outcome == nil || hasOutcome(run, store.RunUnknown) || run.EndSHA == nil {
			h.doubt(run, i)
		}
	}
	if ended := h.left["ended"]; ended != "" {
		h.walk(h.left["before"], ended, func(one *commit) { one.made = true })
	} else if before := h.left["before"]; before != "" {
		h.walk(before, h.run.StartSHA, func(one *commit) { one.unsure = true })
	}
	return first
}

// marksBefore marks what was there when a run started. If Git has removed that commit, the times say it: they
// stay after a rebase.
func (h *history) marksBefore(run store.Run) {
	h.walk("", run.StartSHA, func(one *commit) { one.before = true })
	if h.missing[run.StartSHA] {
		for _, one := range h.order {
			one.before = one.before || one.Authored.Before(run.StartedAt.Truncate(time.Second))
		}
	}
}

// marksMade marks what the sessions of a run made, in the same way. Older commits are not from them: a session, or
// somebody else, can have switched to a branch that has some.
func (h *history) marksMade(run store.Run) {
	if run.EndSHA == nil || *run.EndSHA == run.StartSHA {
		return
	}
	start := run.StartedAt.Truncate(time.Second) // Git has whole seconds
	if h.missing[run.StartSHA] || h.missing[*run.EndSHA] {
		for _, one := range h.order {
			one.made = one.made || run.EndedAt != nil && !one.Authored.Before(start) && !one.Authored.After(*run.EndedAt)
		}
		return
	}
	h.walk(run.StartSHA, *run.EndSHA, func(one *commit) {
		one.made = one.made || !one.Committed.Before(start)
	})
}

// walk goes from a commit to all that it has in its history, but not to those that another one has.
func (h *history) walk(without, from string, do func(*commit)) {
	if without == from {
		return
	}
	h.walks++
	for _, tip := range []string{without, from} {
		waiting := []*commit{h.commits[tip]}
		for len(waiting) > 0 {
			one := waiting[len(waiting)-1]
			waiting = waiting[:len(waiting)-1]
			if one == nil || one.seen == h.walks {
				continue
			}
			one.seen = h.walks
			waiting = append(waiting, one.parents...)
			if tip == from && do != nil {
				do(one)
			}
		}
	}
}

func (h *history) firstParent(one *commit) *commit {
	if len(one.Parents) == 0 {
		return nil
	}
	return h.commits[one.Parents[0]]
}

// doubt marks the commits after a run whose loop was killed, up to the next run that got the worktree. Its
// session can have gone on alone.
func (h *history) doubt(run store.Run, at int) {
	since, until := run.StartSHA, h.run.StartSHA
	if run.EndSHA != nil {
		since = *run.EndSHA
	}
	for _, next := range h.runs[at+1:] {
		if next.ID < h.run.ID && related(run, next) && startsSessions(next) && (next.ResultLine == nil || *next.ResultLine != refused) {
			until = next.StartSHA
			break
		}
	}
	h.walk(since, until, func(one *commit) {
		// On the branch itself only a run on this branch can have made it.
		if (related(run, h.run) || !one.onLine) && !one.Committed.Before(run.StartedAt.Truncate(time.Second)) {
			one.unsure = true
		}
	})
}

// maker is what stays the same in a commit that is written again.
type maker struct {
	author string
	at     int64
}

func (c *commit) maker() maker { return maker{c.Author, c.Authored.Unix()} }

// old has the commits that are not to be counted, or not again. What it says about the stored ones is for the
// manual commits. For decisions there is decided.
type old struct {
	stored  map[string]bool                // by their SHA: those that the database has
	copied  map[*commit]bool               // those that are only another one, written again
	removed map[int64][]store.Intervention // those that Git has removed, by the second when somebody made them
	hide    func(string) string
}

// old finds them. A commit that the run does not start with can be there as another one, for example after a
// rebase or with another message.
func (h *history) old(repository gitx.Repository) (old, error) {
	found := old{stored: map[string]bool{}, copied: map[*commit]bool{}, removed: map[int64][]store.Intervention{}, hide: h.hide}
	for _, one := range h.known {
		if one.SHA == nil {
			continue
		}
		found.stored[*one.SHA] = true
		if h.commits[*one.SHA] == nil {
			found.removed[one.At.Unix()] = append(found.removed[one.At.Unix()], one)
		}
	}
	alike, names := h.alike(found.stored)
	patches, err := repository.Patches(names)
	for one, others := range alike {
		found.copied[one] = slices.ContainsFunc(others, func(other *commit) bool {
			return one.Subject == other.Subject || patches[one.SHA] != "" && patches[one.SHA] == patches[other.SHA]
		})
	}
	return found, err
}

// alike has the commits before the run that can be old ones, with those that they can be, and the SHA of all of
// them. Two commits of the same second are often two different ones, so more has to be the same.
func (h *history) alike(stored map[string]bool) (found map[*commit][]*commit, names []string) {
	left := map[maker][]*commit{}
	for _, one := range h.order {
		if !one.inHead && (one.made || one.before || stored[one.SHA]) {
			left[one.maker()] = append(left[one.maker()], one)
		}
	}
	found = map[*commit][]*commit{}
	for _, one := range h.order {
		for _, other := range left[one.maker()] {
			if one.inHead && (other.made || len(one.sets) == 0) && !one.setsMoreThan(other) {
				found[one] = append(found[one], other)
				names = append(names, one.SHA, other.SHA)
			}
		}
	}
	return found, names
}

func (o old) has(one *commit) bool {
	return o.stored[one.SHA] || o.copied[one] ||
		slices.ContainsFunc(o.removed[one.Authored.Unix()], func(known store.Intervention) bool {
			return known.Kind == store.ManualCommit && strings.HasSuffix(known.Evidence, ": "+o.hide(one.Subject))
		})
}

// setsMoreThan says if somebody added a decision when the other commit was written again.
func (c *commit) setsMoreThan(other *commit) bool {
	return slices.ContainsFunc(c.sets, func(set artifacts.Decision) bool { return !isIn(other.sets, set) })
}
