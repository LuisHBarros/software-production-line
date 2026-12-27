package artifacts_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

// framework is the root of this repository.
const framework = "../../.."

const learnings = "docs/LEARNINGS.md"

// read is Read for files that can be read.
func read(t *testing.T, root, feature string) *artifacts.Feature {
	t.Helper()
	found, err := artifacts.Read(root, feature, learnings)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// write makes the files of a project, with their directories.
func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, text := range files {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readText is what Read finds if the feature docs/x has only this file.
func readText(t *testing.T, name, text string) *artifacts.Feature {
	t.Helper()
	root := t.TempDir()
	write(t, root, map[string]string{"docs/x/" + name: text})
	return read(t, root, "docs/x")
}

// lib calls a function of scripts/lib.sh that reads a file on stdin, and returns its output.
func lib(t *testing.T, stdin string, call ...string) string {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(framework, "scripts", "lib.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{"-c", `. "$0"; "$@"`, script}, call...)...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("lib.sh %q: %v", call, err)
	}
	return string(out)
}

// dump has a line for each value of a feature, with the place that it came from.
type dump struct{ strings.Builder }

func (d *dump) add(from artifacts.Source, name, text string) {
	fmt.Fprintf(d, "%s:%d %s: %s\n", from.File, from.Line, name, text)
}

// value adds a value if it is there.
func (d *dump) value(name string, value artifacts.Value) {
	if value.Text != "" {
		d.add(value.Source, name, value.Text)
	}
}

func (d *dump) tasks(tasks []artifacts.Task) {
	for _, task := range tasks {
		box := " open"
		if task.Done {
			box = " done"
		}
		d.add(task.Source, task.ID+box, task.Title)
		for _, field := range task.Fields {
			for _, line := range field.Lines {
				if line.Text != "" {
					d.add(line.Source, task.ID+" "+field.Name, line.Text)
				}
			}
		}
	}
}

func dumped(feature *artifacts.Feature) string {
	d := &dump{}
	if requirements := feature.Requirements; requirements != nil {
		d.value("Status", requirements.Status)
		for _, criterion := range requirements.Criteria {
			d.add(criterion.Source, criterion.ID, criterion.Text)
		}
	}
	if plan := feature.Plan; plan != nil {
		d.value("Status", plan.Status)
		for _, criterion := range plan.Criteria {
			d.add(criterion.Source, criterion.ID, criterion.Text)
		}
	}
	d.tasks(feature.Tasks)
	if review := feature.Review; review != nil {
		d.value("Base", review.Base)
		d.value("Merge base", review.MergeBase)
		d.value("Reviewed commit", review.ReviewedCommit)
		for _, finding := range review.Findings {
			d.add(finding.Source, finding.ID, finding.Title)
			d.value(finding.ID+" Severity", finding.Severity)
			d.value(finding.ID+" File", finding.File)
			d.value(finding.ID+" Decision", finding.Decision)
			d.value(finding.ID+" Leads to", finding.LeadsTo)
		}
	}
	if verification := feature.Verification; verification != nil {
		for _, finding := range verification.Findings {
			d.add(finding.Source, finding.ID, finding.Title)
			d.value(finding.ID+" Status", finding.Status)
		}
	}
	for _, learning := range feature.Learnings {
		d.add(learning.Source, learning.ID, learning.Title)
		d.value(learning.ID+" Status", learning.Status)
	}
	return d.String()
}

// same compares two texts line by line and shows the first difference.
func same(t *testing.T, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(gotLines), len(wantLines)) {
		gotLine, wantLine := lineOr(gotLines, i), lineOr(wantLines, i)
		if gotLine != wantLine {
			t.Errorf("line %d is\n%s, want\n%s", i+1, gotLine, wantLine)
			return
		}
	}
}

// lineOr quotes a line, or says that there is none.
func lineOr(lines []string, index int) string {
	if index >= len(lines) {
		return "nothing"
	}
	return fmt.Sprintf("%q", lines[index])
}

// firstCommit is what stands for @COMMIT@ in a repository of testrepo.
func firstCommit(t *testing.T, root string) string {
	t.Helper()
	cmd, err := gitx.Command(root, "rev-parse", "main~1")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// features are the features of the fixtures.
var features = map[string]string{
	"go":         ".production-line/features/tips",
	"python":     "docs/unique-slugs",
	"typescript": ".production-line/features/format-duration",
}

func golden(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name+".golden"))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestReadTheFeaturesOfTheFixtures(t *testing.T) {
	for stack, feature := range features {
		t.Run(stack, func(t *testing.T) {
			root := testrepo.New(t, stack)
			want := strings.ReplaceAll(golden(t, stack), "@COMMIT@", firstCommit(t, root))
			same(t, dumped(read(t, root, feature)), want)
		})
	}
}

// A feature that is finished, so the files do not change. The learnings do, so they are not read.
func TestReadAFinishedFeature(t *testing.T) {
	found, err := artifacts.Read(framework, "docs/split-ralph", "docs/none.md")
	if err != nil {
		t.Fatal(err)
	}
	same(t, dumped(found), golden(t, "split-ralph"))
}

// taskFields prints the fields as task_fields of lib.sh does.
func taskFields(tasks []artifacts.Task) string {
	var out strings.Builder
	for _, task := range tasks {
		for _, field := range task.Fields {
			for _, line := range field.Lines {
				fmt.Fprintf(&out, "%s\t%s\t%d\t%d\t%s\t%s\n",
					task.ID, field.Name, field.Line, line.Line, line.Text, line.Exact)
			}
		}
	}
	return out.String()
}

func TestTheTaskFieldsAreThoseOfTheScripts(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(framework, "docs", "*", "TASKS.md"))
	if err != nil || len(files) < 6 {
		t.Fatalf("only %d files with tasks: %v", len(files), err)
	}
	for stack, feature := range features {
		files = append(files, filepath.Join(framework, "tests/fixtures", stack, "project", feature, "TASKS.md"))
	}
	files = append(files, filepath.Join(framework, "templates", "TASKS.md"))
	for _, file := range files {
		name, _ := filepath.Rel(framework, file)
		t.Run(filepath.ToSlash(name), func(t *testing.T) {
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			fields := taskFields(readText(t, "TASKS.md", string(text)).Tasks)
			if fields == "" {
				t.Error("no field was found")
			}
			same(t, fields, lib(t, string(text), "task_fields"))
		})
	}
}

