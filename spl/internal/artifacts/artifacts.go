// Package artifacts reads the files that describe the state of a feature, with the same rules as
// the scripts. It changes none of them.
package artifacts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/project"
)

// spaces are the ones that every awk removes, whatever the locale is.
const spaces = " \t\n\v\f\r"

// Source is the place that something was read from.
type Source struct {
	File string // as the caller names it, from the root of the project
	Line int    // the first one is 1
}

// Value is the text of a line "- Key: value".
//
// Without such a line the text is empty, and the source is where the line belongs: the heading of
// the finding or learning, or else line 1. If there is more than one, the text has them all, on
// lines of their own, so that it is none of the known words. The source is then the first one.
type Value struct {
	Source
	Text string
}

// Feature has what the files of a feature say.
type Feature struct {
	Requirements *Requirements // nil without a REQUIREMENTS.md
	Plan         *Plan         // nil without a PLAN.md
	Tasks        []Task
	Review       *Review       // nil without a REVIEW.md
	Verification *Verification // nil without a VERIFICATION.md
	Learnings    []Learning    // those of every feature
	Cited        []Citation    // the findings of every feature that LEARNINGS.md names
}

// Requirements is a REQUIREMENTS.md.
type Requirements struct {
	Status   Value
	Criteria []Criterion // none until stage 0 has worked out the request
}

// Plan is a PLAN.md.
type Plan struct {
	Status   Value
	Criteria []Criterion
}

// Criterion is an item in the Acceptance Criteria of a plan or of requirements.
type Criterion struct {
	Source
	ID   string // AC-01
	Text string // in one line
}

// Task is a task in TASKS.md.
type Task struct {
	Source
	ID     string // T01 or FIX-001
	Title  string
	Done   bool // its box is ticked
	Fields []Field
}

// Field is a field of a task, such as Risk. Its source is the line with its name.
type Field struct {
	Source
	Name  string
	Lines []FieldLine
}

// FieldLine is a line of a field: the rest of the line with the name, or one below it.
type FieldLine struct {
	Source
	Text  string // without backticks, the sign of a list, and spaces that are not needed
	Exact string // as it is in the file
}

// Review is a REVIEW.md.
type Review struct {
	Base           Value // a ref and its SHA
	MergeBase      Value
	ReviewedCommit Value
	Findings       []Finding
}

// Finding is a finding in REVIEW.md.
type Finding struct {
	Source
	ID       string // R-001
	Title    string
	Severity Value // P0 to P3
	Decision Value
	File     Value // as the review names it: often path:line, at the reviewed commit
	LeadsTo  Value
}

// Verification is a VERIFICATION.md.
type Verification struct {
	VerifiedCommit Value
	Recommendation Value // the first word of its section, and empty if that is no word in capitals
	Findings       []Verified
}

// Verified is a finding in VERIFICATION.md.
type Verified struct {
	Source
	ID     string // R-001
	Title  string
	Status Value
}

// Learning is a learning in LEARNINGS.md.
type Learning struct {
	Source
	ID          string // L-001
	Title       string
	Status      Value
	Enforcement Value // the commit that applied it: often none
}

// Citation is a finding that LEARNINGS.md names, as evidence or in the list of those without a
// learning.
type Citation struct {
	Source
	Finding string // <feature>/R-001
}

// Read reads the files of a feature, and the learnings. The directory of the feature and the file
// with the learnings are relative to the root of the project. A file that does not exist is no
// error, but a feature that does not exist is one.
func Read(root, feature, learnings string) (*Feature, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	in := reader{root: root}
	directory := in.name(feature)
	if info, err := os.Stat(in.path(directory)); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("there is no directory %s (path from the repository root)", feature)
	}
	found := &Feature{}
	if doc := in.read(directory + "/REQUIREMENTS.md"); doc != nil {
		found.Requirements = &Requirements{Status: doc.setting("Status"), Criteria: doc.criteria()}
	}
	if doc := in.read(directory + "/PLAN.md"); doc != nil {
		found.Plan = &Plan{Status: doc.setting("Status"), Criteria: doc.criteria()}
	}
	if doc := in.read(directory + "/TASKS.md"); doc != nil {
		found.Tasks = doc.tasks()
	}
	if doc := in.read(directory + "/REVIEW.md"); doc != nil {
		found.Review = &Review{
			Base:           doc.setting("Base"),
			MergeBase:      doc.setting("Merge base"),
			ReviewedCommit: doc.setting("Reviewed commit"),
			Findings:       doc.findings(),
		}
	}
	if doc := in.read(directory + "/VERIFICATION.md"); doc != nil {
		found.Verification = &Verification{
			VerifiedCommit: doc.setting("Verified commit"),
			Recommendation: doc.recommendation(),
			Findings:       doc.verified(),
		}
	}
	if doc := in.read(in.name(learnings)); doc != nil {
		found.Learnings = doc.learnings()
		found.Cited = doc.citations()
	}
	if in.err != nil {
		return nil, in.err
	}
	return found, nil
}

