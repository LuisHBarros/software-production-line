package loop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

const (
	tests = "Production-Line: tips/T01 test"
	fixes = "Production-Line: tips/FIX-001 "
	todo  = feature + "/TASKS.md"
)

// tick commits the box of a task.
func (s *story) tick(task string, trailers ...string) {
	s.t.Helper()
	s.replace(todo, "- [ ] "+task+" ", "- [x] "+task+" ")
	s.git(append([]string{"commit", "-qam", "tick " + task}, message(trailers)...)...)
}

func (s *story) store(do func(db *store.Store)) {
	s.t.Helper()
	db, err := store.Open(s.t.Context(), s.root)
	s.must(err)
	defer db.Close()
	do(db)
}

func (s *story) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

// session is one that spl recorded. The outcome is empty if spl was killed too.
func (s *story) session(task, stage string, outcome store.AttemptOutcome, work func()) {
	s.t.Helper()
	before := s.git("rev-parse", "HEAD")
	run := store.Run{Kind: store.Loop, Feature: feature, Branch: "feature/x", Worktree: s.root, StartSHA: before,
		Adapter: new("stub"), StartedAt: time.Now()}
	attempt := store.Attempt{Task: &task, Stage: stage, BeforeSHA: before, StartedAt: time.Now()}
	s.store(func(db *store.Store) {
		s.must(db.AddRun(s.t.Context(), &run))
		attempt.RunID = run.ID
		s.must(db.StartAttempt(s.t.Context(), &attempt))
		work()
		if outcome != "" {
			attempt.Outcome, attempt.EndedAt, attempt.AfterSHA = &outcome, new(time.Now()), new(s.git("rev-parse", "HEAD"))
			s.must(db.UpdateAttempt(s.t.Context(), attempt))
		}
	})
}

// imports has a line for each attempt that an import adds. The next import has to add nothing.
func (s *story) imports() (lines []string) {
	s.t.Helper()
	found, err := Import(s.t.Context(), s.root, feature)
	s.must(err)
	for _, one := range found.Attempts {
		outcome := "unknown"
		if one.Outcome != nil {
			outcome = string(*one.Outcome)
		}
		lines = append(lines, fmt.Sprintf("%s %s %d %s", *one.Task, one.Stage, one.Number, outcome))
	}
	again, err := Import(s.t.Context(), s.root, feature)
	s.must(err)
	if len(again.Attempts) > 0 || again.Commits != found.Commits {
		s.t.Errorf("the next import adds %+v, and finds %d commits after %d", again.Attempts, again.Commits, found.Commits)
	}
	return lines
}

// rebase puts the branch on a new commit of main.
func (s *story) rebase() {
	s.t.Helper()
	s.git("switch", "-q", "main")
	s.commit(fmt.Sprintf("main %d", time.Now().UnixNano()))
	s.git("switch", "-q", "feature/x")
	s.git("rebase", "-q", "main")
}

const (
	red      = "T01 2-test 1 red_valid"
	code     = "T01 3-build 1 accepted"
	bugfix   = "FIX-001 6-fix-execution 1 accepted"
	openTest = "T01 2-test 1 unknown"
	openCode = "T01 3-build 1 unknown"
)

func TestImportFindsTheSessionsInTheCommits(t *testing.T) {
	for name, tell := range map[string]func(s *story){
		"a commit of somebody else ends a session": func(s *story) {
			s.commit("one", tests)
			s.commit("two", tests)
			s.commit("three", trailer)
			s.commit("person")
			s.commit("four", trailer)
			s.commit("other", "Production-Line: other/T01 build")
			s.commit("five", trailer)
			s.tick("T01", trailer)
			s.commit("test", fixes+"test")
			s.tick("FIX-001", fixes+"fix")
			s.expect("the import", s.imports(), red, openCode, "T01 3-build 2 unknown", "T01 3-build 3 accepted", bugfix)
		},
		"trailers that are none of the feature": func(s *story) {
			s.commit("other", "Production-Line: other/T01 build")
			s.commit("longer", "Production-Line: more/tips/T01 build")
			s.commit("odd", "Production-Line: tips/T01 review")
			s.commit("empty", "Production-Line:")
			s.commit("not the last paragraph", trailer+"\n\nmore")
			s.expect("the import", s.imports())
		},
		"a red that nobody built on": func(s *story) {
			s.commit("one", tests)
			s.commit("person")
			s.commit("two", tests)
			s.expect("the import", s.imports(), openTest, "T01 2-test 2 unknown")
		},
		"a red before the one that is good": func(s *story) {
			s.commit("one", tests)
			s.commit("person")
			s.commit("two", tests)
			s.commit("three", trailer)
			s.expect("the import", s.imports(), openTest, "T01 2-test 2 red_valid", openCode)
		},
		"a box that a person ticked": func(s *story) {
			s.commit("one", trailer)
			s.tick("T01")
			s.expect("the import", s.imports(), openCode)
		},
		"a box that a person opened again": func(s *story) {
			s.tick("T01", trailer)
			s.replace(todo, "- [x] T01", "- [ ] T01")
			s.git("commit", "-qam", "open it")
			s.expect("the import", s.imports(), openCode)
		},
		"a box that a person opened after the next task": func(s *story) {
			s.tick("T01", trailer)
			s.commit("one", fixes+"test")
			s.replace(todo, "- [x] T01", "- [ ] T01")
			s.git("commit", "-qam", "open it")
			s.expect("the import", s.imports(), code, "FIX-001 6-fix-execution 1 unknown")
		},
		"a branch for a task": func(s *story) {
			s.git("switch", "-qc", "task")
			s.commit("one", tests)
			s.tick("T01", trailer)
			s.git("switch", "-q", "feature/x")
			s.git("merge", "-q", "--no-ff", "-m", "merge", "task")
			s.expect("the import", s.imports(), red, code)
		},
		"no branch": func(s *story) {
			s.tick("T01", trailer)
			s.git("switch", "-q", "--detach")
			s.expect("the import", s.imports(), code)
		},
		"a second worktree": func(s *story) {
			s.tick("T01", trailer)
			s.expect("the import", s.imports(), code)
			root := s.t.TempDir()
			s.git("worktree", "add", "-q", "-b", "other", root+"/other")
			s.root = root + "/other"
			s.commit("test", fixes+"test")
			s.expect("the import in the other one", s.imports(), "FIX-001 6-fix-execution 1 unknown")
		},
	} {
		s := newStory(t)
		t.Run(name, func(t *testing.T) { s.t = t; tell(s) })
	}
}