func TestTaskFieldsWithAnUnusualForm(t *testing.T) {
	const task = "- [ ] T01 — One\n"
	for name, test := range map[string]struct{ text, want string }{
		"a value on the line": {task + "  Risk: Low\n", "T01\tRisk\t2\t2\tLow\t Low\n"},
		"a value below, after empty lines": {task + "Risk:\n\n \n  Low\n",
			"T01\tRisk\t2\t2\t\t\nT01\tRisk\t2\t5\tLow\t  Low\n"},
		"a value below, after a field with one": {task + "Risk: Low\nFiles:\n\n  a.go\n",
			"T01\tRisk\t2\t2\tLow\t Low\nT01\tFiles\t3\t3\t\t\nT01\tFiles\t3\t5\ta.go\t  a.go\n"},
		"the end at an empty line": {task + "Risk: Low\n\nmore\n", "T01\tRisk\t2\t2\tLow\t Low\n"},
		"the end at a heading":     {task + "Risk: Low\n## Next\nmore\n", "T01\tRisk\t2\t2\tLow\t Low\n"},
		"the end at an open box":   {task + "Risk: Low\n  * [ ] more\nmore\n", "T01\tRisk\t2\t2\tLow\t Low\n"},
		"a numbered open box":      {task + "Risk: Low\n1) [ ] more\nmore\n", "T01\tRisk\t2\t2\tLow\t Low\n"},
		"a list": {task + "Files:\n  - `a b`\n  * c   d\n  + e \n",
			"T01\tFiles\t2\t2\t\t\nT01\tFiles\t2\t3\ta b\t  - `a b`\n" +
				"T01\tFiles\t2\t4\tc d\t  * c   d\nT01\tFiles\t2\t5\te\t  + e \n"},
		"a sign in the text": {task + "Files: a - b\n  -c\n", "T01\tFiles\t2\t2\ta - b\t a - b\nT01\tFiles\t2\t3\t-c\t  -c\n"},
		"a second colon":     {task + "File: a.go:8\n", "T01\tFile\t2\t2\ta.go:8\t a.go:8\n"},
		"a line that looks like a field": {task + "Files: a\n  Then this: b\n",
			"T01\tFiles\t2\t2\ta\t a\nT01\tThen this\t3\t3\tb\t b\n"},
		"no name of a field":       {task + "risk: Low\nRisk-level: Low\n", ""},
		"tabs":                     {task + "\tRisk:\tLow\t\n", "T01\tRisk\t2\t2\tLow\t\tLow\t\n"},
		"Windows line breaks":      {"- [ ] T01 — One\r\n  Risk: Low\r\n\r\nmore\r\n", "T01\tRisk\t2\t2\tLow\t Low\r\n"},
		"no line break at the end": {task + "Risk: Low", "T01\tRisk\t2\t2\tLow\t Low\n"},
		"a field before any task":  {"Risk: High\nmore\n" + task, ""},
		"a field after a heading":  {task + "## Next\nRisk: Low\n", "T01\tRisk\t3\t3\tLow\t Low\n"},
		"the same field twice":     {task + "Risk: Low\nRisk: High\n", "T01\tRisk\t2\t2\tLow\t Low\nT01\tRisk\t3\t3\tHigh\t High\n"},
		"two tasks": {task + "Risk: Low\n- [x] FIX-001 — Two\nmore\nRisk: High\n",
			"T01\tRisk\t2\t2\tLow\t Low\nFIX-001\tRisk\t5\t5\tHigh\t High\n"},
	} {
		t.Run(name, func(t *testing.T) {
			tasks := readText(t, "TASKS.md", test.text).Tasks
			if len(tasks) == 0 {
				t.Error("no task was found")
			}
			same(t, taskFields(tasks), test.want)
			same(t, lib(t, test.text, "task_fields"), test.want)
		})
	}
}

