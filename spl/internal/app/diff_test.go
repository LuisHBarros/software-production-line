package app_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

const goneCommit = "0123456789abcdef0123456789abcdef01234567"

// output is what Git prints.
func (r repo) output(args ...string) string {
	r.Helper()
	cmd, err := gitx.Command(r.root, args...)
	if err != nil {
		r.Fatal(err)
	}
	out, err := cmd.Output()
	if err != nil {
		r.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// commit commits everything, and returns the SHA.
func (r repo) commit(message string) string {
	r.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.output("rev-parse", "HEAD")
}

// fixed is the Go fixture on the branch of its feature, with a fix and a verification of a commit
// that is gone.
func fixed(t *testing.T) (project repo, fix string) {
	t.Helper()
	project = newRepo(t)
	project.git("switch", "-qc", "feature/tips")
	fix = project.commit("fix\n\nProduction-Line: tips/FIX-001 fix")
	project.write(tips+"/VERIFICATION.md", "# Verification\n\n- Verified commit: "+goneCommit+"\n")
	return project, fix
}

func expect[T any](t *testing.T, got, want T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestReadPoints(t *testing.T) {
	project, fix := fixed(t)
	base := project.output("rev-parse", "main")
	want := []app.Point{
		{Name: "merge-base", Label: "Merge base", SHA: base},
		{Name: "reviewed", Label: "Reviewed commit", SHA: project.output("rev-parse", "main~1")},
		{Name: "verified", Label: "Verified commit",
			Problem: tips + "/VERIFICATION.md:3: there is no commit " + goneCommit},
		{Name: "FIX-001", Label: "FIX-001", SHA: fix},
		{Name: "head", Label: "HEAD", SHA: fix},
		{Name: "worktree", Label: "Worktree"},
	}
	for _, directory := range []string{project.root, filepath.Join(project.root, tips)} {
		got, err := app.ReadPoints(t.Context(), directory, tips)
		expect(t, got, want, err)
	}
}

func TestReadPointsOfAFeatureThatIsNotThere(t *testing.T) {
	project := newRepo(t)
	if _, err := app.ReadPoints(t.Context(), project.root, "typo"); err == nil ||
		!strings.Contains(err.Error(), "there is no directory typo") {
		t.Errorf("the error is %v", err)
	}
}

func TestFindPoints(t *testing.T) {
	project, fix := fixed(t)
	base := project.output("rev-parse", "main")
	for name, test := range map[string]struct {
		name string
		want app.Point
	}{
		"point":         {"merge-base", app.Point{Name: "merge-base", Label: "Merge base", SHA: base}},
		"fix":           {"FIX-001", app.Point{Name: "FIX-001", Label: "FIX-001", SHA: fix}},
		"small letters": {"fix-001", app.Point{Name: "FIX-001", Label: "FIX-001", SHA: fix}},
		"capitals":      {"HEAD", app.Point{Name: "head", Label: "HEAD", SHA: fix}},
		"worktree":      {"worktree", app.Point{Name: "worktree", Label: "Worktree"}},
		"branch":        {"main", app.Point{Name: "main", Label: "main", SHA: base}},
		"commit":        {fix[:10], app.Point{Name: fix[:10], Label: fix[:10], SHA: fix}},
		"revision":      {"HEAD~1", app.Point{Name: "HEAD~1", Label: "HEAD~1", SHA: base}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := app.FindPoints(t.Context(), project.root, test.name)
			expect(t, got, []app.Point{test.want}, err)
		})
	}
	got, err := app.FindPoints(t.Context(), project.root, "head", "merge-base")
	expect(t, got, []app.Point{{Name: "head", Label: "HEAD", SHA: fix},
		{Name: "merge-base", Label: "Merge base", SHA: base}}, err)
}

// Without a feature there is no review and no fix, but the other points do not need one.
func TestFindPointsWithoutAFeature(t *testing.T) {
	project := newRepo(t) // its branch is feature/x
	head := project.commit("work")
	base := project.output("rev-parse", "main")
	got, err := app.FindPoints(t.Context(), project.root, "merge-base", "head", "worktree", "main")
	expect(t, got, []app.Point{
		{Name: "merge-base", Label: "Merge base", SHA: base},
		{Name: "head", Label: "HEAD", SHA: head},
		{Name: "worktree", Label: "Worktree"},
		{Name: "main", Label: "main", SHA: base},
	}, err)

	// A project that spl knows nothing about has commits too.
	project.remove(".production-line")
	got, err = app.FindPoints(t.Context(), project.root, "head", "worktree", "main")
	expect(t, got, []app.Point{
		{Name: "head", Label: "HEAD", SHA: head},
		{Name: "worktree", Label: "Worktree"},
		{Name: "main", Label: "main", SHA: base},
	}, err)
}

func TestFindPointsSaysWhyNot(t *testing.T) {
	project, fix := fixed(t)
	again := project.commit("fix\n\nProduction-Line: tips/FIX-001 fix")
	for name, wants := range map[string][]string{
		"typo":     {"there is no point or commit typo", "merge-base, reviewed, verified, FIX-001, head, worktree"},
		"-p":       {"there is no point or commit -p"},
		"verified": {"VERIFICATION.md:3: there is no commit " + goneCommit},
		"FIX-001":  {"FIX-001 is more than one commit", fix[:7], again[:7]},
	} {
		t.Run(name, func(t *testing.T) { refuses(t, project, name, wants...) })
	}

	project.git("switch", "-qc", "feature/other")
	refuses(t, project, "reviewed", "there is no point or commit reviewed", "the branch names no feature",
		"merge-base, head, worktree")
	project.remove(".production-line")
	refuses(t, project, "merge-base", "PROJECT.md")
}

func refuses(t *testing.T, project repo, name string, wants ...string) {
	t.Helper()
	_, err := app.FindPoints(t.Context(), project.root, name)
	for _, want := range wants {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the error about %s is %v, want %q in it", name, err, want)
		}
	}
}

// compared makes two commits of these files, and compares them.
func compared(t *testing.T, before, after map[string]string, ignoreSpace bool) []app.File {
	t.Helper()
	project := newRepo(t)
	for name, text := range before {
		project.write(name, text)
	}
	from := app.Point{SHA: project.commit("before")}
	for name := range before {
		if _, ok := after[name]; !ok {
			project.git("rm", "-q", "--", name)
		}
	}
	for name, text := range after {
		project.write(name, text)
	}
	to := app.Point{SHA: project.commit("after")}
	files, err := app.Compare(t.Context(), filepath.Join(project.root, tips), from, to, ignoreSpace)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestCompare(t *testing.T) {
	long := "1\n2\n3\n4\n5\n6\n"
	body := "func f() {\n" + strings.Repeat("\n", 5)
	got := compared(t, map[string]string{"a.go": "func a() {\n\told\n}\n", "b": long, "f.go": body + "}\n"},
		map[string]string{"a.go": "func a() {\n\tnew\n}", "c": long, "d.bin": "\x00", "f.go": body + "x\n}\n"}, false)
	expect(t, got, []app.File{
		{Change: "modified", Old: "a.go", New: "a.go", OldMode: "100644", NewMode: "100644", Hunks: []app.Hunk{{
			OldStart: 1, OldLines: 3, NewStart: 1, NewLines: 3, Lines: []app.Line{
				{Sign: " ", Old: 1, New: 1, Text: "func a() {"},
				{Sign: "-", Old: 2, Text: "    old"},
				{Sign: "-", Old: 3, Text: "}"},
				{Sign: "+", New: 2, Text: "    new"},
				{Sign: "+", New: 3, Text: "}", NoNewline: true},
			}}}},
		{Change: "renamed", Old: "b", New: "c"},
		{Change: "added", New: "d.bin", NewMode: "100644", Binary: true},
		{Change: "modified", Old: "f.go", New: "f.go", OldMode: "100644", NewMode: "100644", Hunks: []app.Hunk{{
			OldStart: 4, OldLines: 4, NewStart: 4, NewLines: 5, Section: "func f() {", Lines: []app.Line{
				{Sign: " ", Old: 4, New: 4},
				{Sign: " ", Old: 5, New: 5},
				{Sign: " ", Old: 6, New: 6},
				{Sign: "+", New: 7, Text: "x"},
				{Sign: " ", Old: 7, New: 8, Text: "}"},
			}}}},
	}, nil)
}

func TestCompareWithoutSpaces(t *testing.T) {
	before, after := map[string]string{"a": "x  y\n"}, map[string]string{"a": "x y\n"}
	if got := compared(t, before, after, false); len(got) != 1 {
		t.Errorf("with spaces %d files differ, want 1", len(got))
	}
	if got := compared(t, before, after, true); len(got) != 0 {
		t.Errorf("without spaces the files differ: %+v", got)
	}
}

func TestCompareWithTheWorktree(t *testing.T) {
	project := newRepo(t)
	project.write("new.txt", "new\n")
	head := app.Point{Name: "head", SHA: project.output("rev-parse", "HEAD")}
	worktree := app.Point{Name: "worktree"}
	for change, points := range map[string][2]app.Point{"added": {head, worktree}, "deleted": {worktree, head}} {
		files, err := app.Compare(t.Context(), project.root, points[0], points[1], false)
		if err != nil || len(files) != 1 || files[0].Change != change {
			t.Errorf("the files are %+v (%v), want one that is %s", files, err, change)
		}
	}
}

func TestCompareRefusesAPointWithAProblem(t *testing.T) {
	project := newRepo(t)
	good := app.Point{SHA: project.output("rev-parse", "HEAD")}
	if _, err := app.Compare(t.Context(), project.root, good, app.Point{Problem: "it is gone"}, false); err == nil ||
		err.Error() != "it is gone" {
		t.Errorf("the error is %v", err)
	}
}

// What a line has besides letters must not move the text or control the terminal.
func TestTextOfALine(t *testing.T) {
	for name, test := range map[string]struct {
		raw  string
		want app.Line
	}{
		"tabs to the next column": {"\ta\tbc\t|", app.Line{Text: "    a   bc  |"}},
		"a tab after wide ones":   {"料\t|", app.Line{Text: "料  |"}},
		"control":                 {"a\x1b[31m\x00\x7f\rb", app.Line{Text: "a^[[31m^@^?^Mb"}},
		"control in Unicode":      {"a\u009b31m", app.Line{Text: "a<U+009B>31m"}},
		"the order of the text":   {"a\u202eb\u2066c", app.Line{Text: "a<U+202E>b<U+2066>c"}},
		"a carriage return":       {"a\r", app.Line{Text: "a", Return: true}},
		"two carriage returns":    {"a\r\r", app.Line{Text: "a^M", Return: true}},
		"not UTF-8":               {"a\xffb", app.Line{Text: "a\ufffdb"}},
		"a family of emoji":       {"👨‍👩‍👧 é", app.Line{Text: "👨‍👩‍👧 é"}},
	} {
		t.Run(name, func(t *testing.T) {
			// Git takes a file with a NUL for a binary one, unless an attribute says no.
			files := compared(t, map[string]string{".gitattributes": "* diff\n"},
				map[string]string{".gitattributes": "* diff\n", "a": test.raw + "\n"}, false)
			if len(files) != 1 || len(files[0].Hunks) != 1 || len(files[0].Hunks[0].Lines) != 1 {
				t.Fatalf("the files are %+v, want one line", files)
			}
			test.want.Sign, test.want.New = "+", 1
			expect(t, files[0].Hunks[0].Lines[0], test.want, nil)
		})
	}
}

func TestEndOfALine(t *testing.T) {
	for want, line := range map[string]app.Line{
		"":                           {Text: "a"},
		"^M":                         {Return: true},
		" (no newline at the end)":   {NoNewline: true},
		"^M (no newline at the end)": {Return: true, NoNewline: true},
	} {
		if got := line.End(); got != want {
			t.Errorf("the end is %q, want %q", got, want)
		}
	}
}

func TestHeadingOfAFile(t *testing.T) {
	hunks := []app.Hunk{{}}
	for want, file := range map[string]app.File{
		"modified a.go":                              {Change: "modified", Old: "a.go", New: "a.go", OldMode: "100644", NewMode: "100644", Hunks: hunks},
		"added a.go":                                 {Change: "added", New: "a.go", NewMode: "100644", Hunks: hunks},
		"deleted a.go":                               {Change: "deleted", Old: "a.go", OldMode: "100644", Hunks: hunks},
		"renamed a.go → b.go":                        {Change: "renamed", Old: "a.go", New: "b.go"},
		"added a.png (binary)":                       {Change: "added", New: "a.png", NewMode: "100644", Binary: true},
		"added a.txt (empty)":                        {Change: "added", New: "a.txt", NewMode: "100644"},
		"deleted a.txt (empty)":                      {Change: "deleted", Old: "a.txt", OldMode: "100644"},
		"added a (link)":                             {Change: "added", New: "a", NewMode: "120000", Hunks: hunks},
		"modified lib (submodule)":                   {Change: "modified", Old: "lib", New: "lib", OldMode: "160000", NewMode: "160000", Hunks: hunks},
		"modified lib (only files in the submodule)": {Change: "modified", Old: "lib", New: "lib"},
		"modified a.sh (mode 100644 → 100755)":       {Change: "modified", Old: "a.sh", New: "a.sh", OldMode: "100644", NewMode: "100755"},
		"renamed a → b (mode 100644 → 100755, binary)": {Change: "renamed", Old: "a", New: "b",
			OldMode: "100644", NewMode: "100755", Binary: true},
		"added a?b?c.go": {Change: "added", New: "a\x1bb\u202ec.go", NewMode: "100644", Hunks: hunks},
	} {
		if got := file.Heading(); got != want {
			t.Errorf("the heading is %q, want %q", got, want)
		}
	}
}

func TestHeadingOfAHunk(t *testing.T) {
	for want, hunk := range map[string]app.Hunk{
		"@@ -1,3 +1,4 @@ func a() {": {OldStart: 1, OldLines: 3, NewStart: 1, NewLines: 4, Section: "func a() {"},
		"@@ -0,0 +1 @@":              {OldStart: 0, OldLines: 0, NewStart: 1, NewLines: 1},
		"@@ -3 +2,0 @@ a?[31m":       {OldStart: 3, OldLines: 1, NewStart: 2, NewLines: 0, Section: "a\x1b[31m"},
	} {
		if got := hunk.Heading(); got != want {
			t.Errorf("the heading is %q, want %q", got, want)
		}
	}
}
