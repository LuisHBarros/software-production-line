package workflow

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// matches says if a name matches a pattern as in [[ name == pattern ]] of Bash. There a star also
// matches a slash, and the extended patterns like !(a|b) always count.
//
// For a star right before such a list, as in *!(a|), Bash has a few answers that do not follow from
// its manual. This does not copy them.
func matches(pattern, name string) bool {
	return matcher{}.match(pattern, name)
}

// matcher remembers its answers, because a pattern with many stars asks the same thing again and
// again. The key is a pattern and a text.
type matcher map[[2]string]bool

func (m matcher) match(pattern, text string) bool {
	key := [2]string{pattern, text}
	answer, known := m[key]
	if !known {
		answer = m.find(pattern, text)
		m[key] = answer
	}
	return answer
}

func (m matcher) find(pattern, text string) bool {
	if pattern == "" {
		return text == ""
	}
	if list, rest, ok := extended(pattern); ok {
		return m.list(pattern[0], list, rest, text)
	}
	if pattern[0] == '*' {
		return m.split(text, func(_, end string) bool { return m.match(pattern[1:], end) })
	}
	if text == "" {
		return false
	}
	first, size := utf8.DecodeRuneInString(text)
	one, rest := character(pattern)
	return one(first) && m.match(rest, text[size:])
}

// split asks for each way to cut a text in two parts.
func (m matcher) split(text string, answer func(start, end string) bool) bool {
	for i := range text {
		if answer(text[:i], text[i:]) {
			return true
		}
	}
	return answer(text, "")
}

// list matches an extended pattern, and the rest of the pattern after it.
func (m matcher) list(sign byte, list []string, rest, text string) bool {
	inList := func(start string) bool {
		return slices.ContainsFunc(list, func(pattern string) bool { return m.match(pattern, start) })
	}
	again := "*(" + strings.Join(list, "|") + ")" + rest
	switch sign {
	case '!':
		return m.split(text, func(start, end string) bool { return !inList(start) && m.match(rest, end) })
	case '+':
		return m.split(text, func(start, end string) bool {
			return inList(start) && (m.match(rest, end) || start != "" && m.match(again, end))
		})
	case '*':
		return m.match(rest, text) || m.split(text, func(start, end string) bool {
			return start != "" && inList(start) && m.match(again, end)
		})
	case '?':
		if m.match(rest, text) {
			return true
		}
	}
	return m.split(text, func(start, end string) bool { return inList(start) && m.match(rest, end) })
}

// extended reads a list like @(a|b) at the start of a pattern. Without its end it is no list.
func extended(pattern string) (list []string, rest string, ok bool) {
	if len(pattern) < 2 || !strings.ContainsRune("?*+@!", rune(pattern[0])) || pattern[1] != '(' {
		return nil, "", false
	}
	depth, start := 0, 2
	for i := 2; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '[':
			if _, after, ok := bracket(pattern[i:]); ok {
				i = len(pattern) - len(after) - 1
			}
		case '(':
			depth++
		case '|':
			if depth == 0 {
				list, start = append(list, pattern[start:i]), i+1
			}
		case ')':
			if depth == 0 {
				return append(list, pattern[start:i]), pattern[i+1:], true
			}
			depth--
		}
	}
	return nil, "", false
}

// condition is what one character has to be.
type condition func(rune) bool

// character reads the part of a pattern that stands for one character.
func character(pattern string) (one condition, rest string) {
	switch pattern[0] {
	case '?':
		return func(rune) bool { return true }, pattern[1:]
	case '[':
		if one, rest, ok := bracket(pattern); ok {
			return one, rest
		}
	case '\\':
		if len(pattern) > 1 {
			pattern = pattern[1:]
		}
	}
	want, size := utf8.DecodeRuneInString(pattern)
	return func(got rune) bool { return got == want }, pattern[size:]
}

// bracket reads a set like [!a-z] at the start of a pattern. Without its end it is no set.
func bracket(pattern string) (one condition, rest string, ok bool) {
	inside := pattern[1:]
	not := inside != "" && strings.ContainsRune("!^", rune(inside[0]))
	if not {
		inside = inside[1:]
	}
	var parts []condition
	for first := true; inside != "" && (first || inside[0] != ']'); first = false {
		var part condition
		part, inside = member(inside)
		parts = append(parts, part)
	}
	if inside == "" {
		return nil, "", false
	}
	return func(got rune) bool {
		return not != slices.ContainsFunc(parts, func(part condition) bool { return part(got) })
	}, inside[1:], true
}

// classes are the ones that a set can name, like [:digit:].
var classes = map[string]condition{
	"alnum":  func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
	"alpha":  unicode.IsLetter,
	"ascii":  func(r rune) bool { return r <= unicode.MaxASCII },
	"blank":  func(r rune) bool { return r == ' ' || r == '\t' },
	"cntrl":  unicode.IsControl,
	"digit":  func(r rune) bool { return '0' <= r && r <= '9' },
	"graph":  func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) },
	"lower":  unicode.IsLower,
	"print":  unicode.IsPrint,
	"punct":  func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) },
	"space":  unicode.IsSpace,
	"upper":  unicode.IsUpper,
	"word":   func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' },
	"xdigit": func(r rune) bool { return strings.ContainsRune("0123456789abcdefABCDEF", r) },
}

// member reads one part of a set: a class, a range or a character.
func member(inside string) (part condition, rest string) {
	if name, after, ok := named(inside, ':'); ok {
		if class, known := classes[name]; known {
			return class, after
		}
		return func(rune) bool { return false }, after
	}
	low, rest := symbol(inside)
	if len(rest) < 2 || rest[0] != '-' || rest[1] == ']' {
		return func(got rune) bool { return got == low }, rest
	}
	high, rest := symbol(rest[1:])
	return func(got rune) bool { return low <= got && got <= high }, rest
}

// symbol reads a character of a set, also one like \x, [.x.] or [=x=].
func symbol(inside string) (symbol rune, rest string) {
	for _, sign := range []byte{'.', '='} {
		if name, after, ok := named(inside, sign); ok && utf8.RuneCountInString(name) == 1 {
			symbol, _ = utf8.DecodeRuneInString(name)
			return symbol, after
		}
	}
	if inside[0] == '\\' && len(inside) > 1 {
		inside = inside[1:]
	}
	symbol, size := utf8.DecodeRuneInString(inside)
	return symbol, inside[size:]
}

// named reads a name in a set that is between two signs, as in [:digit:].
func named(inside string, sign byte) (name, rest string, ok bool) {
	if !strings.HasPrefix(inside, "["+string(sign)) {
		return "", "", false
	}
	return strings.Cut(inside[2:], string(sign)+"]")
}
