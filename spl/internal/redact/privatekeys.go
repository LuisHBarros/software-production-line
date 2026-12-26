package redact

import (
	"regexp"
	"strings"
)

// Files have the first two forms and URLs all of them.
const space = `(?: |\+|%20)`

var (
	beginKey = regexp.MustCompile(`-{4,5}` + space + `?BEGIN` + space + `(?:[A-Z0-9]+` + space + `)*PRIVATE` + space + `KEY` +
		`(?:` + space + `BLOCK)?` + space + `?-{4,5}`)
	endKey = regexp.MustCompile(`-{4,5}` + space + `?END` + space + `(?:[A-Z0-9]+` + space + `)*PRIVATE` + space + `KEY` +
		`(?:` + space + `BLOCK)?` + space + `?-{4,5}`)

	// sameLine is the start of a key without line breaks, as JSON has it.
	sameLine = regexp.MustCompile(`^(?:(?:\\+[nrt]|(?i:%0[ad])|[ \t])*(?:[A-Za-z0-9+/=]|(?i:%2b|%2f|%3d)){16,})+`)
	header   = regexp.MustCompile(`(?:Proc-Type|DEK-Info|Version|Comment|Hash|Charset|MessageID): `)
)

// widestKey is how far the end of a key can be from its start.
const widestKey = 64 << 10

// privateKeys finds the blocks with a private key. Everything up to the end of a block belongs to it, also
// lines that another stream printed in between. If more text can follow, a block whose end is not there
// yet is undecided, and its start is returned. Otherwise it is the length of the text.
func privateKeys(text string, complete bool) (found spans, undecided int) {
	last := span{0, 0} // the first end of a block after the place where the search is
	for at := 0; ; {
		next := strings.Index(text[at:], "BEGIN")
		if next < 0 {
			return found, len(text)
		}
		at += next
		from := max(0, at-len("----- "))
		match := beginKey.FindStringIndex(text[from:min(len(text), at+200)])
		if match == nil || from+match[0] > at {
			at += len("BEGIN")
			continue
		}
		start, body := from+match[0], from+match[1]
		if last.start < body {
			last = span{len(text), len(text) + widestKey + 1}
			if end := endKey.FindStringIndex(text[body:]); end != nil {
				last = span{body + end[0], body + end[1]}
			}
		}
		switch {
		case last.end <= body+widestKey:
			at = last.end
		case !complete && len(text) < body+widestKey:
			return found, start
		default:
			at = body + withoutEnd(text[body:min(len(text), body+widestKey)])
		}
		found.add(start, at)
	}
}

// withoutEnd is the length of what looks like a key after its first line. The start of a block can also be
// only a name in a text.
func withoutEnd(text string) (length int) {
	length = len(sameLine.FindString(text))
	rest, _, _ := strings.Cut(text[length:], "\n")
	if strings.TrimLeft(rest, " \t\r") != "" {
		return length
	}
	at := min(len(text), length+len(rest)+1)
	for line := range strings.Lines(text[at:]) {
		at += len(line)
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		if !header.MatchString(line) && !isKeyLine(words) {
			break
		}
		length = at - len(line) + len(strings.TrimRight(line, " \t\r\n"))
	}
	return length
}

// isKeyLine says if a line has a part of a key, maybe after a number or a time.
func isKeyLine(words []string) bool {
	last := words[len(words)-1]
	if strings.IndexFunc(last, func(r rune) bool { return r > 127 || !isBase64(byte(r)) }) >= 0 {
		return false
	}
	return len(last) >= 40 || len(last) >= 16 && !strings.ContainsFunc(strings.Join(words[:len(words)-1], ""), isAlpha)
}

func isAlpha(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }
