package redact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	// shortest is the length from which a value is hidden at all. So a value of up to three characters is
	// stored. A log without every "a" is of no use, and says what the value is.
	shortest = 4
	// long is the length from which a value is hidden also inside a word. A shorter one is hidden only as a
	// whole word and after a flag, as in -phunter2.
	long = 8
)

// isSecret says if the value of a variable with this name is a secret.
func isSecret(name string) bool {
	name = strings.ToUpper(name)
	return slices.ContainsFunc([]string{"TOKEN", "SECRET", "KEY", "PASSWORD"},
		func(word string) bool { return strings.Contains(name, word) })
}

// worthHiding has the value of a variable without the space around it, and each long line if there are
// several, because a program can print only some of them, or put something before each.
func worthHiding(text string) (values []string) {
	text = strings.TrimSpace(text)
	// Settings like TOKENIZERS_PARALLELISM=false.
	if len(text) < shortest || strings.EqualFold(text, "true") || strings.EqualFold(text, "false") {
		return nil
	}
	values = append(values, text)
	if strings.Contains(text, "\n") {
		for line := range strings.Lines(text) {
			if line = strings.TrimSpace(line); len(line) >= long {
				values = append(values, line)
			}
		}
	}
	return values
}

// value is the value of a variable.
type value struct {
	text string
	// part is the longest part that every form has as it is.
	part string
	// forms finds the value in every form, and is nil if there is only one.
	forms *regexp.Regexp
}

// form is how much longer a character can be in another form, for example \\\\u0022 for a quote.
const form = 16

func (v value) widest() int {
	if v.forms != nil {
		return form*len(v.text) + 256
	}
	return 2*len(v.text) + 256 // broken over lines, with a margin
}

// mostSpecial is the length up to which every mixture of forms is found. A pattern for a longer value is
// too slow, so there each form counts only if the whole value has it.
const mostSpecial = 512

// valuesOf has everything to look for if a variable has this value.
func valuesOf(text string) []value {
	if len(text) <= mostSpecial {
		return []value{newValue(text)}
	}
	forms := []string{text, url.QueryEscape(text), url.PathEscape(text)}
	for _, forHTML := range []bool{false, true} {
		inner := inJSON(text, forHTML)
		forms = append(forms, inner, inJSON(inner, forHTML))
	}
	forms = append(forms, strings.ReplaceAll(text, "'", `'\''`), strings.ReplaceAll(text, "'", `'"'"'`))
	slices.Sort(forms)
	var values []value
	for _, form := range slices.Compact(forms) {
		values = append(values, value{text: form})
	}
	return values
}

// inJSON is a text as JSON has it between the quotes. For HTML it hides characters like <.
func inJSON(text string, forHTML bool) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(forHTML)
	if err := encoder.Encode(text); err != nil {
		return text // no text gets here
	}
	return strings.TrimSuffix(strings.TrimPrefix(out.String(), `"`), "\"\n")
}

// newValue is a value whose characters can each have a form of their own.
func newValue(text string) value {
	one := value{text: text}
	var pattern strings.Builder
	from, special := 0, false
	keep := func(to int) { // the part since the last special character
		if part := text[from:to]; len(part) > len(one.part) {
			one.part = part
		}
		pattern.WriteString(regexp.QuoteMeta(text[from:to]))
	}
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if !isPlain(r) {
			keep(i)
			if r == utf8.RuneError {
				pattern.WriteString("(?s:.)") // a byte that is no text
			} else {
				pattern.WriteString(formsOf(r))
			}
			from, special = i+size, true
		}
		i += size
	}
	keep(len(text))
	if special {
		one.forms = regexp.MustCompile(pattern.String())
	}
	return one
}

// isPlain is for the characters that have only one form.
func isPlain(r rune) bool { return r < utf8.RuneSelf && (isWord(byte(r)) || r == '.' || r == '~') }

