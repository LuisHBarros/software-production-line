package loop

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// setIn finds the values in the evidence of a decision, as evidenceOf writes them.
var setIn = regexp.MustCompile(`(?:^|, )(.+?):[0-9]+ (\S+) (APPROVED|REJECTED|DEFERRED|PROPOSED)`)

// tasksFile is the only one without a status. The commit that adds fix tasks approves them.
const tasksFile = "TASKS.md"

const andSets = " has no trailer of a session and sets "

func evidenceOf(one *commit, sets []artifacts.Decision) string {
	var values []string
	for _, set := range sets {
		values = append(values, fmt.Sprintf("%s:%d %s %s", set.File, set.Line, set.Of, set.Value))
	}
	return fmt.Sprintf("%.10s%s%s", one.SHA, andSets, strings.Join(values, ", "))
}

// value is a decision without its line, which moves.
type value struct{ file, of, value string }

func (h *history) value(set artifacts.Decision) value {
	return value{h.hide(set.File), set.Of, set.Value}
}

func valuesIn(evidence string) map[value]bool {
	found := map[value]bool{}
	_, sets, _ := strings.Cut(evidence, andSets)
	for _, match := range setIn.FindAllStringSubmatch(sets, -1) {
		found[value{match[1], match[2], match[3]}] = true
	}
	return found
}

// event is a decision in a commit.
type event struct {
	*commit
	value
}

// decided has the decisions before the run that the database does not have, by their commits.
func (h *history) decided(old old) map[*commit][]artifacts.Decision {
	stored, doubted := h.stored()
	// Those that a person can have made, the oldest first, and that are not in the database.
	var events []event
	sets := map[event]artifacts.Decision{}
	for _, one := range slices.Backward(h.order) {
		if one.made || one.unsure || one.Trailer != "" || old.copied[one] || doubted[one.SHA] {
			continue
		}
		for _, set := range one.sets {
			if this := (event{one, h.value(set)}); !stored[one.SHA][this.value] {
				events, sets[this] = append(events, this), set
			}
		}
	}
	again := h.follow(events)
	found := map[*commit][]artifacts.Decision{}
	for _, one := range events {
		if one.inHead && !again[one] {
			found[one.commit] = append(found[one.commit], sets[one])
		}
	}
	return found
}

// stored has what the database says about the commits: the decisions in them, and those that nobody can tell from
// one of a session.
func (h *history) stored() (decisions map[string]map[value]bool, doubted map[string]bool) {
	decisions, doubted = map[string]map[value]bool{}, map[string]bool{}
	for _, known := range h.known {
		switch {
		case known.SHA == nil:
		case known.Kind == store.Decision:
			values := valuesIn(known.Evidence)
			maps.Copy(values, decisions[*known.SHA])
			decisions[*known.SHA] = values
		case strings.Contains(known.Evidence, doubt):
			doubted[*known.SHA] = true
		}
	}
	return decisions, doubted
}

// followed is a decision in the database. If its commit leaves the history, for example with a rebase or a
// squash, another commit that comes in its place can set the same value, and that is the same decision.
type followed struct {
	value
	at       time.Time
	original *commit // nil if Git has removed it
	now      event   // the commit that has it now
	seen     bool    // a run had it
	gone     bool    // a later one had it no more, so the same value after that is another decision
}

// follow goes through the runs on this branch, up to the one that starts now, and finds the events that are only
// a decision of the database in another commit.
func (h *history) follow(events []event) map[event]bool {
	all := h.followed()
	taken := map[event]bool{}
	if len(all) == 0 {
		return taken
	}
	byValue := map[value][]event{}
	for _, one := range events {
		byValue[one.value] = append(byValue[one.value], one)
	}
	for _, run := range h.runs {
		if run.ID < h.run.ID && run.Branch == h.run.Branch && startsSessions(run) {
			h.followTo(run, all, byValue, taken)
		}
	}
	for _, one := range all {
		one.seen = true // on another branch, if not on this one
	}
	h.followTo(h.run, all, byValue, taken)
	return taken
}

