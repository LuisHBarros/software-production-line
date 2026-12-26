package metrics_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/metrics"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// asItIs hides nothing.
func asItIs(text string) string { return text }

func export(t *testing.T, db *store.Store, filter metrics.Filter, format metrics.Format) string {
	t.Helper()
	out, err := read(t, db, filter).Export(format, asItIs)
	check(t, err)
	return string(out)
}

// table has the rows of an export to CSV, each with its fields by the names of the columns.
func table(t *testing.T, text string) []map[string]string {
	t.Helper()
	lines, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	check(t, err)
	if len(lines) == 0 {
		t.Fatal("the table is empty")
	}
	var rows []map[string]string
	for _, line := range lines[1:] {
		row := map[string]string{}
		for i, name := range lines[0] {
			row[name] = line[i]
		}
		if len(row) != len(line) {
			t.Fatalf("two columns have the same name: %q", lines[0])
		}
		rows = append(rows, row)
	}
	return rows
}

// recordsOf are the rows of one kind.
func recordsOf(rows []map[string]string, kind string) []map[string]string {
	var found []map[string]string
	for _, row := range rows {
		if row["record"] == kind {
			found = append(found, row)
		}
	}
	return found
}

// object reads an export to JSON, with the numbers as they stand there.
func object(t *testing.T, text string) map[string]any {
	t.Helper()
	var found map[string]any
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	check(t, decoder.Decode(&found))
	return found
}

// at follows the names into an object.
func at(t *testing.T, value any, names ...string) any {
	t.Helper()
	for _, name := range names {
		inside, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("there is no %s in %v", name, value)
		}
		if value, ok = inside[name]; !ok {
			t.Fatalf("there is no %s in %v", name, inside)
		}
	}
	return value
}

// seedExport has a finished task, one that is not, both kinds of costs, one that nobody knows, and texts that are
// not easy to write.
func seedExport(t *testing.T, db *store.Store) {
	t.Helper()
	seed(t, db, `
		docs/tips  T01 2-test  red_valid    Low - 90s   12345678901r
		docs/tips  T01 3-build failed       Low - 2m    100000000e
		docs/other T01 2-test  red_rejected -   - 500ms -
		docs/other T01 2-test  -            -   - -     -`)
	run := addRun(t, db, "docs/tips", store.RunDone)
	check(t, db.StartAttempt(t.Context(), &store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "3-build", Risk: new("Low"),
		BeforeSHA: "b2", AfterSHA: new("c3"), Tool: new("claude"), Model: new("=opus"), Effort: new("high"),
		StartedAt: begin.Add(time.Hour), EndedAt: new(begin.Add(time.Hour + 1500*time.Millisecond)), Outcome: new(store.Accepted),
		Reason: new("it says \"yes\", twice\nand \x1b[31mred\u202e ends <here>"), TokensIn: new(int64(35009)), TokensOut: new(int64(0)),
		CostNanoUSD: new(int64(1)), CostSource: new(store.Estimated), LogPath: new("logs/5.log")}))
	for _, one := range []store.Intervention{
		{Feature: "docs/tips", Kind: store.Restart, Source: store.Inferred, Ref: "2", Evidence: "run 5 started after run 2 had FAILED"},
		{Feature: "docs/tips", Kind: store.Decision, Source: store.Explicit, Ref: "d4", SHA: new("d4"),
			Evidence: "d4 has no trailer of a session and sets docs/tips/PLAN.md:3 Status APPROVED"},
		{Feature: "docs/other", Kind: store.ManualCommit, Source: store.Inferred, Ref: "e5", SHA: new("e5"), Evidence: "e5, by hand"},
	} {
		one.At = begin.Add(30 * time.Minute)
		check(t, db.AddIntervention(t.Context(), &one))
	}
}

func TestExport(t *testing.T) {
	seeded, empty := open(t), open(t)
	seedExport(t, seeded)
	for name, test := range map[string]struct {
		db     *store.Store
		filter metrics.Filter
	}{
		"export":          {seeded, metrics.Filter{}},
		"export-filtered": {seeded, metrics.Filter{Feature: new("docs/other"), Risk: new("")}},
		"export-empty":    {empty, metrics.Filter{}},
	} {
		for _, format := range []metrics.Format{metrics.JSON, metrics.CSV} {
			file := name + "." + string(format)
			t.Run(file, func(t *testing.T) {
				want, err := os.ReadFile(filepath.Join("testdata", file))
				check(t, err)
				if got := export(t, test.db, test.filter, format); got != string(want) {
					t.Errorf("the export is\n%s\nwant\n%s", got, want)
				}
			})
		}
	}
}