// reader reads files of a project, and keeps the first error.
type reader struct {
	root string
	err  error
}

// name is the path from the root, or an absolute path if the file is not below it.
func (r *reader) name(path string) string {
	path = filepath.Clean(path)
	return strings.TrimPrefix(path, r.root+"/")
}

func (r *reader) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(r.root, name)
}

// read returns nil if there is no such file.
func (r *reader) read(name string) *document {
	text, err := os.ReadFile(r.path(name))
	if err != nil {
		if r.err == nil && !errors.Is(err, fs.ErrNotExist) {
			r.err = err
		}
		return nil
	}
	return newDocument(name, string(text))
}

// document is a Markdown file.
type document struct {
	file  string
	text  string
	lines []string
}

func newDocument(file, text string) *document {
	return &document{file: file, text: text, lines: strings.Split(strings.TrimSuffix(text, "\n"), "\n")}
}

// at is the source of the line with this index.
func (d *document) at(index int) Source { return Source{File: d.file, Line: index + 1} }

// setting is the value that setting_in of lib.sh reads.
func (d *document) setting(key string) Value {
	text, line := project.SettingIn(d.text, key)
	return Value{Source: Source{File: d.file, Line: max(line, 1)}, Text: text}
}

var (
	section       = regexp.MustCompile(`^##? `)
	subsection    = regexp.MustCompile(`^### `)
	criteria      = regexp.MustCompile(`^## Acceptance Criteria`)
	criterionItem = regexp.MustCompile(`^[-*] (AC-[0-9]+[A-Z0-9-]*)(.*)`)
	moreOfAnItem  = regexp.MustCompile(`^[ \t]+[^ \t\r]`)
	findingTitle  = regexp.MustCompile(`^###? (R-[0-9]+[A-Z0-9-]*)(.*)`)
	learningTitle = regexp.MustCompile(`^## (L-[0-9]+[A-Z0-9-]*)(.*)`)

	recommendation = regexp.MustCompile(`^## Recommendation[ \t\r]*$`)
	verdict        = regexp.MustCompile(`^[*` + "`" + `]*([A-Z][A-Z_]+)([^A-Za-z_]|$)`)
	evidence       = regexp.MustCompile(`^### Evidence[ \t\r]*$`)
	withoutOne     = regexp.MustCompile(`^## Without a learning`)
	citation       = regexp.MustCompile(`^- (.*?/R-[0-9]+)`)
)

// title is the text after an ID, without the sign between them.
func title(text string) string {
	text = strings.Trim(text, spaces)
	for _, sign := range []string{"—", "–", "-", ":"} {
		if rest, ok := strings.CutPrefix(text, sign); ok {
			return strings.Trim(rest, spaces)
		}
	}
	return text
}

func (d *document) criteria() []Criterion {
	var found []Criterion
	inside := false
	for i := 0; i < len(d.lines); i++ {
		if section.MatchString(d.lines[i]) {
			inside = criteria.MatchString(d.lines[i])
		}
		item := criterionItem.FindStringSubmatch(d.lines[i])
		if !inside || item == nil {
			continue
		}
		criterion := Criterion{Source: d.at(i), ID: item[1], Text: title(item[2])}
		for i+1 < len(d.lines) && moreOfAnItem.MatchString(d.lines[i+1]) {
			i++
			criterion.Text += " " + strings.Trim(d.lines[i], spaces)
		}
		found = append(found, criterion)
	}
	return found
}

