package redact

import (
	"regexp"
	"slices"
	"strings"
)

// Files have the first two forms and URLs all of them.
const space = `(?: |\+|%20)`

var (
	beginKey = regexp.MustCompile(`-{4,5}` + space + `?BEGIN` + space + `(?:[A-Z0-9]+` + space + `)*PRIVATE` + space + `KEY` +
		`(?:` + space + `BLOCK)?` + space + `?-{4,5}`)
	endKey = regexp.MustCompile(`-{4,5}` + space + `?END` + space + `(?:[A-Z0-9]+` + space + `)*PRIVATE` + space + `KEY` +
		`(?:` + space + `BLOCK)?` + space + `?-{4,5}`)

	// lineBreak is also one inside a text in JSON, in a program or in a URL.
	lineBreak = regexp.MustCompile(`\r?\n|(?:\\+r)?\\+n|(?i:(?:%0d)?%0a)`)

	// noKey is what can be between two lines of a key: space, and lines about the key.
	noKey = regexp.MustCompile(`^(?:\s|\\+[nrt]|(?i:%0[ad])|(?:Proc-Type|DEK-Info|Version|Comment|Hash|Charset|MessageID): [^\n]*\n)*$`)

	number = regexp.MustCompile(`^[ \t]*[0-9]+`)
	word   = regexp.MustCompile(`[A-Za-z0-9]`)
	color  = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]|\\+[nrt]`)
)

// widestKey is how far the end of a key can be from its start.
const widestKey = 64 << 10

// widestMargin is how much can come before the lines of a key.
const widestMargin = 256

// blocks are the private keys of a text.
type blocks struct {
	found spans
	// open are the places after the start of a block that has no end. What looks like a key there is one, so
	// a writer must not forget the start before the last of these places.
	open spans
	// undecided is the start of a block whose end can still follow, or the length of the text.
	undecided int
}

// privateKeys finds the blocks with a private key. Everything up to the end of a block belongs to it, also
// lines that another stream printed in between. If the text is not complete, the end can still follow.
func privateKeys(text string, complete bool) blocks {
	b := blocks{undecided: len(text)}
	search := keySearch{text: text}
	for at := 0; ; {
		start, body := search.start(at)
		if start < 0 {
			return b
		}
		if end := search.end(body); end >= 0 {
			b.found.add(start, end)
			at = end
			continue
		}
		if !complete && len(text) < body+widestKey {
			b.undecided = start
			return b
		}
		to := search.lines(body)
		// A line that is longer comes before no key.
		before := text[max(0, start-widestMargin):start]
		b.found.add(start, body)
		b.found.addOpenKey(text, before[lineAt(before, len(before)):], max(body, search.done), to)
		b.open = append(b.open, span{start, to})
		search.done = max(search.done, to)
		at = body
	}
}

// keySearch looks through a text from left to right, and reads no part of it again for the next block.
type keySearch struct {
	text string
	next span // the first end of a block after the last start
	seen int  // up to here the last line is known
	line int  // where it begins
	done int  // up to here the lines of open blocks were searched
}

// start finds the next first line of a block, and where it ends. It returns -1 if there is none.
func (k *keySearch) start(at int) (start, body int) {
	for ; ; at += len("BEGIN") {
		next := strings.Index(k.text[at:], "BEGIN")
		if next < 0 {
			return -1, -1
		}
		at += next
		from := max(0, at-len("----- "))
		match := beginKey.FindStringIndex(k.text[from:min(len(k.text), at+200)])
		if match != nil && from+match[0] <= at {
			return from + match[0], from + match[1]
		}
	}
}

// end finds where the block ends, and is -1 if that is too far away.
func (k *keySearch) end(body int) int {
	if k.next.start < body {
		k.next = span{len(k.text), len(k.text) + widestKey + 1}
		if end := endKey.FindStringIndex(k.text[body:]); end != nil {
			k.next = span{body + end[0], body + end[1]}
		}
	}
	if k.next.end > body+widestKey {
		return -1
	}
	return k.next.end
}

// lines is how far the lines of a block without an end can go: over whole lines, if there are any.
func (k *keySearch) lines(body int) int {
	to := min(len(k.text), body+widestKey)
	if next := strings.LastIndexByte(k.text[k.seen:to], '\n'); next >= 0 {
		k.line = k.seen + next + 1
	}
	k.seen = to
	if to < len(k.text) && k.line > body {
		return k.line
	}
	return to
}

// addOpenKey adds what looks like a key after the start of a block. That can also be only a name in a text,
// so the other lines stay. The last line of a key can be short: it is one if the same comes before it as
// before the line above it.
func (s *spans) addOpenKey(text, before string, from, to int) {
	goesOn := true
	for from < to {
		line, next := text[from:to], to
		if found := lineBreak.FindStringIndex(line); found != nil {
			line, next = line[:found[0]], from+found[1]
		}
		parts := keyParts(line)
		if len(parts) == 0 && goesOn {
			parts = lastPart(line, before)
			// Lines about the key and signs of a program do not end it.
			goesOn = len(parts) == 0 && (!word.MatchString(line) || noKey.MatchString(line+"\n"))
		} else if len(parts) > 0 {
			before, goesOn = line[:parts[len(parts)-1].start], true
		}
		for _, part := range parts {
			start := from + part.start
			if end := (*s)[len(*s)-1].end; end <= start && noKey.MatchString(text[end:start]) {
				start = end
			}
			s.add(start, from+part.end)
		}
		from = next
	}
}

// keyParts finds what is as long as a line of a key and has the characters of one. A commit has no capitals.
func keyParts(line string) (found spans) {
	for at := 0; at < len(line); {
		if skip := color.FindStringIndex(line[at:min(len(line), at+32)]); skip != nil && skip[0] == 0 {
			at += skip[1]
			continue
		}
		end := keyPart(line, at)
		if end-at >= 40 && hasCapital(line[at:end]) {
			found.add(at, end)
		}
		at = max(end, at+1)
	}
	return found
}

// lastPart finds the last line of a key, or the start of one that was cut.
func lastPart(line, before string) spans {
	start := sameMargin(line, before)
	if start < 0 {
		return nil
	}
	end := keyPart(line, start)
	part, rest := line[start:end], color.ReplaceAllLiteralString(line[end:], "")
	alone := !word.MatchString(rest)
	// A shorter part says nothing about the key, and is rather a word.
	if alone && strings.HasSuffix(part, "=") || len(part) >= 8 && (alone ||
		hasCapital(part) && (len(part) >= 16 || strings.ContainsAny(part, "0123456789"))) {
		return spans{{start, end}}
	}
	return nil
}

// sameMargin is where a line goes on after what came before a key in another line, or -1 if it begins with
// something else. Only numbers can differ.
func sameMargin(line, before string) int {
	if len(before) > widestMargin {
		return -1
	}
	at := 0
	for before != "" {
		if theirs := len(number.FindString(before)); theirs > 0 {
			ours := len(number.FindString(line[at:]))
			if ours == 0 {
				return -1
			}
			before, at = before[theirs:], at+ours
			continue
		}
		if at == len(line) || line[at] != before[0] {
			return -1
		}
		before, at = before[1:], at+1
	}
	return at
}

// keyPart is where the characters of a key end that begin at a place. JSON can have \/ for a slash.
func keyPart(line string, at int) int {
	for at < len(line) {
		rest := line[at:]
		switch {
		case isBase64(rest[0]):
			at++
		case strings.HasPrefix(rest, `\/`):
			at += 2
		case len(rest) >= 3 && slices.Contains([]string{"%2B", "%2F", "%3D"}, strings.ToUpper(rest[:3])):
			at += 3
		default:
			return at
		}
	}
	return at
}

func hasCapital(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return r >= 'A' && r <= 'Z' })
}
