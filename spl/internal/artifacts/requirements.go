package artifacts

import (
	"errors"
	"slices"
	"strings"
)

// requestHeading is the section of a REQUIREMENTS.md with the words of the person.
const requestHeading = "## Request"

// Quote is a text of a person as a REQUIREMENTS.md has it: with "> " before each line, so nothing in it counts as a part of
// the file.
func Quote(text string) string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight("> "+line, " \t")
	}
	return strings.Join(lines, "\n")
}

// Unquote is the text of such lines. Lines without the mark are left out.
func Unquote(text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		if quoted, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), ">"); ok {
			lines = append(lines, strings.TrimPrefix(quoted, " "))
		}
	}
	return strings.Join(lines, "\n")
}

// RequestIn is what the text of a REQUIREMENTS.md has under Request, without comments and without spaces at the end of a
// line. More than one such section is one text. It is empty if there is none.
func RequestIn(text string) string {
	lines, _ := withoutComments(strings.Split(text, "\n"))
	var request []string
	for _, one := range requestsIn(lines) {
		request = append(request, lines[one.start+1:one.end]...)
	}
	for i, line := range request {
		request[i] = strings.TrimRight(line, " \t\r")
	}
	return strings.TrimSpace(strings.Join(request, "\n"))
}

// WithRequest is the text with this request, and with no other one. Everything else stays as it is.
func WithRequest(text, request string) string {
	lines := strings.Split(strings.TrimRight(text, "\n")+"\n", "\n")
	section := []string{requestHeading, "", request, ""}
	visible, open := withoutComments(lines)
	found := requestsIn(visible)
	for _, one := range slices.Backward(found[min(1, len(found)):]) {
		lines = slices.Delete(lines, one.start, one.end)
	}
	place := span{len(lines), len(lines)}
	if next := slices.IndexFunc(visible, startsSection); next >= 0 {
		place = span{next, next}
	} else if open { // it would hide the request
		section = append([]string{"-->", ""}, section...)
	}
	if len(found) > 0 {
		place = found[0]
	}
	return strings.Join(slices.Replace(lines, place.start, place.end, section...), "\n")
}

// NewRequirements is a REQUIREMENTS.md that has only a request, as the template of the framework begins.
func NewRequirements(template, feature, request string) (string, error) {
	lines := strings.Split(template, "\n")
	visible, _ := withoutComments(lines)
	found := requestsIn(visible)
	if len(found) == 0 {
		return "", errors.New("the template of REQUIREMENTS.md has no section Request")
	}
	head := strings.ReplaceAll(strings.Join(lines[:found[0].start], "\n"), "<feature>", feature)
	return head + "\n" + requestHeading + "\n\n" + request + "\n", nil
}

// span is a section: the line of its heading, and the one after its last.
type span struct{ start, end int }

func requestsIn(lines []string) []span {
	var found []span
	for i, line := range lines {
		if strings.TrimRight(line, " \t\r") != requestHeading {
			continue
		}
		end := len(lines)
		if next := slices.IndexFunc(lines[i+1:], startsSection); next >= 0 {
			end = i + 1 + next
		}
		found = append(found, span{i, end})
	}
	return found
}

func startsSection(line string) bool {
	return strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ")
}

// withoutComments has the lines without what is in a comment, and says if the last one has no end. The words of a person
// can look like the start of one.
func withoutComments(lines []string) (visible []string, open bool) {
	const opens, closes = "<!--", "-->"
	visible = make([]string, len(lines))
	for i, line := range lines {
		if !open && strings.HasPrefix(line, ">") {
			visible[i] = line
			continue
		}
		for line != "" {
			mark := opens
			if open {
				mark = closes
			}
			before, after, there := strings.Cut(line, mark)
			if !open {
				visible[i] += before
			}
			if there {
				open = !open
			}
			line = after
		}
	}
	return visible, open
}
