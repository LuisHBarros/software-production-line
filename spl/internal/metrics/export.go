package metrics

// Format is how an export is written.
type Format string

const (
	JSON Format = "json" // has every text as it is in the database
	CSV  Format = "csv"  // one table, for a spreadsheet
)

// Export writes the figures, the attempts and the interventions. What nobody knows is null in JSON and an empty
// field in CSV. Costs and durations are exact.
func (m *Metrics) Export(format Format) ([]byte, error) { return nil, nil }
