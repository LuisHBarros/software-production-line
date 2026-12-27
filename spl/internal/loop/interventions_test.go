package loop

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const (
	feature = ".production-line/features/tips"
	plan    = feature + "/PLAN.md"
	review  = feature + "/REVIEW.md"
)

// story is a repository with runs that did not need a loop. Its commits do what the subject says.
type story struct {
	t     *testing.T
	root  string
	runs  []store.Run
	known []store.Intervention
	left  map[string]string
	of    string // the feature that runs
}

func newStory(t *testing.T) *story {
	t.Helper()
	return &story{t: t, root: testrepo.New(t, "go"), of: feature}
}

func (s *story) git(args ...string) string {
	s.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = s.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (s *story) replace(file, before, after string) {
	s.t.Helper()
	path := filepath.Join(s.root, file)
	text, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(text), before) {
		s.t.Fatalf("%s has no %q, %v", file, before, err)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(text), before, after)), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *story) write(file, text string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.root, file), []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// commit adds a file with the name of the subject.
func (s *story) commit(subject string, trailers ...string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.root, subject), []byte(subject+"\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}
	s.git("add", "-A")
	s.git(append([]string{"commit", "-qm", subject}, message(trailers)...)...)
}

func message(trailers []string) []string {
	if len(trailers) == 0 {
		return nil
	}
	return []string{"-m", strings.Join(trailers, "\n")}
}

// decide changes the status of the plan or the decision of the finding, with a commit.
func (s *story) decide(file, before, after string, trailers ...string) {
	s.t.Helper()
	key := "- Status: "
	if strings.HasSuffix(file, "/REVIEW.md") {
		key = "- Decision: "
	}
	s.replace(file, key+before, key+after)
	s.git(append([]string{"commit", "-qam", after}, message(trailers)...)...)
}

// other makes another feature like the first one, with a plan that waits, and returns its directory.
func (s *story) other(directory string) string {
	s.t.Helper()
	if err := os.CopyFS(filepath.Join(s.root, directory), os.DirFS(filepath.Join(s.root, feature))); err != nil {
		s.t.Fatal(err)
	}
	s.replace(directory+"/PLAN.md", "Status: APPROVED", "Status: PROPOSED")
	s.replace(directory+"/REVIEW.md", "Decision: APPROVED", "Decision: PENDING")
	s.git("add", "-A")
	s.git("commit", "-qm", "plan "+filepath.Base(directory))
	return directory
}

// prune makes Git forget what no branch has.
func (s *story) prune() {
	s.t.Helper()
	s.git("reflog", "expire", "--expire=now", "--expire-unreachable=now", "--all")
	s.git("gc", "-q", "--prune=now")
}

// revert takes the last commit back.
func (s *story) revert(subject string) {
	s.t.Helper()
	s.git("revert", "--no-edit", "HEAD")
	s.git("commit", "-q", "--amend", "-m", subject)
}

// run is a run of the feature that ends after its session. Before that it finds what is new in the commits.
func (s *story) run(outcome store.RunOutcome, session func()) (found []string) {
	s.t.Helper()
	run := store.Run{ID: int64(len(s.runs) + 1), Kind: store.Loop, Feature: s.of, Branch: s.git("branch", "--show-current"),
		Worktree: s.root, StartSHA: s.git("rev-parse", "HEAD"), StartedAt: time.Now()}
	s.runs = append(s.runs, run)
	found = s.find(run)
	if again := s.find(run); again != nil {
		s.t.Errorf("reading it again finds %q", again)
	}
	if session != nil {
		session()
	}
	if outcome != "" { // otherwise spl was killed too
		last := &s.runs[len(s.runs)-1]
		last.Outcome, last.EndedAt, last.EndSHA = &outcome, new(time.Now()), new(s.git("rev-parse", "HEAD"))
	}
	return found
}

// wait makes the next commit in another second than the last one.
func (s *story) wait() { time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second))) }

