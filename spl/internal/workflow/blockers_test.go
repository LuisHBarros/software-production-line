package workflow_test

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// framework is the root of this repository.
const framework = "../../.."

// The cases of a table run at the same time, because the loop takes seconds. testrepo changes the
// environment, so the repositories are made one after the other in the test itself.

func (r repo) script(name string) string {
	r.Helper()
	path, err := filepath.Abs(filepath.Join(framework, "scripts", name))
	if err != nil {
		r.Fatal(err)
	}
	return path
}

// loop is what a piece of Bash prints that can call the functions of the loop.
func (r repo) loop(script string) string {
	r.Helper()
	script = `set -euo pipefail; shopt -s inherit_errexit; . "$0"; feature=$1` + "\n" + script
	cmd := exec.Command("bash", "-c", script, r.script("loop/start.sh"), feature)
	cmd.Dir = r.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("the loop: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// quick gives the project a check and a report that need no Go. A file in tests/ is a test, which
// passes if it is empty or if src/ has a file with its name.
func (r repo) quick() {
	r.Helper()
	const run = "for t in tests/*; do\n  [[ ! -s $t || -f src/${t##*/} ]] && result=passed || result=failed\n"
	r.write(".production-line/check.sh", "#!/usr/bin/env bash\n"+run+"  [[ $result == passed ]] || exit 1\ndone\n")
	r.write(".production-line/test-report.sh", "#!/usr/bin/env bash\n{\n"+run+
		"  printf '%s\\t%s\\n' \"$result\" \"$t\"\ndone\necho complete; } >\"$PL_TEST_REPORT\"\n")
	r.write("tests/start", "")
	r.edit(projectFile, "- Test paths: *_test.go", "- Test paths: tests/")
	r.write("gate.txt", "") // the other gates are Sources too
	r.edit(projectFile, "- Gate paths: go.mod", "- Gate paths: gate.txt")
	r.describe()
}

// describe commits, and says in PROJECT.md that it describes this commit.
func (r repo) describe() {
	r.Helper()
	sha := r.save("")
	line := r.at(projectFile, "- Discovered at")
	text := strings.Split(r.read(projectFile), "\n")
	for i := range text {
		if strings.HasPrefix(text[i], "- Discovered at") {
			text[i] = "- Discovered at: " + sha
		}
	}
	r.write(projectFile, strings.Join(text, "\n"))
	if line == "" || r.save("") == sha {
		r.Fatal("nothing was described")
	}
}

// The lines with the status of a file.
const (
	isApproved = "- Status: APPROVED"
	isProposed = "- Status: PROPOSED"
	isRejected = "- Status: REJECTED"
)

// empty makes a commit that changes nothing.
func (r repo) empty(message string) {
	r.Helper()
	r.git("commit", "-q", "--allow-empty", "-m", message)
}

// ralph runs the real loop. The agent is this piece of Bash, which can kill the loop and commit.
// It returns the last line that the loop prints.
func (r repo) ralph(agent string) string {
	r.Helper()
	directory := r.TempDir()
	adapter, pid := filepath.Join(directory, "agent"), filepath.Join(directory, "pid")
	agent = "#!/usr/bin/env bash\nset -euo pipefail\ncat >/dev/null\nmkdir -p src\n" +
		`commit() { git add -A; git commit -q --allow-empty -m "$1" -m "Production-Line: tips/$PL_TASK $1"; }
tick() { sed -i "s/^- \[ \] $PL_TASK /- [x] $PL_TASK /" ` + tasks + `; }
kill_loop() { kill -9 "$(<` + pid + `)"; exit 1; }
` + agent
	if err := os.WriteFile(adapter, []byte(agent), 0o755); err != nil {
		r.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", `echo $$ >"$0"; exec "$@"`, pid,
		r.script("ralph.sh"), "--agent", adapter, feature, "1")
	cmd.Dir = r.root
	out, _ := cmd.CombinedOutput() // it waits for the agent too
	if ctx.Err() != nil {
		r.Fatalf("the loop hangs:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1]
}

// starts runs the loop until its first session, and returns the task and the stage of this one. If
// the loop refuses to start, they are empty.
func (r repo) starts() (session, lastLine string) {
	r.Helper()
	file := filepath.Join(r.TempDir(), "session")
	lastLine = r.ralph(`echo "$PL_TASK $PL_STAGE" >` + file + `; exit 3`)
	text, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		r.Fatal(err)
	}
	return strings.TrimSpace(string(text)), lastLine
}

// expectBlockers compares the blockers with these, each one a kind and a reason.
func (r repo) expectBlockers(got []workflow.Blocker, want ...workflow.Blocker) {
	r.Helper()
	for i := range max(len(got), len(want)) {
		switch {
		case i >= len(got):
			r.Errorf("there is no blocker %+v", want[i])
		case i >= len(want):
			r.Errorf("there is another blocker %+v", got[i])
		case got[i] != want[i]:
			r.Errorf("blocker %d is\n%+v, want\n%+v", i+1, got[i], want[i])
		}
	}
}

// setProtected changes the setting Protected branches.
func (r repo) setProtected(patterns string) {
	r.Helper()
	r.edit(projectFile, "- Base branch: main\n", "- Base branch: main\n- Protected branches: "+patterns+"\n")
}

// Each case is a loop that would start or not. If there is a blocker, the real loop refuses.
func TestNextHasTheBlockersOfTheLoop(t *testing.T) {
	type blocker = workflow.Blocker
	for name, prepare := range map[string]func(r repo) []blocker{
		"nothing": func(r repo) []blocker { return nil },
		"a new file": func(r repo) []blocker {
			r.write("new.txt", "")
			return nil
		},
		"a detached HEAD": func(r repo) []blocker {
			r.git("switch", "-q", "--detach")
			return []blocker{{workflow.Detached, "HEAD is on no branch. Go back to one first"}}
		},
		"artifacts that are not committed": func(r repo) []blocker {
			r.git("rm", "-q", "--cached", plan, tasks)
			r.git("commit", "-qm", "without them")
			return []blocker{
				{workflow.Uncommitted, plan + ": not committed"}, {workflow.Uncommitted, tasks + ": not committed"}}
		},
		"PROJECT.md is only added": func(r repo) []blocker {
			r.git("rm", "-q", "--cached", projectFile)
			r.git("commit", "-qm", "without it")
			r.git("add", projectFile)
			return []blocker{{workflow.Uncommitted, projectFile + ": not committed"}}
		},
		"a script of the checks that is not committed": func(r repo) []blocker {
			r.write("new.sh", "#!/bin/sh\n")
			r.set("- Check: ", "bash new.sh")
			r.describe()
			r.git("rm", "-q", "--cached", "new.sh")
			r.git("commit", "-qm", "without it")
			return []blocker{{workflow.Uncommitted, "new.sh: not committed. The loop runs it, so read it and commit it yourself"}}
		},
		"the base branch": func(r repo) []blocker {
			r.git("branch", "-f", "main", "HEAD")
			r.git("switch", "-q", "main")
			return []blocker{{workflow.Protected, r.at(projectFile, "- Base branch") + "main is the base branch"}}
		},
		"a protected branch": func(r repo) []blocker {
			r.setProtected("release/*, `feature/*`")
			r.describe()
			return []blocker{{workflow.Protected, r.at(projectFile, "- Protected branches") +
				"feature/x is a protected branch"}}
		},
		"every branch but one is protected": func(r repo) []blocker {
			r.setProtected("!(hotfix/*)")
			r.describe()
			return []blocker{{workflow.Protected, r.at(projectFile, "- Protected branches") +
				"feature/x is a protected branch"}}
		},
		"a protected branch without the plan": func(r repo) []blocker {
			r.setProtected("feature/*")
			r.describe()
			r.git("rm", "-q", "--cached", plan)
			r.git("commit", "-qm", "without it")
			return []blocker{{workflow.Uncommitted, plan + ": not committed"},
				{workflow.Protected, r.at(projectFile, "- Protected branches") + "feature/x is a protected branch"}}
		},
		"another branch is protected": func(r repo) []blocker {
			r.setProtected("feature, x")
			r.describe()
			return nil
		},
		"changed files": func(r repo) []blocker {
			r.edit("go.mod", "module", " module")
			r.git("rm", "-q", "README.md")
			return []blocker{{workflow.Changed, "uncommitted changes: README.md, go.mod"}}
		},
		"a changed source": func(r repo) []blocker {
			r.write("README.md", "")
			r.write("bill.go", "package bill\n")
			r.save("")
			return []blocker{{workflow.Sources, r.at(projectFile, "- Sources") +
				"changed since PROJECT.md was written: README.md. Refresh PROJECT.md with spl init"}}
		},
		"an unknown commit": func(r repo) []blocker {
			r.edit(projectFile, "- Discovered at: ", "- Discovered at: 0123456")
			r.save("")
			return []blocker{{workflow.Sources, r.at(projectFile, "- Discovered at") +
				"no commit of this repository. Refresh PROJECT.md with spl init"}}
		},
		"a branch as the commit": func(r repo) []blocker {
			r.edit(projectFile, "- Discovered at: "+r.git("rev-parse", "HEAD^"), "- Discovered at: feature/x")
			r.save("")
			return []blocker{{workflow.Sources, r.at(projectFile, "- Discovered at") +
				"no commit of this repository. Refresh PROJECT.md with spl init"}}
		},
		"an open dependency": func(r repo) []blocker {
			r.edit(tasks, "Depends on: none", "Depends on: T02, T03 and FIX-001")
			r.write(tasks, r.read(tasks)+"\n- [ ] T02 — Two\n- [x] T03 — Three\n")
			r.save("")
			return []blocker{
				{workflow.Dependency, r.at(tasks, "  Depends on") + "T01 depends on T02, which is open"},
				{workflow.Dependency, r.at(tasks, "  Depends on") + "T01 depends on FIX-001, which is open"}}
		},
		"a dependency that is done": func(r repo) []blocker {
			r.edit(tasks, "Depends on: none", "Depends on: T02")
			r.write(tasks, r.read(tasks)+"\n- [x] T02 — Two\n")
			r.save("")
			return nil
		},
		"a fix": func(r repo) []blocker {
			r.tasksDone()
			return nil
		},
		"a fix of a rejected finding": func(r repo) []blocker {
			r.tasksDone()
			r.decide("REJECTED")
			r.save("")
			return []blocker{{workflow.Finding, r.at(review, "- Decision") +
				"FIX-001 is for R-001, which is REJECTED"}}
		},
		"a fix whose review is not committed": func(r repo) []blocker {
			r.tasksDone()
			r.git("rm", "-q", "--cached", review)
			r.git("commit", "-qm", "without it")
			return []blocker{{workflow.Uncommitted, review + ": not committed"}}
		},
		"more than one": func(r repo) []blocker {
			r.setProtected("feature/*")
			r.write("README.md", "")
			r.save("")
			r.edit("go.mod", "module", " module")
			return []blocker{
				{workflow.Protected, r.at(projectFile, "- Protected branches") + "feature/x is a protected branch"},
				{workflow.Changed, "uncommitted changes: go.mod"},
				{workflow.Sources, r.at(projectFile, "- Sources") +
					"changed since PROJECT.md was written: README.md. Refresh PROJECT.md with spl init"}}
		},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			want := prepare(r)

			got := r.next()

			r.expectBlockers(got.Blockers, want...)
			session, lastLine := r.starts()
			if (session == "") != (len(want) > 0) {
				t.Errorf("the loop starts %q, with the last line %s", session, lastLine)
			}
			if session != "" && session != got.Task+" "+got.Stage {
				t.Errorf("the loop starts %q, but next is %s %s", session, got.Task, got.Stage)
			}
		})
	}
}

// What stops the loop does not stop a person or a stage that commits nothing.
func TestNextHasOnlyTheBlockersOfItsStage(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(r repo)
		stage   string
		kinds   []workflow.BlockerKind
	}{
		"a review": {func(r repo) {
			r.withoutFixes()
			r.tasksDone()
			r.git("rm", "-q", review)
			r.setProtected("feature/*")
			r.save("")
			r.edit("bill.go", "package bill", "package bill ")
			r.write("README.md", "")
		}, workflow.Review, nil},
		"a review with another PROJECT.md": {func(r repo) {
			r.withoutFixes()
			r.tasksDone()
			r.git("rm", "-q", review)
			r.save("")
			r.setProtected("feature/*")
		}, workflow.Review, []workflow.BlockerKind{workflow.Uncommitted}},
		"a decision": {func(r repo) {
			r.tasksDone()
			r.decide("PENDING")
			r.setProtected("feature/*")
		}, workflow.Decide, nil},
		"stage 9 commits": {func(r repo) {
			r.verified()
			r.learn("APPROVED", "none")
			r.setProtected("feature/*")
			r.save("")
			r.write("README.md", "")
		}, workflow.ApplyLearning, []workflow.BlockerKind{workflow.Protected, workflow.Changed}},
		"stage 9 without a branch": {func(r repo) {
			r.verified()
			r.learn("APPROVED", "none")
			r.git("switch", "-q", "--detach")
		}, workflow.ApplyLearning, []workflow.BlockerKind{workflow.Detached}},
		"nothing left": {func(r repo) {
			r.everythingDone()
			r.setProtected("feature/*")
		}, workflow.Nothing, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			test.prepare(r)
			got := r.next()
			if got.Stage != test.stage {
				t.Errorf("next is %q, want %q", got.Stage, test.stage)
			}
			if len(got.Blockers) != len(test.kinds) {
				t.Fatalf("the blockers are %+v, want %q", got.Blockers, test.kinds)
			}
			for i, kind := range test.kinds {
				if got.Blockers[i].Kind != kind {
					t.Errorf("a blocker is %+v, want %s", got.Blockers[i], kind)
				}
			}
		})
	}
}

