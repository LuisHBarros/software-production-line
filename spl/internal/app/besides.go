package app

import (
	"fmt"
	"path"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
)

// wholeFile is what a question is about that is not about one of many findings or learnings.
const wholeFile = "Status"

// named is how many of the other changes have their name on the screen, so that they fit in 60 columns.
const named = 3

// aboutTheRest finds what else a decision about one of many commits, because the commit has the whole file.
func (q *Question) aboutTheRest() error {
	file := q.Files[0]
	before, there, err := q.committed()
	if err != nil {
		return err
	}
	q.before = before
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
	q.Besides = strings.Join(names, ", ")
	if more := len(names) - named; more > 0 {
		q.Besides = fmt.Sprintf("%s and %d more", strings.Join(names[:named], ", "), more)
	}
	return nil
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
