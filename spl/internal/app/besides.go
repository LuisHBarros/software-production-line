package app

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// wholeFile is what a question is about that is not about one of many findings or learnings.
const wholeFile = "Status"

// named is how many of the other changes have their name on the screen, so that they fit in 60 columns.
const named = 3

// aboutTheRest finds what else a decision about one of many commits, because the commit has the whole file. It is an error
// if that is another decision.
func (q *Question) aboutTheRest() error {
	file := q.Files[0]
	before, there, err := q.committed()
	if err != nil {
		return err
	}
	q.before = before
	if stray := workflow.Strays(file.Name, before, file.Text, q.of); stray != "" {
		return errors.New(stray)
	}
	if !there {
		q.Besides = "all of " + path.Base(file.Name) + ", which is not in Git yet"
		return nil
	}
	var names []string
	for _, id := range artifacts.Besides(file.Name, before, file.Text, q.of) {
		switch id {
		case "":
			id = "other lines"
		case q.of:
			id = "the text of " + id
		}
		names = append(names, id)
	}
	q.Besides = few(names)
	return nil
}

// few names only the first ones of many.
func few(names []string) string {
	if more := len(names) - named; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:named], ", "), more)
	}
	return strings.Join(names, ", ")
}

// committed is the text of the first file in the last commit, and false if it is not there.
func (q *Question) committed() (string, bool, error) {
	return gitx.Repository{Root: q.root}.File("HEAD", q.Files[0].Name)
}

// isStillBefore says if the commit would still change what the person saw, and not take back another one.
func (q *Question) isStillBefore() error {
	if q.of == wholeFile {
		return nil
	}
	now, _, err := q.committed()
	if err == nil && now != q.before {
		err = fmt.Errorf("%s %w: there is another commit of it", q.Files[0].Name, ErrChanged)
	}
	return err
}
