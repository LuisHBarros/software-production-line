package diffs

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	fileStart = "diff --git "
	hunkStart = "@@ "
)

// parser reads what git diff prints, and keeps the first error.
type parser struct {
	lines []string // those that it has not read
	err   error
}

func parse(text string) ([]File, error) {
	p := &parser{lines: strings.Split(text, "\n")}
	if last := len(p.lines) - 1; p.lines[last] == "" {
		p.lines = p.lines[:last]
	}
	var files []File
	for len(p.lines) > 0 && p.err == nil {
		files = append(files, p.file())
	}
	if p.err != nil {
		return nil, p.err
	}
	return files, nil
}

// line takes the next line if it starts like this.
func (p *parser) line(start string) (rest string, ok bool) {
	if len(p.lines) == 0 {
		return "", false
	}
	if rest, ok = strings.CutPrefix(p.lines[0], start); ok {
		p.lines = p.lines[1:]
	}
	return rest, ok
}

// unexpected keeps an error about the next line.
func (p *parser) unexpected() {
	if p.err != nil {
		return
	}
	line := "nothing more"
	if len(p.lines) > 0 {
		line = strconv.Quote(p.lines[0])
	}
	p.err = fmt.Errorf("git diff printed what spl cannot read: %s", line)
}

func (p *parser) file() File {
	names, ok := p.line(fileStart)
	if !ok {
		p.unexpected()
		return File{}
	}
	file := File{Change: Modified}
	for len(p.lines) > 0 && !strings.HasPrefix(p.lines[0], fileStart) && !strings.HasPrefix(p.lines[0], hunkStart) {
		file.header(p.lines[0])
		p.lines = p.lines[1:]
	}
	if file.Change != Renamed {
		// Without a rename the line has the same path twice: "a/<path> b/<path>".
		name := path(names[:len(names)/2])
		if len(name) < len("a/") {
			p.unexpected()
			return file
		}
		file.Old, file.New = name[len("a/"):], name[len("a/"):]
	}
	switch file.Change {
	case Added:
		file.Old = ""
	case Deleted:
		file.New = ""
	}
	for p.err == nil && len(p.lines) > 0 && strings.HasPrefix(p.lines[0], hunkStart) {
		file.Hunks = append(file.Hunks, p.hunk())
	}
	return file
}

// index is the line with the hashes, and with the mode if both versions have the same.
var index = regexp.MustCompile(`^index [0-9a-f]+\.\.[0-9a-f]+ ([0-7]+)$`)

// header reads a line between the name of a file and its first hunk.
func (f *File) header(line string) {
	if match := index.FindStringSubmatch(line); match != nil {
		f.OldMode, f.NewMode = match[1], match[1]
		return
	}
	for _, field := range []struct {
		start string
		read  func(value string)
	}{
		{"old mode ", func(mode string) { f.OldMode = mode }},
		{"new mode ", func(mode string) { f.NewMode = mode }},
		{"new file mode ", func(mode string) { f.Change, f.NewMode = Added, mode }},
		{"deleted file mode ", func(mode string) { f.Change, f.OldMode = Deleted, mode }},
		{"rename from ", func(name string) { f.Change, f.Old = Renamed, path(name) }},
		{"rename to ", func(name string) { f.Change, f.New = Renamed, path(name) }},
		{"Binary files ", func(string) { f.Binary = true }},
	} {
		if value, ok := strings.CutPrefix(line, field.start); ok {
			field.read(value)
		}
	}
}

// ranges is the first line of a hunk. A number of lines that is 1 is not there.
var ranges = regexp.MustCompile(`^-([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@ ?(.*)$`)

func (p *parser) hunk() Hunk {
	match := ranges.FindStringSubmatch(strings.TrimPrefix(p.lines[0], hunkStart))
	if match == nil {
		p.unexpected()
		return Hunk{}
	}
	p.lines = p.lines[1:]
	hunk := Hunk{
		OldStart: number(match[1]), OldLines: number(match[2]),
		NewStart: number(match[3]), NewLines: number(match[4]), Section: match[5],
	}
	// Without lines the start is the line before the hunk, but then no line needs the number.
	before, after := hunk.OldStart, hunk.NewStart
	// The numbers say where it ends, because its lines can have any text.
	for before < hunk.OldStart+hunk.OldLines || after < hunk.NewStart+hunk.NewLines {
		line := Line{Old: before, New: after}
		var ok bool
		if line.Text, ok = p.unchanged(); ok {
			line.Kind = Both
			before, after = before+1, after+1
		} else if line.Text, ok = p.line("-"); ok {
			line.Kind, line.New = Removed, 0
			before++
		} else if line.Text, ok = p.line("+"); ok {
			line.Kind, line.Old = Inserted, 0
			after++
		} else {
			p.unexpected()
			return hunk
		}
		_, line.NoNewline = p.line(`\ `)
		hunk.Lines = append(hunk.Lines, line)
	}
	return hunk
}

// unchanged takes the next line if both versions have it. Git can leave out the space before an empty
// one: diff.suppressBlankEmpty.
func (p *parser) unchanged() (text string, ok bool) {
	if len(p.lines) > 0 && p.lines[0] == "" {
		return p.line("")
	}
	return p.line(" ")
}

func number(text string) int {
	if text == "" {
		return 1
	}
	value, _ := strconv.Atoi(text) // the caller has only digits
	return value
}

// escape is a special character in a path: a letter, or three digits for a byte.
var escape = regexp.MustCompile(`\\([0-7]{3}|.)`)

// path is a path as Git prints it: with quotes and escapes if it has special characters. It is not
// always valid UTF-8, so strconv.Unquote could change it.
func path(text string) string {
	inside, quoted := strings.CutPrefix(text, `"`)
	if !quoted {
		return text
	}
	return escape.ReplaceAllStringFunc(strings.TrimSuffix(inside, `"`), func(code string) string {
		code = code[1:]
		if letter := strings.Index(`abtnvfr`, code); letter >= 0 {
			return "\a\b\t\n\v\f\r"[letter : letter+1]
		}
		if value, err := strconv.ParseUint(code, 8, 8); err == nil {
			return string([]byte{byte(value)})
		}
		return code // a quote or a backslash
	})
}