// Whatever comes next, it would get in the way of the session.
func TestNextWaitsForALoopThatRuns(t *testing.T) {
	for name, prepare := range map[string]func(r *repo){
		"an open task": func(r *repo) {},
		"a decision":   func(r *repo) { r.tasksDone(); r.decide("PENDING") },
		"the project":  func(r *repo) { r.edit(projectFile, isApproved, isProposed) },
		"another worktree": func(r *repo) {
			other := filepath.Join(r.TempDir(), "worktree")
			r.git("worktree", "add", "-q", "-b", "other", other)
			r.root = other
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			prepare(&r)
			directory := strings.TrimPrefix(r.git("rev-parse", "--absolute-git-dir"), r.root+"/")
			cmd := exec.Command("bash", "-c", `. "$0"; lock_worktree; echo locked; read -r _ || true`, r.script("loop/start.sh"))
			cmd.Dir = r.root
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { stdin.Close(); cmd.Wait() }()
			if line, _ := bufio.NewReader(stdout).ReadString('\n'); line != "locked\n" {
				t.Fatalf("the loop has no lock: %q", line)
			}

			r.expectBlockers(r.next().Blockers, workflow.Blocker{Kind: workflow.Locked,
				Reason: directory + "/production-line.lock: a loop is running, or a session that outlived it"})
		})
	}
}

