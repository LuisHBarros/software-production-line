package app

// FilterNames are what the attempts can be filtered by, in the order of FilterValues.
var FilterNames = []string{"feature", "risk", "stage", "model"}

// FilterValues are the parts of a filter. Nil lets every value through, and an empty one only the unknown ones.
func FilterValues(filter *MetricsFilter) []**string {
	return []**string{&filter.Feature, &filter.Risk, &filter.Stage, &filter.Model}
}

// FilterText says what a part of a filter lets through.
func FilterText(value *string, name string) string {
	switch {
	case value == nil:
		return "every " + name
	case *value == "":
		return "unknown " + name
	}
	return *value
}

// FilterTexts has every part of a filter, with its name if the value does not say it.
func FilterTexts(filter MetricsFilter) []string {
	var parts []string
	for i, value := range FilterValues(&filter) {
		text := FilterText(*value, FilterNames[i])
		if *value != nil && **value != "" {
			text = FilterNames[i] + " " + text
		}
		parts = append(parts, text)
	}
	return parts
}
