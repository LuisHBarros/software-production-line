package main_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const variable = "SPL_FRAMEWORK_DIR"

// build compiles spl with these flags of go build, and returns the path of the program.
func build(t *testing.T, flags ...string) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "spl")
	args := append([]string{"build", "-buildvcs=true", "-o", program}, flags...)
	if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return program
}

// run starts the program far from the clone, with SPL_FRAMEWORK_DIR set to directory, or not set
// if that is empty.
func run(t *testing.T, program, directory string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	return runIn(t, t.TempDir(), program, directory, args...)
}

// runIn does the same in this working directory.
func runIn(t *testing.T, working, program, directory string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = working
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, variable+"=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	if directory != "" {
		cmd.Env = append(cmd.Env, variable+"="+directory)
	}
	var out, problems strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &problems
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		t.Fatalf("cannot start spl: %v", err)
	}
	return out.String(), problems.String(), cmd.ProcessState.ExitCode()
}

// versionLine is the first line that spl version must print. The module has no release, so the
// commit is the version, and it says if there were changes on top.
func versionLine(t *testing.T) string {
	t.Helper()
	line := "spl devel-" + git(t, "rev-parse", "HEAD")[:12]
	if git(t, "status", "--porcelain") != "" {
		line += "+dirty"
	}
	return line + "\n"
}

func git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// framework makes a directory that has the loop.
func framework(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "scripts", "ralph.sh"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return directory
}

func TestVersionNamesTheCloneItWasBuiltFrom(t *testing.T) {
	clone, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	program := build(t)
	stdout, stderr, code := run(t, program, "", "version")
	if want := versionLine(t) + "framework " + clone + "\n"; code != 0 || stdout != want {
		t.Errorf("exit code %d, stdout %q, want 0 and %q\nstderr: %s", code, stdout, want, stderr)
	}
}

func TestVersionPrefersTheVariable(t *testing.T) {
	directory := framework(t)
	program := build(t)
	stdout, stderr, code := run(t, program, directory, "version")
	if want := versionLine(t) + "framework " + directory + "\n"; code != 0 || stdout != want {
		t.Errorf("exit code %d, stdout %q, want 0 and %q\nstderr: %s", code, stdout, want, stderr)
	}
}

// Going on with the clone would hide a mistake in the variable.
func TestVersionRefusesAVariableWithoutAFramework(t *testing.T) {
	directory := t.TempDir()
	program := build(t)
	stdout, stderr, code := run(t, program, directory, "version")
	if want := versionLine(t); code != 1 || stdout != want {
		t.Errorf("exit code %d, stdout %q, want 1 and %q", code, stdout, want)
	}
	if !strings.Contains(stderr, variable) || !strings.Contains(stderr, directory) {
		t.Errorf("stderr %q does not name %s and %s", stderr, variable, directory)
	}
}

// With -trimpath the program does not know its clone, as after the clone was moved.
func TestVersionAsksForTheVariableWithoutAClone(t *testing.T) {
	program := build(t, "-trimpath")
	stdout, stderr, code := run(t, program, "", "version")
	if want := versionLine(t); code != 1 || stdout != want {
		t.Errorf("exit code %d, stdout %q, want 1 and %q", code, stdout, want)
	}
	if !strings.Contains(stderr, "set "+variable) {
		t.Errorf("stderr %q does not say to set %s", stderr, variable)
	}
}

func TestRefusesOtherArguments(t *testing.T) {
	program := build(t)
	for _, args := range [][]string{nil, {"versoin"}, {"version", "more"}} {
		stdout, stderr, code := run(t, program, "", args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: spl version") {
			t.Errorf("spl %q: exit code %d, stdout %q, stderr %q, want 2 and the usage on stderr",
				args, code, stdout, stderr)
		}
	}
}

// The usage text is the one list of the commands, so a new one has to be there and in the README.
func TestTheReadmeHasEveryCommand(t *testing.T) {
	const heading = "\n## The terminal app\n"
	_, section, found := strings.Cut(read(t, "../../../README.md"), heading)
	if !found {
		t.Fatalf("README.md has no section %q", strings.TrimSpace(heading))
	}
	section, _, _ = strings.Cut(section, "\n## ")
	commands := commandsInUsage(t)
	if len(commands) < 7 {
		t.Errorf("the usage text has only the commands %q", commands)
	}
	for _, command := range commands {
		if !strings.Contains(section, "\n- `"+command+"`") {
			t.Errorf("the section has no item for `%s`", command)
		}
	}
}

func TestTheUsageSaysThatAnImportAddsDecisions(t *testing.T) {
	for line := range strings.Lines(usageText(t)) {
		if strings.Contains(line, "spl import ") {
			if !strings.Contains(line, "decisions") {
				t.Errorf("it says only %q", strings.TrimSpace(line))
			}
			return
		}
	}
	t.Error("the usage text has no spl import")
}

func usageText(t *testing.T) string {
	t.Helper()
	_, stderr, _ := run(t, build(t), "")
	return stderr
}

// commandsInUsage are the commands with their arguments, without what the text says about them in brackets.
func commandsInUsage(t *testing.T) []string {
	t.Helper()
	var commands []string
	for line := range strings.Lines(usageText(t)) {
		command, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, "usage: ")), " (")
		if command == "spl" || strings.HasPrefix(command, "spl ") {
			commands = append(commands, command)
		}
	}
	return commands
}

