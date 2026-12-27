package metrics

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// Format is how an export is written.
type Format string

const (
	JSON Format = "json" // has every text as it is in the database
	CSV  Format = "csv"  // one table, for a spreadsheet
)

// Export writes the figures, the attempts and the interventions. What nobody knows is null in JSON and an empty
// field in CSV. Costs and durations are exact. Every text goes through hide, which takes the secrets out, because the
// database can have rows from before spl did that.
func (m *Metrics) Export(format Format, hide func(string) string) ([]byte, error) {
	all := m.exported()
	all.hide(hide)
	switch format {
	case JSON:
		return all.json()
	case CSV:
		return all.csv(), nil
	}
	return nil, fmt.Errorf("there is no export to %q, only to %s and %s", format, JSON, CSV)
}

// exported is what both formats write, so that they cannot differ. Its JSON is the export.
type exported struct {
	// Filter has only what the export was filtered by. Null means those for which nobody knows the value.
	Filter        map[string]*string     `json:"filter"`
	Figures       exportedFigures        `json:"figures"`
	Attempts      []exportedAttempt      `json:"attempts"`
	Interventions []exportedIntervention `json:"interventions"`
}

type exportedFigures struct {
	Attempts  int               `json:"attempts"`
	Outcomes  exportedOutcomes  `json:"outcomes"`
	Retries   int               `json:"retries"`
	FirstPass exportedFirstPass `json:"first_pass"`
	Durations exportedDurations `json:"duration_seconds"`
	Cost      exportedCost      `json:"cost_usd"`
	Decisions int               `json:"explicit_decisions"`
	Inferred  int               `json:"inferred_interventions"`
}

type exportedOutcomes struct {
	Accepted    int `json:"accepted"`
	ExpectedRed int `json:"expected_red"`
	RejectedRed int `json:"rejected_red"`
	Failed      int `json:"failed"`
	TimedOut    int `json:"timed_out"`
	Cancelled   int `json:"cancelled"`
	Unknown     int `json:"unknown"`
}

type exportedFirstPass struct {
	Passed   int          `json:"passed_tasks"`
	Finished int          `json:"finished_tasks"`
	Partly   int          `json:"partly_imported_tasks"` // of the finished ones, and none of them passed
	Imported int          `json:"imported_tasks_left_out"`
	Rate     *json.Number `json:"rate"`
}

type exportedDurations struct {
	Median   *json.Number `json:"median"`
	P95      *json.Number `json:"p95"`
	Attempts int          `json:"attempts"`
	Unknown  int          `json:"unknown_attempts"`
}

type exportedCost struct {
	Total     *json.Number   `json:"total"`
	Partial   bool           `json:"partial"`
	Attempts  int            `json:"attempts"`
	Unknown   int            `json:"unknown_attempts"`
	Reported  exportedAmount `json:"reported"`
	Estimated exportedAmount `json:"estimated"`
	PerTask   *json.Number   `json:"per_finished_task"`
	Tasks     int            `json:"finished_tasks"`
	Imported  int            `json:"imported_tasks_left_out"` // also those that are only partly imported

	PerTaskUnknown int  `json:"per_finished_task_unknown_attempts"`
	PerTaskPartial bool `json:"per_finished_task_partial"`
}

type exportedAmount struct {
	Total    *json.Number `json:"total"`
	Attempts int          `json:"attempts"`
}

type exportedAttempt struct {
	ID         int64                 `json:"id"`
	Feature    *string               `json:"feature"`
	RunID      int64                 `json:"run_id"`
	Task       *string               `json:"task"`
	Stage      string                `json:"stage"`
	Number     int                   `json:"attempt"`
	Risk       *string               `json:"risk"`
	Outcome    *store.AttemptOutcome `json:"outcome"`
	Reason     *string               `json:"reason"`
	Retry      bool                  `json:"retry"`
	Imported   bool                  `json:"imported"` // so that the tasks that the figures leave out can be found
	StartedAt  time.Time             `json:"started_at"`
	EndedAt    *time.Time            `json:"ended_at"`
	Duration   *json.Number          `json:"duration_seconds"`
	Tool       *string               `json:"tool"`
	Model      *string               `json:"model"`
	Effort     *string               `json:"effort"`
	TokensIn   *int64                `json:"tokens_in"`
	TokensOut  *int64                `json:"tokens_out"`
	Cost       *json.Number          `json:"cost_usd"`
	CostSource *store.CostSource     `json:"cost_source"`
	BeforeSHA  string                `json:"before_sha"`
	AfterSHA   *string               `json:"after_sha"`
	LogPath    *string               `json:"log_path"`
}