func TestATaskIsALineWithABoxAndAnID(t *testing.T) {
	tasks := readText(t, "TASKS.md", `# Tasks
- [ ] T01 — Open
- [x] FIX-002 — Ticked: with `+"`code`"+`
- [ ] T03   without a dash
- [X] T04 — A large X
  - [ ] T05 — Indented
- [ ] T06
- [ ] T09 `+`
- [ ] T7b — Another ID
- [ ] Not a task
* [ ] T08 — Another sign
`).Tasks
	d := &dump{}
	d.tasks(tasks)
	same(t, d.String(), `docs/x/TASKS.md:2 T01 open: Open
docs/x/TASKS.md:3 FIX-002 done: Ticked: with `+"`code`"+`
docs/x/TASKS.md:4 T03 open: without a dash
`)
}

func TestTheStatusOfAPlanIsWhatTheScriptsRead(t *testing.T) {
	for name, test := range map[string]struct {
		text, want string
		line       int
	}{
		"approved":           {"# Plan\n\n- Status: APPROVED\n", "APPROVED", 3},
		"backticks, spaces":  {"- Status:  `APPROVED` \n", "APPROVED", 1},
		"Windows lines":      {"# Plan\r\n- Status: APPROVED\r\n", "APPROVED", 2},
		"another word":       {"- Status: APPROVED?\n", "APPROVED?", 1},
		"the first one":      {"\n- Status: PROPOSED\n- Status: APPROVED\n", "PROPOSED", 2},
		"an indented line":   {"  - Status: APPROVED\n- Status: PROPOSED\n", "PROPOSED", 2},
		"a placeholder":      {"# Plan\n- Status: <status>\n- Status: APPROVED\n", "", 2},
		"no value":           {"# Plan\n- Status:\n", "", 2},
		"no line":            {"# Plan\n\nStatus: APPROVED\n", "", 1},
		"no line at all":     {"", "", 1},
		"after other fields": {"- Owner: me\n- Status: APPROVED", "APPROVED", 2},
	} {
		t.Run(name, func(t *testing.T) {
			status := readText(t, "PLAN.md", test.text).Plan.Status
			want := artifacts.Value{Source: artifacts.Source{File: "docs/x/PLAN.md", Line: test.line}, Text: test.want}
			if status != want {
				t.Errorf("read %+v, want %+v", status, want)
			}
			if out := strings.TrimSuffix(lib(t, test.text, "setting_in", "/dev/stdin", "Status"), "\n"); out != status.Text {
				t.Errorf("read %q, but lib.sh %q", status.Text, out)
			}
		})
	}
}