// expectRow compares the fields of an object in JSON with those of its row in CSV.
func expectRow(t *testing.T, name string, row map[string]string, object map[string]any) {
	t.Helper()
	for field, value := range object {
		if field == "reason" || field == "model" {
			continue // their texts are not easy, see TestTextsInAnExport
		}
		want := ""
		if value != nil {
			want = fmt.Sprint(value)
		}
		expect(t, "the "+field+" of "+name, row[field], want)
	}
}

// A field of an attempt is in both formats under the same name, and what is null in one is empty in the other.
func TestBothExportsSayTheSame(t *testing.T) {
	db := open(t)
	seedExport(t, db)
	fromJSON := object(t, export(t, db, metrics.Filter{}, metrics.JSON))
	rows := table(t, export(t, db, metrics.Filter{}, metrics.CSV))
	for kind, name := range map[string]string{"attempt": "attempts", "intervention": "interventions"} {
		objects, fromCSV := at(t, fromJSON, name).([]any), recordsOf(rows, kind)
		if len(objects) != len(fromCSV) || len(objects) == 0 {
			t.Fatalf("there are %d %s in JSON and %d in CSV", len(objects), name, len(fromCSV))
		}
		for i, one := range objects {
			expectRow(t, fmt.Sprintf("%s %d", kind, i+1), fromCSV[i], one.(map[string]any))
		}
	}
	figures := map[string]string{}
	for _, row := range recordsOf(rows, "figure") {
		figures[row["name"]] = strings.Join([]string{row["value"], row["sample"], row["unknown"], row["partial"]}, "|")
	}
	total, perTask := at(t, fromJSON, "figures", "cost_usd", "total"), at(t, fromJSON, "figures", "cost_usd", "per_finished_task")
	expect(t, "the total", figures["total_cost_usd"], fmt.Sprintf("%v|3|2|true", total))
	expect(t, "the cost for each task", figures["cost_per_finished_task_usd"], fmt.Sprintf("%v|1|2|true", perTask))
	expect(t, "the rate", figures["first_pass_rate"], fmt.Sprintf("%v|1||", at(t, fromJSON, "figures", "first_pass", "rate")))
}

// partlyImported has every kind of finished task: T01 without an import, T02 and T03 only from one, and T04 from both.
const partlyImported = `
		docs/tips        T01 3-build accepted  - - 1m 10000000000r
		docs/tips        T01 3-build failed    - - 1m -
		import docs/tips T02 3-build accepted  - - -  -
		import docs/tips T03 3-build accepted  - - -  -
		import docs/tips T04 2-test  red_valid - - -  -
		docs/tips        T04 3-build accepted  - - 1m 2000000000r`

func TestAnExportSaysWhichTasksAnImportLeavesOut(t *testing.T) {
	db := open(t)
	seed(t, db, partlyImported)
	fromJSON := object(t, export(t, db, metrics.Filter{}, metrics.JSON))
	expect(t, "the first pass in JSON", at(t, fromJSON, "figures", "first_pass"), any(map[string]any{"passed_tasks": json.Number("1"),
		"finished_tasks": json.Number("2"), "partly_imported_tasks": json.Number("1"), "imported_tasks_left_out": json.Number("2"),
		"rate": json.Number("0.5")}))
	for name, want := range map[string]any{"unknown_attempts": json.Number("4"), "partial": true, "per_finished_task": json.Number("12"),
		"finished_tasks": json.Number("1"), "imported_tasks_left_out": json.Number("3"), "per_finished_task_unknown_attempts": json.Number("1"),
		"per_finished_task_partial": true} {
		expect(t, name+" of the cost in JSON", at(t, fromJSON, "figures", "cost_usd", name), want)
	}
	figures := map[string]string{}
	for _, row := range recordsOf(table(t, export(t, db, metrics.Filter{}, metrics.CSV)), "figure") {
		figures[row["name"]] = strings.Join([]string{row["value"], row["sample"], row["unknown"], row["partial"]}, "|")
	}
	for name, want := range map[string]string{"finished_tasks": "2|||", "first_pass_tasks": "1|2||", "first_pass_rate": "0.5|2||",
		"partly_imported_tasks": "1|2||", "imported_tasks_left_out": "2|||", "total_cost_usd": "12|2|4|true",
		"cost_per_finished_task_usd": "12|1|1|true", "cost_imported_tasks_left_out": "3|||"} {
		expect(t, name+" in CSV", figures[name], want)
	}
}

