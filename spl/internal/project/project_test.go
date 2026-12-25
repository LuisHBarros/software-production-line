package project_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const variable = "PRODUCTION_LINE_DIR"

// framework is the root of this repository.
const framework = "../../.."

// lib calls a function of scripts/lib.sh in the root of a project, as the scripts do. It returns
// what the function prints, and its error message if it fails.
func lib(t *testing.T, root string, call ...string) (out, problem string) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(framework, "scripts", "lib.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{"-c", `. "$0"; "$@"`, script}, call...)...)
	cmd.Dir = root
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatalf("cannot start bash: %v", err)
	}
	problem = strings.TrimSuffix(stderr.String(), "\n")
	if (err != nil) != (problem != "") {
		t.Fatalf("lib.sh %q: %v, stderr %q", call, err, problem)
	}
	return strings.TrimSuffix(stdout.String(), "\n"), problem
}

// message is the text of an error, and empty without one.
func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// write makes a file of a project, with its directories.
func write(t *testing.T, root, path, text string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindSearchesInTheOrderOfTheScripts(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "PROJECT.md", "")
	for name, test := range map[string]struct {
		files []string
		value string // of the variable, where ROOT is the root of the project
		want  string
	}{
		"production-line":             {files: []string{".production-line/PROJECT.md"}, want: ".production-line"},
		"docs":                        {files: []string{"docs/PROJECT.md"}, want: "docs"},
		"production-line before docs": {files: []string{"docs/PROJECT.md", ".production-line/PROJECT.md"}, want: ".production-line"},
		"a directory without it":      {files: []string{".production-line/other.md", "docs/PROJECT.md"}, want: "docs"},
		"a directory with its name":   {files: []string{".production-line/PROJECT.md/x", "docs/PROJECT.md"}, want: "docs"},
		"the variable first":          {files: []string{".production-line/PROJECT.md", "tools/line/PROJECT.md"}, value: "tools/line", want: "tools/line"},
		"the variable with a slash":   {files: []string{"tools/line/PROJECT.md"}, value: "tools/line/", want: "tools/line"},
		"the variable with the root":  {files: []string{"tools/line/PROJECT.md"}, value: "ROOT/tools/line", want: "tools/line"},
		"the variable outside":        {files: []string{"docs/PROJECT.md"}, value: outside, want: outside},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for _, file := range test.files {
				write(t, root, file, "")
			}
			t.Setenv(variable, strings.Replace(test.value, "ROOT", root, 1))

			found, err := project.Find(root)
			if err != nil {
				t.Fatal(err)
			}
			if found.Dir != test.want {
				t.Errorf("found %q, want %q", found.Dir, test.want)
			}
			if out, problem := lib(t, root, "project_dir"); out != found.Dir {
				t.Errorf("found %q, but lib.sh %q %s", found.Dir, out, problem)
			}
		})
	}
}

func TestFindFailsAsTheScriptsDo(t *testing.T) {
	for name, test := range map[string]struct{ value, want string }{
		"nowhere":                   {"", "no PROJECT.md in .production-line/ or docs/: run project-discovery first"},
		"not where the variable is": {"empty/", "no PROJECT.md in empty, the value of PRODUCTION_LINE_DIR"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "empty/other.md", "")
			if test.value != "" {
				// Going on with it would hide a mistake in the variable.
				write(t, root, "docs/PROJECT.md", "")
			}
			t.Setenv(variable, test.value)

			_, err := project.Find(root)
			if message(err) != test.want {
				t.Errorf("the error %q, want %q", message(err), test.want)
			}
			if _, problem := lib(t, root, "project_dir"); problem != message(err) {
				t.Errorf("the error %q, but lib.sh says %q", message(err), problem)
			}
		})
	}
}

// settingLine has the key of a line that can be a setting.
var settingLine = regexp.MustCompile(`(?m)^- ([A-Z][A-Za-z ]*):`)