// The pieces of Bash that play a session.
const (
	goodTest = `echo test >tests/T01; commit test; `
	// A test that passes makes the red not valid.
	badTest      = `echo test >"tests/$PL_TASK"; : >tests/passes; commit test; `
	untaggedTest = `echo test >tests/T01; git add -A; git commit -qm test; `
	rejectedFix  = badTest + `echo >src/FIX-001; tick; commit fix`
	stage2       = `[[ $PL_STAGE == 3-build ]] || { ` + goodTest + `exit; }; `
)

// Each case is what a real loop left. The loop starts again if there is no blocker. With one it can
// start too: only running the checks again shows if what it did not accept is right now.
func TestNextKnowsWhatTheLoopWaitsFor(t *testing.T) {
	const (
		stopped = `: the loop stopped at T01 %s and did not accept it. Look at what the session did, with git status and git diff BEFORE. Then ` +
			`start the loop again, or commit on top if it is right`
		untagged = `: the loop does not accept the tests of T01, because a commit of its session does not have ` +
			`the trailer "T01 test". A commit on top does not change that: revert the commits of the task`
		rejected = `: the loop rejected the tests of %s. A commit on top does not change that: ` +
			`revert the commits of the task`
	)
	evidence := func(task string) string { return ".git/production-line-red/tips-" + task }
	for name, test := range map[string]struct {
		prepare func(r repo)
		reason  string // of the blocker, with STATE for the state file, or empty without one
		refuses bool   // the loop does not start again
	}{
		"a session that did nothing": {prepare: func(r repo) { r.ralph(`exit 3`) }},
		"a loop that was killed":     {prepare: func(r repo) { r.ralph(goodTest + `kill_loop`) }},
		"a session that left a file": {
			func(r repo) { r.ralph(`echo >new.txt; exit 3`) },
			"STATE" + strings.Replace(stopped, "%s", "2-test", 1), true},
		"a session that changed a gate": {
			func(r repo) { r.ralph(stage2 + `echo >>gate.txt; commit build`) },
			"STATE" + strings.Replace(stopped, "%s", "3-build", 1), true},
		"a person committed on top": {prepare: func(r repo) {
			r.ralph(stage2 + `echo >>gate.txt; commit build`)
			r.describe()
		}},
		"another feature went on": {
			func(r repo) {
				r.ralph(stage2 + `echo >>gate.txt; commit build`)
				r.empty("x\n\nProduction-Line: other/T01 test")
			},
			"STATE" + strings.Replace(stopped, "%s", "3-build", 1), true},
		"a person took the commits away": {prepare: func(r repo) {
			before := r.git("rev-parse", "HEAD")
			r.ralph(stage2 + `echo >>gate.txt; commit build`)
			r.git("reset", "-q", "--hard", before)
		}},
		"a session without the box": {
			func(r repo) { r.ralph(stage2 + `echo >src/T01; commit build`) },
			"STATE" + strings.Replace(stopped, "%s", "3-build", 1), false},
		"a session that left the branch": {
			func(r repo) { r.ralph(`git switch -qc other`) },
			"STATE: the session of T01 2-test began on the branch feature/x. Go back to it, or commit on top to go on here", true},
		"a session that left the branch, and a commit on top": {prepare: func(r repo) { r.ralph(`git switch -qc other`); r.save("") }},
		"a rejected test": {
			func(r repo) { r.ralph(badTest) },
			evidence("T01") + strings.Replace(rejected, "%s", "T01", 1), true},
		"a rejected test with a commit on top": {
			func(r repo) { r.ralph(badTest); r.save("") },
			evidence("T01") + strings.Replace(rejected, "%s", "T01", 1), true},
		"a rejected test, and the loop ran again": {
			func(r repo) { r.ralph(badTest); r.save(""); r.starts() },
			evidence("T01") + strings.Replace(rejected, "%s", "T01", 1), true},
		"a rejected test that was reverted": {prepare: func(r repo) {
			r.ralph(badTest)
			r.git("revert", "--no-edit", "HEAD")
		}},
		// For an open task the loop looks only at the commits of the branch itself.
		"a rejected test, and a merge brings the revert": {
			func(r repo) {
				r.ralph(badTest)
				r.git("switch", "-qc", "side")
				r.git("revert", "--no-edit", "HEAD")
				r.git("switch", "-q", branch)
				r.git("merge", "-q", "--no-ff", "-m", "merge", "side")
			},
			evidence("T01") + strings.Replace(rejected, "%s", "T01", 1), true},
		"a rejected fix, and only its test was reverted": {
			func(r repo) {
				r.tasksDone()
				r.ralph(rejectedFix)
				r.git("revert", "--no-edit", "HEAD^")
			},
			evidence("FIX-001") + strings.Replace(rejected, "%s", "FIX-001", 1), true},
		"a rejected test that was removed": {prepare: func(r repo) {
			r.ralph(badTest)
			r.git("reset", "-q", "--hard", "HEAD^")
		}},
		"a rejected fix with a commit on top": {
			func(r repo) {
				r.tasksDone()
				r.ralph(rejectedFix)
				r.save("")
			},
			evidence("FIX-001") + strings.Replace(rejected, "%s", "FIX-001", 1), true},
		"a test without a trailer": {
			func(r repo) { r.ralph(untaggedTest + `exit 3`) }, "STATE" + untagged, true},
		"a test without a trailer, and a commit on top": {
			func(r repo) { r.ralph(untaggedTest + `exit 3`); r.save("") }, "STATE" + untagged, true},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			test.prepare(r)

			got := r.next()

			var want []workflow.Blocker
			if test.reason != "" {
				reason := test.reason
				if strings.HasPrefix(reason, "STATE") {
					reason = r.stateFile() + strings.TrimPrefix(reason, "STATE")
					reason = strings.Replace(reason, "BEFORE", r.before(), 1)
				}
				want = []workflow.Blocker{{Kind: workflow.Stopped, Reason: reason}}
			}
			r.expectBlockers(got.Blockers, want...)
			session, lastLine := r.starts()
			if (session == "") != test.refuses {
				t.Errorf("the loop starts %q, with the last line %s", session, lastLine)
			}
		})
	}
}