type exportedIntervention struct {
	ID       int64                    `json:"id"`
	Feature  *string                  `json:"feature"`
	At       time.Time                `json:"at"`
	Kind     store.InterventionKind   `json:"kind"`
	Source   store.InterventionSource `json:"source"`
	Evidence string                   `json:"evidence"`
	Ref      string                   `json:"ref"`
	SHA      *string                  `json:"sha"`
}

func (m *Metrics) exported() *exported {
	all := &exported{Filter: m.Filter.exported(), Figures: m.exportedFigures(), Attempts: []exportedAttempt{},
		Interventions: []exportedIntervention{}}
	for _, one := range m.Attempts {
		all.Attempts = append(all.Attempts, one.exported())
	}
	for _, one := range slices.Concat(m.Decisions, m.Inferred) {
		all.Interventions = append(all.Interventions, exportedIntervention{ID: one.ID, Feature: orUnknown(one.Feature),
			At: one.At, Kind: one.Kind, Source: one.Source, Evidence: one.Evidence, Ref: one.Ref, SHA: one.SHA})
	}
	slices.SortFunc(all.Interventions, func(a, b exportedIntervention) int { return cmp.Compare(a.ID, b.ID) })
	return all
}

// hide replaces the texts that can say anything. The others are commits, IDs, and words that the loop knows.
func (e *exported) hide(hide func(string) string) {
	in := func(texts ...**string) {
		for _, text := range texts {
			if *text != nil {
				*text = new(hide(**text)) // the figures still have the other one
			}
		}
	}
	for name, value := range e.Filter {
		in(&value)
		e.Filter[name] = value
	}
	for i := range e.Attempts {
		one := &e.Attempts[i]
		in(&one.Feature, &one.Risk, &one.Reason, &one.Tool, &one.Model, &one.Effort, &one.LogPath)
	}
	for i := range e.Interventions {
		one := &e.Interventions[i]
		in(&one.Feature)
		one.Evidence = hide(one.Evidence)
	}
}

func (f Filter) exported() map[string]*string {
	found := map[string]*string{}
	for name, value := range map[string]*string{"feature": f.Feature, "risk": f.Risk, "stage": f.Stage, "model": f.Model} {
		if value != nil {
			found[name] = orUnknown(*value)
		}
	}
	return found
}

func (m *Metrics) exportedFigures() exportedFigures {
	first, cost := m.FirstPass, m.Cost
	return exportedFigures{
		Attempts: len(m.Attempts),
		Outcomes: exportedOutcomes(m.Outcomes),
		Retries:  m.Retries,
		FirstPass: exportedFirstPass{Passed: first.Passed, Finished: first.Finished, Partly: first.PartlyImported,
			Imported: first.Imported, Rate: rate(first.Rate)},
		Durations: exportedDurations{Median: billionths(m.Durations.Median), P95: billionths(m.Durations.P95),
			Attempts: m.Durations.Attempts, Unknown: m.Durations.Unknown},
		Cost: exportedCost{Total: billionths(cost.Total), Partial: cost.Partial, Attempts: cost.Attempts, Unknown: cost.Unknown,
			Reported: cost.Reported.exported(), Estimated: cost.Estimated.exported(), PerTask: billionths(cost.PerTask), Tasks: cost.Tasks,
			Imported: cost.Imported, PerTaskUnknown: cost.PerTaskUnknown, PerTaskPartial: cost.PerTaskPartial},
		Decisions: len(m.Decisions),
		Inferred:  len(m.Inferred),
	}
}

func (a Amount) exported() exportedAmount {
	return exportedAmount{Total: billionths(a.NanoUSD), Attempts: a.Attempts}
}

func (a Attempt) exported() exportedAttempt {
	return exportedAttempt{ID: a.ID, Feature: orUnknown(a.Feature), RunID: a.RunID, Task: a.Task, Stage: a.Stage,
		Number: a.Number, Risk: a.Risk, Outcome: a.Outcome, Reason: a.Reason, Retry: a.Retry, Imported: a.Imported,
		StartedAt: a.StartedAt, EndedAt: a.EndedAt, Duration: billionths(a.Duration), Tool: a.Tool, Model: a.UsedModel(),
		Effort: a.Effort, TokensIn: a.TokensIn, TokensOut: a.TokensOut, Cost: billionths(a.CostNanoUSD),
		CostSource: a.CostSource, BeforeSHA: a.BeforeSHA, AfterSHA: a.AfterSHA, LogPath: a.LogPath}
}

