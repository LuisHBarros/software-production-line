package main_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// No secret here is real. They are put together when a test runs, so that no scanner takes them for one.

const mark = "[redacted]"

// logOf is the text of the log of an attempt. It checks that only its owner can read it, and that it is
// with the database and not in a worktree.
func logOf(t *testing.T, project string, attempt store.Attempt) string {
	t.Helper()
	if attempt.LogPath == nil {
		t.Fatalf("%s %s has no log", known(attempt.Task), attempt.Stage)
	}
	directory := filepath.Join(project, ".git", "spl")
	path := filepath.Join(directory, *attempt.LogPath)
	if !strings.HasPrefix(path, directory+"/") {
		t.Errorf("the log is %s, want one in %s", path, directory)
	}
	for file, mode := range map[string]fs.FileMode{path: 0o600, filepath.Dir(path): fs.ModeDir | 0o700} {
		info, err := os.Lstat(file)
		if err != nil {
			t.Fatal(err)
		}
		expect(t, "the mode of "+file, info.Mode(), mode)
	}
	return read(t, path)
}

// stored is everything that spl has in its directory, byte by byte.
func stored(t *testing.T, project string) string {
	t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(filepath.Join(project, ".git", "spl"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		all.WriteString(path + "\n" + read(t, path) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

// The agent prints every kind of secret, also in two pieces and in a line that looks like one of the loop.
// Then it fails, or a secret is the name of a test and gets into the evidence.
func TestLoopStoresNoSecret(t *testing.T) {
	program := build(t)
	token, key := "ghp"+"_"+strings.Repeat("MADEUP", 6), strings.Repeat("MADEUP00", 8)
	bearer, value := strings.Repeat("made-up.", 4), `made "up" & $1/`
	inJSON, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	prints := `printf 'the token is ` + token[:10] + `'; sleep 0.2; echo '` + token[10:] + `'
printf 'ralph: a line with ` + token[:20] + `'; sleep 0.2; echo '` + token[20:] + ` in it'
echo "ralph: the password is $DEPLOY_PASSWORD"
echo '{"password":` + string(inJSON) + `}'
curl() { echo "curl $*"; }; curl -H 'Authorization: Bearer ` + bearer + `' https://example.com
echo '-----BEGIN PRIVATE ` + `KEY-----'; echo ` + key + `; sleep 0.2; echo ` + key + `; echo '-----END PRIVATE ` + `KEY-----'
echo "nothing to hide"
`
	const failed = "FAILED 1 ralph: FAILED T01 2-test: the session failed (exit 3)"
	another(t, `file=$`+eventsVariable+` # which has to be there
[[ ! -e .git/old ]] || unset `+eventsVariable+`
exec "$real" "$@"`)
	for name, test := range map[string]struct {
		script, ending string
		old            bool // the loop writes no events
	}{
		"a session that fails": {script: prints + "exit 3", ending: failed},
		"a rejected Red": {script: prints + `: >"tests/` + token + `"; work`,
			ending: "FAILED 1 ralph: FAILED T01 2-test: red is not valid: a new test did not fail, it is passed: tests/" + mark},
		"an older loop": {script: prints + "exit 3", ending: failed, old: true},
	} {
		project := quick(t)
		if test.old {
			write(t, project, ".git/old", "")
		}
		agent := player(t, test.script)
		t.Setenv("DEPLOY_PASSWORD", value)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := starts(t, project, program, "loop", "--agent", agent, tips, "--", "--token", token, "--password="+value)

			run := onlyRecord(t, project)
			expect(t, "the end", run.ending(), test.ending)
			expect(t, "the arguments", known(run.Args), `["--agent","`+agent+`","`+tips+`","--","--token","`+mark+`","--password=`+mark+`"]`)
			if verdict := run.verdicts[0]; verdict != nil && !strings.Contains(verdict.Evidence+known(verdict.Reasons), mark) {
				t.Errorf("the verdict is %+v", verdict)
			}
			expectHiddenLines(t, logOf(t, project, run.attempts[0]))
			const said = "log ralph: a line with " + mark + " in it\nlog ralph: the password is " + mark
			if strings.Contains(run.kinds(), said) != test.old || strings.Contains(run.kinds(), "log ") != test.old {
				t.Errorf("the events are\n%s", run.kinds())
			}
			expectPrintedButNotStored(t, got.stdout, stored(t, project), token, value, bearer, key)
		})
	}
}

// expectHiddenLines looks for the lines of the agent in a log.
func expectHiddenLines(t *testing.T, text string) {
	t.Helper()
	for _, line := range []string{"== T01 2-test", "the token is " + mark, "ralph: a line with " + mark + " in it",
		"ralph: the password is " + mark, `{"password":"` + mark + `"}`,
		"curl -H Authorization: Bearer " + mark + " https://example.com\n" + mark + "\nnothing to hide"} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the log does not have\n%s\nbut\n%s", line, text)
		}
	}
}

