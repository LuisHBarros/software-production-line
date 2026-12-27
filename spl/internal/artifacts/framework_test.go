package artifacts_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// known has the statuses and fields that each function of scripts/artifacts.sh looks for, as spl knows them. Change it
// only together with the code of spl that has the same rules: internal/project for the settings, internal/artifacts
// for the files of a feature, internal/route for the Route of a task, internal/workflow for what a status means for the next action, and internal/loop for
// the decisions of a person.
var known = map[string][]string{
	"check_status": {"PROPOSED", "APPROVED"},
	"check_project": {"Status", "Discovered at", "Check", "Test report", "Base branch", "Test paths", "Gate paths",
		"Allowed commands", "Sources", "Features", "Learnings"},
	"check_plan":         {"Status", "PROPOSED", "APPROVED", "REJECTED"},
	"check_tasks":        {"Regression test", "Red exceptions", "Requirements", "Route", "Finding", "Depends on"},
	"learnings_of":       {"Leads to"},
	"check_review":       {decision, "PENDING", "APPROVED", "REJECTED", "DEFERRED", "Leads to"},
	"check_verification": {"Status", "RESOLVED", "PARTIALLY_RESOLVED", "UNRESOLVED", "INVALID", "BLOCKED"},
	"check_learnings": {"Status", "PROPOSED", "APPROVED", "REJECTED", "DEFERRED", "ENFORCED", "Occurrences", "Mechanism",
		"Enforcement commit"},
}

const decision = "Decision"

// L-009 in docs/LEARNINGS.md: spl repeats rules of the scripts, and a new word in only one of them makes spl status
// name a wrong next action.
func TestTheWordsAreThoseOfTheFramework(t *testing.T) {
	for _, problem := range differences(fromFramework(t, "scripts/artifacts.sh")) {
		t.Errorf("scripts/artifacts.sh: %s. Look at the rules in internal/project, internal/artifacts, "+
			"internal/workflow and internal/loop, and then change the list in this test", problem)
	}
}

func TestSplReadsTheTemplatesOfTheFramework(t *testing.T) {
	for _, problem := range unread(t, templates(t)) {
		t.Errorf("templates/%s. Change internal/artifacts, and the packages that use this field", problem)
	}
}

// The rules themselves, on the mistakes of R-010 and similar ones.
func TestTheComparisonFindsAChangeOfTheFramework(t *testing.T) {
	script := fromFramework(t, "scripts/artifacts.sh")
	for _, test := range []struct{ old, new, want string }{
		{"PROPOSED | APPROVED | REJECTED | ''", "PROPOSED | APPROVED | ''", `check_plan has no "REJECTED"`},
		{"PENDING APPROVED REJECTED DEFERRED", "PENDING APPROVED REJECTED DEFERRED DUPLICATE",
			`check_review has "DUPLICATE", which spl does not know`},
		{"PROPOSED | APPROVED | ''", "PROPOSED | APPROVED | OUTDATED | ''", `check_status has "OUTDATED", which spl does not know`},
		{"UNRESOLVED INVALID BLOCKED", "UNRESOLVED BLOCKED", `check_verification has no "INVALID"`},
		{"/^- Mechanism:/", "/^- Rule:/", `check_learnings has "Rule", which spl does not know`},
		{`field == "Finding"`, `field == "Findings"`, `check_tasks has "Findings", which spl does not know`},
		{"Sources Features", "Sources Owners Features", `check_project has "Owners", which spl does not know`},
		{"\ncheck_all() {", "\ncheck_notes() {\n  has(\"OPEN CLOSED\", x)\n}\ncheck_all() {", `check_notes has "OPEN", which spl does not know`},
	} {
		if !strings.Contains(script, test.old) {
			t.Fatalf("%q is not in the script", test.old)
		}
		if got := differences(strings.Replace(script, test.old, test.new, 1)); !slices.Contains(got, test.want) {
			t.Errorf("%q instead of %q: found %q, want %q", test.new, test.old, got, test.want)
		}
	}
	for old, want := range map[string]string{
		"REQUIREMENTS.md: - Status:":       "REQUIREMENTS.md has no Status that spl can read",
		"REVIEW.md: - Decision:":           "REVIEW.md has no Decision that spl can read",
		"VERIFICATION.md: Status:":         "VERIFICATION.md has no Status that spl can read",
		"LEARNINGS.md: - Status:":          "LEARNINGS.md has no Status that spl can read",
		"TASKS.md:   Depends on:":          "TASKS.md has no Depends on that spl can read",
		"VERIFICATION.md: REQUEST_CHANGES": "VERIFICATION.md has other words for the recommendation",
	} {
		file, text, _ := strings.Cut(old, ": ")
		files := templates(t)
		if !strings.Contains(files[file], text) {
			t.Fatalf("%q is not in %s", text, file)
		}
		files[file] = strings.ReplaceAll(files[file], text, "- Other:")
		if got := unread(t, files); !slices.Contains(got, want) {
			t.Errorf("without %q: found %q, want %q", old, got, want)
		}
	}
}