// keys are the settings that the template has, or that the PROJECT.md of a project has.
func keys(t *testing.T, file string) []string {
	t.Helper()
	var found []string
	for _, path := range []string{filepath.Join(framework, "templates", "PROJECT.md"), file} {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range settingLine.FindAllStringSubmatch(string(text), -1) {
			found = append(found, match[1])
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func TestSettingsOfTheFixtures(t *testing.T) {
	for stack, want := range map[string]struct {
		dir, check string
		gates      []string
	}{
		"go":         {".production-line", ".production-line/check.sh", []string{"go.mod", ".production-line/check.sh"}},
		"python":     {"docs", "scripts/check.sh", []string{"pyproject.toml", "scripts/"}},
		"typescript": {".production-line", ".production-line/check.sh", []string{"package.json", ".production-line/check.sh"}},
	} {
		t.Run(stack, func(t *testing.T) {
			found, err := project.Find(testrepo.New(t, stack))
			if err != nil {
				t.Fatal(err)
			}
			if found.Dir != want.dir {
				t.Errorf("found %q, want %q", found.Dir, want.dir)
			}
			if check, err := found.Setting("Check"); check != want.check || err != nil {
				t.Errorf("Check is %q, %v, want %q", check, err, want.check)
			}
			if gates, err := found.List("Gate paths"); !slices.Equal(gates, want.gates) || err != nil {
				t.Errorf("Gate paths are %q, %v, want %q", gates, err, want.gates)
			}
		})
	}
}

// sameAsTheScripts compares a setting and its items with what lib.sh reads, and returns if the
// project has it.
func sameAsTheScripts(t *testing.T, root string, found *project.Project, key string) bool {
	t.Helper()
	value, err := found.Setting(key)
	out, problem := lib(t, root, "setting", key)
	if value != out || message(err) != problem {
		t.Errorf("%s is %q, %q, but lib.sh reads %q, %q", key, value, message(err), out, problem)
	}
	if err != nil {
		return false
	}
	items, err := found.List(key)
	out, _ = lib(t, root, "items", value)
	if err != nil || strings.Join(items, "\n") != out {
		t.Errorf("the items of %s are %q, %v, but lib.sh has %q", key, items, err, out)
	}
	return true
}

func TestEverySettingOfTheFixturesIsWhatTheScriptsRead(t *testing.T) {
	for _, stack := range []string{"go", "python", "typescript"} {
		t.Run(stack, func(t *testing.T) {
			root := testrepo.New(t, stack)
			found, err := project.Find(root)
			if err != nil {
				t.Fatal(err)
			}
			present := 0
			for _, key := range keys(t, filepath.Join(root, found.Dir, "PROJECT.md")) {
				if sameAsTheScripts(t, root, found, key) {
					present++
				}
			}
			if present < 11 {
				t.Errorf("only %d settings were compared", present)
			}
		})
	}
}

func TestSettingReadsALineAsTheScriptsDo(t *testing.T) {
	const missing = "docs/PROJECT.md: the setting Check is missing"
	for name, test := range map[string]struct{ text, want, problem string }{
		"spaces":                   {text: "- Check:   ./check.sh --all  src \t\n", want: "./check.sh --all  src"},
		"no space":                 {text: "- Check:make\n", want: "make"},
		"backticks":                {text: "- Check: `make check`, ` x`\n", want: "make check,  x"},
		"spaces in backticks":      {text: "- Check: ` make `\n", want: "make"},
		"other characters":         {text: `- Check: tool --url=http://host:80/a#b --x=\n&1` + "\n", want: `tool --url=http://host:80/a#b --x=\n&1`},
		"Windows line breaks":      {text: "- Check: make\r\n- Other: x\r\n", want: "make"},
		"no line break at the end": {text: "- Check: make", want: "make"},
		"a similar key":            {text: "- Check timeout: 5m\n- Check: make\n", want: "make"},
		"a line that is indented":  {text: "  - Check: other\n- Check: make\n", want: "make"},
		"the first line":           {text: "- Check: make\n- Check: other\n", want: "make"},
		"a part in brackets":       {text: "- Check: <a> b\n", want: "<a> b"},
		"a long line":              {text: "- Check: " + strings.Repeat("x", 100_000) + "\n", want: strings.Repeat("x", 100_000)},
		"no line":                  {text: "- Checks: make\n", problem: missing},
		"no value":                 {text: "- Check: ``\n", problem: missing},
		"a placeholder":            {text: "- Check: `<command>`\n", problem: missing},
		"a placeholder first":      {text: "- Check: <command>\n- Check: make\n", problem: missing},
		"an empty file":            {text: "", problem: missing},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "docs/PROJECT.md", test.text)
			t.Setenv(variable, "")

			found, err := project.Find(root)
			if err != nil {
				t.Fatal(err)
			}
			value, err := found.Setting("Check")
			if value != test.want || message(err) != test.problem {
				t.Errorf("read %.80q, %q, want %.80q, %q", value, message(err), test.want, test.problem)
			}
			out, problem := lib(t, root, "setting", "Check")
			if value != out || message(err) != problem {
				t.Errorf("read %.80q, %q, but lib.sh %.80q, %q", value, message(err), out, problem)
			}
		})
	}
}