// What the database has can be in the branch as other commits.
func TestImportKnowsCommitsThatWereWrittenAgain(t *testing.T) {
	recorded := func(s *story) {
		s.session("T01", "2-test", store.RedValid, func() { s.commit("one", tests) })
		s.wait()
		s.session("T01", "3-build", store.Accepted, func() { s.commit("two", trailer); s.tick("T01", trailer) })
	}
	imported := func(s *story) {
		s.commit("one", tests)
		s.wait()
		s.commit("two", trailer)
		s.wait()
		s.tick("T01", trailer)
		s.expect("the first import", s.imports(), red, code)
	}
	// The messages of all commits stay, as after git rebase -i with squash. Its author date is that of the first one.
	squash := func(s *story) {
		at := s.git("log", "-1", "--format=%aI", "HEAD~2")
		s.git("reset", "-q", "--soft", "HEAD~3")
		s.git("commit", "-q", "--date", at, "-m", "one\n\n"+tests+"\n\ntwo\n\n"+trailer)
	}
	for name, change := range map[string]func(s *story){
		"a rebase": (*story).rebase,
		"a squash": squash,
		// One of its own words has the time of the first commit and only the trailer of the last one.
		"a squash into a commit of a person": func(s *story) {
			s.git("reset", "-q", "--soft", "main")
			s.git("commit", "-q", "--date", "2026-01-01T00:00:00Z", "-m", "mine\n\none\n\n"+tests+"\n\ntwo\n\n"+trailer)
		},
		"a squash with another message": func(s *story) {
			squash(s)
			s.git("commit", "-q", "--amend", "-m", "all of it", "-m", trailer)
		},
		"a squash as GitHub makes it": func(s *story) {
			squash(s)
			s.git("commit", "-q", "--amend", "--no-edit", "--reset-author")
		},
		"another message": func(s *story) {
			s.git("commit", "-q", "--amend", "-m", "other words", "-m", trailer)
		},
		"another branch with copies": func(s *story) {
			commits := strings.Fields(s.git("rev-list", "--reverse", "main..HEAD"))
			s.git("switch", "-qc", "copy", "main")
			s.commit("start")
			s.git(append([]string{"cherry-pick"}, commits...)...)
		},
		"a rebase that was merged with the old commits": func(s *story) {
			s.git("branch", "old")
			s.rebase()
			s.git("merge", "-q", "-m", "merge", "old")
		},
	} {
		for from, start := range map[string]func(s *story){"recorded": recorded, "imported": imported} {
			for _, prune := range []bool{false, true} {
				s := newStory(t)
				t.Run(fmt.Sprintf("%s of %s sessions, pruned %v", name, from, prune), func(t *testing.T) {
					t.Parallel() // most of the time it waits for the next second
					s.t = t
					start(s)
					s.wait()
					change(s)
					if prune {
						s.prune()
					}
					s.expect("the import", s.imports())
					s.wait()
					s.commit("test", fixes+"test")
					s.tick("FIX-001", fixes+"fix")
					s.expect("the import of what is new", s.imports(), bugfix)
				})
			}
		}
	}
}

