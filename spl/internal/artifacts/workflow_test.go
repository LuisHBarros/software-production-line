package artifacts_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// What the next action needs beyond the statuses.

func TestTheRecommendationOfAVerification(t *testing.T) {
	const name = "docs/x/VERIFICATION.md"
	for title, test := range map[string]struct {
		text, want string
		line       int
	}{
		"approved":             {"# V\n\n## Recommendation\n\nAPPROVE — all is well\n", "APPROVE", 5},
		"changes":              {"## Recommendation\nREQUEST_CHANGES — R-001,\nAPPROVE later\n", "REQUEST_CHANGES", 2},
		"alone":                {"## Recommendation\n\nAPPROVE", "APPROVE", 3},
		"bold":                 {"## Recommendation\n\n**APPROVE** — done\n", "APPROVE", 3},
		"code":                 {"## Recommendation\n\n`REQUEST_CHANGES`: more\n", "REQUEST_CHANGES", 3},
		"Windows lines":        {"## Recommendation\r\n\r\nAPPROVE\r\n", "APPROVE", 3},
		"the placeholder":      {"## Recommendation\n\n<APPROVE / REQUEST_CHANGES> — <reason>\n", "", 3},
		"a sentence":           {"## Recommendation\n\nI would APPROVE this.\n", "", 3},
		"a longer word":        {"## Recommendation\n\nAPPROVED\n", "APPROVED", 3},
		"nothing below":        {"# V\n## Recommendation\n\n## Notes\nAPPROVE\n", "", 2},
		"no section":           {"# V\n\nAPPROVE\n", "", 1},
		"a word in a section":  {"## R-001 — One\nStatus: BLOCKED\nAPPROVE\n## Recommendation\nAPPROVE\n", "APPROVE", 5},
		"a section with a tag": {"## Recommendations for later\nAPPROVE\n## Recommendation\nREQUEST_CHANGES\n", "REQUEST_CHANGES", 4},
	} {
		t.Run(title, func(t *testing.T) {
			got := readText(t, "VERIFICATION.md", test.text).Verification.Recommendation
			want := artifacts.Value{Source: artifacts.Source{File: name, Line: test.line}, Text: test.want}
			if got != want {
				t.Errorf("read %+v, want %+v", got, want)
			}
		})
	}
}

// Only features that are finished, so the files do not change.
func TestTheVerificationsOfThisRepository(t *testing.T) {
	for feature, want := range map[string][2]string{
		"project-agnostic": {"APPROVE", "fe234f64f033a66b18fe4a5d70ca46cf12ebfe94"},
		"split-ralph":      {"APPROVE", "98e7e296575584647b854f35962904425ba8acdc"},
	} {
		found := read(t, framework, "docs/"+feature).Verification
		if got := [2]string{found.Recommendation.Text, found.VerifiedCommit.Text}; got != want {
			t.Errorf("%s has %q, want %q", feature, got, want)
		}
	}
}

func TestTheEnforcementOfALearning(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"docs/x/other.md": "", learnings: `# Learnings
## L-001 — One
- Status: APPROVED
- Enforcement commit: 0123abc
### Action
- Enforcement commit: in the text
## L-002 — Two
- Status: APPROVED
`})
	var got []artifacts.Value
	for _, learning := range read(t, root, "docs/x").Learnings {
		got = append(got, learning.Enforcement)
	}
	want := []artifacts.Value{
		{Source: artifacts.Source{File: learnings, Line: 4}, Text: "0123abc"},
		{Source: artifacts.Source{File: learnings, Line: 7}},
	}
	if !slices.Equal(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

// The findings are the ones that artifacts.sh counts.
func TestTheFindingsThatTheLearningsCite(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"docs/x/other.md": "", learnings: `# Learnings
- x/R-001 is before any learning
## L-001 — One
- Status: PROPOSED
- Mechanism: x/R-002
### Evidence

- x/R-003
- x/R-004: again in other/R-005
  - x/R-006
### Action
- x/R-007
## Without a learning

- a b/R-008: no rule is needed
* x/R-009
- R-010
## More
- x/R-011
`})
	want := []artifacts.Citation{
		{Source: artifacts.Source{File: learnings, Line: 8}, Finding: "x/R-003"},
		{Source: artifacts.Source{File: learnings, Line: 9}, Finding: "x/R-004"},
		{Source: artifacts.Source{File: learnings, Line: 15}, Finding: "a b/R-008"},
	}
	if got := read(t, root, "docs/x").Cited; !slices.Equal(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

func TestTheTasksInATextAreThoseOfTheFile(t *testing.T) {
	file := features["go"] + "/TASKS.md"
	text, err := os.ReadFile(filepath.Join(framework, "tests/fixtures/go/project", file))
	if err != nil {
		t.Fatal(err)
	}
	d := &dump{}
	d.tasks(artifacts.TasksIn(file, string(text)))
	var want []string
	for _, line := range strings.Split(golden(t, "go"), "\n") {
		if strings.HasPrefix(line, file) {
			want = append(want, line+"\n")
		}
	}
	same(t, d.String(), strings.Join(want, ""))
}
