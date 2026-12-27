package artifacts_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

const (
	aPlan     = "docs/x/PLAN.md"
	aReview   = "docs/x/REVIEW.md"
	aRequest  = "docs/x/REQUIREMENTS.md"
	aLearning = "docs/LEARNINGS.md"
)

func TestDecideChangesOneLine(t *testing.T) {
	const findings = "# Review\n\n### R-001 — a\n\n- Decision: PENDING\n\nSo:\n- Decision: later\n\n### R-0010 — b\n- Decision: PENDING\n## End\n- Decision: PENDING"
	const learned = "## L-001 — a\n\n- Status: PROPOSED\n- Occurrences: 1\n\n### Action\n\n- Status: none\n\n## L-002 — b\n- Status: PROPOSED\n"
	for name, test := range map[string]struct{ file, text, of, value, old, changed string }{
		"a plan":                     {aPlan, "# X\n\n- Status: PROPOSED\n\n- Status: PROPOSED\n", "Status", "APPROVED", "X\n\n- Status: PROPOSED", "X\n\n- Status: APPROVED"},
		"a project":                  {"docs/PROJECT.md", "- Status: PROPOSED\n- Check: x\n", "Status", "APPROVED", "PROPOSED", "APPROVED"},
		"requirements":               {aRequest, "- Status: PROPOSED\n## Request\n> - Status: PROPOSED\n", "Status", "REJECTED", "- Status: PROPOSED\n##", "- Status: REJECTED\n##"},
		"lines of Windows":           {aPlan, "# X\r\n- Status: `PROPOSED` \r\nmore\r\n", "Status", "APPROVED", " `PROPOSED` ", " APPROVED"},
		"no line break at the end":   {aPlan, "# X\n- Status:", "Status", "APPROVED", "Status:", "Status: APPROVED"},
		"a word that nobody knows":   {aPlan, "- Status: APPROVED if it works\n", "Status", "APPROVED", " if it works", ""},
		"the same value":             {aPlan, "- Status: PROPOSED\n", "Status", "PROPOSED", "", ""},
		"a finding":                  {aReview, strings.Replace(findings, "- Decision: later\n", "", 1), "R-001", "DEFERRED", "- Decision: PENDING\n\nSo", "- Decision: DEFERRED\n\nSo"},
		"a finding with a like ID":   {aReview, findings, "R-0010", "REJECTED", "b\n- Decision: PENDING", "b\n- Decision: REJECTED"},
		"a learning":                 {aLearning, learned, "L-001", "APPROVED", "a\n\n- Status: PROPOSED", "a\n\n- Status: APPROVED"},
		"the last learning":          {aLearning, learned, "L-002", "REJECTED", "b\n- Status: PROPOSED", "b\n- Status: REJECTED"},
		"what a terminal would obey": {aPlan, "\x1b[2J\n- Status: PROPOSED\n\x00\xff\n", "Status", "APPROVED", "PROPOSED", "APPROVED"},
	} {
		got, err := artifacts.Decide(test.file, test.text, test.of, test.value)
		if want := strings.Replace(test.text, test.old, test.changed, 1); err != nil || got != want {
			t.Errorf("%s: %q and %v, want %q", name, got, err, want)
		}
		decided, err := artifacts.DecisionIn(test.file, got, test.of)
		if err != nil || decided.Value != test.value || decided.Of != test.of || decided.File != test.file {
			t.Errorf("%s: it has %+v and %v then", name, decided, err)
		}
	}
}

func TestDecideRefusesWhatIsNotClear(t *testing.T) {
	for name, test := range map[string]struct{ file, text, of, want string }{
		"no status":                     {aPlan, "# X\n", "Status", aPlan + ` has no line "- Status:"`},
		"another thing in a plan":       {aPlan, "- Status: PROPOSED\n", "R-001", aPlan + " has only a Status to decide, not R-001"},
		"the status of the request":     {aRequest, "# X\n\n## Request\n\n- Status: PROPOSED\n", "Status", aRequest + `:5: "- Status:" has to stand before the first section`},
		"no such finding":               {aReview, "### R-001 — a\n- Decision: PENDING\n", "R-002", aReview + " has no R-002"},
		"the status of a review":        {aReview, "- Status: PENDING\n", "Status", aReview + " has no Status"},
		"a finding without a decision":  {aReview, "\n### R-001 — a\n", "R-001", aReview + `:2: R-001 has no line "- Decision:"`},
		"a finding with two decisions":  {aReview, "### R-001 — a\n- Decision: PENDING\n- Decision: APPROVED\n", "R-001", aReview + `:2: R-001 has the line "- Decision:" more than once`},
		"a finding that is there twice": {aReview, "### R-001 — a\n- Decision: PENDING\n### R-001 — b\n- Decision: PENDING\n", "R-001", aReview + ":3: R-001 is already on line 1"},
		"a learning without a status":   {aLearning, "## L-001 — a\n### Action\n- Status: PROPOSED\n", "L-001", aLearning + `:1: L-001 has no line "- Status:"`},
	} {
		if got, err := artifacts.Decide(test.file, test.text, test.of, "APPROVED"); err == nil || err.Error() != test.want {
			t.Errorf("%s: %q and %v, want %s", name, got, err, test.want)
		}
	}
}