func TestImportAddsWhatOnlyLooksKnown(t *testing.T) {
	for name, tell := range map[string]func(s *story){
		"a session after another one that was thrown away": func(s *story) {
			s.session("T01", "3-build", store.Failed, func() { s.commit("one", trailer) })
			s.git("reset", "-q", "--hard", "HEAD~1")
			s.wait()
			s.tick("T01", trailer)
			s.expect("the import", s.imports(), "T01 3-build 2 accepted")
		},
		"one below a recorded one": func(s *story) {
			s.commit("one", trailer)
			s.session("T01", "3-build", store.Accepted, func() { s.tick("T01", trailer) })
			s.expect("the import", s.imports(), "T01 3-build 2 unknown")
		},
		"one that was squashed below a recorded one": func(s *story) {
			s.commit("one", trailer)
			s.git("commit", "-q", "--amend", "-m", "one\n\n"+trailer+"\n\ntwo\n\n"+trailer)
			s.commit("person")
			s.wait()
			s.session("T01", "3-build", store.Accepted, func() { s.tick("T01", trailer) })
			s.rebase()
			s.expect("the import", s.imports(), "T01 3-build 2 unknown")
		},
		"one on top of an imported one that Git knows no more": func(s *story) {
			s.commit("one", trailer)
			s.wait()
			s.commit("two", trailer)
			s.expect("the first import", s.imports(), openCode)
			s.wait()
			s.rebase()
			s.prune()
			s.commit("three", trailer)
			s.expect("the import", s.imports(), "T01 3-build 2 unknown")
		},
		"the same task of another feature": func(s *story) {
			s.session("T01", "3-build", store.Accepted, func() { s.commit("one", "Production-Line: other/T01 build") })
			s.tick("T01", trailer)
			s.expect("the import", s.imports(), "T01 3-build 2 accepted")
		},
		// Its session can have gone on alone, so nobody can say that the commit is of another one.
		"none after a session whose end nobody saw": func(s *story) {
			s.session("T01", "3-build", "", func() { s.commit("one", trailer) })
			s.commit("two", trailer)
			s.expect("the import", s.imports())
			s.commit("person")
			s.tick("T01", trailer)
			s.expect("the import after a person", s.imports(), "T01 3-build 2 accepted")
		},
	} {
		s := newStory(t)
		t.Run(name, func(t *testing.T) { s.t = t; tell(s) })
	}
}

// A loop that ends while an import reads the commits: its session commits for the last time after the import has read
// the branch, and it holds its lock no more when the import asks for that.
func TestImportReadsTheEndOfALoopThatEndsMeanwhile(t *testing.T) {
	s := newStory(t)
	s.commit("one", fixes+"test")
	real, err := exec.LookPath("git")
	s.must(err)
	directory := t.TempDir()
	script := fmt.Sprintf(`#!/usr/bin/env bash
if [[ " $* " == *" status "* && ! -e %[1]s/ended ]]; then
  touch %[1]s/ended
  %[2]s commit -q --allow-empty -m fix -m "%[3]sfix"
fi
exec %[2]s "$@"
`, directory, real, fixes)
	s.must(os.WriteFile(filepath.Join(directory, "git"), []byte(script), 0o755))
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	s.expect("the import", s.imports(), "FIX-001 6-fix-execution 1 unknown")

	s.store(func(db *store.Store) {
		all, err := db.AllAttempts(t.Context())
		s.must(err)
		if head := s.git("rev-parse", "HEAD"); len(all) != 1 || *all[0].AfterSHA != head {
			t.Errorf("the attempts are %+v, and HEAD is %s", all, head)
		}
	})
}

func TestImportStoresNoOddTimeAndNoSecret(t *testing.T) {
	s := newStory(t)
	s.replace(todo, "Risk: Low", "Risk: High because of made-up-secret-value")
	s.git("commit", "-qam", "risk")
	t.Setenv("SOME_API_KEY", "made-up-secret-value")
	t.Setenv("GIT_AUTHOR_DATE", "@300000000000 +0000") // the year 11476
	t.Setenv("GIT_COMMITTER_DATE", "@1700000000 +0000")
	s.commit("made-up-secret-value", tests)
	t.Setenv("GIT_AUTHOR_DATE", "@0 +0000")
	s.commit("early", trailer)
	t.Setenv("GIT_AUTHOR_DATE", "@300000000000 +0000")
	t.Setenv("GIT_COMMITTER_DATE", "@300000000000 +0000")
	s.commit("never", fixes+"test")
	begin := time.Now()

	s.expect("the import", s.imports(), red, openCode, "FIX-001 6-fix-execution 1 unknown")

	s.store(func(db *store.Store) {
		all, err := db.AllAttempts(t.Context())
		s.must(err)
		if len(all) != 3 || all[0].StartedAt.Unix() != 1700000000 || all[1].StartedAt.Unix() != 0 || all[2].StartedAt.Before(begin) {
			t.Fatalf("the attempts are %+v", all)
		}
		if risk := *all[0].Risk; !strings.HasPrefix(risk, "High because of ") || strings.Contains(risk, "secret-value") {
			t.Errorf("the risk is %s", risk)
		}
	})
}
