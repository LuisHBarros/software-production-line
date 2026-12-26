package loop

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	return strings.Join([]string{shown(attempt.Model), shown(attempt.TokensIn), shown(attempt.TokensOut),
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

// Every attempt with the model that the arguments ask for has the same name in the metrics, also one that crashed.
func TestTheModelThatWasAskedForStays(t *testing.T) {
	file := usages(t)
	appendTo(t, file.path, line+"\n")
	attempt := attemptOf("T01", "2-test")
	attempt.Model = new("opus")
	file.fill(&attempt)
	if got := figures(attempt); got != "opus 10 2 123456790 estimated" {
		t.Errorf("it has %s", got)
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