func (s *story) find(run store.Run) (names []string) {
	s.t.Helper()
	p := placesOf(s.root, s.of)
	if p == nil {
		s.t.Fatal("the project does not say where its decisions are")
	}
	found, err := p.inCommits(earlier{run: run, runs: s.runs, known: s.known, left: s.left, hide: redact.New(nil).Text})
	if err != nil {
		s.t.Fatal(err)
	}
	for _, one := range found {
		if one.SHA == nil || one.Ref != *one.SHA || !strings.HasPrefix(one.Evidence, one.Ref[:10]+" ") ||
			(one.Kind == store.Decision) != (one.Source == store.Explicit) {
			s.t.Errorf("the intervention %+v", one)
		}
		name := string(one.Kind) + " " + s.git("log", "-1", "--format=%s", one.Ref)
		if strings.Contains(one.Evidence, "nobody saw") {
			name += "?"
		}
		if one.Feature != feature {
			name += " of " + filepath.Base(one.Feature)
		}
		names = append(names, name)
	}
	s.known = append(s.known, found...)
	return names
}

func (s *story) expect(what string, got []string, want ...string) {
	s.t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		s.t.Errorf("%s finds %q, want %q", what, got, want)
	}
}

// asked is the file with the requirements in the directory of a feature.
const asked = "/REQUIREMENTS.md"

const trailer = "Production-Line: tips/T01 build"