// The figures only count the tasks that they leave out. The attempts say which ones that are.
func TestAnExportMarksTheAttemptsOfAnImport(t *testing.T) {
	db := open(t)
	seed(t, db, partlyImported)
	const want = "[T01 false T01 false T02 true T03 true T04 true T04 false]"
	var fromJSON, fromCSV []string
	for _, one := range at(t, object(t, export(t, db, metrics.Filter{}, metrics.JSON)), "attempts").([]any) {
		fromJSON = append(fromJSON, fmt.Sprint(at(t, one, "task"), " ", at(t, one, "imported")))
	}
	for _, row := range recordsOf(table(t, export(t, db, metrics.Filter{}, metrics.CSV)), "attempt") {
		fromCSV = append(fromCSV, row["task"]+" "+row["imported"])
	}
	expect(t, "the attempts in JSON", fmt.Sprint(fromJSON), want)
	expect(t, "the attempts in CSV", fmt.Sprint(fromCSV), want)
}

func TestTextsInAnExport(t *testing.T) {
	for text, inCSV := range map[string]string{
		"plain":                    "plain",
		"a, \"b\"; c\td":           "a, \"b\"; c?d",
		"two\nlines":               "two\nlines",
		"two\r\nlines\r":           "two\nlines?",
		"=1+1":                     "'=1+1",
		"+1":                       "'+1",
		"-1":                       "'-1",
		"@SUM(A1)":                 "'@SUM(A1)",
		"＝1+1":                     "'＝1+1",
		"\n=1+1":                   "\n'=1+1",
		"fix;=1+1;x":               "fix;'=1+1;x",
		"a|@b; -1\n\n+2":           "a|'@b; '-1\n\n'+2",
		`"=1+1";"=2`:               `"'=1+1";"'=2`,
		"'=1+1;''=2":               "''=1+1;'''=2",
		"a, -b; it's = 'c'":        "a, -b; it's = 'c'",
		"\t=1+1":                   "?=1+1",
		"1+1=2":                    "1+1=2",
		" leading and trailing ":   " leading and trailing ",
		"\x00\x1b[2J\x7f\u009b1m":  "??[2J??1m",
		"abc\u202edcba\u2066":      "abc?dcba?",
		"<a href=\"x\">&</a>":      "<a href=\"x\">&</a>",
		"não, 料金 \U0001f600\u2028": "não, 料金 \U0001f600\u2028",
		`\.`:                       `\.`,
		`a \u001b that is text`:    `a \u001b that is text`,
	} {
		t.Run(fmt.Sprintf("%q", text), func(t *testing.T) {
			db := open(t)
			run := addRun(t, db, "docs/tips", "")
			check(t, db.StartAttempt(t.Context(), &store.Attempt{RunID: run.ID, Stage: "3-build", BeforeSHA: "a1", StartedAt: begin, Reason: &text}))

			asJSON := export(t, db, metrics.Filter{}, metrics.JSON)
			expect(t, "the text in JSON", at(t, at(t, object(t, asJSON), "attempts").([]any)[0], "reason"), any(text))
			if harmful := regexp.MustCompile(`[\x00-\x09\x0b-\x1f\x7f-\x{9f}\x{202a}-\x{202e}\x{2066}-\x{2069}]`).FindString(asJSON); harmful != "" {
				t.Errorf("the JSON has %q, which a terminal can obey", harmful)
			}
			expect(t, "the text in CSV", recordsOf(table(t, export(t, db, metrics.Filter{}, metrics.CSV)), "attempt")[0]["reason"], inCSV)
		})
	}
	t.Run("bytes that are no text", func(t *testing.T) {
		db := open(t)
		run := addRun(t, db, "docs/tips", "")
		check(t, db.StartAttempt(t.Context(), &store.Attempt{RunID: run.ID, Stage: "3-build", BeforeSHA: "a1", StartedAt: begin, Reason: new("a\xffb")}))
		for _, format := range []metrics.Format{metrics.JSON, metrics.CSV} {
			if got := export(t, db, metrics.Filter{}, format); !strings.Contains(got, "a\ufffdb") || !bytes.Equal([]byte(got), bytes.ToValidUTF8([]byte(got), nil)) {
				t.Errorf("the export to %s is\n%q", format, got)
			}
		}
	})
}

// runs finds what a program would run that breaks the lines at semicolons, as Excel does in many countries, or at bars.
// Then the quotes of the format do not count.
var runs = regexp.MustCompile(`(?m)(?:^|[;|])[ "]*[=+\-@＝＋－＠].*`)

// guard is the apostrophe in front of a formula. A program can take it away to have the text back.
var guard = regexp.MustCompile(`((?:^|[;|\n])[ "]*)'('*[=+\-@＝＋－＠])`)