// orUnknown is nil for an empty text, which the store has where it always wants one.
func orUnknown(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// billionths is a number of them, never negative, as an exact decimal: dollars, or seconds.
func billionths[N int64 | time.Duration](number *N) *json.Number {
	if number == nil {
		return nil
	}
	const one = 1_000_000_000
	text := fmt.Sprintf("%d.%09d", *number/one, *number%one)
	return new(json.Number(strings.TrimSuffix(strings.TrimRight(text, "0"), ".")))
}

func rate(value *float64) *json.Number {
	if value == nil {
		return nil
	}
	return new(json.Number(strconv.FormatFloat(*value, 'f', -1, 64)))
}

func (e *exported) json() ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(e); err != nil {
		return nil, err
	}
	// Those that JSON lets through stand only in texts. Escaped they mean the same, and no terminal obeys them.
	var safe bytes.Buffer
	for _, char := range out.String() {
		if char != '\n' && obeyed(char) {
			fmt.Fprintf(&safe, `\u%04x`, char)
		} else {
			safe.WriteRune(char)
		}
	}
	return safe.Bytes(), nil
}

// obeyed says if a terminal can do something with a character instead of showing it. See app.Visible.
func obeyed(char rune) bool {
	return unicode.IsControl(char) || unicode.Is(unicode.Bidi_Control, char)
}

// The table has a row for each part of the filter, each figure, each attempt and each intervention, and the first
// column says which one it is. Each kind of row fills the columns that it has, and leaves the others empty.
var (
	// The sample is how many attempts the figure is about or, if it counts tasks, how many finished tasks. Unknown
	// is how many attempts are missing in it, because nobody knows their value. The tasks that a figure leaves out
	// because of an import are figures of their own.
	figureColumns  = []string{"name", "value", "sample", "unknown", "partial"}
	commonColumns  = []string{"id", "feature"}
	attemptColumns = []string{"run_id", "task", "stage", "attempt", "risk", "outcome", "reason", "retry", "imported",
		"started_at", "ended_at", "duration_seconds", "tool", "model", "effort", "tokens_in", "tokens_out", "cost_usd",
		"cost_source", "before_sha", "after_sha", "log_path"}
	interventionColumns = []string{"at", "kind", "source", "evidence", "ref", "sha"}
)

// row has the fields of one line. What is not there is empty.
type row struct {
	record                                string
	figure, common, attempt, intervention []string
}

func (r row) fields() []string {
	fields := []string{r.record}
	for _, part := range []struct{ values, columns []string }{{r.figure, figureColumns}, {r.common, commonColumns},
		{r.attempt, attemptColumns}, {r.intervention, interventionColumns}} {
		fields = append(fields, part.values...)
		fields = append(fields, make([]string, len(part.columns)-len(part.values))...)
	}
	return fields
}