// Rejected tests count until the reverts that the loop looks at have all of them.
func TestNextFollowsTheRevertsOfRejectedTests(t *testing.T) {
	for name, steps := range map[string][2]func(r repo){
		// The first step leaves something to judge, and the second one nothing.
		"a fix": {func(r repo) {
			r.tasksDone()
			r.ralph(rejectedFix)
			r.git("revert", "--no-edit", "HEAD^")
		}, func(r repo) { r.git("revert", "--no-edit", "HEAD^") }},
		"a fix whose test is of an earlier session": {func(r repo) {
			r.tasksDone()
			r.ralph(badTest + `exit 3`)
			r.ralph(`echo >src/FIX-001; tick; commit fix`)
			r.expectStopped()
			r.git("revert", "--no-edit", "HEAD")
		}, func(r repo) { r.git("revert", "--no-edit", "HEAD^^") }},
		"a test without a trailer": {func(r repo) {
			r.ralph(goodTest + `: >tests/passes; git add -A; git commit -qm test; exit 3`)
			r.save("")
			r.expectStopped()
			r.starts() // now there is a verdict too
		}, func(r repo) { r.git("revert", "--no-edit", "HEAD^") }},
		// The loop cannot tell the commit of the person from those of the session.
		"a test of a session that was killed": {func(r repo) {
			r.ralph(goodTest + `: >tests/passes; commit test; kill_loop`)
			r.write("notes.txt", "")
			r.save("")
			r.starts()
		}, func(r repo) { r.git("revert", "--no-edit", "HEAD^") }},
		"a fix of a session that was killed": {func(r repo) {
			r.tasksDone()
			r.ralph(rejectedFix + `; kill_loop`)
			r.save("")
			r.starts()
		}, func(r repo) { r.git("revert", "--no-edit", "HEAD^", "HEAD^^") }},
		"the second of two commits with tests": {func(r repo) {
			r.ralph(goodTest + `: >tests/passes; commit test`)
			r.git("switch", "-qc", "side")
			r.git("revert", "--no-edit", "HEAD")
			r.git("switch", "-q", branch)
			r.git("merge", "-q", "--no-ff", "-m", "merge", "side")
		}, func(r repo) {
			r.empty("This reverts commit " + r.git("rev-parse", "HEAD^") + ".")
		}},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			steps[0](r)
			r.expectStopped()
			steps[1](r)
			r.expectBlockers(r.next().Blockers)
			if session, lastLine := r.starts(); session == "" {
				t.Errorf("the loop does not start: %s", lastLine)
			}
		})
	}
}

