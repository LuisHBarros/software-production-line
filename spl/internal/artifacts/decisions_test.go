package artifacts_test

import (
	"reflect"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

func TestDecisionsHasWhatOnlyAPersonMaySet(t *testing.T) {
	at := func(file string, line int, of, value string) artifacts.Decision {
		return artifacts.Decision{Source: artifacts.Source{File: file, Line: line}, Of: of, Value: value}
	}
	for name, test := range map[string]struct {
		file, text string
		want       []artifacts.Decision
	}{
		"an approved plan": {"docs/x/PLAN.md", "# X\n\n- Status: `APPROVED`\r\n- Status: PROPOSED\n",
			[]artifacts.Decision{at("docs/x/PLAN.md", 3, "Status", "APPROVED")}},
		"rejected requirements": {"docs/x/REQUIREMENTS.md", "# X\n\n- Status: REJECTED\n\n## Request\n\n> - Status: APPROVED\n",
			[]artifacts.Decision{at("docs/x/REQUIREMENTS.md", 3, "Status", "REJECTED")}},
		"a rejected project": {"docs/PROJECT.md", "- Status: REJECTED\n",
			[]artifacts.Decision{at("docs/PROJECT.md", 1, "Status", "REJECTED")}},
		"a plan that waits":        {"docs/x/PLAN.md", "- Status: PROPOSED\n", nil},
		"a plan that is not clear": {"docs/x/PLAN.md", "- Status: APPROVED if the tests pass\n", nil},
		"no text":                  {"docs/x/PLAN.md", "", nil},
		"findings": {"docs/x/REVIEW.md", "- Status: APPROVED\n### R-001 — a\n- Decision: APPROVED\n### R-002 — b\n" +
			"- Decision: PENDING\n### R-003 — c\n\n- Decision: DEFERRED\n### R-004 — d\n- Decision: APPROVED\n- Decision: REJECTED\n",
			[]artifacts.Decision{at("docs/x/REVIEW.md", 3, "R-001", "APPROVED"), at("docs/x/REVIEW.md", 8, "R-003", "DEFERRED")}},
		"tasks, which have no status": {"docs/x/TASKS.md", "## L-001 — a\n- Status: APPROVED\n", nil},
		"learnings": {"notes/learned.md", "## L-001 — a\n- Status: ENFORCED\n## L-002 — b\n- Status: REJECTED\n### Action\n- Status: APPROVED\n",
			[]artifacts.Decision{at("notes/learned.md", 4, "L-002", "REJECTED")}},
	} {
		if got := artifacts.Decisions(test.file, test.text); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}