func TestListSplitsOnCommas(t *testing.T) {
	for name, test := range map[string]struct {
		value   string
		want    []string
		problem string
	}{
		"one item":          {value: "make", want: []string{"make"}},
		"spaces":            {value: "*_test.go,testdata/ ,  my files/*", want: []string{"*_test.go", "testdata/", "my files/*"}},
		"backticks":         {value: "`Makefile`, `ci/*.yml`", want: []string{"Makefile", "ci/*.yml"}},
		"items without any": {value: ",a,, ,b,", want: []string{"a", "b"}},
		"only commas":       {value: ", ,"},
		"no value":          {value: "", problem: "docs/PROJECT.md: the setting Sources is missing"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "docs/PROJECT.md", "- Sources: "+test.value+"\n")
			t.Setenv(variable, "")

			found, err := project.Find(root)
			if err != nil {
				t.Fatal(err)
			}
			items, err := found.List("Sources")
			if !slices.Equal(items, test.want) || message(err) != test.problem {
				t.Errorf("read %q, %q, want %q, %q", items, message(err), test.want, test.problem)
			}
			value, _ := lib(t, root, "optional_setting", "Sources", "")
			if out, _ := lib(t, root, "items", value); strings.Join(items, "\n") != out {
				t.Errorf("read %q, but lib.sh %q", items, out)
			}
		})
	}
}

// The scripts read the file for each setting, so a change counts at once.
func TestSettingReadsTheFileAsItIsNow(t *testing.T) {
	root := t.TempDir()
	write(t, root, "docs/PROJECT.md", "- Status: PROPOSED\n")
	t.Setenv(variable, "")
	found, err := project.Find(root)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "docs/PROJECT.md", "- Status: APPROVED\n")
	if status, err := found.Setting("Status"); status != "APPROVED" || err != nil {
		t.Errorf("read %q, %v, want APPROVED", status, err)
	}
	if err := os.Remove(filepath.Join(root, "docs", "PROJECT.md")); err != nil {
		t.Fatal(err)
	}
	if status, err := found.Setting("Status"); err == nil {
		t.Errorf("read %q from a file that is gone", status)
	}
}

func TestTextIsTheFileThatFindFound(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "PROJECT.md", "outside\n")
	for name, test := range map[string]struct{ value, file, text string }{
		"in the project":      {"", "docs/PROJECT.md", "# Project\n- Status: APPROVED"},
		"outside the project": {outside, outside + "/PROJECT.md", "outside\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "docs/PROJECT.md", "# Project\n- Status: APPROVED")
			t.Setenv(variable, test.value)
			p, err := project.Find(root)
			if err != nil {
				t.Fatal(err)
			}
			file, text, err := p.Text()
			if err != nil || file != test.file || text != test.text {
				t.Errorf("read %q, %q and %v, want %q and %q", file, text, err, test.file, test.text)
			}
		})
	}
}

func TestTextOfAFileThatIsGone(t *testing.T) {
	t.Setenv(variable, "")
	root := t.TempDir()
	write(t, root, "docs/PROJECT.md", "")
	p, err := project.Find(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "docs/PROJECT.md")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Text(); !os.IsNotExist(err) {
		t.Errorf("the error is %v, want that there is no such file", err)
	}
}
