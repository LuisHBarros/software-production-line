package main_test

import (
	"strings"
	"testing"
)

// It asks before it starts something, so it is for a person at a terminal.
func TestContinueNeedsAPersonAtATerminal(t *testing.T) {
	program := build(t)
	project := quick(t)
	refuses := func(code int, want string, args ...string) {
		t.Helper()
		ended := starts(t, project, program, append([]string{"continue"}, args...)...)
		if ended.code != code || !strings.Contains(ended.stderr, want) || ended.stdout != "" {
			t.Errorf("%q: exit code %d, stdout %q, stderr %q, want %d and %q", args, ended.code, ended.stdout, ended.stderr, code, want)
		}
	}
	refuses(1, "no terminal")
	refuses(1, "no terminal", tips)
	t.Setenv("PL_TASK", "T01")
	refuses(1, "PL_TASK is set", tips)
	refuses(2, "usage: ", tips, "3")
	refuses(2, "usage: ", "--yes")
	refuses(2, "usage: ", "")
}