func TestFixesApprovedIn(t *testing.T) {
	for message, want := range map[string][]string{
		"docs: approve FIX-001 of x\n\nFixes-Approved: docs/x/TASKS.md\n": {"docs/x/TASKS.md"},
		"docs: x\n\n> Fixes-Approved: docs/x/TASKS.md\n":                  nil,
		"docs: request changes\n\nChanges-Requested: docs/x/PLAN.md\n":    nil,
		"docs: x\n\nFixes-Approved: docs/x/TASKS.md\n\nmore words":        nil,
	} {
		if got := artifacts.FixesApprovedIn(message); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, want %q", message, got, want)
		}
	}
}

func TestRequestedIn(t *testing.T) {
	for message, want := range map[string][]string{
		"": nil,
		"docs: request changes\n\n> more\n\nChanges-Requested: docs/x/PLAN.md\n":                   {"docs/x/PLAN.md"},
		"docs: x\n\nSigned-off-by: a\nChanges-Requested: a/PLAN.md\nChanges-Requested:  b/PLAN.md": {"a/PLAN.md", "b/PLAN.md"},
		"docs: x\n\nChanges-Requested: docs/x/PLAN.md\n\nmore words":                               nil,
		"docs: x\n\n> Changes-Requested: docs/x/PLAN.md\n":                                         nil,
		"Changes-Requested: docs/x/PLAN.md":                                                        nil, // a subject
		"docs: x\n\nChanges-Requested:\n":                                                          nil,
	} {
		if got := artifacts.RequestedIn(message); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, want %q", message, got, want)
		}
	}
}

func TestBesidesADecision(t *testing.T) {
	const review = "# Review\n\n- Base: main\n\n### R-001 — a\n\n- Decision: PENDING\n\nText.\n\n### R-002 — b\n- Decision: PENDING\n\n## Risks\n\nNone.\n"
	const learned = "# L\n\n## L-001 — a\n\n- Status: PROPOSED\n\n### Action\n\nNone.\n\n## L-002 — b\n- Status: PROPOSED\n"
	for name, test := range map[string]struct {
		file, before string
		change       []string // old and new texts
		want         []string
	}{
		"nothing":                 {aReview, review, nil, nil},
		"only the decision":       {aReview, review, []string{"a\n\n- Decision: PENDING", "a\n\n- Decision: APPROVED"}, nil},
		"another decision":        {aReview, review, []string{"b\n- Decision: PENDING", "b\n- Decision: APPROVED"}, []string{"R-002"}},
		"its own text":            {aReview, review, []string{"Text.", "More."}, []string{"R-001"}},
		"other lines":             {aReview, review, []string{"Base: main", "Base: dev", "None.", "Some."}, []string{""}},
		"all of them":             {aReview, review, []string{"main", "dev", "Text.", "More.", "b\n", "c\n"}, []string{"R-001", "R-002", ""}},
		"a new finding":           {aReview, review, []string{"## Risks", "### R-003 — c\n\n- Decision: PENDING\n\n## Risks"}, []string{"R-003"}},
		"a finding that is gone":  {aReview, review, []string{"### R-002 — b\n- Decision: PENDING\n", ""}, []string{"R-002"}},
		"a file without the text": {aReview, "", []string{"", review}, []string{"R-001", "R-002", ""}},
		"empty lines":             {aReview, review, []string{"Text.\n", "\nText.\n\n"}, nil},
		"lines of Windows":        {aReview, review, []string{"\n", "\r\n"}, nil},
		"another learning":        {aLearning, learned, []string{"b\n- Status: PROPOSED", "b\n- Status: APPROVED"}, []string{"L-002"}},
		"its own action":          {aLearning, learned, []string{"None.", "Some."}, []string{"L-001"}},
	} {
		of := "R-001"
		if test.file == aLearning {
			of = "L-001"
		}
		now := test.before
		if len(test.change) > 0 && test.change[0] == "" {
			now = test.change[1]
		} else if len(test.change) > 0 {
			now = strings.NewReplacer(test.change...).Replace(now)
		}
		if got := artifacts.Besides(test.file, test.before, now, of); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %q, want %q", name, got, test.want)
		}
	}
}