func TestInterventionsInTheCommits(t *testing.T) {
	const manual, decision = "manual_commit ", "decision "
	for name, tell := range map[string]func(s *story){
		"commits between two runs, and those of a session": func(s *story) {
			s.commit("before")
			s.expect("the first run", s.run(store.RunFailed, func() { s.commit("own", trailer); s.commit("forgot") }))
			s.commit("one")
			s.commit("late", trailer)
			s.commit("two")
			s.expect("the second run", s.run(store.RunDone, nil), manual+"one", manual+"two")
		},
		"nothing at all": func(s *story) {
			s.git("reset", "-q", "--hard", "main")
			s.expect("the first run", s.run(store.RunFailed, nil))
			s.expect("the second run", s.run(store.RunFailed, nil))
		},
		"trailers that are none of the loop": func(s *story) {
			s.run(store.RunFailed, nil)
			s.commit("other", "Production-Line: other/T01 build")
			s.commit("odd", "Production-Line: what is this")
			s.commit("small", "production-line: tips/T01 build")
			s.commit("signed", "Signed-off-by: a <a@example.com>")
			s.commit("empty", "Production-Line:")
			s.commit("not the last paragraph", trailer+"\n\nmore")
			s.expect("the second run", s.run(store.RunDone, nil), manual+"signed", manual+"empty", manual+"not the last paragraph")
		},
		"decisions, also before the first run": func(s *story) {
			s.decide(plan, "APPROVED", "PROPOSED")
			s.decide(plan, "PROPOSED", "APPROVED")
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"APPROVED")
			s.replace(plan, "APPROVED", "PROPOSED")
			s.replace(review, "Decision: APPROVED", "Decision: DEFERRED")
			s.git("commit", "-qam", "both")
			s.commit("one")
			s.decide(plan, "PROPOSED", "REJECTED")
			s.expect("the second run", s.run(store.RunDone, nil), decision+"both", manual+"one", decision+"REJECTED")
		},
		"decisions about requirements, also of another feature": func(s *story) {
			other := s.other(".production-line/features/other")
			for _, directory := range []string{feature, other} {
				s.write(directory+asked, "# Requirements\n\n- Status: PROPOSED\n\n## Request\n\n> - Status: APPROVED\n")
			}
			s.commit("ask")
			s.expect("the first run", s.run(store.RunFailed, nil))
			s.decide(feature+asked, "PROPOSED", "REJECTED")
			s.decide(other+asked, "PROPOSED", "REJECTED")
			s.expect("the second run", s.run(store.RunDone, nil), decision+"REJECTED", decision+"REJECTED of other")
		},
		"requests for changes, also without a change of the status": func(s *story) {
			requests := func(subject, file string, trailers ...string) {
				s.commit(subject, append(trailers, "Changes-Requested: "+file)...)
			}
			s.decide(plan, "APPROVED", "PROPOSED")
			requests("first", plan)
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"first")
			requests("second", plan)
			requests("of a session", plan, trailer)
			requests("of no plan", "bill.go")
			requests("of no file", feature+"/none/PLAN.md")
			s.commit("only words", "Changes-Requested")
			s.decide(plan, "PROPOSED", "APPROVED")
			requests("of what is approved", plan)
			s.expect("the second run", s.run(store.RunDone, nil), decision+"second", manual+"of no plan", manual+"of no file",
				manual+"only words", decision+"APPROVED", manual+"of what is approved")
			s.git("rebase", "-q", "--force-rebase", "main")
			s.expect("the run after a rebase", s.run(store.RunDone, nil))
		},
		"fix tasks that a person approves in spl": func(s *story) {
			tasks := feature + "/TASKS.md"
			approved := "Fixes-Approved: " + tasks
			adds := func(subject, id string, trailers ...string) {
				s.t.Helper()
				s.replace(tasks, "# Tasks — tips\n", "# Tasks — tips\n\n- [ ] "+id+" — More\n")
				s.commit(subject, trailers...)
			}
			adds("first", "FIX-002", approved)
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"first")
			if len(s.known) == 0 || !strings.HasSuffix(s.known[0].Evidence, " sets "+tasks+":3 FIX-002 APPROVED") {
				s.t.Errorf("the database has %+v", s.known)
			}
			adds("second", "FIX-003", approved)
			adds("by hand", "FIX-004")
			adds("of a session", "FIX-005", trailer, approved)
			adds("no fix", "T02", approved)
			adds("another file", "FIX-007", "Fixes-Approved: docs/other/TASKS.md")
			s.commit("nothing new", approved)
			s.expect("the second run", s.run(store.RunDone, nil), decision+"second", manual+"by hand", manual+"no fix", manual+"another file",
				manual+"nothing new")
			s.git("rebase", "-q", "--force-rebase", "main")
			s.expect("the run after a rebase", s.run(store.RunDone, nil))
			s.git("switch", "-qc", "other")
			adds("asked", "FIX-006", approved)
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "--no-ff", "-m", "merged", "-m", approved, "other")
			s.expect("the run after a merge", s.run(store.RunDone, nil), decision+"asked", manual+"merged")
		},
		"the same fix task again, after its approval came into the base branch and was taken back": func(s *story) {
			tasks, title := feature+"/TASKS.md", "# Tasks — tips\n"
			approve := func(subject string) {
				s.t.Helper()
				s.wait()
				s.replace(tasks, title, title+"\n- [ ] FIX-002 — More\n")
				s.commit(subject, "Fixes-Approved: "+tasks)
			}
			approve("first")
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"first")
			s.git("switch", "-q", "main")
			s.git("merge", "-q", "--squash", "feature/x")
			s.git("commit", "-qm", "all (#1)")
			s.git("switch", "-qc", "next")
			s.wait()
			s.replace(tasks, title+"\n- [ ] FIX-002 — More\n", title)
			s.commit("not this one")
			approve("again")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"not this one", decision+"again")
		},
		"fix tasks of another feature": func(s *story) {
			other := s.other(".production-line/features/other")
			s.run(store.RunFailed, nil)
			s.replace(other+"/TASKS.md", "FIX-001", "FIX-007")
			s.commit("theirs", "Fixes-Approved: "+other+"/TASKS.md")
			s.expect("the second run", s.run(store.RunDone, nil), decision+"theirs of other")
		},
		"the message of a merge can be a copy of the request that it brings": func(s *story) {
			s.decide(plan, "APPROVED", "PROPOSED")
			s.run(store.RunFailed, nil)
			s.git("switch", "-qc", "other")
			s.commit("asked", "Changes-Requested: "+plan)
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "--no-ff", "-m", "merged", "-m", "Changes-Requested: "+plan, "other")
			s.expect("the second run", s.run(store.RunDone, nil), decision+"asked", manual+"merged")
		},
		"decisions of a session are none": func(s *story) {
			s.decide(plan, "APPROVED", "PROPOSED", trailer)
			s.decide(plan, "PROPOSED", "APPROVED", trailer)
			s.run(store.RunFailed, func() { s.decide(review, "APPROVED", "DEFERRED"); s.decide(review, "DEFERRED", "REJECTED", trailer) })
			s.expect("the second run", s.run(store.RunDone, nil))
		},
		"decisions that only moved are none": func(s *story) {
			s.run(store.RunFailed, nil)
			s.git("mv", ".production-line/PROJECT.md", "docs.md")
			s.git("commit", "-qm", "away")
			s.git("mv", "docs.md", ".production-line/PROJECT.md")
			s.git("commit", "-qm", "back")
			s.replace(plan, "# Tips\n", "# Tips\n\nMore words.\n")
			s.git("commit", "-qam", "words")
			s.expect("the second run", s.run(store.RunDone, nil), manual+"away", manual+"back", manual+"words")
		},
		"a revert, and a revert of it": func(s *story) {
			s.run(store.RunFailed, nil)
			s.commit("one")
			s.revert("back")
			s.revert("again")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one", manual+"back", manual+"again")
		},
		"a commit that is made again after it was taken away": func(s *story) {
			s.run(store.RunFailed, nil)
			s.commit("one")
			one := s.git("rev-parse", "HEAD")
			s.revert("back")
			s.git("cherry-pick", one)
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one", manual+"back", manual+"one")
		},
		"a rebase": func(s *story) {
			s.commit("before")
			s.decide(review, "APPROVED", "DEFERRED")
			s.wait()
			s.expect("the first run", s.run(store.RunFailed, func() { s.commit("own", trailer); s.commit("forgot") }), decision+"DEFERRED")
			s.wait()
			s.commit("one")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one")
			s.git("switch", "-q", "main")
			s.commit("new on main")
			s.git("switch", "-q", "feature/x")
			s.git("rebase", "-q", "main")
			s.expect("the run after a rebase", s.run(store.RunFailed, nil))
			s.prune()
			s.commit("two")
			s.expect("the run after that", s.run(store.RunFailed, nil), manual+"two")
		},
		"amended commits": func(s *story) {
			s.run(store.RunFailed, nil)
			s.commit("one")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one")
			s.git("commit", "-q", "--amend", "-m", "one, in other words")
			s.expect("the run after new words", s.run(store.RunFailed, nil))
			s.replace(review, "Decision: APPROVED", "Decision: REJECTED")
			s.git("commit", "-qa", "--amend", "-m", "one, and a decision")
			s.expect("the run after a decision in it", s.run(store.RunFailed, nil), decision+"one, and a decision")
			s.git("commit", "-q", "--amend", "-m", "again")
			s.expect("the run after new words for the decision", s.run(store.RunFailed, nil))
		},
		"a branch that was reset": func(s *story) {
			start := s.git("rev-parse", "HEAD")
			s.run(store.RunFailed, func() { s.commit("own", trailer); s.commit("forgot") })
			s.commit("one")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one")
			s.git("reset", "-q", "--hard", start)
			s.expect("the run after the reset", s.run(store.RunFailed, nil))
			s.commit("two")
			s.expect("the run after that", s.run(store.RunFailed, nil), manual+"two")
		},
		"a clone without the older commits": func(s *story) {
			s.commit("one")
			if err := os.WriteFile(filepath.Join(s.root, ".git", "shallow"), []byte(s.git("rev-parse", "HEAD")+"\n"), 0o644); err != nil {
				s.t.Fatal(err)
			}
			s.decide(plan, "APPROVED", "REJECTED")
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"REJECTED")
		},
		"a merged pull request counts as one commit, and its decisions count": func(s *story) {
			s.run(store.RunDone, nil)
			s.git("switch", "-qc", "task")
			s.commit("side")
			s.decide(review, "APPROVED", "DEFERRED")
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "--no-ff", "-m", "Merge pull request #1", "task")
			s.git("switch", "-q", "main")
			s.commit("on main")
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "-m", "Merge main", "main")
			s.expect("the second run", s.run(store.RunDone, nil), decision+"DEFERRED", manual+"Merge pull request #1", manual+"Merge main")
		},
		"a run on a branch that was merged": func(s *story) {
			s.git("switch", "-qc", "task")
			s.run(store.RunDone, func() { s.commit("own", trailer); s.decide(review, "APPROVED", "DEFERRED") })
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "--no-ff", "-m", "Merge task", "task")
			s.git("branch", "-qD", "task")
			s.expect("the second run", s.run(store.RunDone, nil), manual+"Merge task")
		},
		"after a killed loop its session can still commit": func(s *story) {
			s.run(store.RunUnknown, func() { s.commit("own", trailer) })
			s.commit("one")
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one?", manual+"DEFERRED?")
			s.decide(review, "DEFERRED", "REJECTED")
			s.commit("two")
			s.expect("the third run", s.run(store.RunFailed, nil), decision+"REJECTED", manual+"two")
		},
		"after spl was killed too": func(s *story) {
			s.run("", nil)
			s.runs = append(s.runs, store.Run{ID: 2, Kind: store.Loop, Feature: feature, Worktree: s.root, StartSHA: s.git("rev-parse", "HEAD"),
				EndSHA: new(s.git("rev-parse", "HEAD")), Outcome: new(store.RunFailed), StartedAt: time.Now(), EndedAt: new(time.Now()), ResultLine: new(refused)})
			s.commit("one")
			s.expect("the third run", s.run(store.RunFailed, nil), manual+"one?")
		},
		"a session of a loop without spl": func(s *story) {
			s.run(store.RunFailed, nil)
			before := s.git("rev-parse", "HEAD")
			s.decide(review, "APPROVED", "DEFERRED")
			s.left = map[string]string{"before": before, "ended": s.git("rev-parse", "HEAD")}
			s.commit("one")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one")
		},
		"a loop without spl that was killed": func(s *story) {
			s.run(store.RunFailed, nil)
			s.commit("one")
			s.left = map[string]string{"before": s.git("rev-parse", "HEAD")}
			s.commit("two")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one", manual+"two?")
		},
		"a run of another feature on the branch": func(s *story) {
			s.run(store.RunFailed, nil)
			s.run(store.RunFailed, func() { s.commit("forgot") })
			s.runs[1].Feature = "docs/other"
			s.commit("one")
			s.expect("the third run", s.run(store.RunFailed, nil), manual+"one")
		},
		"a loop that refused its arguments and an import are no runs": func(s *story) {
			s.run(store.RunUsage, nil)
			s.commit("one")
			s.runs = append(s.runs, store.Run{ID: 2, Kind: store.Import, Feature: feature, StartSHA: s.git("rev-parse", "main"),
				EndSHA: new(s.git("rev-parse", "HEAD")), Outcome: new(store.RunDone), StartedAt: time.Now()})
			s.expect("the third run", s.run(store.RunFailed, nil))
		},
		"decisions about another feature, whichever runs next": func(s *story) {
			other := s.other(".production-line/features/other")
			s.run(store.RunFailed, nil)
			s.decide(other+"/PLAN.md", "PROPOSED", "APPROVED")
			s.replace(plan, "Status: APPROVED", "Status: REJECTED")
			s.replace(other+"/REVIEW.md", "Decision: PENDING", "Decision: DEFERRED")
			s.replace(".production-line/PROJECT.md", "Status: APPROVED", "Status: REJECTED")
			s.git("commit", "-qam", "both")
			s.expect("the second run", s.run(store.RunFailed, nil), decision+"APPROVED of other", decision+"both of other", decision+"both")
			s.of = other
			s.expect("the run of the other feature", s.run(store.RunFailed, nil))
			s.decide(plan, "REJECTED", "APPROVED")
			s.expect("its next run", s.run(store.RunFailed, nil), decision+"APPROVED")
			s.of = feature
			s.expect("the last run", s.run(store.RunFailed, nil))
		},
		"a feature that is not with the others": func(s *story) {
			other := s.other("elsewhere")
			s.run(store.RunFailed, nil)
			s.decide(other+"/PLAN.md", "PROPOSED", "APPROVED")
			s.of = other
			s.expect("its first run", s.run(store.RunFailed, nil), decision+"APPROVED of elsewhere")
			s.of = feature
			s.decide(other+"/PLAN.md", "APPROVED", "REJECTED")
			s.expect("the last run", s.run(store.RunFailed, nil), decision+"REJECTED of elsewhere")
		},
		"decisions that are squashed with other commits": func(s *story) {
			s.run(store.RunFailed, nil)
			s.commit("one")
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"one", decision+"DEFERRED")
			s.commit("two")
			s.git("reset", "-q", "--soft", "HEAD~3")
			s.git("commit", "-qm", "all")
			s.expect("the run after the squash", s.run(store.RunFailed, nil))
			s.decide(review, "DEFERRED", "PENDING")
			s.decide(review, "PENDING", "DEFERRED")
			s.expect("the run after a second decision", s.run(store.RunFailed, nil), manual+"PENDING", decision+"DEFERRED")
			s.git("reset", "-q", "--soft", "HEAD~3")
			s.prune()
			s.replace(review, "Decision: DEFERRED", "Decision: REJECTED")
			s.git("commit", "-qam", "all, and another value")
			s.expect("the run after another value", s.run(store.RunFailed, nil), decision+"all, and another value")
		},
		"decisions on a branch that is squashed into this one": func(s *story) {
			s.git("switch", "-qc", "task")
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"DEFERRED")
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "--squash", "task")
			s.wait()
			s.git("commit", "-qm", "task (#1)")
			s.expect("the second run", s.run(store.RunFailed, nil))
			s.git("switch", "-q", "main")
			s.git("merge", "-q", "--squash", "task")
			s.git("commit", "-qm", "task (#2)")
			s.git("switch", "-qc", "next")
			s.wait()
			s.decide(review, "DEFERRED", "PENDING")
			s.decide(review, "PENDING", "DEFERRED")
			s.expect("the run after the same decision on the next branch", s.run(store.RunFailed, nil), manual+"PENDING", decision+"DEFERRED")
		},
		"the same decision again, after a rebase or a run without it": func(s *story) {
			start := s.git("rev-parse", "HEAD")
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"DEFERRED")
			s.git("switch", "-q", "main")
			s.commit("new on main")
			s.git("switch", "-q", "feature/x")
			s.git("rebase", "-q", "main")
			s.decide(review, "DEFERRED", "PENDING")
			s.decide(review, "PENDING", "DEFERRED")
			s.expect("the second run", s.run(store.RunFailed, nil), manual+"PENDING", decision+"DEFERRED")
			s.git("reset", "-q", "--hard", start)
			s.expect("the run after a reset", s.run(store.RunFailed, nil))
			s.wait() // in the same second it is the same commit
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the run after that", s.run(store.RunFailed, nil), decision+"DEFERRED")
		},
		"two squashes with a run in between": func(s *story) {
			s.run(store.RunFailed, nil)
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the second run", s.run(store.RunFailed, nil), decision+"DEFERRED")
			for _, subject := range []string{"one", "two"} {
				s.commit(subject)
				s.git("reset", "-q", "--soft", "HEAD~2")
				s.wait()
				s.git("commit", "-qm", "with "+subject)
				s.expect("the run after the squash with "+subject, s.run(store.RunFailed, nil))
			}
		},
		"the same decision again, when Git has removed the runs with the first one": func(s *story) {
			start := s.git("rev-parse", "HEAD")
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the first run", s.run(store.RunFailed, nil), decision+"DEFERRED")
			s.git("reset", "-q", "--hard", start)
			s.prune()
			s.wait()
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the run after a reset and the same decision", s.run(store.RunFailed, nil))
			s.git("reset", "-q", "--hard", start)
			s.expect("the run without it", s.run(store.RunFailed, nil))
			s.wait()
			s.decide(review, "APPROVED", "DEFERRED")
			s.expect("the last run", s.run(store.RunFailed, nil), decision+"DEFERRED")
		},
		"a branch that was switched during a run": func(s *story) {
			s.run(store.RunFailed, nil)
			s.git("switch", "-qc", "other")
			s.commit("one")
			s.decide(review, "APPROVED", "DEFERRED")
			s.git("switch", "-q", "feature/x")
			s.wait()
			s.run(store.RunFailed, func() { s.git("switch", "-q", "other"); s.commit("forgot") })
			s.expect("the next run", s.run(store.RunFailed, nil), manual+"one", decision+"DEFERRED")
		},
		"times that the database does not take": func(s *story) {
			s.run(store.RunFailed, nil)
			s.t.Setenv("GIT_AUTHOR_DATE", "@99999999999999 +0000")
			s.commit("one")
			s.run(store.RunFailed, nil)
			if len(s.known) != 1 || !s.known[0].At.Equal(s.runs[1].StartedAt) {
				s.t.Errorf("it finds %+v", s.known)
			}
		},
	} {
		t.Run(name, func(t *testing.T) { tell(newStory(t)) })
	}
}