// The person can write anything in the request, also what looks like a part of the file.
func TestTheRequirementsHaveNothingFromTheRequest(t *testing.T) {
	same(t, dumped(readText(t, "REQUIREMENTS.md", `# Requirements — x

- Status: PROPOSED

## Request

> ## Acceptance Criteria
> - AC-01: in the request
> - Status: APPROVED

## Acceptance Criteria

- AC-02: from stage 0
`)), `docs/x/REQUIREMENTS.md:3 Status: PROPOSED
docs/x/REQUIREMENTS.md:13 AC-02: from stage 0
`)
}

func TestCriteriaAreTheItemsOfTheirSection(t *testing.T) {
	plan := readText(t, "PLAN.md", `# Plan
- AC-01: before the section
## Acceptance Criteria
- AC-01: one line
* AC-02: more
  than one,
  with `+"`code`"+`
- AC-03 — a dash
AC-04: no item
- See AC-05

- AC-06: the end

  another paragraph
### A part
- AC-07: still in the section
## Test Strategy
- AC-01: a test
`).Plan
	d := &dump{}
	for _, criterion := range plan.Criteria {
		d.add(criterion.Source, criterion.ID, criterion.Text)
	}
	same(t, d.String(), `docs/x/PLAN.md:4 AC-01: one line
docs/x/PLAN.md:5 AC-02: more than one, with `+"`code`"+`
docs/x/PLAN.md:8 AC-03: a dash
docs/x/PLAN.md:12 AC-06: the end
docs/x/PLAN.md:16 AC-07: still in the section
`)
}

// sections has a REVIEW.md with sections that end a finding, and some that do not.
const sections = `# Review
- Merge base: ` + "`abc`" + `
- Decision: APPROVED
### R-001 — One
- Decision:   APPROVED  
- File: a.go:8, b.go
- Severity:  P1 
#### A detail
- Leads to: learning
## R-002: two
### Notes
- Decision: REJECTED
## Risks
- Decision: DEFERRED
- File: c.go
### R-003
- Decision: ` + "`APPROVED`" + `
### R-004 — Twice
- Decision: APPROVED
- Decision: PENDING
#### R-005 — Too deep
- Leads to: learning
### R-006 — Nothing
`

func TestAFindingHasTheLinesOfItsSection(t *testing.T) {
	found := readText(t, "REVIEW.md", sections)
	same(t, dumped(found), `docs/x/REVIEW.md:2 Merge base: abc
docs/x/REVIEW.md:4 R-001: One
docs/x/REVIEW.md:7 R-001 Severity: P1
docs/x/REVIEW.md:6 R-001 File: a.go:8, b.go
docs/x/REVIEW.md:5 R-001 Decision: APPROVED
docs/x/REVIEW.md:9 R-001 Leads to: learning
docs/x/REVIEW.md:10 R-002: two
docs/x/REVIEW.md:12 R-002 Decision: REJECTED
docs/x/REVIEW.md:16 R-003: 
docs/x/REVIEW.md:17 R-003 Decision: `+"`APPROVED`"+`
docs/x/REVIEW.md:18 R-004: Twice
docs/x/REVIEW.md:19 R-004 Decision: APPROVED
PENDING
docs/x/REVIEW.md:22 R-004 Leads to: learning
docs/x/REVIEW.md:23 R-006: Nothing
`)
}

