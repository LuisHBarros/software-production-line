package main_test

import (
	"strings"
	"testing"
)

func TestDecideNeedsAPersonAtATerminal(t *testing.T) {
	program := build(t)
	project := quick(t)
	changes(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED", "propose")
	before := git(t, "-C", project, "rev-parse", "HEAD")
	refuses := func(want string, args ...string) {
		t.Helper()
		ended := starts(t, project, program, append([]string{"decide"}, args...)...)
		if ended.code == 0 || !strings.Contains(ended.stderr, want) {
			t.Errorf("%q: exit code %d, stderr %q, want %q", args, ended.code, ended.stderr, want)
		}
	}
	refuses("no terminal", planFile, "Status", "APPROVED")
	t.Setenv("PL_TASK", "T01")
	refuses("PL_TASK is set", planFile, "Status", "APPROVED")
	refuses("usage: ", planFile, "Status")
	refuses("usage: ", planFile, "Status", "APPROVED", "--yes")
	expect(t, "HEAD", git(t, "-C", project, "rev-parse", "HEAD"), before)
	expect(t, "the changes", git(t, "-C", project, "status", "--porcelain"), "")
}
