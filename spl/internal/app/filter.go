package app

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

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

// FilterWarnings has a line for each value of the filter that nothing in the database has, with those that there are.
// It can be a typing error, or a feature that nobody has worked on yet. The lines can be printed, and have no secret
// that is known now.
func FilterWarnings(found *Metrics) []string {
	secrets := redact.New(os.Environ())
	quoted := func(value string) string {
		if value == "" {
			return `"" (unknown)`
		}
		return `"` + Visible(secrets.Text(value)) + `"`
	}
	there := found.Choices
	choices := [][]string{there.Features, there.Risks, there.Stages, there.Models}
	var warnings []string
	for i, value := range FilterValues(&found.Filter) {
		if *value == nil || slices.Contains(choices[i], **value) {
			continue
		}
		nothing := "no attempt"
		if i == 0 {
			nothing = "no attempt or intervention" // which has a feature, but none of the others
		}
		rest := "because there is " + nothing + " yet"
		if len(choices[i]) > 0 {
			var all []string
			for _, choice := range choices[i] {
				all = append(all, quoted(choice))
			}
			rest = "only " + strings.Join(all, ", ")
		}
		warnings = append(warnings, fmt.Sprintf("%s has the %s %s, %s", nothing, FilterNames[i], quoted(**value), rest))
	}
	return warnings
}