// expectStopped wants one blocker, about what the loop left.
func (r repo) expectStopped() {
	r.Helper()
	if got := r.next(); len(got.Blockers) != 1 || got.Blockers[0].Kind != workflow.Stopped {
		r.Errorf("the blockers are %+v, want one that is %s", got.Blockers, workflow.Stopped)
	}
}

// The file with a verdict stays until the loop judges the task again. So it can be about an attempt
// that a person took back, and says nothing about the session after it.
func TestNextDoesNotTakeAnOldVerdictForANewSession(t *testing.T) {
	const again = `echo again >tests/$PL_TASK; commit test; exit 3`
	revertFix := func(r repo) {
		r.tasksDone()
		r.ralph(rejectedFix)
		r.git("revert", "--no-edit", "HEAD", "HEAD^")
	}
	for name, test := range map[string]struct {
		prepare func(r repo)
		stopped string // the task and the stage of the blocker, or empty without one
	}{
		"a fix":                      {func(r repo) { revertFix(r); r.ralph(again) }, "FIX-001 6-fix-execution"},
		"a fix with a commit on top": {func(r repo) { revertFix(r); r.ralph(again); r.save("") }, ""},
		"a fix that is done, with a commit on top": {func(r repo) {
			revertFix(r)
			r.ralph(`echo test >tests/$PL_TASK; commit test; echo >src/$PL_TASK; tick; commit fix; exit 3`)
			r.save("")
		}, ""},
		// The loop judges a fix only if its box is ticked.
		"a fix whose rejected test is back": {func(r repo) {
			revertFix(r)
			r.ralph(`exit 3`)
			r.git("revert", "--no-edit", "HEAD")
			r.ralph(`echo >src/other; commit fix; exit 3`)
		}, "FIX-001 6-fix-execution"},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			test.prepare(r)

			got := r.next()

			var want []workflow.Blocker
			if test.stopped != "" {
				want = []workflow.Blocker{{Kind: workflow.Stopped, Reason: r.stateFile() + ": the loop stopped at " +
					test.stopped + " and did not accept it. Look at what the session did, with git status and git diff " +
					r.before() + ". Then start the loop again, or commit on top if it is right"}}
			}
			r.expectBlockers(got.Blockers, want...)
			if session, lastLine := r.starts(); session == "" && lastLine != "ralph: DONE: no open tasks" {
				t.Errorf("the loop does not start: %s", lastLine)
			}
		})
	}
}

// stateFile is the one file about a session that the loop has not accepted.
func (r repo) stateFile() string {
	r.Helper()
	files, err := filepath.Glob(filepath.Join(r.root, ".git", "production-line.*"))
	if err != nil {
		r.Fatal(err)
	}
	for _, file := range files {
		if filepath.Ext(file) != ".lock" {
			return ".git/" + filepath.Base(file)
		}
	}
	r.Fatal("the loop left no state file")
	return ""
}