func TestNoTextInTheCSVIsAFormula(t *testing.T) {
	db := open(t)
	run := addRun(t, db, "docs/tips", "")
	texts := []string{"=1+1", "fix;=1+1;x", `a";"=1+1;`, "a\n=1+1", "a;\r\n =1+1", "|+1;;-1", "'=1;'@a", "x; \"\" -1", "a;＝1+1",
		"it's 'fine'; a = b"}
	for _, text := range texts {
		check(t, db.StartAttempt(t.Context(), &store.Attempt{RunID: run.ID, Stage: "3-build", BeforeSHA: "a1", StartedAt: begin,
			Reason: &text, Model: &text}))
		check(t, db.AddIntervention(t.Context(), &store.Intervention{Feature: "docs/tips", At: begin, Kind: store.ManualCommit,
			Source: store.Inferred, Evidence: "a1 " + text, Ref: text}))
	}
	text := export(t, db, metrics.Filter{}, metrics.CSV)
	if found := runs.FindString(text); found != "" {
		t.Errorf("the export has the formula %q:\n%s", found, text)
	}
	attempts := recordsOf(table(t, text), "attempt")
	for i, want := range texts {
		expect(t, "the text without the apostrophes", guard.ReplaceAllString(attempts[i]["reason"], "$1$2"),
			strings.ReplaceAll(want, "\r\n", "\n"))
	}
	// Otherwise a program that breaks the lines at commas and at semicolons has more fields than names.
	if !strings.Contains(text, `,"fix;'=1+1;x",`) {
		t.Errorf("a semicolon is not in quotes:\n%s", text)
	}
}

// A row can be older than the first spl that hid secrets. Then any text can have one.
func TestExportHidesSecretsInEveryText(t *testing.T) {
	const secret, mark = "s3cret", "[hidden]"
	db := open(t)
	run := addRun(t, db, "docs/"+secret, "")
	text := func(name string) *string { return new(name + " " + secret) }
	check(t, db.StartAttempt(t.Context(), &store.Attempt{RunID: run.ID, Task: new("T01"), Stage: "3-build", BeforeSHA: "a1", StartedAt: begin,
		Outcome: new(store.Accepted), Risk: text("risk"), Reason: text("reason"), Tool: text("tool"), Model: text("model"), Effort: text("effort"),
		LogPath: text("log")}))
	check(t, db.AddIntervention(t.Context(), &store.Intervention{Feature: "docs/" + secret, At: begin, Kind: store.Decision,
		Source: store.Explicit, Evidence: *text("evidence"), Ref: "a1"}))
	hide := func(text string) string { return strings.ReplaceAll(text, secret, mark) }
	filter := metrics.Filter{Feature: new("docs/" + secret), Risk: text("risk"), Model: text("model")}
	for _, format := range []metrics.Format{metrics.JSON, metrics.CSV} {
		found := read(t, db, filter)
		out, err := found.Export(format, hide)
		check(t, err)
		for name, want := range map[string]int{secret: 0, "docs/" + mark: 3, "risk " + mark: 2, "reason " + mark: 1, "tool " + mark: 1,
			"model " + mark: 2, "effort " + mark: 1, "log " + mark: 1, "evidence " + mark: 1} {
			if got := strings.Count(string(out), name); got != want {
				t.Errorf("the export to %s has %q %d times, want %d:\n%s", format, name, got, want, out)
			}
		}
		expect(t, "the model after the export", *found.Attempts[0].Model, *text("model"))
	}
}

func TestCostsInAnExportAreExact(t *testing.T) {
	for nano, want := range map[int64]string{0: "0", 1: "0.000000001", 100: "0.0000001", 1_000_000_000: "1",
		10_000_000_000: "10", 1_230_000_000: "1.23", 123_456_789_012: "123.456789012", math.MaxInt64: "9223372036.854775807"} {
		db := open(t)
		seed(t, db, fmt.Sprintf("docs/tips T01 3-build accepted - - 1m %dr", nano))
		fromJSON, rows := object(t, export(t, db, metrics.Filter{}, metrics.JSON)), table(t, export(t, db, metrics.Filter{}, metrics.CSV))
		attempt := at(t, fromJSON, "attempts").([]any)[0]
		for name, got := range map[string]any{
			"the total in JSON":     at(t, fromJSON, "figures", "cost_usd", "total"),
			"what was reported":     at(t, fromJSON, "figures", "cost_usd", "reported", "total"),
			"for each task in JSON": at(t, fromJSON, "figures", "cost_usd", "per_finished_task"),
			"an attempt in JSON":    at(t, attempt, "cost_usd"),
			"an attempt in CSV":     recordsOf(rows, "attempt")[0]["cost_usd"],
		} {
			expect(t, name, fmt.Sprint(got), want)
		}
		expect(t, "the source", at(t, attempt, "cost_source"), any("reported"))
		expect(t, "what was estimated", at(t, fromJSON, "figures", "cost_usd", "estimated", "total"), nil)
	}
}

func TestThereIsNoOtherExport(t *testing.T) {
	out, err := read(t, open(t), metrics.Filter{}).Export("xml", asItIs)
	if out != nil || err == nil || !strings.Contains(err.Error(), `"xml"`) {
		t.Errorf("the export is %q, %v", out, err)
	}
}
