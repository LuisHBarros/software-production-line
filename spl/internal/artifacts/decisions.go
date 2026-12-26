package artifacts

// Decision is a value that only a person may set.
type Decision struct {
	Source
	Of    string // Status, or the ID of a finding or a learning
	Value string // APPROVED, REJECTED or DEFERRED
}

// Decisions has the decisions in the text of a file, for example of an older commit.
func Decisions(string, string) []Decision { return nil }