// entry is a finding or a learning: its heading, and the lines below it.
type entry struct {
	Source
	id, title string
	document  *document
	first     int // the indexes of the lines below the heading
	end       int
}

// entries are the parts that start with a heading that matches. Like in the scripts, they end at
// the next one, or at a heading of the first two levels.
func (d *document) entries(heading *regexp.Regexp) []entry {
	var found []entry
	open := false
	for i, text := range d.lines {
		if match := heading.FindStringSubmatch(text); match != nil {
			found = append(found, entry{Source: d.at(i), id: match[1], title: title(match[2]), document: d, first: i + 1})
			open = true
		} else if section.MatchString(text) {
			open = false
		}
		if open {
			found[len(found)-1].end = i + 1
		}
	}
	return found
}

// value has what follows one of the prefixes in the lines of the entry.
func (e entry) value(prefixes ...string) Value {
	value := Value{Source: e.Source}
	var texts []string
	for i := e.first; i < e.end; i++ {
		for _, prefix := range prefixes {
			if rest, ok := strings.CutPrefix(e.document.lines[i], prefix); ok {
				if texts == nil {
					value.Source = e.document.at(i)
				}
				texts = append(texts, strings.Trim(rest, spaces))
			}
		}
	}
	value.Text = strings.Join(texts, "\n")
	return value
}

// beforeItsSections is a learning without them. They are about it, and do not have its fields.
func (e entry) beforeItsSections() entry {
	for i := e.first; i < e.end; i++ {
		if subsection.MatchString(e.document.lines[i]) {
			e.end = i
		}
	}
	return e
}

func (d *document) findings() []Finding {
	var found []Finding
	for _, e := range d.entries(findingTitle) {
		found = append(found, Finding{
			Source: e.Source, ID: e.id, Title: e.title,
			Severity: e.value("- Severity:"),
			Decision: e.value("- Decision:"),
			File:     e.value("- File:"),
			LeadsTo:  e.value("- Leads to:"),
		})
	}
	return found
}

func (d *document) verified() []Verified {
	var found []Verified
	for _, e := range d.entries(findingTitle) {
		found = append(found, Verified{
			Source: e.Source, ID: e.id, Title: e.title,
			Status: e.value("Status:", "- Status:"),
		})
	}
	return found
}

// LearningsIn has the learnings in the text of a file, for example of an older commit.
func LearningsIn(file, text string) []Learning { return newDocument(file, text).learnings() }

func (d *document) learnings() []Learning {
	var found []Learning
	for _, e := range d.entries(learningTitle) {
		e = e.beforeItsSections()
		found = append(found, Learning{
			Source: e.Source, ID: e.id, Title: e.title,
			Status:      e.value("- Status:"),
			Enforcement: e.value("- Enforcement commit:"),
		})
	}
	return found
}

// citations has the findings that artifacts.sh counts: in the evidence of a learning, and in the
// list of those without one.
func (d *document) citations() []Citation {
	var found []Citation
	inLearning, inside := false, false
	for i, text := range d.lines {
		switch {
		case section.MatchString(text):
			inLearning, inside = learningTitle.MatchString(text), withoutOne.MatchString(text)
		case subsection.MatchString(text) && inLearning:
			inside = evidence.MatchString(text)
		}
		if match := citation.FindStringSubmatch(text); inside && match != nil {
			found = append(found, Citation{Source: d.at(i), Finding: strings.Trim(match[1], spaces)})
		}
	}
	return found
}

// recommendation is the word that the first line of its section starts with.
func (d *document) recommendation() Value {
	value := Value{Source: d.at(0)}
	inside := false
	for i, text := range d.lines {
		if section.MatchString(text) {
			if inside {
				break
			}
			if inside = recommendation.MatchString(text); inside {
				value.Source = d.at(i)
			}
		} else if inside && strings.Trim(text, spaces) != "" {
			value.Source = d.at(i)
			if match := verdict.FindStringSubmatch(text); match != nil {
				value.Text = match[1]
			}
			break
		}
	}
	return value
}
