// Package visible makes a text from outside safe to print. Every message of spl goes through it, because the names
// of files and of what Git has can have any character.
package visible

import (
	"strings"
	"unicode"
)

// Text has question marks for what a terminal would obey.
func Text(text string) string {
	return strings.Map(func(char rune) rune {
		if Obeyed(char) {
			return '?'
		}
		return char
	}, text)
}

// Lines does the same for a text that can have several lines, and keeps them. A tab becomes four spaces, because
// Git has some in its errors.
func Lines(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n")
	for i, line := range lines {
		lines[i] = Text(line)
	}
	return strings.Join(lines, "\n")
}

// Obeyed says if a terminal can do something with a character instead of showing it. That is a control
// character, or one that turns the order of the text around it, so that code looks like other code.
func Obeyed(char rune) bool {
	return unicode.IsControl(char) || unicode.Is(unicode.Bidi_Control, char)
}
