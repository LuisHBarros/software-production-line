package main_test

import (
	"os"
	"strings"
	"testing"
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
