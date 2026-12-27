package main_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// types answers the screen of spl decide with these keys, and returns the exit code.
func types(t *testing.T, project, program, keys string, args ...string) (string, int) {
	t.Helper()
	return inTerminal(t, project, program, "Status:", func(person *os.File, _ *os.Process) { person.WriteString(keys) },
		append([]string{"decide"}, args...)...)
}

// The versions of a plan are in Git, only the approved one runs, and the metrics know who decided.
func TestOnlyAnApprovedPlanRuns(t *testing.T) {
	program := build(t)
	project := quick(t)
	changes(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED", "propose")
	agent := player(t, "work")
	loop := func() ended { return starts(t, project, program, "loop", "--agent", agent, tips, "1") }
	var decisions []string
	decide := func(keys, value, subject, status string) {
		t.Helper()
		if out, code := types(t, project, program, keys, planFile, "Status", value); code != 0 || !strings.Contains(out, "docs: "+subject+" of tips (") {
			t.Fatalf("exit code %d, it prints %q", code, out)
		}
		expect(t, "the commit", git(t, "-C", project, "show", "--format=%s", "--name-only", "HEAD"),
			"docs: "+subject+" of tips\n\n"+planFile+"\n"+tips+"/TASKS.md")
		decisions = append(decisions, "decision explicit: "+git(t, "-C", project, "rev-parse", "HEAD")[:10]+
			" has no trailer of a session and sets "+planFile+":3 Status "+status)
	}
	version := func(text string) {
		t.Helper()
		write(t, project, planFile, read(t, project+"/"+planFile)+"\n"+text+"\n")
		write(t, project, tips+"/TASKS.md", read(t, project+"/"+tips+"/TASKS.md")+"\n"+text+"\n")
	}

	version("one")
	decide("cToo long\x13", "PROPOSED", "request changes to the plan", "PROPOSED")
	expect(t, "the loop after the first version", loop().code, 1)
	version("two")
	decide("cStill\x13", "PROPOSED", "request changes to the plan", "PROPOSED")
	expect(t, "the loop after the second version", loop().code, 1)
	version("three")
	decide("a", "APPROVED", "approve the plan", "APPROVED")
	expect(t, "the loop after the approval", loop().code, 0)
	version("four")
	decide("rNo\x13", "REJECTED", "reject the plan", "REJECTED")
	expect(t, "the loop after the rejection", loop().code, 1)

	var got []string
	for _, one := range interventions(t, project) {
		if strings.HasPrefix(one, "decision ") {
			got = append(got, one)
		}
	}
	expect(t, "the decisions", got, decisions)
}

func TestDecideWithoutADecision(t *testing.T) {
	program := build(t)
	project := quick(t)
	head := git(t, "-C", project, "rev-parse", "HEAD")
	if out, code := types(t, project, program, "\x1b", planFile, "Status", "REJECTED"); code != 1 || !strings.Contains(out, "spl: nothing was decided") {
		t.Errorf("exit code %d, it prints %q", code, out)
	}
	expect(t, "HEAD", git(t, "-C", project, "rev-parse", "HEAD"), head)
}

// Without a screen nobody sees what they decide.
func TestDecideNeedsATerminalForTheOutput(t *testing.T) {
	program := build(t)
	project := quick(t)
	changes(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED", "propose")
	person, input := terminal(t)
	defer input.Close()
	person.WriteString("a")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "decide", planFile, "Status", "APPROVED")
	cmd.Dir, cmd.Stdin = project, input
	out, err := cmd.CombinedOutput()
	if err == nil || string(out) != "spl: the output is no terminal, so nobody can see what they decide\n" {
		t.Errorf("the error is %v, it prints %q", err, out)
	}
	expect(t, "the last commit", git(t, "-C", project, "log", "-1", "--format=%s"), "propose")
}

// What stops spl in the middle of a decision takes it back, as Ctrl+C does, and spl ends after that. Otherwise the
// file would say APPROVED without a commit, or Git would commit after the end.
func TestStoppingSplDuringADecision(t *testing.T) {
	program := build(t)
	home := []string{}
	direct := []string{"decide", planFile, "Status", "APPROVED"}
	const closed = syscall.Signal(0)
	for _, one := range []struct {
		during string
		signal syscall.Signal // or the terminal is closed
		args   []string
	}{
		{"artifacts", syscall.SIGTERM, direct},
		{"artifacts", syscall.SIGHUP, direct},
		{"hook", syscall.SIGTERM, direct},
		{"hook", syscall.SIGHUP, direct},
		{"hook", syscall.SIGINT, direct},
		{"hook", closed, direct},
		{"hook", syscall.SIGTERM, home},
		{"hook", closed, home},
	} {
		t.Run(fmt.Sprint(one.signal, " during the ", one.during, one.args), func(t *testing.T) {
			project, begun, late := slowDecision(t, one.during)
			before := git(t, "-C", project, "rev-parse", "HEAD")
			when, keys := "approve", "a"
			if len(one.args) == 0 {
				when, keys = "Next action", "\ra"
			}
			out, code := inTerminal(t, project, program, when, func(person *os.File, spl *os.Process) {
				typesUntil(t, person, keys, begun)
				if one.signal == closed {
					person.Close()
					return
				}
				spl.Signal(one.signal)
			}, one.args...)

			if code != 1 {
				t.Errorf("exit code %d, it prints %q", code, out)
			}
			look := func(when string) {
				t.Helper()
				expect(t, "HEAD "+when, git(t, "-C", project, "rev-parse", "HEAD"), before)
				expect(t, "the changes "+when, git(t, "-C", project, "status", "--porcelain"), "")
			}
			look("at the end")
			time.Sleep(2500 * time.Millisecond)
			look("later")
			if one.during == "hook" && exists(late) {
				t.Error("the hook goes on after the end of spl")
			}
		})
	}
}

// slowDecision is a project with a proposed plan, whose decision takes two seconds in a hook or in the check of the
// artifacts. The first file is there from the beginning of that time, and the other one from its end.
func slowDecision(t *testing.T, during string) (project, begun, late string) {
	t.Helper()
	project = quick(t)
	changes(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED", "propose")
	git(t, "-C", project, "checkout", "--quiet", "-B", filepath.Base(tips))
	directory := t.TempDir()
	begun, late = filepath.Join(directory, "begun"), filepath.Join(directory, "late")
	script := "#!/bin/sh\ntouch " + begun + "\nsleep 2\ntouch " + late + "\n"
	if during == "hook" {
		executable(t, filepath.Join(project, preCommit), script)
		return project, begun, late
	}
	executable(t, filepath.Join(directory, "scripts/ralph.sh"), "")
	executable(t, filepath.Join(directory, "scripts/artifacts.sh"), script)
	t.Setenv(variable, directory)
	return project, begun, late
}

const preCommit = ".git/hooks/pre-commit"

// typesUntil types one key after the other, with time for the screen in between, and waits for the file.
func typesUntil(t *testing.T, person *os.File, keys, file string) {
	t.Helper()
	for i, key := range keys {
		if i > 0 {
			time.Sleep(time.Second)
		}
		person.WriteString(string(key))
	}
	for end := time.Now().Add(20 * time.Second); !exists(file); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Error("nothing is decided")
			return
		}
	}
}

