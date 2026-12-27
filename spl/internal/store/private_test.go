package store_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

func TestAPrivateFileGivesItsLines(t *testing.T) {
	file, err := store.NewPrivateFile(filepath.Join(t.TempDir(), "spl"), "session")
	check(t, err)
	for path, want := range map[string]fs.FileMode{file.Path: 0o600, filepath.Dir(file.Path): fs.ModeDir | 0o700} {
		info, err := os.Stat(path)
		check(t, err)
		expect(t, "the mode of "+path, info.Mode(), want)
	}
	for _, test := range []struct {
		text string
		want []string
	}{{"", nil}, {"one\ntw", []string{"one"}}, {"", nil}, {"o\n\nthree\n", []string{"two", "", "three"}}} {
		to, err := os.OpenFile(file.Path, os.O_APPEND|os.O_WRONLY, 0)
		check(t, err)
		fmt.Fprint(to, test.text)
		check(t, to.Close())
		expect(t, "the lines", file.Next(), test.want)
	}
	file.Remove()
	if _, err := os.Stat(filepath.Dir(file.Path)); err == nil {
		t.Error("the directory is still there")
	}
}

// A spl that was killed leaves its files. Those of one that runs have to stay, also in another worktree, and so does
// everything else.
func TestANewPrivateFileRemovesWhatAKilledSplLeft(t *testing.T) {
	directory := t.TempDir()
	in := func(name string) string { return filepath.Join(directory, name) }
	left := []string{"events-1", "usage-23", "session-456"}
	stays := []string{"logs", "events-1x", "events", "other-7", "session-8"}
	for _, name := range append([]string{"kept"}, append(left, stays[:4]...)...) {
		check(t, os.Mkdir(in(name), 0o700))
		check(t, os.WriteFile(filepath.Join(in(name), "text"), nil, 0o600))
	}
	check(t, os.WriteFile(in("session-8"), nil, 0o600)) // no directory
	check(t, os.Symlink(in("kept"), in("events-9")))
	first, err := store.NewPrivateFile(directory, "events")
	check(t, err)
	defer first.Remove()
	second, err := store.NewPrivateFile(directory, "events")
	check(t, err)
	defer second.Remove()

	for _, name := range left {
		if _, err := os.Stat(in(name)); err == nil {
			t.Errorf("%s is still there", name)
		}
	}
	for _, path := range []string{first.Path, second.Path, in("kept/text"), in("events-9"), in("logs/text"), in("events-1x/text"),
		in("events/text"), in("other-7/text"), in("session-8")} {
		if _, err := os.Lstat(path); err != nil {
			t.Error(err)
		}
	}
}
