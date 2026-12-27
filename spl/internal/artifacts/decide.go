package artifacts

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// ChangesRequested is the trailer of a commit in which a person asks for changes. It names the file, because its status
// can be the same as before.
const ChangesRequested = "Changes-Requested"

// FixesApproved is the trailer of a commit in which a person approves new fix tasks. It names the TASKS.md, because a task
// has no status that says it.
const FixesApproved = "Fixes-Approved"

// wholeFile is what a decision is about that is not about a finding or a learning: the setting with this name.
const wholeFile = "Status"

const (
	statusKey   = "- Status:"
	decisionKey = "- Decision:"
)

// DecisionIn is what a person can decide in the text of a file, with its value of now. The name says what the file is, as
// for Decisions. Of is Status, or the ID of a finding or a learning.
func DecisionIn(file, text, of string) (Decision, error) {
	found, _, err := newDocument(file, text).decision(of)
	return found, err
}

// Decide is the text of the file with another value of a decision. Everything else stays as it is.
func Decide(file, text, of, value string) (string, error) {
	found, key, err := newDocument(file, text).decision(of)
	if err != nil {
		return "", err
	}
	lines := strings.SplitAfter(text, "\n")
	line := lines[found.Line-1]
	end := line[len(strings.TrimRight(line, "\r\n")):]
	lines[found.Line-1] = key + " " + value + end
	return strings.Join(lines, ""), nil
}

// decision finds the line, and what it starts with.
func (d *document) decision(of string) (found Decision, key string, err error) {
	switch filepath.Base(d.file) {
	case "PROJECT.md", "REQUIREMENTS.md", "PLAN.md":
		if of != wholeFile {
			return Decision{}, "", fmt.Errorf("%s has only a Status to decide, not %s", d.file, of)
		}
		found, err = d.status()
		return found, statusKey, err
	case "REVIEW.md":
		found, err = d.decisionOf(findingTitle, of, decisionKey)
		return found, decisionKey, err
	}
	found, err = d.decisionOf(learningTitle, of, statusKey)
	return found, statusKey, err
}

// status is the first one of the file, as for the scripts.
func (d *document) status() (Decision, error) {
	value := d.setting(wholeFile)
	if !strings.HasPrefix(d.lines[value.Line-1], statusKey) {
		return Decision{}, fmt.Errorf("%s has no line %q", d.file, statusKey)
	}
	// Then it is one in the request, or in another part that is not about the whole file.
	if filepath.Base(d.file) == "REQUIREMENTS.md" {
		for _, line := range d.lines[:value.Line-1] {
			if strings.HasPrefix(line, "## ") {
				return Decision{}, fmt.Errorf("%s:%d: %q has to stand before the first section", d.file, value.Line, statusKey)
			}
		}
	}
	return Decision{Source: value.Source, Of: wholeFile, Value: value.Text}, nil
}

// decisionOf is the one of a finding or a learning. If the file has more than one, nobody can say which one counts.
func (d *document) decisionOf(heading *regexp.Regexp, id, key string) (Decision, error) {
	var found []entry
	for _, one := range d.entries(heading) {
		if one.id == id {
			found = append(found, one)
		}
	}
	switch len(found) {
	case 0:
		return Decision{}, fmt.Errorf("%s has no %s", d.file, id)
	case 1:
	default:
		return Decision{}, fmt.Errorf("%s:%d: %s is already on line %d", d.file, found[1].Line, id, found[0].Line)
	}
	one, end := found[0], found[0].end
	if heading == learningTitle {
		one = one.beforeItsSections()
	}
	value := one.value(key)
	switch {
	case value.Line == one.Line:
		return Decision{}, fmt.Errorf("%s:%d: %s has no line %q", d.file, one.Line, id, key)
	case strings.Contains(value.Text, "\n"):
		return Decision{}, fmt.Errorf("%s:%d: %s has the line %q more than once", d.file, value.Line, id, key)
	}
	return Decision{Source: value.Source, Of: id, Value: value.Text, Title: one.title, End: end}, nil
}

// CriteriaIn has the acceptance criteria in the text of a plan or of requirements.
func CriteriaIn(file, text string) []Criterion { return newDocument(file, text).criteria() }

// FixesApprovedIn has the files whose new fix tasks a commit approves.
func FixesApprovedIn(message string) []string { return trailersIn(message, FixesApproved) }

// RequestedIn has the files that the message of a commit asks to change.
func RequestedIn(message string) []string { return trailersIn(message, ChangesRequested) }

// trailersIn has the values of a trailer in the last paragraph of a message.
func trailersIn(message, name string) []string {
	message = strings.TrimSpace(message)
	last := strings.LastIndex(message, "\n\n")
	if last < 0 { // there is only the subject
		return nil
	}
	var values []string
	for line := range strings.Lines(message[last:]) {
		if value, ok := strings.CutPrefix(line, name+":"); ok && strings.TrimSpace(value) != "" {
			values = append(values, strings.TrimSpace(value))
		}
	}
	return values
}

// Besides names what differs between two texts of a file apart from the value of one decision in it: the IDs of the
// findings or learnings, also of those that only one of them has, and at last an empty name for the lines outside of them.
// Empty lines and the ends of lines do not count.
func Besides(file, before, now, of string) []string {
	old, ids := newDocument(file, before).partsWithout(of)
	parts, more := newDocument(file, now).partsWithout(of)
	for _, id := range ids {
		if _, ok := parts[id]; !ok {
			more = append(more, id)
		}
	}
	var others []string
	for _, id := range append(more, "") {
		if old[id] != parts[id] {
			others = append(others, id)
		}
	}
	return others
}

// partsWithout has the text of each finding or learning, in the order of the IDs, and at an empty ID all other lines. The
// value of one decision is not in it.
func (d *document) partsWithout(of string) (parts map[string]string, ids []string) {
	heading := learningTitle
	if filepath.Base(d.file) == "REVIEW.md" {
		heading = findingTitle
	}
	owners := make([]string, len(d.lines))
	for _, one := range d.entries(heading) {
		ids = append(ids, one.id)
		for i := one.Line - 1; i < one.end; i++ {
			owners[i] = one.id
		}
	}
	decided := 0
	if found, key, err := d.decision(of); err == nil && key != "" {
		decided = found.Line
	}
	parts = map[string]string{}
	for i, line := range d.lines {
		if line = strings.TrimRight(line, "\r"); strings.TrimSpace(line) != "" && i != decided-1 {
			parts[owners[i]] += line + "\n"
		}
	}
	return parts, ids
}
