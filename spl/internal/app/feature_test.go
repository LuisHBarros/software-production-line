package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
)

const (
	featuresDirectory = ".production-line/features"
	checkScript       = ".production-line/check.sh"
	reportScript      = ".production-line/test-report.sh"

	bills       = "split-a-bill"
	billsBranch = "feature/" + bills
	billsPlace  = featuresDirectory + "/" + bills
)

// onMain is a project between two features.
func onMain(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	r.git("switch", "-q", "main")
	return r
}

// where is the branch, its last commit, and what is not committed.
func (r repo) where() string {
	r.Helper()
	return r.says("rev-parse", "--abbrev-ref", "HEAD") + "\n" + r.says("rev-parse", "HEAD") + "\n" + r.says("status", "--porcelain")
}

func (r repo) has(path string) bool {
	r.Helper()
	_, err := os.Lstat(filepath.Join(r.root, path))
	return !errors.Is(err, os.ErrNotExist)
}

// makes starts a feature.
func (r repo) makes(slug string) *app.MadeFeature {
	r.Helper()
	plan, err := app.PlanFeature(r.Context(), r.root)
	if err != nil {
		r.Fatal(err)
	}
	made, err := plan.Make(r.Context(), slug)
	if err != nil {
		r.Fatalf("%s: %v", slug, err)
	}
	return made
}

// makesNone expects that a name is refused, and that nothing changes.
func (r repo) makesNone(plan *app.NewFeature, slug, want string) {
	r.Helper()
	before, branches := r.where(), r.says("branch")
	if made, err := plan.Make(r.Context(), slug); err == nil || !strings.Contains(err.Error(), want) {
		r.Errorf("%q: it is %+v and the error %v, want one with %q", slug, made, err, want)
	}
	same(r.T, r.where(), before)
	same(r.T, r.says("branch"), branches)
	if r.has(featuresDirectory + "/" + bills) {
		r.Errorf("%q left a directory", slug)
	}
}

func (r repo) plans() *app.NewFeature {
	r.Helper()
	plan, err := app.PlanFeature(r.Context(), r.root)
	if err != nil {
		r.Fatal(err)
	}
	return plan
}

// AC-02.
func TestANewFeature(t *testing.T) {
	r := onMain(t)
	r.write("notes.txt", "mine\n") // a new file stays where it is
	r.git("config", "branch.autoSetupMerge", "always")
	before := r.says("rev-parse", "HEAD")
	plan := r.plans()
	same(t, plan.From+" "+plan.Base+" "+plan.Features, "main main "+featuresDirectory)

	made := r.makes(bills)

	same(t, *made, app.MadeFeature{Branch: billsBranch, Directory: billsPlace})
	same(t, r.where(), billsBranch+"\n"+before+"\n?? notes.txt")
	if left, err := os.ReadDir(filepath.Join(r.root, billsPlace)); err != nil || len(left) > 0 {
		t.Errorf("the directory has %v, %v", left, err)
	}
	status := read(t, r.root, "")
	if status.Next == nil {
		t.Fatalf("the branch names no feature: %+v", status)
	}
	same(t, status.Feature+" "+status.Next.Stage, billsPlace+" 0-requirements")
	if len(status.Next.Blockers) > 0 {
		t.Errorf("the blockers are %+v", status.Next.Blockers)
	}
	if _, err := app.OpenConversation(t.Context(), r.root, app.ConversationStart{Feature: made.Directory}); err != nil && !strings.Contains(err.Error(), "adapter") {
		t.Error(err)
	}
}

// A project can have features that go on from each other, and an empty directory that Git does not know.
func TestANewFeatureOnTopOfAnother(t *testing.T) {
	r := newRepo(t)
	if err := os.MkdirAll(filepath.Join(r.root, billsPlace), 0o755); err != nil {
		t.Fatal(err)
	}
	same(t, r.plans().From, "feature/x")
	same(t, r.makes(bills).Branch, billsBranch)
}

func TestTheFirstFeatureOfAProject(t *testing.T) {
	r := onMain(t)
	r.edit("- Features: "+featuresDirectory, "- Features: `docs/work/`")
	r.git("commit", "-qam", "another place")
	made := r.makes("one")
	same(t, made.Directory, "docs/work/one")
	if !r.has(made.Directory) {
		t.Error("there is no directory")
	}
}

