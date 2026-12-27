package loop

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// line is what an adapter appends for T01 2-test.
const line = `{"task":"T01","stage":"2-test","tool":"claude","model":"m","tokens_in":10,"tokens_out":2,` +
	`"cost_usd":0.1234567895,"cost_source":"estimated"}`

func usages(t *testing.T) *usageFile {
	t.Helper()
	file, err := newUsageFile(filepath.Join(t.TempDir(), "spl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(file.remove)
	return file
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func attemptOf(task, stage string) store.Attempt { return store.Attempt{Task: &task, Stage: stage} }

// figures are those of an attempt, with ? for what is unknown.
func figures(attempt store.Attempt) string {
	return strings.Join([]string{shown(attempt.ReportedModel), shown(attempt.TokensIn), shown(attempt.TokensOut),
		shown(attempt.CostNanoUSD), shown(attempt.CostSource)}, " ")
}

func shown[T any](value *T) string {
	if value == nil {
		return "?"
	}
	return fmt.Sprint(*value)
}

func TestOnlyASureLineCounts(t *testing.T) {
	const (
		all     = "m 10 2 123456790 estimated"
		nothing = "? ? ? ? ?"
		noCost  = "m 10 2 ? ?"
	)
	change := func(from, to string) string { return strings.Replace(line, from, to, 1) + "\n" }
	other := change("T01", "T02") + change("2-test", "3-build")
	for name, test := range map[string]struct{ text, want string }{
		"the line":                 {line + "\n", all},
		"a reported cost":          {change("estimated", "reported"), "m 10 2 123456790 reported"},
		"a known zero":             {change("0.1234567895", "0"), "m 10 2 0 estimated"},
		"among others":             {other + line + "\n" + other, all},
		"after broken ones":        {"{\n\nwords\n\x00\xff\n[]\nnull\n" + line + "\n", all},
		"with more fields":         {change(`"tool"`, `"new":[1],"tool"`), all},
		"nothing":                  {"", nothing},
		"only of others":           {other, nothing},
		"twice":                    {line + "\n" + line + "\n", nothing},
		"two that differ":          {line + "\n" + change(":10", ":11"), nothing},
		"without its end":          {line, nothing},
		"a part":                   {line[:60] + "\n", nothing},
		"with a part before it":    {line[:60] + line + "\n", nothing},
		"with a field twice":       {change(`"tool"`, `"task":"T01","tool"`), nothing},
		"null as the task":         {change(`"T01"`, `null`), nothing},
		"in other letters":         {change("T01", "t01"), nothing},
		"all null":                 {`{"task":"T01","stage":"2-test","tool":"x","model":null,"tokens_in":null,"tokens_out":null,"cost_usd":null,"cost_source":null}` + "\n", nothing},
		"no other field":           {`{"task":"T01","stage":"2-test"}` + "\n", nothing},
		"an empty model":           {change(`"m"`, `""`), "? 10 2 123456790 estimated"},
		"negative tokens":          {change(":10", ":-10"), "m ? 2 123456790 estimated"},
		"a negative cost":          {change(":0.1", ":-0.1"), noCost},
		"a huge cost":              {change("0.1234567895", "1e999999999"), noCost},
		"a cost that is a text":    {change("0.1234567895", `"0.1"`), noCost},
		"a cost without a source":  {change(`"estimated"`, "null"), noCost},
		"a source without a cost":  {change("0.1234567895", "null"), noCost},
		"a source nobody knows":    {change("estimated", "guessed"), noCost},
		"a flood":                  {strings.Repeat(other, 20000) + line + "\n", nothing},
		"a flood in only one line": {strings.Repeat("x", 5<<20) + "\n" + line + "\n", nothing},
	} {
		file := usages(t)
		appendTo(t, file.path, test.text)
		attempt := attemptOf("T01", "2-test")
		file.fill(&attempt)
		if got := figures(attempt); got != test.want {
			t.Errorf("%s: it has %s, want %s", name, got, test.want)
		}
	}
}

// What was asked for and what the tool said stand beside each other.
func TestTheModelThatWasAskedForStays(t *testing.T) {
	file := usages(t)
	appendTo(t, file.path, line+"\n")
	attempt := attemptOf("T01", "2-test")
	attempt.Tool, attempt.Model, attempt.Effort = new("mine"), new("opus"), new("high")
	file.fill(&attempt)
	got := []string{shown(attempt.Tool), shown(attempt.Model), shown(attempt.Effort), shown(attempt.ReportedTool),
		shown(attempt.ReportedModel), shown(attempt.ReportedEffort)}
	if want := []string{"mine", "opus", "high", "claude", "m", "?"}; !slices.Equal(got, want) {
		t.Errorf("it has %q, want %q", got, want)
	}
}

// The first line is the one of the adapter. What comes later can be from the session or from a check.
func TestTheRouteOfASession(t *testing.T) {
	const route = `{"task":"T01","stage":"2-test","tool":"one","model":"big","effort":"","rule":"risk High"}` + "\n"
	first := SessionRoute{Task: "T01", Stage: "2-test", Tool: "one", Model: "big", Rule: "risk High"}
	for name, test := range map[string]struct {
		text string
		want SessionRoute
	}{
		"the line":              {route, first},
		"with more fields":      {strings.Replace(route, `"rule"`, `"new":1,"rule"`, 1), first},
		"another one after it":  {route + strings.Replace(route, "one", "two", 1), first},
		"after broken ones":     {"{\n\x00\xff\n" + strings.Replace(route, "T01", "T02", 1) + strings.Replace(route, "2-test", "3-build", 1) + route, first},
		"nothing":               {"", SessionRoute{}},
		"without its end":       {strings.TrimSuffix(route, "\n"), SessionRoute{}},
		"without a tool":        {strings.Replace(route, "one", "", 1), SessionRoute{}},
		"only of another stage": {strings.Replace(route, "2-test", "3-build", 1), SessionRoute{}},
	} {
		file := usages(t)
		file.routing(nil, Loop{Routed: true})
		appendTo(t, file.routes(), test.text)
		if got, ok := file.route("T01", "2-test"); got != test.want || ok != (test.want != SessionRoute{}) {
			t.Errorf("%s: it is %+v, %v", name, got, ok)
		}
	}
	if _, ok := (*usageFile)(nil).route("T01", "2-test"); ok {
		t.Error("there is a route without a file")
	}
}

// Nobody gets a file or a program of somebody else, and without routes nobody gets any.
func TestTheVariablesOfTheRoutes(t *testing.T) {
	inherited := []string{"A=1", "PL_SPL=/theirs", "PL_ROUTE_FILE=/theirs", "PL_ROUTE_FEATURE=docs/theirs"}
	file := usages(t)
	routes := filepath.Join(filepath.Dir(file.path), "routes.jsonl")
	for name, test := range map[string]struct {
		file *usageFile
		loop Loop
		want []string
	}{
		"without routes":    {file, Loop{Spl: "/spl"}, []string{"A=1"}},
		"with routes":       {file, Loop{Spl: "/spl", Routed: true}, []string{"A=1", "PL_SPL=/spl", "PL_ROUTE_FILE=" + routes}},
		"with its feature":  {nil, Loop{Spl: "/spl", Routed: true, Feature: "docs/tips"}, []string{"A=1", "PL_SPL=/spl", "PL_ROUTE_FEATURE=docs/tips"}},
		"without a file":    {nil, Loop{Spl: "/spl", Routed: true}, []string{"A=1", "PL_SPL=/spl"}},
		"without its path":  {nil, Loop{Routed: true}, []string{"A=1"}},
		"without any of it": {nil, Loop{}, []string{"A=1"}},
	} {
		if got := test.file.routing(slices.Clone(inherited), test.loop); !slices.Equal(got, test.want) {
			t.Errorf("%s: it is %q, want %q", name, got, test.want)
		}
	}
	if info, err := os.Stat(routes); err != nil || info.Mode() != 0o600 {
		t.Errorf("the file for the routes is %v, %v", info, err)
	}
}

func TestTheFileIsPrivate(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "spl")
	first, err := newUsageFile(directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := newUsageFile(directory)
	if err != nil {
		t.Fatal(err)
	}
	if first.path == second.path {
		t.Error("two runs have the same file")
	}
	for path, want := range map[string]fs.FileMode{first.path: 0o600, filepath.Dir(first.path): fs.ModeDir | 0o700} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != want {
			t.Errorf("%s has the mode %v, want %v", path, info.Mode(), want)
		}
	}
	if !strings.HasPrefix(first.path, directory+"/") {
		t.Errorf("the file is %s, want one in %s", first.path, directory)
	}

	first.remove()
	second.remove()

	if left, err := os.ReadDir(directory); err != nil || len(left) > 0 {
		t.Errorf("%v is left, %v", left, err)
	}
	// A session that outlives its loop finds no place for its line.
	if file, err := os.OpenFile(first.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		file.Close()
		t.Error("the file can be made again")
	}
	attempt := attemptOf("T01", "2-test")
	first.fill(&attempt)
	if got := figures(attempt); got != "? ? ? ? ?" {
		t.Errorf("without a file it has %s", got)
	}
}
