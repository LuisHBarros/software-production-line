package workflow

import (
	"os/exec"
	"strings"
	"testing"
)

// Bash itself says what a pattern in Protected branches means, as in require_feature_branch.
func TestMatchesIsThePatternOfBash(t *testing.T) {
	names := []string{"feature/x", "release/1.2/a", "a[b]c", "fix+a.b", `a\b`, "a-b", "a]b", "a^b", "a!b", "a&&b"}
	patterns := []string{
		"", "*", "**", "feature/x", "feature", "Feature/*", "feature/?", "feature?x", "release/*", "release/1.*", "*/x",
		"release/**/a", "fix+a.b", "fix+a?b", "fix.a.b", "?n?", `feature/\x`, `a\[b\]c`, `a\\b`, `a\*b`, `feature/x\`,
		"feature/[a-z]", "feature/[!a-z]", "feature/[^x]", "feature/[xy]*", "[ef]*", "[[:lower:]]*x", "feature/[[:digit:]]",
		"a[b]c", "a[[]b[]]c", "a[]]b", "a[!]]b", "a[^]b]b", `a[\]]b`, `a[\\]b`, "a[x-]b", "a[-x]b", "a[x^]b", "a[!^]b", "a[&&]*b",
		"[", "a[b", "a[]b", "]", "a]b", "(a|b)*", "a-b|x", "$", "^a-b$",
	}
	script := `names=("${@:1:$1}"); names=("${names[@]:1}"); shift "$1"
for name in "${names[@]}"; do for pattern; do [[ $name == $pattern ]] && echo yes || echo no; done; done`
	// The first argument says where the patterns start.
	args := append([]string{"-c", script, "bash", "11"}, names...)
	out, err := exec.Command("bash", append(args, patterns...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	answers := strings.Fields(string(out))
	if len(answers) != len(names)*len(patterns) {
		t.Fatalf("%d answers for %d names and %d patterns", len(answers), len(names), len(patterns))
	}
	for i, answer := range answers {
		name, pattern := names[i/len(patterns)], patterns[i%len(patterns)]
		if got := matches(pattern, name); got != (answer == "yes") {
			t.Errorf("%q matches %q: %t, but Bash says %s", name, pattern, got, answer)
		}
	}
}