// The loop has to look at the session first, because it cannot tell its commits from later ones. If
// the loop comes next anyway, that is no blocker.
func TestNextLetsTheLoopLookAtAKilledSession(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.withoutFixes()
	r.describe()
	r.ralph(stage2 + `echo >src/T01; tick; commit build; kill_loop`)

	got := r.next()

	if got.Stage != workflow.FixPlanning {
		t.Errorf("next is %q, want %q", got.Stage, workflow.FixPlanning)
	}
	r.expectBlockers(got.Blockers, workflow.Blocker{Kind: workflow.Stopped, Reason: r.stateFile() +
		": T01 3-build was interrupted, and nobody checked it. Start the loop once before you commit"})
	if _, lastLine := r.starts(); lastLine != "ralph: DONE: no open tasks" {
		t.Errorf("the loop ends with %s", lastLine)
	}
	r.expectBlockers(r.next().Blockers)
}

// A stage outside the loop goes by what the session committed, so it waits also if the loop needs something else first.
func TestNextWaitsForTheLoopAfterAChangedSource(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.withoutFixes()
	r.describe()
	r.ralph(changesASource)
	r.expectBlockers(r.next().Blockers, workflow.Blocker{Kind: workflow.Stopped, Reason: r.stateFile() +
		": T01 3-build was interrupted, and nobody checked it. Refresh PROJECT.md with spl init, because one of its sources changed. " +
		"Then start the loop once before you commit anything else"})
}

// waiting is what Waiting says about a decision in this file: why it waits, or what a person has to know.
func (r repo) waiting(file string) (reason, know string) {
	r.Helper()
	found, err := (&workflow.Service{Root: r.root}).Waiting(file)
	if err != nil {
		r.Fatal(err)
	}
	var notes []string
	for _, one := range found.Killed {
		notes = append(notes, one.Note)
	}
	return found.Reason, strings.Join(notes, "\n")
}

// before is the commit before the last session, as spl names it.
func (r repo) before() string {
	r.Helper()
	for _, value := range strings.Split(r.read(r.stateFile()), "\x00") {
		if sha, ok := strings.CutPrefix(value, "before="); ok {
			return sha[:7]
		}
	}
	r.Fatal("the loop did not write down the commit before the session")
	return ""
}

func TestTheLoopWaitsForAPersonBeforeADecision(t *testing.T) {
	const (
		gate    = stage2 + `echo >>gate.txt; commit build`
		stopped = "the loop stopped at T01 3-build and did not accept it"
	)
	for name, test := range map[string]struct {
		prepare func(r repo)
		want    string // in the reason, or empty if nothing waits
	}{
		"no loop":                    {func(r repo) {}, ""},
		"a session that did nothing": {func(r repo) { r.ralph(`exit 3`) }, ""},
		"a session that is accepted": {func(r repo) { r.ralph(stage2 + `echo >src/T01; tick; commit build`) }, ""},
		"a commit":                   {func(r repo) { r.ralph(gate) }, stopped},
		"a file":                     {func(r repo) { r.ralph(`echo >new.txt; exit 3`) }, "the loop stopped at T01 2-test"},
		"a commit on top":            {func(r repo) { r.ralph(gate); r.save("") }, ""},
		"another feature on top": {func(r repo) {
			r.ralph(gate)
			r.empty("x\n\nProduction-Line: other/T01 test")
		}, stopped},
		"the trailer of this feature on top, which a person copied": {func(r repo) { r.ralph(gate); r.save("T01 build") }, ""},
		"the commits are gone": {func(r repo) {
			before := r.git("rev-parse", "HEAD")
			r.ralph(gate)
			r.git("reset", "-q", "--hard", before)
		}, ""},
		"another branch with the commits": {func(r repo) { r.ralph(gate); r.git("switch", "-qc", "elsewhere") }, stopped},
		"another branch without them": {func(r repo) {
			before := r.git("rev-parse", "HEAD")
			r.ralph(gate)
			r.git("switch", "-qc", "elsewhere", before)
		}, ""},
		"another branch of the session":          {func(r repo) { r.ralph(`git switch -qc other`) }, "began on the branch feature/x. Go back to it"},
		"another branch with a commit on top":    {func(r repo) { r.ralph(`git switch -qc other`); r.save("") }, ""},
		"a loop that was killed":                 {func(r repo) { r.ralph(goodTest + `kill_loop`) }, "T01 2-test was interrupted, and nobody checked it. Start the loop once"},
		"a killed loop on another branch":        {func(r repo) { r.ralph(goodTest + `kill_loop`); r.git("switch", "-qc", "elsewhere", "HEAD^") }, ""},
		"a killed loop that left a change":       {func(r repo) { r.ralph(goodTest + `echo >>gate.txt; kill_loop`) }, "so put them away until then: git stash"},
		"a killed loop that changed a source":    {func(r repo) { r.ralph(changesASource) }, "Refresh PROJECT.md with spl init"},
		"tests that are rejected":                {func(r repo) { r.ralph(badTest) }, "the loop stopped at T01 2-test"},
		"rejected tests with a commit on top":    {func(r repo) { r.ralph(badTest); r.save("") }, ""},
		"no PROJECT.md any more, which is worse": {func(r repo) { r.ralph(stage2 + `git rm -q ` + projectFile + `; commit build`) }, stopped},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			test.prepare(r)
			got, know := r.waiting(plan)
			if (got == "") != (test.want == "") || !strings.Contains(got, test.want) {
				t.Errorf("the reason is %q, want %q", got, test.want)
			}
			if know != "" {
				t.Errorf("a person has to know %q", know)
			}
		})
	}
}

