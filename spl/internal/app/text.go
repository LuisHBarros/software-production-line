package app

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Wrap breaks a text at the spaces between its words into lines of this width, and keeps all others, so
// that a path can be copied. Only a word that is longer than a line is broken too, after a slash if it
// has one. What could control the terminal becomes a question mark, because names of files can have any
// character.
func Wrap(text string, width int) []string {
	var lines []string
	line := ""
	for i, word := range strings.Split(Visible(text), " ") {
		if longer := line + " " + word; i > 0 && lipgloss.Width(longer) <= width {
			line = longer
			continue
		}
		if i > 0 {
			lines = append(lines, line)
		}
		parts := split(word, width)
		lines = append(lines, parts[:len(parts)-1]...)
		line = parts[len(parts)-1]
	}
	return append(lines, line)
}

// split breaks a word into parts of at most this width. A character that is wider stays whole.
func split(word string, width int) []string {
	var parts []string
	for lipgloss.Width(word) > width {
		part := ansi.Truncate(word, width, "")
		if part == "" {
			break
		}
		if slash := strings.LastIndex(part, "/"); slash >= 0 {
			part = part[:slash+1]
		}
		parts = append(parts, part)
		word = word[len(part):]
	}
	return append(parts, word)
}

// Visible has question marks for what a terminal would obey, so that it can be printed.
func Visible(text string) string {
	return strings.Map(func(char rune) rune {
		if obeyed(char) {
			return '?'
		}
		return char
	}, text)
}

// obeyed says if a terminal can do something with a character instead of showing it. That is a control
// character, or one that turns the order of the text around it, so that code looks like other code.
func obeyed(char rune) bool {
	return unicode.IsControl(char) || unicode.Is(unicode.Bidi_Control, char)
}