// A file of a project that somebody cloned must not change the terminal, or hide a part of a message there.
func TestPrintsNothingThatATerminalObeys(t *testing.T) {
	program := build(t)
	for name, test := range map[string]struct {
		change func(t *testing.T, project string)
		args   []string
		want   string // on stderr
	}{
		"the reviewed commit": {
			change: func(t *testing.T, project string) {
				gitIn(t, project, "switch", "-q", "-c", "feature/tips")
				write(t, project, tips+"/REVIEW.md", "# Review\n\n- Reviewed commit: \x1b[31mred\n")
			},
			args: []string{"diff", "reviewed", "head"},
			want: "spl: " + tips + "/REVIEW.md:3: there is no commit ?[31mred\n",
		},
		"the base branch": {
			change: func(t *testing.T, project string) {
				const file = ".production-line/PROJECT.md"
				text := read(t, filepath.Join(project, file))
				write(t, project, file, strings.Replace(text, "Base branch: main", "Base branch: \x1b[31mred", 1))
			},
			args: []string{"status", tips},
			want: "spl: there is no base branch ?[31mred, here or in origin\n",
		},
		"an error with several lines": {
			args: []string{"status", "one\r\n\ttwo\u202e"},
			want: "spl: there is no directory one?\n    two? (path from the root of the repository)\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			project := testrepo.New(t, "go")
			if test.change != nil {
				test.change(t, project)
			}
			stdout, stderr, code := runIn(t, project, program, "", test.args...)
			if code != 1 || stdout != "" || stderr != test.want {
				t.Errorf("exit code %d, stdout %q, stderr %q, want 1 and %q on stderr", code, stdout, stderr, test.want)
			}
		})
	}
}

func TestVersionPrintsNothingThatATerminalObeys(t *testing.T) {
	program := build(t)
	directory := filepath.Join(t.TempDir(), "red\x1b[31m\nline")
	if err := os.Rename(framework(t), directory); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run(t, program, directory, "version")
	if want := "/red?[31m?line\n"; code != 0 || stderr != "" || !strings.HasSuffix(stdout, want) {
		t.Errorf("exit code %d, stdout %q, stderr %q, want 0 and %q at the end", code, stdout, stderr, want)
	}
}

func TestLoopWarnsWithNothingThatATerminalObeys(t *testing.T) {
	program := build(t)
	project := filepath.Join(t.TempDir(), "red\x1b[31m")
	if err := os.Rename(quick(t), project); err != nil {
		t.Fatal(err)
	}
	write(t, project, ".git/spl", "") // so spl cannot make its directory
	got := starts(t, project, program, "loop", "--agent", player(t, "work"), tips)
	if got.code != 0 || !strings.HasPrefix(got.stderr, "spl: warning: ") || !strings.Contains(got.stderr, "red?[31m/.git/spl") {
		t.Errorf("exit code %d, stderr %q, want 0 and a warning with the path", got.code, got.stderr)
	}
	expectNothingObeyed(t, got.stderr)
}

// The path of the usage file is in the Git directory, and in a submodule a cloned repository names that one.
func TestASessionOfTheLoopWarnsWithNothingThatATerminalObeys(t *testing.T) {
	program := build(t)
	project := filepath.Join(t.TempDir(), "red\x1b[31m")
	if err := os.Rename(quick(t), project); err != nil {
		t.Fatal(err)
	}
	installs(t, "claude", `work; for f in .git/spl/usage-*/usage.jsonl; do rm -r "$f"; mkdir "$f"; done`)
	got := starts(t, project, program, "loop", "--agent", "claude", tips, "1")
	const warning = "spl: warning: the tokens and the cost of this session are unknown: open "
	// The loop prints what its sessions print, also their stderr, on stdout.
	if got.code != 0 || strings.Count(got.stdout, warning) != 2 || strings.Count(got.stdout, "red?[31m/.git/spl/usage-") != 2 {
		t.Errorf("exit code %d, stdout %q, want 0 and a warning with the path from both sessions", got.code, got.stdout)
	}
	expectNothingObeyed(t, got.stdout)
}

// Git allows these characters in the name of a branch.
func TestDiffNamesACommitWithNothingThatATerminalObeys(t *testing.T) {
	program := build(t)
	project := testrepo.New(t, "go")
	const branch = "feature/a\u009bb\u202ec"
	gitIn(t, project, "branch", branch)
	for want, args := range map[string][2]string{
		"Nothing differs between feature/a?b?c and HEAD\n": {branch, "head"},
		"Nothing differs between HEAD and feature/a?b?c\n": {"head", branch},
	} {
		if got := succeeds(t, project, program, "diff", args[0], args[1]); got != want {
			t.Errorf("stdout is %q, want %q", got, want)
		}
	}
}

// A program that reads the JSON still gets every text as it is.
func TestStatusInJSONHasNothingThatATerminalObeys(t *testing.T) {
	const branch, title = "feature/a\u009bb\u202ec", "bill\x7f \x1b[31m é料😀\u2028<&>"
	program := build(t)
	project := testrepo.New(t, "go")
	gitIn(t, project, "switch", "-q", "-c", branch)
	write(t, project, ".production-line/PROJECT.md", "# Project — "+title+"\n\n- Status: PROPOSED\n")
	out := succeeds(t, project, program, "status", "--json")
	expectNothingObeyed(t, out)
	var status app.Status
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("%v in\n%s", err, out)
	}
	expect(t, "branch", status.Branch, branch)
	expect(t, "project", status.Project, title)
}

// expectNothingObeyed allows only the line breaks.
func expectNothingObeyed(t *testing.T, printed string) {
	t.Helper()
	for _, char := range printed {
		if char != '\n' && (unicode.IsControl(char) || unicode.Is(unicode.Bidi_Control, char)) {
			t.Errorf("it prints %U in %q", char, printed)
			return
		}
	}
}
