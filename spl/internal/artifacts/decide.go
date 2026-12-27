package artifacts

// ChangesRequested is the trailer of a commit in which a person asks for changes. It names the file, because its status
// can be the same as before.
const ChangesRequested = "Changes-Requested"

// DecisionIn is what a person can decide in the text of a file, with its value of now. The name says what the file is, as
// for Decisions. Of is Status, or the ID of a finding or a learning.
func DecisionIn(file, text, of string) (Decision, error) { return Decision{}, nil }

// Decide is the text of the file with another value of a decision. Everything else stays as it is.
func Decide(file, text, of, value string) (string, error) { return "", nil }

// RequestedIn has the files that the message of a commit asks to change.
func RequestedIn(message string) []string { return nil }