func fromFramework(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

var (
	function = regexp.MustCompile(`(?m)^([a-z_]+)\(\) \{`)
	// The forms in which the script has its words: a list for has, the case of a status, a line "- Field:", a field
	// of a task, and the settings after require.
	lists    = regexp.MustCompile(`has\("([A-Z_ ]+)"|(?m)^ +([A-Z_]+(?: \| [A-Z_]+)*) \| ''\)`)
	fields   = regexp.MustCompile(`/\^(?:- |\(- \)\?)([A-Z][A-Za-z ]*):|field == "([^"]+)"`)
	required = regexp.MustCompile(`require "\$1"((?: +"[^"]+"| +\w+| +\\\n)+)`)
	setting  = regexp.MustCompile(`"([^"]+)"|(\w+)`)
	word     = regexp.MustCompile(`[A-Z_]+`)
)

// words has what each function of the script looks for.
func words(script string) map[string][]string {
	found := map[string][]string{}
	starts := function.FindAllStringSubmatchIndex(script, -1)
	for i, start := range starts {
		end := len(script)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		body := script[start[1]:end]
		var all []string
		for _, list := range lists.FindAllStringSubmatch(body, -1) {
			all = append(all, word.FindAllString(list[1]+list[2], -1)...)
		}
		for _, field := range fields.FindAllStringSubmatch(body, -1) {
			all = append(all, field[1]+field[2])
		}
		for _, settings := range required.FindAllStringSubmatch(body, -1) {
			for _, name := range setting.FindAllStringSubmatch(settings[1], -1) {
				all = append(all, name[1]+name[2])
			}
		}
		if all != nil {
			found[script[start[2]:start[3]]] = all
		}
	}
	return found
}

// differences says what the script has and spl does not know, and the other way around.
func differences(script string) []string {
	var problems []string
	found := words(script)
	for name, all := range found {
		for _, one := range all {
			if !slices.Contains(known[name], one) {
				problems = append(problems, fmt.Sprintf("%s has %q, which spl does not know", name, one))
			}
		}
	}
	for name, all := range known {
		for _, one := range all {
			if !slices.Contains(found[name], one) {
				problems = append(problems, fmt.Sprintf("%s has no %q", name, one))
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func templates(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, name := range []string{"REQUIREMENTS.md", "PLAN.md", "TASKS.md", "REVIEW.md", "VERIFICATION.md", "LEARNINGS.md"} {
		files[name] = fromFramework(t, "templates/"+name)
	}
	return files
}

// placeholder is a text between < and > that a stage replaces, and no comment.
var placeholder = regexp.MustCompile(`<[^!<>][^<>]*>`)

// unread says which fields spl does not find in the templates once somebody has filled them in.
func unread(t *testing.T, files map[string]string) []string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(placeholder.ReplaceAllString(text, "filled")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	feature, err := artifacts.Read(root, ".", "LEARNINGS.md")
	if err != nil {
		t.Fatal(err)
	}
	if feature.Requirements == nil || feature.Plan == nil || len(feature.Review.Findings) != 1 || len(feature.Verification.Findings) != 1 || len(feature.Learnings) != 1 {
		t.Fatalf("spl does not find the parts of the templates: %+v", feature)
	}
	var problems []string
	expect := func(file string, read bool, field string) {
		if !read {
			problems = append(problems, file+" has no "+field+" that spl can read")
		}
	}
	const status = "Status"
	review, finding := feature.Review, feature.Review.Findings[0]
	for field, value := range map[string]artifacts.Value{"Base": review.Base, "Merge base": review.MergeBase,
		"Reviewed commit": review.ReviewedCommit, "Severity": finding.Severity, decision: finding.Decision,
		"File": finding.File, "Leads to": finding.LeadsTo} {
		expect("REVIEW.md", value.Text != "", field)
	}
	expect("REQUIREMENTS.md", feature.Requirements.Status.Text != "", status)
	expect("PLAN.md", feature.Plan.Status.Text != "", status)
	expect("VERIFICATION.md", feature.Verification.VerifiedCommit.Text != "", "Verified commit")
	expect("VERIFICATION.md", feature.Verification.Findings[0].Status.Text != "", status)
	expect("LEARNINGS.md", feature.Learnings[0].Status.Text != "", status)
	expect("LEARNINGS.md", feature.Learnings[0].Enforcement.Text != "", "Enforcement commit")
	for _, field := range []string{"Requirements", "Depends on", "Risk", "Finding"} {
		expect("TASKS.md", slices.ContainsFunc(feature.Tasks, func(task artifacts.Task) bool {
			return slices.ContainsFunc(task.Fields, func(f artifacts.Field) bool { return f.Name == field && f.Lines[0].Text != "" })
		}), field)
	}
	// spl compares this word, which only the template and a skill have.
	if !strings.Contains(files["VERIFICATION.md"], "<APPROVE / REQUEST_CHANGES>") {
		problems = append(problems, "VERIFICATION.md has other words for the recommendation")
	}
	return problems
}