func TestWhenNoFeatureCanStart(t *testing.T) {
	for name, test := range map[string]struct {
		before func(r repo)
		want   string
	}{
		"no PROJECT.md": {func(r repo) { r.git("rm", "-q", projectFile) }, "run project-discovery first. spl init does that"},
		"a PROJECT.md that nobody approved": {func(r repo) { r.edit("- Status: APPROVED", "- Status: PROPOSED") },
			projectFile + ":3: the Status is PROPOSED, not APPROVED"},
		"an approval that is not in Git": {func(r repo) { r.edit("## Settings", "## Settings\n") }, projectFile + ": not as in the last commit"},
		"a protected branch": {func(r repo) {
			r.edit("- Base branch: main", "- Base branch: main\n- Protected branches: next, release/*")
			r.git("commit", "-qam", "protect")
			r.git("switch", "-qc", "release/1")
		}, projectFile + ":10: release/1 is a protected branch"},
		"a changed file": {func(r repo) { r.write("bill.go", "package bill\n") }, "uncommitted changes: bill.go"},
		"a staged file": {func(r repo) {
			r.write("tip.go", "package bill\n")
			r.git("add", "tip.go")
		}, "uncommitted changes: tip.go"},
		"scripts that are not in Git": {func(r repo) {
			r.git("rm", "-q", "--cached", checkScript, reportScript)
			r.git("commit", "-qm", "without scripts")
		}, checkScript + ": not as in the last commit. Commit it first; " + reportScript + ": not as in the last commit"},
		"no branch":      {func(r repo) { r.git("switch", "-q", "--detach") }, "HEAD is on no branch"},
		"no base branch": {func(r repo) { r.edit("- Base branch: main", "- Base branch: trunk"); r.git("commit", "-qam", "trunk") }, "there is no base branch trunk"},
	} {
		t.Run(name, func(t *testing.T) {
			r := onMain(t)
			test.before(r)
			before := r.where()
			if plan, err := app.PlanFeature(t.Context(), r.root); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the plan is %+v and the error %v, want one with %q", plan, err, test.want)
			}
			same(t, r.where(), before)
		})
	}
}

// Git takes no file behind a link, so the feature has its real place.
func TestAFeatureBehindALinkOfTheProject(t *testing.T) {
	r := onMain(t)
	r.write("docs/README.md", "ours\n")
	r.link("docs", filepath.Join(r.root, "work"))
	r.edit("- Features: "+featuresDirectory, "- Features: work/features")
	r.git("add", "-A")
	r.git("commit", "-qm", "another place")
	same(t, r.makes(bills).Directory, "docs/features/"+bills)
	same(t, read(t, r.root, "").Feature, "docs/features/"+bills)
}

// What was right when the person began to type can be wrong by now.
func TestNamesThatNoFeatureGets(t *testing.T) {
	r := onMain(t)
	plan := r.plans()
	for _, name := range []string{"", "Bill", "a_bill", "-bill", "bill-", "a--bill", "../bill", "a/bill", "a bill", "bill\n", "bíll", "."} {
		r.makesNone(plan, name, "is no name for a feature")
	}
	r.makesNone(plan, "tips", "there is "+goTips+" already")
	r.makesNone(plan, "x", "a branch named 'feature/x' already exists")
	r.git("branch", billsBranch)
	r.makesNone(plan, bills, "a branch named '"+billsBranch+"' already exists")
	r.git("branch", "-D", billsBranch)
	r.git("update-ref", "refs/remotes/origin/"+billsBranch, "HEAD")
	r.makesNone(plan, bills, "there is origin/"+billsBranch+" already, from somebody else or from another clone")
	r.git("update-ref", "-d", "refs/remotes/origin/"+billsBranch)
	r.write("bill.go", "package bill\n")
	r.makesNone(plan, bills, "uncommitted changes: bill.go")
	r.git("checkout", "--", "bill.go")

	r.edit("- Base branch: main", "- Base branch: main\n- Protected branches: feature/s*")
	r.git("commit", "-qam", "protect")
	r.makesNone(plan, bills, billsBranch+" is a protected branch")
	r.edit("- Protected branches: feature/s*\n", "")
	r.write(".gitignore", featuresDirectory+"/split*\n")
	r.git("add", "-A")
	r.git("commit", "-qm", "ignore")
	r.makesNone(plan, bills, "Git ignores "+billsPlace+"/REQUIREMENTS.md")
}

// The setting comes from a file of the project, which somebody else can have written.
func TestAFeatureStaysInTheProject(t *testing.T) {
	outside := t.TempDir()
	for name, change := range map[string]func(r repo) (features string){
		"a path": func(repo) string { return "../elsewhere" },
		"a link": func(r repo) string {
			r.link(outside, filepath.Join(r.root, "work"))
			return "work/features"
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := onMain(t)
			r.edit("- Features: "+featuresDirectory, "- Features: "+change(r))
			r.git("add", "-A")
			r.git("commit", "-qm", "another place")
			r.makesNone(r.plans(), bills, "is outside of the project")
			if left, err := os.ReadDir(outside); err != nil || len(left) > 0 {
				t.Errorf("the other directory has %v, %v", left, err)
			}
		})
	}
}

// The new branch would have that commit too, and nobody would look at it there.
func TestNothingStartsOverACommitOfTheAgent(t *testing.T) {
	k := newTalk(t, testagent.Step{Commits: true})
	k.says(request)
	if _, err := app.PlanFeature(t.Context(), k.root); err == nil || !strings.Contains(err.Error(), seen) {
		t.Errorf("a feature: the error is %v, want one with %q", err, seen)
	}
	if _, err := app.StartDiscovery(t.Context(), k.root, ""); err == nil || !strings.Contains(err.Error(), seen) {
		t.Errorf("project-discovery: the error is %v, want one with %q", err, seen)
	}
}

func TestNoFeatureBesideASession(t *testing.T) {
	k := newTalk(t, testagent.Step{Hangs: true})
	turn, err := k.Send(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Stop()
	k.waits()
	if _, err := app.PlanFeature(t.Context(), k.root); err == nil || !strings.Contains(err.Error(), "another session is still running") {
		t.Errorf("the error is %v", err)
	}
}