// formsOf is a pattern for a character as it is, in a URL, and with a backslash for JSON, for a shell or for
// a programming language. JSON in JSON has more than one backslash.
func formsOf(r rune) string {
	forms := []string{regexp.QuoteMeta(string(r))}
	add := func(format string, values ...any) { forms = append(forms, fmt.Sprintf(format, values...)) }
	inURL, octal, hex, unicodes := "", "", "", ""
	for _, b := range []byte(string(r)) {
		inURL += fmt.Sprintf(`%%(?:25)*%02x`, b)
		octal += fmt.Sprintf(`\\+%03o`, b)
		hex += fmt.Sprintf(`\\+x%02x`, b)
	}
	for _, unit := range utf16.Encode([]rune{r}) {
		unicodes += fmt.Sprintf(`\\+u%04x`, unit)
	}
	add("(?i:%s|%s|%s|%s)", inURL, octal, hex, unicodes)
	if r > 0xffff {
		add(`\\+(?i:U%08x|u\{%x\})`, r, r)
	} else if r > 0x7f && r <= 0xff {
		add(`\\+(?i:x%02x)`, r)
	}
	if unicode.IsPrint(r) {
		add(`\\+%s`, regexp.QuoteMeta(string(r)))
	}
	switch r {
	case ' ':
		add(`\+`)
	case '\'':
		add(`'\\+''|'\\*"'\\*"'|''`) // a shell, Python and SQL end the quotes, or double it
	case '"':
		add(`""`)
	case '\\':
		add(`\\+`)
	case '\t':
		add(`\\+t`)
	case '\r':
		add(`\\+r`)
	case '\n':
		add(`\r\n|\\+n|\\+r\\+n|(?i:%%0d%%0a)`)
	}
	return "(?:" + strings.Join(forms, "|") + ")"
}

// in finds the value in a text.
func (v value) in(text string) (found spans) {
	add := func(start, end int) {
		if len(v.text) >= long || (startsWord(text, start) || afterFlag(text, start)) && (end == len(text) || !isLetter(text[end])) {
			found.add(start, end)
		}
	}
	if v.forms == nil {
		for at := 0; ; at++ {
			next := strings.Index(text[at:], v.text)
			if next < 0 {
				return found
			}
			at += next
			add(at, at+len(v.text))
		}
	}
	for _, near := range v.near(text) {
		for _, match := range v.forms.FindAllStringIndex(text[near.start:near.end], -1) {
			add(near.start+match[0], near.start+match[1])
		}
	}
	return found
}

// afterFlag says if a dash and one letter come right before a place, and the dash is not inside a word.
func afterFlag(text string, at int) bool {
	return at >= 2 && isLetter(text[at-1]) && text[at-1] > '9' && text[at-2] == '-' && startsWord(text, at-2)
}

// near is where the text can have the value: around its longest part, because a pattern is slow.
func (v value) near(text string) (places spans) {
	if v.part == "" {
		return spans{{0, len(text)}}
	}
	for at := 0; ; at += len(v.part) {
		next := strings.Index(text[at:], v.part)
		if next < 0 {
			return places
		}
		at += next
		places.add(max(0, at-form*len(v.text)), min(len(text), at+form*len(v.text)))
	}
}

// broken is a text without its line breaks and the space around them, because some programs break a line that
// is too long.
type broken struct {
	text   string
	joints []joint
}

// joint is where a line break was.
type joint struct{ at, original int } // of what follows it, in the text without and with breaks

func withoutBreaks(text string) broken {
	if !strings.Contains(text, "\n") {
		return broken{}
	}
	var b broken
	var out strings.Builder
	out.Grow(len(text))
	at := 0
	for line := range strings.Lines(text) {
		inner := strings.TrimLeft(line, " \t")
		b.joints = append(b.joints, joint{out.Len(), at + len(line) - len(inner)})
		out.WriteString(strings.TrimRight(inner, " \t\r\n"))
		at += len(line)
	}
	b.text = out.String()
	return b
}

// find has the places in the original text where a break is in the middle of a value.
func (b broken) find(v value) (found spans) {
	if len(v.text) < long || b.text == "" {
		return nil
	}
	for _, one := range v.in(b.text) {
		first, last := b.line(one.start), b.line(one.end-1)
		if first != last {
			start, end := b.joints[first], b.joints[last]
			found.add(start.original+one.start-start.at, end.original+one.end-end.at)
		}
	}
	return found
}

// line is the number of the line that has this place. An empty line has none.
func (b broken) line(place int) int {
	after, _ := slices.BinarySearchFunc(b.joints, place+1, func(j joint, at int) int { return j.at - at })
	return after - 1
}
