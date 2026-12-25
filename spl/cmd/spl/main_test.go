package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
