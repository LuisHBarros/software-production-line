package workflow_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// blockersOf are the kinds of what stops a new feature.
func (r repo) blockersOf(branch string) string {
	r.Helper()
	service := workflow.Service{Root: r.root}
	begin, err := service.Beginning(context.Background(), branch)
	if err != nil {
		r.Fatal(err)
	}
	var kinds []string
	for _, blocker := range begin.Blockers {
		kinds = append(kinds, string(blocker.Kind))
	}
	return strings.Join(kinds, " ")
}

// A feature starts from the base branch, and its own branch must be none that the loop refuses.
func TestTheBranchesOfANewFeature(t *testing.T) {
	r := newRepo(t)
	r.edit(projectFile, "- Base branch: main", "- Base branch: main\n- Protected branches: release/*, next")
	r.save("protect")
	for _, one := range []struct{ from, branch, want string }{
		{"main", "", ""},
		{"main", "feature/one", ""},
		{"feature/two", "feature/one", ""},
		{"release/1", "", "protected"},
		{"feature/two", "release/2", "protected"},
		{"next", "release/2", "protected protected"},
		{"feature/two", "main", "protected"},
	} {
		r.git("switch", "-q", "-C", one.from)
		if got := r.blockersOf(one.branch); got != one.want {
			t.Errorf("%s from %s: the blockers are %q, want %q", one.branch, one.from, got, one.want)
		}
	}
	r.git("switch", "-q", "--detach")
	r.write("bill.go", "package bill\n")
	r.write(projectFile, r.read(projectFile)+"\nmore\n")
	if got, want := r.blockersOf(""), "detached uncommitted changed"; got != want {
		t.Errorf("the blockers are %q, want %q", got, want)
	}
}

// set gives a setting of PROJECT.md another value.
func (r repo) set(setting, value string) {
	r.Helper()
	before, rest, _ := strings.Cut(r.read(projectFile), "\n"+setting)
	_, after, _ := strings.Cut(rest, "\n")
	r.write(projectFile, before+"\n"+setting+value+"\n"+after)
}

// The loop refuses to start without them in Git. It also runs what no file of the project is.
func TestTheScriptsThatAreNotInGit(t *testing.T) {
	r := newRepo(t)
	check, report := r.at(projectFile, "- Check"), r.at(projectFile, "- Test report")
	if check == "" || report == "" {
		t.Fatal("the fixture has other settings")
	}
	r.write("new.sh", "#!/bin/sh\n")
	r.write("-", "")
	for name, one := range map[string]struct{ check, report, want string }{
		"both are in Git":          {".production-line/check.sh", "`bash .production-line/test-report.sh`", ""},
		"a new one":                {"./new.sh", "bash .production-line/test-report.sh", "new.sh"},
		"an argument, only once":   {"new.sh --all", "bash ./new.sh new.sh", "new.sh"},
		"none is a program's name": {"new.sh", "go test ./...", ""},
		"a directory, a missing one and one of the machine": {"make -C .production-line all", "/bin/sh missing.sh ../x", ""},
		"no value": {"<one command>", "", ""},
	} {
		r.set("- Check: ", one.check)
		r.set("- Test report: ", one.report)
		service := workflow.Service{Root: r.root}
		got, err := service.LooseScripts()
		if err != nil || strings.Join(got, " ") != one.want {
			t.Errorf("%s: it is %q, %v, want %q", name, got, err, one.want)
		}
	}
	r.write(".production-line/check.sh", "#!/bin/sh\n")
	r.edit(projectFile, "- Check: ", "- Check: .production-line/check.sh ")
	service := workflow.Service{Root: r.root}
	if got, err := service.LooseScripts(); err != nil || len(got) == 0 || got[0] != ".production-line/check.sh" {
		t.Errorf("a changed one: it is %q, %v", got, err)
	}
}

// It is the same that the loop asks for before its first session.
func TestAnOutdatedProject(t *testing.T) {
	const changed = "changed since PROJECT.md was written: "
	for name, test := range map[string]struct {
		prepare func(r repo)
		want    string // a part of the reason, or empty
	}{
		"as it was written":              {func(repo) {}, ""},
		"another file":                   {func(r repo) { r.write("other.txt", "x"); r.save("") }, ""},
		"a source":                       {func(r repo) { r.write("README.md", "# New\n"); r.save("") }, changed + "README.md"},
		"a source that is gone":          {func(r repo) { r.remove("README.md"); r.save("") }, changed + "README.md"},
		"a source that is not committed": {func(r repo) { r.write("README.md", "# New\n") }, ""},
		"a source that is as before": {func(r repo) {
			before := r.read("README.md")
			r.write("README.md", "# New\n")
			r.save("")
			r.write("README.md", before)
			r.save("")
		}, ""},
		"an unknown commit": {func(r repo) {
			r.edit(projectFile, "- Discovered at: ", "- Discovered at: 0000000")
		}, "no commit of this repository"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			test.prepare(r)
			got, err := (&workflow.Service{Root: r.root}).Outdated()
			if err != nil || (got == "") != (test.want == "") || !strings.Contains(got, test.want) {
				t.Errorf("it is %q, %v, want %q", got, err, test.want)
			}
		})
	}
	r := newRepo(t)
	r.edit(projectFile, "- Sources:", "- Source:")
	if got, err := (&workflow.Service{Root: r.root}).Outdated(); err == nil || !strings.Contains(err.Error(), "the setting Sources is missing") {
		t.Errorf("without Sources it is %q, %v", got, err)
	}
}
