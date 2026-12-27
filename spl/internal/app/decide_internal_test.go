package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The last look comes when the new text is ready, right before it takes the place of the old one. So a file that
// somebody saved until then stops the decision before anything changes.
func TestTheLastLookBeforeTheFileIsReplaced(t *testing.T) {
	root := t.TempDir()
	save := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stat := func() os.FileInfo {
		t.Helper()
		info, err := os.Stat(filepath.Join(root, planName))
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	question := &Question{Files: []ShownFile{{Name: planName, Text: "plan\n"}, {Name: tasksName, Text: "tasks\n"}}, root: root}
	for _, name := range []string{planName, tasksName} {
		save(planName, "plan\n")
		save(tasksName, "tasks\n")
		save(name, "saved\n")
		before := stat()
		if _, err := question.commit(t.Context(), "approved\n", "docs: x\n"); !errors.Is(err, ErrChanged) {
			t.Errorf("%s: the error is %v", name, err)
		}
		if !os.SameFile(before, stat()) {
			t.Errorf("%s was saved, and the file with the decision was replaced", name)
		}
		if left, err := os.ReadDir(root); err != nil || len(left) != 2 {
			t.Errorf("%s: the directory has %v, and %v", name, left, err)
		}
	}
}
