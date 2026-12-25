// Package artifacts reads the files that describe the state of a feature, with the same rules as
// the scripts. It changes none of them.
package artifacts

import "errors"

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
	Plan         *Plan // nil without a PLAN.md
	Tasks        []Task
	Review       *Review       // nil without a REVIEW.md
	Verification *Verification // nil without a VERIFICATION.md
	Learnings    []Learning    // those of every feature
}

// Plan is a PLAN.md.
type Plan struct {
	Status   Value
	Criteria []Criterion
}

// Criterion is an item in the Acceptance Criteria of a plan.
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
	Decision Value
	File     Value // as the review names it: often path:line, at the reviewed commit
	LeadsTo  Value
}

// Verification is a VERIFICATION.md.
type Verification struct {
	Findings []Verified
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
	ID     string // L-001
	Title  string
	Status Value
}

// Read reads the files of a feature, and the learnings. The directory of the feature and the file
// with the learnings are relative to the root of the project. A file that does not exist is no
// error, but a feature that does not exist is one.
func Read(root, feature, learnings string) (*Feature, error) {
	return nil, errors.New("not implemented")
}