func TestTheEvidenceOfADecisionNamesTheFileTheLineAndTheValue(t *testing.T) {
	s := newStory(t)
	s.replace(plan, "Status: APPROVED", "Status: REJECTED")
	s.replace(review, "Decision: APPROVED", "Decision: DEFERRED")
	s.git("commit", "-qam", "both")
	s.run(store.RunFailed, nil)
	if len(s.known) != 1 {
		t.Fatalf("it finds %+v", s.known)
	}
	sha := s.git("rev-parse", "HEAD")
	if want := sha[:10] + " has no trailer of a session and sets " + plan + ":3 Status REJECTED, " + review + ":29 R-001 DEFERRED"; s.known[0].Evidence != want {
		t.Errorf("the evidence is %q, want %q", s.known[0].Evidence, want)
	}
}

// Two features read the same commits at the same time, and one of them is the first to write.
func TestWhatAnotherFeatureStoredInTheMeantimeIsNotNew(t *testing.T) {
	about := func(feature string, kind store.InterventionKind, sha string) store.Intervention {
		return store.Intervention{Feature: feature, Kind: kind, SHA: &sha, Ref: sha, Evidence: sha + " " + string(kind)}
	}
	restart := store.Intervention{Feature: "b", Kind: store.Restart, Ref: "1", Evidence: "why"}
	known := []store.Intervention{about("a", store.ManualCommit, "1"), about("a", store.Decision, "2"), restart}
	got := onlyNew(known, []store.Intervention{restart, about("b", store.ManualCommit, "1"), about("b", store.Decision, "2"),
		about("b", store.ManualCommit, "3"), about("b", store.Decision, "4")})
	if want := []store.Intervention{restart, about("b", store.ManualCommit, "3"), about("b", store.Decision, "4")}; !reflect.DeepEqual(got, want) {
		t.Errorf("new are %+v, want %+v", got, want)
	}
}