func (e *exported) csv() []byte {
	rows := []row{{"record", figureColumns, commonColumns, attemptColumns, interventionColumns}}
	for _, name := range []string{"feature", "risk", "stage", "model"} {
		if value, ok := e.Filter[name]; ok {
			rows = append(rows, row{record: "filter", figure: []string{name, field(value)}})
		}
	}
	for _, one := range e.Figures.rows() {
		rows = append(rows, row{record: "figure", figure: one})
	}
	for _, one := range e.Attempts {
		rows = append(rows, one.row())
	}
	for _, one := range e.Interventions {
		rows = append(rows, row{record: "intervention", common: []string{number(one.ID), field(one.Feature)},
			intervention: []string{moment(&one.At), field(&one.Kind), field(&one.Source), field(&one.Evidence),
				field(&one.Ref), field(one.SHA)}})
	}
	var out bytes.Buffer
	for _, one := range rows {
		for i, field := range one.fields() {
			if i > 0 {
				out.WriteByte(',')
			}
			out.WriteString(quoted(field))
		}
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// quoted has quotes around a field that needs them. encoding/csv has none around one with a semicolon, and a program
// that also separates there would break the field.
func quoted(field string) string {
	if !strings.ContainsAny(field, ",;|\"\n") && !strings.HasPrefix(field, " ") {
		return field
	}
	return `"` + strings.ReplaceAll(field, `"`, `""`) + `"`
}

// rows have the values of figureColumns.
func (f exportedFigures) rows() [][]string {
	attempts, tasks := number(f.Attempts), number(f.FirstPass.Finished)
	durations, cost := f.Durations, f.Cost
	timed, untimed := number(durations.Attempts), number(durations.Unknown)
	free, partial := number(cost.Unknown), strconv.FormatBool(cost.Partial)
	return [][]string{
		{"attempts", attempts},
		{"accepted", number(f.Outcomes.Accepted), attempts},
		{"expected_red", number(f.Outcomes.ExpectedRed), attempts},
		{"rejected_red", number(f.Outcomes.RejectedRed), attempts},
		{"failed", number(f.Outcomes.Failed), attempts},
		{"timed_out", number(f.Outcomes.TimedOut), attempts},
		{"cancelled", number(f.Outcomes.Cancelled), attempts},
		{"unknown_outcome", number(f.Outcomes.Unknown), attempts},
		{"retries", number(f.Retries), attempts},
		{"finished_tasks", tasks},
		{"first_pass_tasks", number(f.FirstPass.Passed), tasks},
		{"first_pass_rate", decimal(f.FirstPass.Rate), tasks},
		{"partly_imported_tasks", number(f.FirstPass.Partly), tasks},
		{"imported_tasks_left_out", number(f.FirstPass.Imported)},
		{"median_duration_seconds", decimal(durations.Median), timed, untimed},
		{"p95_duration_seconds", decimal(durations.P95), timed, untimed},
		{"total_cost_usd", decimal(cost.Total), number(cost.Attempts), free, partial},
		{"reported_cost_usd", decimal(cost.Reported.Total), number(cost.Reported.Attempts)},
		{"estimated_cost_usd", decimal(cost.Estimated.Total), number(cost.Estimated.Attempts)},
		{"cost_per_finished_task_usd", decimal(cost.PerTask), number(cost.Tasks), number(cost.PerTaskUnknown),
			strconv.FormatBool(cost.PerTaskPartial)},
		{"cost_imported_tasks_left_out", number(cost.Imported)},
		{"explicit_decisions", number(f.Decisions)},
		{"inferred_interventions", number(f.Inferred)},
	}
}

func (a exportedAttempt) row() row {
	return row{record: "attempt", common: []string{number(a.ID), field(a.Feature)}, attempt: []string{
		number(a.RunID), field(a.Task), field(&a.Stage), number(a.Number), field(a.Risk), field(a.Outcome), field(a.Reason),
		strconv.FormatBool(a.Retry), strconv.FormatBool(a.Imported), moment(&a.StartedAt), moment(a.EndedAt), decimal(a.Duration),
		field(a.Tool), field(a.Model), field(a.Effort), tokens(a.TokensIn), tokens(a.TokensOut), decimal(a.Cost),
		field(a.CostSource), field(&a.BeforeSHA), field(a.AfterSHA), field(a.LogPath)}}
}

func number[N int | int64](value N) string { return strconv.FormatInt(int64(value), 10) }

func tokens(value *int64) string {
	if value == nil {
		return ""
	}
	return number(*value)
}

func decimal(value *json.Number) string {
	if value == nil {
		return ""
	}
	return value.String()
}

func moment(at *time.Time) string {
	if at == nil {
		return ""
	}
	return at.Format(time.RFC3339Nano)
}

// formula is the start of what a spreadsheet would run: at the start of a text, and after a semicolon, a bar or a line
// break, because some programs separate the fields there, whatever the quotes say. The apostrophes that are there
// already belong to it, so that a program can take away the one of field, and has the text back.
var formula = regexp.MustCompile(`((?:^|[;|\n])[ "]*)('*[=+\-@＝＋－＠])`)

// field is a text for a spreadsheet, with an apostrophe in front of each formula, so that no program runs it. CSV
// cannot escape what a terminal would obey, so that becomes a question mark. Only a line break stays.
func field[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	return formula.ReplaceAllString(strings.Map(func(char rune) rune {
		if char != '\n' && obeyed(char) {
			return '?'
		}
		return char
	}, strings.ReplaceAll(string(*value), "\r\n", "\n")), "$1'$2")
}