// followTo finds the decisions that were seen before in what a run started with.
func (h *history) followTo(run store.Run, all []*followed, byValue map[value][]event, taken map[event]bool) {
	if h.missing[run.StartSHA] {
		// Nobody can see what it had. What was made before it, and is gone too, was most likely in it.
		for _, one := range all {
			one.seen = one.seen || one.original == nil && !one.at.After(run.StartedAt)
		}
		return
	}
	h.walk("", run.StartSHA, nil)
	for _, one := range all {
		if !one.isThere(h.walks) && one.seen {
			h.find(one, byValue, taken)
		}
	}
}

// find looks in the commits of the last walk for the one that has the decision now.
func (h *history) find(one *followed, byValue map[value][]event, taken map[event]bool) {
	if one.gone {
		return
	}
	delete(taken, one.now)
	next := slices.IndexFunc(byValue[one.value], func(other event) bool {
		return other.commit.seen == h.walks && !taken[other] && !h.takenBack(one, other)
	})
	if one.gone = next < 0; !one.gone {
		one.now, one.seen = byValue[one.value][next], true
		taken[one.now] = true
	}
}

// takenBack says if somebody took the decision back before the other commit set the value, so that is a second
// decision. The first one can be in the base branch, as part of a squashed commit.
func (h *history) takenBack(one *followed, other event) bool {
	older := h.order[slices.Index(h.order, other.commit)+1:]
	return slices.ContainsFunc(older, func(commit *commit) bool {
		return commit.seen == h.walks && commit.Authored.After(one.at) &&
			slices.ContainsFunc(commit.unsets, func(set artifacts.Decision) bool { return h.value(set) == one.value })
	})
}

// followed has the decisions of the database that are not in the base branch.
func (h *history) followed() []*followed {
	var all []*followed
	for _, known := range h.known {
		if known.Kind != store.Decision || known.SHA == nil || h.commits[*known.SHA] == nil && !h.missing[*known.SHA] {
			continue
		}
		original := h.commits[*known.SHA]
		for value := range valuesIn(known.Evidence) {
			all = append(all, &followed{value: value, at: known.At, original: original, now: event{original, value}})
		}
	}
	return all
}

// isThere says if the last walk came to the commit that has the decision, or to the first one that had it.
func (f *followed) isThere(walk int) bool {
	if f.original != nil && f.original.seen == walk {
		f.now, f.gone = event{f.original, f.value}, false
	}
	there := f.now.commit != nil && f.now.commit.seen == walk
	f.seen = f.seen || there
	return there
}

// decisions has one for each feature whose files the commit changes. What is in a file for all features goes
// with the first of them, and if there is none, with the feature that runs.
func (h *history) decisions(one *commit, sets []artifacts.Decision) []store.Intervention {
	byFeature := map[string][]artifacts.Decision{}
	var features []string
	var shared []artifacts.Decision
	for _, set := range sets {
		if !isOfAFeature(set.File) {
			shared = append(shared, set)
			continue
		}
		feature := filepath.Dir(set.File)
		if byFeature[feature] == nil {
			features = append(features, feature)
		}
		byFeature[feature] = append(byFeature[feature], set)
	}
	if features == nil {
		features = []string{h.run.Feature}
	}
	byFeature[features[0]] = append(byFeature[features[0]], shared...)
	var found []store.Intervention
	for _, feature := range features {
		decision := h.about(one, store.Decision, store.Explicit, evidenceOf(one, byFeature[feature]))
		decision.Feature = feature
		found = append(found, decision)
	}
	return found
}

// ofAFeature are the files with the decisions of one feature: the one with their directory.
var ofAFeature = []string{"REQUIREMENTS.md", "PLAN.md", tasksFile, "REVIEW.md"}

func isOfAFeature(file string) bool { return slices.Contains(ofAFeature, filepath.Base(file)) }

// onlyNew leaves out what the database has got in the meantime, from a run of another feature that read the
// same commits. A commit is a manual one only once, and a decision counts for one feature.
func onlyNew(known, found []store.Intervention) []store.Intervention {
	there := map[string]bool{}
	for _, one := range known {
		if one.SHA != nil {
			there[*one.SHA], there[one.Evidence] = true, true
		}
	}
	return slices.DeleteFunc(slices.Clone(found), func(one store.Intervention) bool {
		if one.Kind == store.ManualCommit {
			return there[one.Ref]
		}
		return there[one.Evidence]
	})
}