// reviews has the text of every REVIEW.md of this repository, by the name of its feature.
func reviews(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(framework, "docs", "*", "REVIEW.md"))
	if err != nil || len(files) < 4 {
		t.Fatalf("only %d reviews: %v", len(files), err)
	}
	texts := map[string]string{}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		texts[filepath.Base(filepath.Dir(file))] = string(text)
	}
	return texts
}

func TestTheDecisionsAreThoseOfTheScripts(t *testing.T) {
	texts := reviews(t)
	texts["sections"] = sections
	heading := regexp.MustCompile(`(?m)^###? R-[0-9]+`)
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			findings := readText(t, "REVIEW.md", text).Review.Findings
			if want := len(heading.FindAllString(text, -1)); len(findings) != want {
				t.Errorf("found %d findings, want %d", len(findings), want)
			}
			for _, finding := range findings {
				out := strings.TrimSuffix(lib(t, text, "decision", finding.ID), "\n")
				if finding.Decision.Text != out {
					t.Errorf("%s is %q, but lib.sh reads %q", finding.ID, finding.Decision.Text, out)
				}
			}
		})
	}
}

func TestAVerificationHasAStatusForEachFinding(t *testing.T) {
	found := readText(t, "VERIFICATION.md", `# Verification
Status: APPROVED
## R-001 — One
Status: RESOLVED
Evidence:
- Status: is in the text
### R-002 — Two
- Status: UNRESOLVED
  Status: BLOCKED
## New defects
Status: INVALID
`)
	same(t, dumped(found), `docs/x/VERIFICATION.md:3 R-001: One
docs/x/VERIFICATION.md:4 R-001 Status: RESOLVED
is in the text
docs/x/VERIFICATION.md:7 R-002: Two
docs/x/VERIFICATION.md:8 R-002 Status: UNRESOLVED
`)
}

func TestALearningHasItsStatusBeforeItsSections(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"docs/x/other.md": "", learnings: `# Learnings
- Status: APPROVED
## L-001 — One
- Category: Tests
- Status: PROPOSED
### Action
- Status: ENFORCED
## L-002 — Two
### Evidence
- Status: APPROVED
### L-003 — Too deep
## Without a learning
- Status: REJECTED
## L-004 — Four
- Status: DEFERRED
`})
	same(t, dumped(read(t, root, "docs/x")), `docs/LEARNINGS.md:3 L-001: One
docs/LEARNINGS.md:5 L-001 Status: PROPOSED
docs/LEARNINGS.md:8 L-002: Two
docs/LEARNINGS.md:14 L-004: Four
docs/LEARNINGS.md:15 L-004 Status: DEFERRED
`)
}

// check runs scripts/artifacts.sh on a feature, and returns the problems that it prints.
func check(t *testing.T, root, feature string) string {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(framework, "scripts", "artifacts.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", script, feature)
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, _ := cmd.Output() // it fails if there is a problem
	return string(out)
}

// problem is the message of artifacts.sh about a value that is wrong or missing.
func problem(value artifacts.Value, unknown, missing string) string {
	text := missing
	if value.Text != "" {
		text = fmt.Sprintf(unknown, value.Text)
	}
	return fmt.Sprintf("%s:%d: %s", value.File, value.Line, text)
}

// problems are the messages if every value of the feature is wrong or missing.
func problems(found *artifacts.Feature) string {
	var all []string
	for _, learning := range found.Learnings {
		all = append(all, problem(learning.Status, "unknown Status %s", learning.ID+" has no Status"))
	}
	for _, status := range []artifacts.Value{found.Requirements.Status, found.Plan.Status} {
		all = append(all, problem(status, "unknown Status %s: use PROPOSED, APPROVED or REJECTED", "Status is missing"))
	}
	for _, finding := range found.Review.Findings {
		all = append(all, problem(finding.Decision, "unknown Decision %s", finding.ID+" has no Decision"))
		if finding.LeadsTo.Text != "" {
			all = append(all, problem(finding.LeadsTo,
				`unknown value "%s" of Leads to: use learning, or leave out the line`, ""))
		}
	}
	for _, finding := range found.Verification.Findings {
		all = append(all, problem(finding.Status, "unknown Status %s", finding.ID+" has no Status"))
	}
	return strings.Join(all, "\n") + "\n"
}

