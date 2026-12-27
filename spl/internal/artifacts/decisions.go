package artifacts

import "path/filepath"

// Decision is a value that only a person may set.
type Decision struct {
	Source
	Of    string // Status, or the ID of a finding or a learning
	Value string // APPROVED, REJECTED or DEFERRED
}

// Decisions has the decisions in the text of a file, for example of an older commit. The name says what the
// file is: a PROJECT.md, a REQUIREMENTS.md, a PLAN.md, a REVIEW.md, or else the learnings.
func Decisions(file, text string) []Decision {
	doc := newDocument(file, text)
	var found []Decision
	add := func(of string, value Value) {
		switch value.Text {
		case "APPROVED", "REJECTED", "DEFERRED":
			found = append(found, Decision{Source: value.Source, Of: of, Value: value.Text})
		}
	}
	switch filepath.Base(file) {
	case "PROJECT.md", "REQUIREMENTS.md", "PLAN.md":
		add("Status", doc.setting("Status"))
	case "REVIEW.md":
		for _, finding := range doc.findings() {
			add(finding.ID, finding.Decision)
		}
	default:
		for _, learning := range doc.learnings() {
			add(learning.ID, learning.Status)
		}
	}
	return found
}
