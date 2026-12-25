package app

// Wrap breaks a text at the spaces between its words into lines of this width, and keeps all others, so
// that a path can be copied. Only a word that is longer than a line is broken too, after a slash if it
// has one. What could control the terminal becomes a question mark, because names of files can have any
// character.
func Wrap(text string, width int) []string { return nil }
