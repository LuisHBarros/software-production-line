package app_test

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

func TestWrap(t *testing.T) {
	for name, test := range map[string]struct {
		text string
		want []string
	}{
		"empty":                       {"", []string{""}},
		"fits":                        {"0123456789", []string{"0123456789"}},
		"between words":               {"one two three four", []string{"one two", "three four"}},
		"more spaces in a path":       {"a  b.go", []string{"a  b.go"}},
		"a path at its slashes":       {"see docs/a/plans/x.md", []string{"see", "docs/a/", "plans/x.md"}},
		"a long word":                 {"0123456789abcdefghijk", []string{"0123456789", "abcdefghij", "k"}},
		"a slash after the limit":     {"0123456789/a", []string{"0123456789", "/a"}},
		"a hyphen after the limit":    {"0123456789-", []string{"0123456789", "-"}},
		"two hyphens at the limit":    {"012345678--", []string{"012345678-", "-"}},
		"the rest of a line is used":  {"0123456789ab cd", []string{"0123456789", "ab cd"}},
		"wide characters":             {"料金料金料金", []string{"料金料金料", "金"}},
		"wide at an odd limit":        {"a料金料金料金", []string{"a料金料金", "料金"}},
		"what controls the terminal":  {"a\x1b[31m\nb", []string{"a?[31m?b"}},
		"what controls it in Unicode": {"a\u009b31m", []string{"a?31m"}},
		"what turns the text around":  {"a\u202eb\u2066c", []string{"a?b?c"}},
	} {
		t.Run(name, func(t *testing.T) { same(t, app.Wrap(test.text, 10), test.want) })
	}
}

// No text may make a line longer than the panel or the terminal that it is for.
func TestWrapKeepsTheWidth(t *testing.T) {
	const word = "a-b/--//料-金/x"
	for width := 2; width <= 20; width++ {
		text := strings.Repeat(word, 5) + " " + word
		lines := app.Wrap(text, width)
		for _, line := range lines {
			if lipgloss.Width(line) > width {
				t.Errorf("%d columns instead of %d: %q", lipgloss.Width(line), width, line)
			}
		}
		if got := strings.Join(lines, ""); strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(text, " ", "") {
			t.Errorf("width %d: %q lost a part of the text", width, lines)
		}
	}
}