func TestARestartComesAfterAFailure(t *testing.T) {
	at := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	run := func(id int64, minutes int, outcome store.RunOutcome, change func(*store.Run)) store.Run {
		one := store.Run{ID: id, Kind: store.Loop, Feature: feature, Branch: "feature/x", Worktree: "/a", StartedAt: at}
		if outcome != "" {
			one.Outcome, one.EndedAt = &outcome, new(at.Add(time.Duration(minutes)*time.Minute))
		}
		if change != nil {
			change(&one)
		}
		return one
	}
	const failed = store.RunFailed
	for name, test := range map[string]struct {
		runs []store.Run
		want int64
	}{
		"the first run":                {nil, 0},
		"after a failure":              {[]store.Run{run(1, 1, store.RunDone, nil), run(2, 2, failed, nil)}, 2},
		"after a success":              {[]store.Run{run(1, 1, failed, nil), run(2, 2, store.RunDone, nil)}, 0},
		"after a cancel":               {[]store.Run{run(1, 1, failed, nil), run(2, 2, store.RunCancelled, nil)}, 0},
		"after a killed loop":          {[]store.Run{run(1, 1, store.RunUnknown, nil)}, 0},
		"after a typo":                 {[]store.Run{run(1, 1, failed, nil), run(2, 2, store.RunUsage, nil)}, 1},
		"after one that was refused":   {[]store.Run{run(1, 5, store.RunDone, nil), run(2, 2, failed, nil)}, 0},
		"after a restart was killed":   {[]store.Run{run(1, 1, failed, nil), run(2, 2, "", nil)}, 1}, // the same one
		"while the failed one ran":     {[]store.Run{run(1, 90, failed, nil)}, 0},
		"after an import":              {[]store.Run{run(1, 1, failed, nil), run(2, 2, store.RunDone, func(one *store.Run) { one.Kind = store.Import })}, 1},
		"after another feature failed": {[]store.Run{run(1, 1, failed, func(one *store.Run) { one.Feature = "docs/other" })}, 0},
		"after a stage without a loop": {[]store.Run{run(1, 1, failed, nil), run(2, 2, failed, func(one *store.Run) { one.Kind = store.Stage })}, 1},
		"on another branch":            {[]store.Run{run(1, 1, failed, func(one *store.Run) { one.Branch = "" })}, 1},
		"in another worktree":          {[]store.Run{run(1, 1, failed, func(one *store.Run) { one.Worktree = "/b" })}, 1},
		"somewhere else":               {[]store.Run{run(1, 1, failed, func(one *store.Run) { one.Worktree, one.Branch = "/b", "other" })}, 0},
	} {
		now := run(9, 0, "", func(one *store.Run) { one.StartedAt = at.Add(time.Hour) })
		got := int64(0)
		if one := restartOf(now, append(test.runs, now)); one != nil {
			got = one.ID
		}
		if got != test.want {
			t.Errorf("%s: it restarts run %d, want %d", name, got, test.want)
		}
	}
}

func TestAProjectWithoutSettingsHasNoPlaces(t *testing.T) {
	s := newStory(t)
	if got, want := placesOf(s.root, feature).files, []string{".production-line/LEARNINGS.md", ".production-line/PROJECT.md",
		plan, feature + asked, review, feature + "/TASKS.md", "docs/PROJECT.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the files are %q, want %q", got, want)
	}
	s.replace(".production-line/PROJECT.md", "- Base branch: main\n", "")
	if got := placesOf(s.root, feature); got != nil {
		t.Errorf("without a base branch it has %+v", got)
	}
	if err := os.Remove(filepath.Join(s.root, ".production-line", "PROJECT.md")); err != nil {
		t.Fatal(err)
	}
	if got := placesOf(s.root, feature); got != nil {
		t.Errorf("without a PROJECT.md it has %+v", got)
	}
}