// The program that has the terminal, like a shell, can live on after the terminal. Then spl gets no signal, and the
// decision can also go on to its end. Only a half of it would be wrong.
func TestTheTerminalIsGoneDuringADecision(t *testing.T) {
	program := build(t)
	project, begun, _ := slowDecision(t, "hook")
	_, code := inTerminal(t, project, "/bin/sh", "approve", func(person *os.File, _ *os.Process) {
		typesUntil(t, person, "a", begun)
		person.Close()
	}, "-c", `trap : HUP; "$0" "$@"; exit $?`, program, "decide", planFile, "Status", "APPROVED")
	if code != 1 {
		t.Errorf("exit code %d", code)
	}
	head := git(t, "-C", project, "rev-parse", "HEAD")
	expect(t, "the changes", git(t, "-C", project, "status", "--porcelain"), "")
	time.Sleep(2500 * time.Millisecond)
	expect(t, "HEAD later", git(t, "-C", project, "rev-parse", "HEAD"), head)
}

// If somebody makes another file of it in the meantime, spl cannot take the decision back, and the person has to look.
func TestADecisionThatCannotBeTakenBack(t *testing.T) {
	program := build(t)
	project := quick(t)
	changes(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED", "propose")
	executable(t, filepath.Join(project, preCommit), "#!/bin/sh\necho 'Status: another plan' >"+planFile+"\nexit 1\n")
	seen := false
	out, code := inTerminal(t, project, program, "approve", func(person *os.File, _ *os.Process) {
		person.WriteString("a")
		time.Sleep(3 * time.Second)
		person.WriteString("\x1b")
		seen = true
	}, "decide", planFile, "Status", "APPROVED")
	if !seen || code != 1 || !strings.Contains(out, "spl: nothing was decided: ") ||
		!strings.Contains(out, planFile+" stays as it is, so the decision can still be in it, without a commit") {
		t.Errorf("exit code %d, it prints %q", code, out)
	}
	expect(t, "the plan", read(t, project+"/"+planFile), "Status: another plan\n")
}

func executable(t *testing.T, path, script string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(script), 0o755)); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// The decision is in Git, so spl decide says that, and what the person has to do.
func TestDecideSaysWhatWentWrongAfterTheCommit(t *testing.T) {
	program := build(t)
	project := quick(t)
	changes(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED", "propose")
	executable(t, filepath.Join(project, preCommit), "#!/bin/sh\nif (read -r key </dev/tty) 2>&-; then exit 1; fi\n") // no key is for a hook
	executable(t, filepath.Join(project, ".git/hooks/reference-transaction"), "#!/bin/sh\n[ \"$1\" != committed ] || touch .git/index.lock\n")
	out, code := types(t, project, program, "a", planFile, "Status", "APPROVED")
	sha := git(t, "-C", project, "log", "-1", "--format=%H")
	if code != 0 || !strings.Contains(out, "docs: approve the plan of tips ("+sha[:10]+")\nspl: warning: ") ||
		!strings.Contains(out, "index.lock") || strings.Contains(out, "othing was decided") {
		t.Errorf("exit code %d, it prints %q", code, out)
	}
}

// The loop does a fix only after a person has committed its task, and spl decide does that.
func TestTheLoopDoesAFixAfterItsApproval(t *testing.T) {
	program := build(t)
	project := quick(t)
	tasks := tips + "/TASKS.md"
	done, fixes, _ := strings.Cut(read(t, project+"/"+tasks), "\n## Review fixes")
	write(t, project, tasks, strings.Replace(done, "- [ ] T01", "- [x] T01", 1))
	gitIn(t, project, "commit", "-qam", "without the fix")
	write(t, project, tasks, read(t, project+"/"+tasks)+"\n## Review fixes"+fixes)
	agent := player(t, "work")
	loop := func() ended { return starts(t, project, program, "loop", "--agent", agent, tips, "1") }

	expect(t, "the loop before the approval", loop().code, 1)
	out, code := inTerminal(t, project, program, "approve", func(person *os.File, _ *os.Process) { person.WriteString("a") },
		"decide", tasks, "FIX-001", "APPROVED")
	if code != 0 || !strings.Contains(out, "docs: approve FIX-001 of tips (") {
		t.Fatalf("exit code %d, it prints %q", code, out)
	}
	expect(t, "the commit", git(t, "-C", project, "show", "--format=%s", "--name-only", "HEAD"), "docs: approve FIX-001 of tips\n\n"+tasks)
	approved := git(t, "-C", project, "rev-parse", "HEAD")[:10]
	expect(t, "the loop after the approval", loop().code, 0)
	expect(t, "the fix", strings.Contains(read(t, project+"/"+tasks), "- [x] FIX-001"), true)
	// Nobody approved T01 or anything else, and the approval is no manual commit.
	var got []string
	for _, one := range interventions(t, project) {
		if !strings.HasPrefix(one, "restart ") {
			got = append(got, one)
		}
	}
	line := strings.Count(done, "\n") + 4
	expect(t, "the interventions", got, []string{fmt.Sprintf("decision explicit: %s has no trailer of a session and sets %s:%d FIX-001 APPROVED", approved, tasks, line)})
	if export := starts(t, project, program, "metrics", "--export", "json").stdout; !strings.Contains(export, `"explicit_decisions": 1`) {
		t.Errorf("the export has not one decision:\n%s", export)
	}
}
