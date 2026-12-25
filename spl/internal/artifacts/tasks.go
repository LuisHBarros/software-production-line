package artifacts

import (
	"regexp"
	"strings"
)

// The lines of TASKS.md, as task_fields of lib.sh tells them apart.
var (
	taskLine  = regexp.MustCompile(`^- \[([ x])\] ((?:T|FIX-)[0-9]+) +([^ ].*)`)
	fieldsEnd = regexp.MustCompile(`^#|^[ \t\n\v\f\r]*([-*+]|[0-9]+[.)])[ \t\n\v\f\r]+\[ \]`)
	fieldLine = regexp.MustCompile(`^[ \t\n\v\f\r]*([A-Z][A-Za-z ]*):(.*)`)
	manySpace = regexp.MustCompile(`[ \t\n\v\f\r]+`)
	listSign  = regexp.MustCompile(`^ ?([-*+] )? *`)
)

// TasksIn has the tasks in the text of a TASKS.md, for example of an older commit. The file is only
// for their sources.
func TasksIn(file, text string) []Task { return newDocument(file, text).tasks() }

// tasks reads the tasks and their fields by the rules of task_fields. The text of a field can
// start after empty lines. It ends at the next field, heading or empty line.
func (d *document) tasks() []Task {
	var found []Task
	open := false    // the next lines are for the last field
	started := false // that field already has a text
	add := func(index int, exact string) {
		task := &found[len(found)-1]
		field := &task.Fields[len(task.Fields)-1]
		line := FieldLine{Source: d.at(index), Text: fieldText(exact), Exact: exact}
		field.Lines = append(field.Lines, line)
		started = started || line.Text != ""
	}
	for i, text := range d.lines {
		if match := taskLine.FindStringSubmatch(text); match != nil {
			found = append(found, Task{
				Source: d.at(i), ID: match[2], Title: title(match[3]), Done: match[1] == "x",
			})
			open = false
		} else if len(found) == 0 || fieldsEnd.MatchString(text) {
			open = false
		} else if match := fieldLine.FindStringSubmatch(text); match != nil {
			task := &found[len(found)-1]
			task.Fields = append(task.Fields, Field{Source: d.at(i), Name: match[1]})
			open, started = true, false
			add(i, match[2])
		} else if strings.Trim(text, spaces) == "" {
			open = open && !started
		} else if open {
			add(i, text)
		}
	}
	return found
}

// fieldText is a line of a field without backticks, the sign of a list, and needless spaces.
func fieldText(exact string) string {
	text := manySpace.ReplaceAllString(strings.ReplaceAll(exact, "`", ""), " ")
	return strings.TrimSuffix(listSign.ReplaceAllString(text, ""), " ")
}
