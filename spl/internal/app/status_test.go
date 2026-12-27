package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// The Go fixture has one feature, and its first open task is T01.
const (
	projectFile = ".production-line/PROJECT.md"
	features    = ".production-line/features"
	tips        = features + "/tips"
)

// repo is a project in a throwaway repository.
type repo struct {
	*testing.T
	root string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	return repo{t, testrepo.New(t, "go")}
}

func (r repo) git(args ...string) {
	r.Helper()
	cmd, err := gitx.Command(r.root, args...)
	if err != nil {
		r.Fatal(err)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		r.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func (r repo) write(path, text string) {
	r.Helper()
	path = filepath.Join(r.root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		r.Fatal(err)
	}
}

// edit replaces a text that PROJECT.md has.
func (r repo) edit(old, text string) {
	r.Helper()
	before, err := os.ReadFile(filepath.Join(r.root, projectFile))
	if err != nil {
		r.Fatal(err)
	}
	if !strings.Contains(string(before), old) {
		r.Fatalf("%s has no %q", projectFile, old)
	}
	r.write(projectFile, strings.Replace(string(before), old, text, 1))
}

func (r repo) remove(path string) {
	r.Helper()
	if err := os.RemoveAll(filepath.Join(r.root, path)); err != nil {
		r.Fatal(err)
	}
}

// link makes a symbolic link to a file or directory, and returns its path.
func (r repo) link(to, path string) string {
	r.Helper()
	if err := os.Symlink(to, path); err != nil {
		r.Fatal(err)
	}
	return path
}

func read(t *testing.T, directory, feature string) *app.Status {
	t.Helper()
	status, err := app.ReadStatus(context.Background(), directory, feature)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// open is the next action of the Go fixture, when nothing stops it.
func open() *app.Next {
	return &app.Next{Stage: "2-test", Task: "T01", Reason: tips + "/TASKS.md:10: T01 is open", Blockers: []app.Blocker{}}
}

func TestStatusOfAFeature(t *testing.T) {
	r := newRepo(t)
	same(t, read(t, r.root, tips),
		&app.Status{Project: "bill", Branch: "feature/x", Feature: tips, Next: open(), Features: []string{}})
}

func TestStatusHasTheBlockers(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-q", "main")
	r.write("bill.go", "package bill\n")
	same(t, read(t, r.root, tips).Next.Blockers, []app.Blocker{
		{Kind: "protected", Reason: projectFile + ":9: main is the base branch"},
		{Kind: "changed", Reason: "uncommitted changes: bill.go"},
	})
}

// The last part of the branch is the name of the feature. A branch that only looks like one could be
// for something else, so spl does not guess.
func TestStatusPicksTheFeatureOfTheBranch(t *testing.T) {
	for branch, picked := range map[string]bool{
		"tips":           true,
		"feature/tips":   true,
		"luis/feat/tips": true,
		"feature/tips-2": false,
		"feature/tip":    false,
		"feature/x":      false,
		"tips/more":      false,
	} {
		t.Run(branch, func(t *testing.T) {
			r := newRepo(t)
			r.git("switch", "-q", "-C", branch)
			want := &app.Status{Project: "bill", Branch: branch, Features: []string{tips}}
			if picked {
				want.Feature, want.Next, want.Features = tips, open(), []string{}
			}
			same(t, read(t, r.root, ""), want)
		})
	}
}

// With a tag of the same name, the short name of a branch in Git is longer.
func TestStatusPicksTheFeatureAlsoWithATagOfTheSameName(t *testing.T) {
	r := newRepo(t)
	r.git("switch", "-q", "-c", "tips")
	r.git("tag", "tips")
	status := read(t, r.root, "")
	same(t, []string{status.Branch, status.Feature}, []string{"tips", tips})
}

func TestStatusWithoutABranch(t *testing.T) {
	r := newRepo(t)
	r.git("checkout", "-q", "--detach")
	same(t, read(t, r.root, ""), &app.Status{Project: "bill", Features: []string{tips}})
	same(t, read(t, r.root, tips).Next.Blockers,
		[]app.Blocker{{Kind: "detached", Reason: "HEAD is on no branch. Go back to one first"}})
}

// The setting Features is often a directory that has other things too, such as docs.
func TestStatusListsOnlyFeatures(t *testing.T) {
	r := newRepo(t)
	r.edit("- Features: "+features, "- Features: ./docs/")
	r.write("docs/README.md", "")
	r.write("docs/images/logo.svg", "")
	r.write("docs/planned/PLAN.md", "")
	r.write("docs/asked/REQUIREMENTS.md", "")
	r.write("docs/component/REVIEW.md", "")
	r.write("docs/broken/TASKS.md", "")
	r.write("docs/deep/er/PLAN.md", "")
	same(t, read(t, r.root, "").Features, []string{"docs/asked", "docs/broken", "docs/component", "docs/planned"})
}

func TestStatusWithoutAnyFeature(t *testing.T) {
	r := newRepo(t)
	r.remove(features)
	same(t, read(t, r.root, ""), &app.Status{Project: "bill", Branch: "feature/x", Features: []string{}})
}

// Until PROJECT.md is approved, that comes first for every feature, and there may be none yet.
func TestStatusNeedsNoFeatureBeforeTheProjectIsApproved(t *testing.T) {
	t.Run("not approved", func(t *testing.T) {
		r := newRepo(t)
		r.edit("- Status: APPROVED", "- Status: PROPOSED")
		same(t, read(t, r.root, ""), &app.Status{Project: "bill", Branch: "feature/x", Features: []string{},
			Next: &app.Next{Stage: "decide", Blockers: []app.Blocker{},
				Reason: projectFile + ":3: the Status is PROPOSED, not APPROVED", File: projectFile, Of: "Status"}})
	})
	t.Run("missing", func(t *testing.T) {
		r := newRepo(t)
		r.remove(projectFile)
		same(t, read(t, r.root, ""), &app.Status{Project: "project", Branch: "feature/x", Features: []string{},
			Next: &app.Next{Stage: "project-discovery", Blockers: []app.Blocker{},
				Reason: "no PROJECT.md in .production-line/ or docs/: run project-discovery first"}})
	})
}

// A path that is not the one that Git knows would make every file look as if it was not committed.
func TestStatusFindsTheFeatureByEveryPath(t *testing.T) {
	type paths struct{ directory, feature string }
	for name, arrange := range map[string]func(r repo) paths{
		"from the root":            func(r repo) paths { return paths{r.root, tips} },
		"with dots and a slash":    func(r repo) paths { return paths{r.root, "./.production-line/../" + tips + "/"} },
		"absolute":                 func(r repo) paths { return paths{r.root, filepath.Join(r.root, tips)} },
		"from a directory below":   func(r repo) paths { return paths{filepath.Join(r.root, tips), tips} },
		"through a link to a part": func(r repo) paths { r.link(tips, filepath.Join(r.root, "now")); return paths{r.root, "now"} },
		"the root is a link, the feature is not": func(r repo) paths {
			return paths{r.link(r.root, filepath.Join(r.TempDir(), "link")), filepath.Join(r.root, tips)}
		},
		"the feature is a link, the root is not": func(r repo) paths {
			return paths{r.root, filepath.Join(r.link(r.root, filepath.Join(r.TempDir(), "link")), tips)}
		},
		"both are links": func(r repo) paths {
			link := r.link(r.root, filepath.Join(r.TempDir(), "link"))
			return paths{link, filepath.Join(link, tips)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			from := arrange(r)
			status := read(t, from.directory, from.feature)
			same(t, status.Feature, tips)
			same(t, status.Next, open())
		})
	}
}

// The loop asks Git for this path as it is, so that spl has to say the same as Git.
func TestStatusWithTheDirectoryOfTheProject(t *testing.T) {
	for directory, committed := range map[string]bool{
		".production-line": true, "./.production-line/": true, ".production-line/../.production-line": false,
	} {
		t.Run(directory, func(t *testing.T) {
			r := newRepo(t)
			t.Setenv("PRODUCTION_LINE_DIR", directory)
			cmd, err := gitx.Command(r.root, "cat-file", "-e", "HEAD:"+strings.TrimSuffix(directory, "/")+"/PROJECT.md")
			if err != nil {
				t.Fatal(err)
			}
			if git := cmd.Run() == nil; git != committed {
				t.Fatalf("Git finds the file: %t, want %t", git, committed)
			}
			if got := len(read(t, r.root, tips).Next.Blockers) == 0; got != committed {
				t.Errorf("without a blocker: %t, want %t", got, committed)
			}
		})
	}
}

// The setting Features can lead through a link too.
func TestStatusPicksAFeatureBehindALink(t *testing.T) {
	r := newRepo(t)
	r.link(features, filepath.Join(r.root, "work"))
	r.edit("- Features: "+features, "- Features: work")
	r.git("commit", "-qam", "docs: another directory")
	r.git("switch", "-q", "-c", "feature/tips")
	status := read(t, r.root, "")
	same(t, status.Feature, tips)
	same(t, status.Next, open())
}

// A feature can itself be a link, as for ralph.sh. A link that leads to no directory of the project is
// none. The branch feature/more-tips also has no feature, although it ends like one.
func TestStatusFindsAFeatureThatIsALink(t *testing.T) {
	r := newRepo(t)
	r.write("real/PLAN.md", "# Plan\n\n- Status: PROPOSED\n")
	for name, to := range map[string]string{
		"linked":  filepath.Join(r.root, "real"),
		"file":    filepath.Join(r.root, "real/PLAN.md"),
		"broken":  filepath.Join(r.root, "gone"),
		"outside": t.TempDir(),
	} {
		r.link(to, filepath.Join(r.root, features, name))
	}
	r.git("switch", "-q", "-c", "feature/more-tips")
	same(t, read(t, r.root, ""), &app.Status{Project: "bill", Branch: "feature/more-tips",
		Features: []string{features + "/linked", tips}})

	r.git("switch", "-q", "-c", "feature/linked")
	same(t, read(t, r.root, ""), &app.Status{Project: "bill", Branch: "feature/linked", Feature: "real",
		Features: []string{}, Next: &app.Next{Stage: "1-plan", Blockers: []app.Blocker{},
			Reason: "real/TASKS.md: there are no tasks"}})
}

func TestStatusTakesTheNameFromTheTitle(t *testing.T) {
	for title, want := range map[string]string{
		"# Project — my shop":  "my shop",
		"# Project — `shop` ":  "shop",
		"# Project — <name>":   "project", // the name of the directory
		"# Project":            "project",
		"# Something — else":   "project",
		"\n\n# Project — late": "late",
	} {
		t.Run(title, func(t *testing.T) {
			r := newRepo(t)
			r.edit("# Project — bill", title)
			same(t, read(t, r.root, tips).Project, want)
		})
	}
}

func TestStatusFails(t *testing.T) {
	for name, test := range map[string]struct {
		change  func(r repo)
		feature string
		want    string
	}{
		"no such directory": {feature: features + "/tpis", want: "there is no directory " + features + "/tpis"},
		"a file":            {feature: tips + "/PLAN.md", want: "there is no directory " + tips + "/PLAN.md"},
		"the root":          {feature: ".", want: "there is no directory . "},
		"outside":           {feature: "..", want: "there is no directory .. "},
		"no setting Features": {
			change: func(r repo) { r.edit("- Features: "+features+"\n", "") },
			want:   projectFile + ": the setting Features is missing",
		},
		"no repository": {
			change: func(r repo) { r.remove(".git") },
			want:   "not a git repository",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			if test.change != nil {
				test.change(r)
			}
			status, err := app.ReadStatus(context.Background(), r.root, test.feature)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %+v and the error %v, want an error with %q", status, err, test.want)
			}
		})
	}
}

func TestStatusStopsWithItsContext(t *testing.T) {
	r := newRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, feature := range []string{"", tips} {
		if _, err := app.ReadStatus(ctx, r.root, feature); !errors.Is(err, context.Canceled) {
			t.Errorf("feature %q: the error is %v, want %v", feature, err, context.Canceled)
		}
	}
}
