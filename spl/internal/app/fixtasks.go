package app

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

// TASKS.md has no status. A person approves its fix tasks by committing them, all together because they are in one file.

func (q *Question) isAboutTasks() bool { return path.Base(q.Files[0].Name) == tasksName }

// aboutTheTasks finds the fix tasks that are not in Git, and what else the commit would change.
func (q *Question) aboutTheTasks() error {
	file := q.Files[0]
	before, err := q.committed()
	if err != nil {
		return err
	}
	q.before = before
	tasks := artifacts.TasksIn(file.Name, file.Text)
	added := newFixes(artifacts.TasksIn(file.Name, before), tasks)
	switch {
	case len(added) == 0:
		return fmt.Errorf("%w: every fix task is in Git", notDecided(file.Name))
	case !slices.Contains(added, q.of):
		return fmt.Errorf("%s has no fix task %s that waits for a person. These do: %s", file.Name, q.of, strings.Join(added, ", "))
	}
	q.What, q.Value = listed(added)+" of "+path.Base(q.feature), "not committed"
	var notes []string
	if line := besides(added, file.Name, before, file.Text); line > 0 {
		notes = append(notes, fmt.Sprintf("%s:%d is no part of these tasks and changes too. Stage 5 only adds fix tasks, so "+
			"look for why before you commit it with them.", file.Name, line))
	}
	for _, task := range tasks {
		if task.Done && slices.Contains(added, task.ID) {
			notes = append(notes, task.ID+" is ticked already, so the loop will not do it.")
		}
	}
	q.Note = strings.Join(notes, " ")
	hunks, err := diffs.CompareTexts(q.root, file.Name, before, file.Text)
	if err == nil && len(hunks) == 0 {
		err = fmt.Errorf("Git sees no change in %s, so there is nothing to commit. Look for a filter in .gitattributes", file.Name)
	}
	q.Changes = newHunks(hunks)
	return err
}

// committed is the text of TASKS.md in the last commit, and empty if it is not there.
func (q *Question) committed() (string, error) {
	text, _, err := gitx.Repository{Root: q.root}.File("HEAD", q.Files[0].Name)
	return text, err
}

// isStillBefore says if the changes that the person saw are still those that the commit would have.
func (q *Question) isStillBefore() error {
	if !q.isAboutTasks() {
		return nil
	}
	now, err := q.committed()
	if err == nil && now != q.before {
		err = fmt.Errorf("%s %w: there is another commit of it", q.Files[0].Name, ErrChanged)
	}
	return err
}

// newFixes has the IDs of the fix tasks that only the second list has.
func newFixes(before, now []artifacts.Task) []string {
	var added []string
	for _, task := range now {
		there := slices.ContainsFunc(before, func(other artifacts.Task) bool { return other.ID == task.ID })
		if strings.HasPrefix(task.ID, "FIX-") && !there {
			added = append(added, task.ID)
		}
	}
	return added
}

// listed is "FIX-001, FIX-002 and FIX-003".
func listed(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// besides is the first line of the new text where it differs from the old one in anything but these tasks, and 0 if there
// is none. New headings and empty lines do not count.
func besides(added []string, name, before, now string) int {
	starts := map[int]bool{} // the lines with a task, and if it is one of these
	for _, task := range artifacts.TasksIn(name, now) {
		starts[task.Line] = slices.Contains(added, task.ID)
	}
	old := slices.DeleteFunc(textLines(before), isEmpty)
	inside := false
	heading, last := 0, 1 // a new heading that can be in the place of an old one, and the last line that both have
	for i, line := range textLines(now) {
		isHeading := strings.HasPrefix(line, "#")
		if isOne, ok := starts[i+1]; ok || isHeading {
			inside = isOne
		}
		switch {
		case isEmpty(line):
		case inside:
			heading = 0 // it is the one of the new tasks
		case len(old) > 0 && old[0] == line:
			old, heading, last = old[1:], 0, i+1
		case !isHeading:
			return cmp.Or(heading, i+1)
		case heading == 0:
			heading = i + 1
		}
	}
	if len(old) > 0 { // the end is gone
		return cmp.Or(heading, last)
	}
	return 0
}

func textLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

func isEmpty(line string) bool { return strings.TrimSpace(line) == "" }