// Before a decision, the status names the ones in the same file that no commit has.
func TestADecisionBesideOthersIsBlocked(t *testing.T) {
	r := newRepo(t)
	r.withoutFixes()
	r.finish("T01")
	r.edit(review, "## Risks", "### R-002 — Two\n\n- Decision: PENDING\n\n## Risks")
	r.save("")
	r.expectBlockers(r.next().Blockers)
	r.decide("REJECTED")
	got := r.next()
	if got.Stage != workflow.Decide || got.Of != "R-002" {
		t.Errorf("next is %+v", got)
	}
	r.expectBlockers(got.Blockers, workflow.Blocker{Kind: workflow.Uncommitted, Reason: review +
		": R-001 is REJECTED, and the last commit does not have that. Take it back in the file " +
		"(a finding without a decision is PENDING), or commit it yourself if it is yours"})
	r.save("")
	r.expectBlockers(r.next().Blockers)
}

// changesASource is a killed build that changes what PROJECT.md is about, and ticks its task.
const changesASource = stage2 + `echo >src/T01; echo >>.production-line/check.sh; tick; commit build; kill_loop`

// Before the loop looks at a session that was interrupted, it wants approvals. So a decision cannot wait for the loop then.
func TestNoDecisionWaitsForALoopThatCannotStart(t *testing.T) {
	interrupted := func(r repo) { r.ralph(stage2 + `echo >src/T01; commit build; kill_loop`) }
	for name, test := range map[string]struct {
		prepare func(r repo)
		feature string
		about   string       // the file with the decision
		stage   string       // the next one
		refuses string       // what the loop says before the decision
		decide  func(r repo) // what the person does then
	}{
		"another plan": {func(r repo) { interrupted(r); r.edit(plan, isApproved, isProposed) }, feature, plan, workflow.Decide,
			"PLAN.md is not APPROVED", func(r repo) { r.edit(plan, isProposed, isApproved); r.write(plan, r.read(plan)+"\nMore.\n") }},
		"a rejected plan": {func(r repo) { interrupted(r); r.edit(plan, isApproved, isRejected); r.save("") }, feature, plan, workflow.Plan,
			"PLAN.md is not APPROVED", func(r repo) { r.edit(plan, isRejected, isApproved) }},
		"another PROJECT.md": {func(r repo) { interrupted(r); r.edit(projectFile, isApproved, isProposed) }, feature, projectFile, workflow.Decide,
			"PROJECT.md is not APPROVED", func(r repo) {
				r.edit(projectFile, isProposed, isApproved)
				r.write(projectFile, r.read(projectFile)+"\nMore.\n")
			}},
		"a changed source": {func(r repo) {
			r.ralph(changesASource)
			r.edit(projectFile, isApproved, isProposed)
		}, feature, projectFile, workflow.Decide, "PROJECT.md is not APPROVED", func(r repo) { r.edit(projectFile, isProposed, isApproved); r.describe() }},
	} {
		r := newRepo(t)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := repo{t, r.root}
			r.quick()
			test.prepare(r)

			reason, know := r.waiting(test.about)
			if want := "was interrupted, and nobody checked it. The loop checks it once this is approved. Commits since it began changed "; reason != "" || !strings.Contains(know, want) {
				t.Errorf("it waits for %q, and a person has to know %q, want %q", reason, know, want)
			}
			next, err := (&workflow.Service{Root: r.root}).Next(t.Context(), test.feature)
			if err != nil || next.Stage != test.stage {
				t.Fatalf("the next action is %+v, %v, want %s", next, err, test.stage)
			}
			for _, blocker := range next.Blockers {
				if blocker.Kind == workflow.Stopped {
					t.Errorf("the next action has the blocker %+v", blocker)
				}
			}
			if session, last := r.starts(); session != "" || !strings.Contains(last, test.refuses) {
				t.Errorf("the loop starts %q and ends with %q, want %q", session, last, test.refuses)
			}
			// The loop takes the commit of the decision for one of the session, and the next one for the look.
			test.decide(r)
			r.save("")
			if session, last := r.starts(); session != "" || !strings.Contains(last, "FAILED T01 3-build: ") {
				t.Errorf("the loop starts %q and ends with %q", session, last)
			}
			if reason, _ := r.waiting(plan); !strings.Contains(reason, "did not accept it") {
				t.Errorf("nothing waits after that, but %q", reason)
			}
			r.empty("seen")
			if reason, know := r.waiting(plan); reason+know != "" {
				t.Errorf("it waits for %q, and a person has to know %q", reason, know)
			}
			if session, last := r.starts(); session == "" {
				t.Errorf("the loop does not start, and ends with %q", last)
			}
		})
	}
}