// expectPrintedButNotStored checks that the person sees what the loop prints, and that not even the start of
// a secret is stored.
func expectPrintedButNotStored(t *testing.T, printed, stored string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if !strings.Contains(printed, secret) {
			t.Errorf("%s is not in the output\n%s", secret, printed)
		}
		if strings.Contains(stored, secret[:12]) {
			t.Errorf("%s is stored", secret)
		}
	}
}

// What is no feature can be a secret that was typed in the wrong place.
func TestLoopStoresNoSecretInsteadOfAFeature(t *testing.T) {
	program := build(t)
	project := quick(t)
	token := "ghp" + "_" + strings.Repeat("MADEUP", 6)

	starts(t, project, program, "loop", "--agent", player(t, "work"), token)

	run := onlyRecord(t, project)
	expect(t, "the feature", run.Feature, mark)
	expect(t, "the end", run.ending(), "USAGE 1 ralph: there is no directory "+mark+" (path from the root of the repository)")
	if strings.Contains(stored(t, project), token) {
		t.Error("the token is stored")
	}
}

// Together the logs have everything from the first session on. The words of the loop always begin a line,
// also if the session before did not end its last one.
func TestEachSessionHasALog(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `echo "$PL_STAGE of $PL_TASK"; printf 'a\r\x1b[31mb\xff\x00\n'; work; printf 'no end'`)
	worktree := filepath.Join(t.TempDir(), "other")
	gitIn(t, project, "worktree", "add", "-q", "-b", "other", worktree)

	got := starts(t, worktree, program, "loop", "--agent", agent, tips)

	run := onlyRecord(t, project)
	expect(t, "the attempts", run.summary(), allDone)
	all := ""
	for _, attempt := range run.attempts {
		text := logOf(t, project, attempt)
		if start := "== " + *attempt.Task + " " + attempt.Stage + "\n" + attempt.Stage + " of "; !strings.HasPrefix(text, start) {
			t.Errorf("the log of %s begins with %.50q", attempt.Stage, text)
		}
		all += text
	}
	printed := got.stdout[strings.Index(got.stdout, "== T01 2-test"):]
	expect(t, "the logs", all, strings.NewReplacer("no end==", "no end\n==", "no endralph: ", "no end\nralph: ").Replace(printed))
	expect(t, "what Git sees in the worktree", git(t, "-C", worktree, "status", "--porcelain", "--ignored"), "")
}

// A key that is cut off by the end of its session has no last line. Then the next session starts.
func TestLoopStoresNoPartOfACutKey(t *testing.T) {
	program := build(t)
	line := func(name string) string { return strings.Repeat("MADEUP0"+name, 8) }
	agent := player(t, `[[ $PL_STAGE != 2-test ]] || echo '-----BEGIN RSA PRIVATE `+`KEY-----'
if [[ $PL_STAGE == 2-test ]]; then echo `+line("a")+`; echo -n `+line("b")[:40]+`; work; exit; fi
echo '-----BEGIN RSA PRIVATE `+`KEY-----'; echo `+line("c")+`; echo -n `+line("d")[:12]+`; exit 3`)
	project := quick(t)

	got := starts(t, project, program, "loop", "--agent", agent, tips)

	expect(t, "the attempts", onlyRecord(t, project).summary(), redValid+"\nT01 3-build 1 failed: the session failed (exit 3)")
	if !strings.Contains(got.stdout, line("a")) || !strings.Contains(got.stdout, line("d")[:12]) {
		t.Errorf("the key is not in the output\n%s", got.stdout)
	}
	if all := stored(t, project); strings.Contains(all, "MADEUP0") {
		t.Errorf("a part of the key is stored:\n%s", all[strings.Index(all, "/logs/"):])
	}
}

func TestLoopGoesOnWithoutALog(t *testing.T) {
	program := build(t)
	project := quick(t)
	records(t, project) // makes the directory
	write(t, project, ".git/spl/logs", "")

	got := starts(t, project, program, "loop", "--agent", player(t, "work"), tips)

	if got.code != 0 || lastLine(got.stdout) != doneLine {
		t.Errorf("exit code %d, it prints\n%s", got.code, got.stdout)
	}
	if !strings.HasPrefix(got.stderr, "spl: warning: ") || strings.Count(got.stderr, "\n") != 1 ||
		!strings.Contains(got.stderr, filepath.Join(project, ".git", "spl", "logs")) {
		t.Errorf("stderr is %q, want one line with the path", got.stderr)
	}
	run := onlyRecord(t, project)
	expect(t, "the end", run.ending(), isDone)
	expect(t, "the attempts", run.summary(), allDone)
	for _, attempt := range run.attempts {
		expect(t, "the log", known(attempt.LogPath), "unknown")
	}
}