// artifacts.sh names the line of every wrong value. The source of the value is the same line, also
// if there is no value.
func TestAWrongValueIsWhereTheScriptsFindIt(t *testing.T) {
	const feature = "docs/unique-slugs"
	for name, plan := range map[string]string{
		"a plan with a wrong status": "# Plan\n\n- Status: DRAFT\n",
		"a plan without a status":    "# Plan\n\n## Problem\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := testrepo.New(t, "python")
			if err := os.Remove(filepath.Join(root, feature, "TASKS.md")); err != nil {
				t.Fatal(err)
			}
			write(t, root, map[string]string{
				feature + "/REQUIREMENTS.md": plan,
				feature + "/PLAN.md":         plan,
				feature + "/REVIEW.md": "# Review\n\n### R-001 — One\n- File: a\n- Decision: MAYBE\n- Leads to: fix\n" +
					"### R-002 — Two\n\n- File: b\n",
				feature + "/VERIFICATION.md": "# Verification\n## R-001 — One\n\nStatus: FIXED\n## R-002 — Two\n",
				learnings: "# Learnings\n## L-001 — One\n- Status: DONE\n- Occurrences: 0\n\n" +
					"## L-002 — Two\n- Occurrences: 0\n",
			})
			out := check(t, root, feature)
			if lines := strings.Count(out, "\n"); lines != 9 {
				t.Fatalf("artifacts.sh has %d problems, want 9:\n%s", lines, out)
			}
			same(t, problems(read(t, root, feature)), out)
		})
	}
}

func TestAFileThatDoesNotExistIsNoError(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"docs/x/notes.md": ""})
	found := read(t, root, "docs/x")
	if found.Requirements != nil || found.Plan != nil || found.Review != nil || found.Verification != nil {
		t.Errorf("read files that do not exist: %+v", found)
	}
	if len(found.Tasks) != 0 || len(found.Learnings) != 0 {
		t.Errorf("read tasks or learnings from nowhere: %+v", found)
	}

	write(t, root, map[string]string{"docs/x/REQUIREMENTS.md": "", "docs/x/PLAN.md": "", "docs/x/REVIEW.md": "", "docs/x/VERIFICATION.md": ""})
	found = read(t, root, "docs/x")
	if found.Requirements == nil || found.Plan == nil || found.Review == nil || found.Verification == nil {
		t.Errorf("a file without text counts as missing: %+v", found)
	}
}

func TestReadFailsIfItCannotKnowTheState(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"docs/file":              "",
		"docs/x/REVIEW.md/wrong": "",
	})
	for name, test := range map[string]struct{ feature, want string }{
		"no directory":        {"docs/y", "there is no directory docs/y (path from the repository root)"},
		"a file":              {"docs/file", "there is no directory docs/file (path from the repository root)"},
		"a directory as file": {"docs/x", "docs/x/REVIEW.md"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := artifacts.Read(root, test.feature, learnings)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the error is %v, want %q", err, test.want)
			}
		})
	}
}

func TestTheDirectoryCanHaveAnotherForm(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"docs/x/PLAN.md": "- Status: APPROVED\n"})
	for name, test := range map[string]struct{ feature, want string }{
		"a slash at the end": {"docs/x/", "docs/x/PLAN.md"},
		"a dot":              {"./docs/x", "docs/x/PLAN.md"},
		"an absolute path":   {root + "/docs/x", "docs/x/PLAN.md"},
	} {
		t.Run(name, func(t *testing.T) {
			if status := read(t, root, test.feature).Plan.Status; status.File != test.want || status.Text != "APPROVED" {
				t.Errorf("read %+v, want APPROVED from %s", status, test.want)
			}
		})
	}
}