// The loop looks only once PROJECT.md is refreshed, and its approval is a commit on top. So that one cannot wait for the loop.
func TestARefreshGoesBeforeTheLook(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(changesASource)
	const refresh = "Refresh PROJECT.md with spl init"
	expect := func() {
		t.Helper()
		if reason, know := r.waiting(projectFile); reason != "" || !strings.Contains(know, "git diff "+r.before()) {
			t.Errorf("PROJECT.md waits for %q, and a person has to know %q", reason, know)
		}
	}
	expect()
	for _, file := range []string{plan, feature + "/REQUIREMENTS.md", feature + "/REVIEW.md", ""} {
		if reason, _ := r.waiting(file); !strings.Contains(reason, refresh) || !strings.Contains(reason, "Then start the loop once") {
			t.Errorf("%s waits for %q", file, reason)
		}
	}
	if session, last := r.starts(); session != "" || !strings.Contains(last, "changed since PROJECT.md was written") {
		t.Errorf("the loop starts %q and ends with %q", session, last)
	}

	r.edit(projectFile, isApproved, isProposed)
	expect()
	r.edit(projectFile, isProposed, isApproved)
	r.describe()
	if reason, _ := r.waiting(projectFile); !strings.Contains(reason, "Start the loop once") || strings.Contains(reason, refresh) {
		t.Errorf("after the refresh it waits for %q", reason)
	}
	if session, last := r.starts(); session != "" || !strings.Contains(last, "FAILED T01 3-build: ") {
		t.Errorf("the loop starts %q and ends with %q", session, last)
	}
}

// A decision that the loop does not need would go on top of what nobody has looked at, and so would a stage.
func TestOnlyTheApprovalGoesBeforeTheLook(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(stage2 + `echo >src/T01; commit build; kill_loop`)
	requirements, review, other := feature+"/REQUIREMENTS.md", feature+"/REVIEW.md", ".production-line/features/other/PLAN.md"
	expect := func(waits bool, files ...string) {
		t.Helper()
		for _, file := range files {
			if reason, know := r.waiting(file); (reason != "") != waits || (know == "") != waits {
				t.Errorf("%s waits for %q, and a person has to know %q", file, reason, know)
			}
		}
	}
	expect(true, plan, projectFile, requirements, review, other)
	for _, missing := range []string{plan, projectFile} {
		r.edit(missing, isApproved, isProposed)
		expect(false, plan, projectFile, requirements)
		expect(true, review, other, tasks, "")
		if reason, _ := r.waiting(review); !strings.Contains(reason, "once "+missing+" is approved. Decide about "+missing+" first") {
			t.Errorf("the reason is %q", reason)
		}
		r.edit(missing, isProposed, isApproved)
	}

	r.edit(plan, isApproved, isRejected)
	for stage, waits := range map[string]bool{workflow.Requirements: false, workflow.Plan: false, workflow.Learn: true} {
		blockers, err := (&workflow.Service{Root: r.root}).Blockers(t.Context(), feature, stage)
		stopped := slices.ContainsFunc(blockers, func(one workflow.Blocker) bool { return one.Kind == workflow.Stopped })
		if err != nil || stopped != waits {
			t.Errorf("%s has the blockers %+v, %v", stage, blockers, err)
		}
	}
}

// Two loops can have been killed, and each can want another approval. Neither may wait for the other.
func TestTwoKilledLoopsNeedTwoApprovals(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(stage2 + `echo >src/T01; commit build; kill_loop`)
	r.edit(plan, isApproved, isProposed)
	const other = ".production-line/features/other"
	r.write(other+"/PLAN.md", r.read(plan))
	r.write(".git/production-line.g", strings.ReplaceAll(r.read(r.stateFile()), "feature="+feature, "feature="+other))
	for _, file := range []string{plan, other + "/PLAN.md", projectFile} {
		if reason, know := r.waiting(file); reason != "" || strings.Count(know, "\n") != 1 {
			t.Errorf("%s waits for %q, and a person has to know %q", file, reason, know)
		}
	}
}

// Then the loop cannot start again either, so only a commit on top is left.
func TestAStoppedLoopThatCannotStart(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(stage2 + `echo >>gate.txt; commit build`)
	r.edit(plan, isApproved, isProposed)
	want := r.stateFile() + ": the loop stopped at T01 3-build and did not accept it. " +
		"Look at what the session did, with git status and git diff " + r.before() + ". Then commit on top if it is right: git commit --allow-empty -m seen"
	if got, _ := r.waiting(plan); got != want {
		t.Errorf("the reason is\n%s, want\n%s", got, want)
	}
	stopped := workflow.Blocker{Kind: workflow.Stopped, Reason: want}
	r.expectBlockers(r.next().Blockers, stopped)
	r.edit(projectFile, isApproved, isProposed)
	r.expectBlockers(r.next().Blockers, stopped)
	r.empty("seen")
	r.expectBlockers(r.next().Blockers)
}

// Every feature and branch has a file of its own, and each of them can be the one that waits.
func TestTheLoopWaitsWithSeveralSessions(t *testing.T) {
	r := newRepo(t)
	r.quick()
	r.ralph(goodTest + `kill_loop`)
	state := r.read(r.stateFile())
	for _, name := range []string{"0", "g"} { // one before the other file, and one after it
		r.write(".git/production-line."+name, strings.ReplaceAll(state, "branch="+branch, "branch=gone"))
	}
	if reason, _ := r.waiting(plan); !strings.Contains(reason, "T01 2-test was interrupted") {
		t.Errorf("the reason is %q", reason)
	}
	for _, file := range []string{projectFile, plan} {
		r.edit(file, isApproved, isProposed)
		if reason, know := r.waiting(plan); reason != "" || know == "" {
			t.Errorf("%s: it waits for %q, and a person has to know %q", file, reason, know)
		}
		r.edit(file, isProposed, isApproved)
	}
}
