package gitx_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func TestStartABranch(t *testing.T) {
	root := testrepo.New(t, "go")
	repository := gitx.Repository{Root: root}
	git(t, root, "config", "branch.autoSetupMerge", "always")
	write(t, root, "new.txt", "new\n")
	before := headOf(t, root)
	starts := func(name string) error { return repository.StartBranch(context.Background(), name) }
	if err := starts("feature/one"); err != nil {
		t.Fatal(err)
	}
	if now, at := git(t, root, "branch", "--show-current"), headOf(t, root); now != "feature/one" || at != before {
		t.Errorf("it is %s at %s, want feature/one at %s", now, at, before)
	}
	if left := git(t, root, "status", "--porcelain"); left != "?? new.txt" {
		t.Errorf("the changes are %q", left)
	}
	if followed := git(t, root, "for-each-ref", "--format=%(upstream)", "refs/heads/feature/one"); followed != "" {
		t.Errorf("it follows %s", followed)
	}
	for _, name := range []string{"feature/one", "feature/one/two", "a..b"} {
		if err := starts(name); err == nil || !strings.Contains(err.Error(), "git switch: ") {
			t.Errorf("%s: the error is %v", name, err)
		}
	}
	// Git stays on the new branch, whatever this hook says.
	hook(t, root, "post-checkout", "exit 3")
	if err := starts("feature/two"); err != nil {
		t.Error(err)
	}
	if now := git(t, root, "branch", "--show-current"); now != "feature/two" {
		t.Errorf("it is %s", now)
	}
}
