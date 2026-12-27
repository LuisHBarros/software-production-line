package main_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// module is how the packages of spl start.
const module = "github.com/LuisHBarros/software-production-line/spl/"

// printers are the only functions that may print, by file and name.
var printers = map[string]string{
	"cmd/spl/main.go show":           "makes every text of spl safe",
	"cmd/spl/main.go pass":           "prints JSON and CSV for a program, whose texts are safe already",
	"internal/agents/session.go say": "makes the messages of spl in a session safe",
	// What an agent says stays as it is.
	"internal/agents/session.go copies": "passes on the last words of the agent",
	"internal/agents/session.go plain":  "passes on a line of the agent",
	"internal/agents/session.go object": "passes on a line of the agent, or the words in it",
	"internal/testagent/play.go say":    "plays an agent, which says what it wants",
}

// L-010 in docs/LEARNINGS.md: a text of a file or of Git can have characters that a terminal obeys. So spl prints
// through one function, and nobody has to remember app.Visible.
func TestNothingElsePrints(t *testing.T) {
	const root = "../.."
	used := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		found, err := prints(path, nil)
		for _, one := range found {
			printer := name + " " + one.function
			used[printer] = true
			if printers[printer] == "" {
				t.Errorf("%s:%d: %s prints with %s. Use show or say, which make the text safe", name, one.line, one.function, one.call)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, printer := range slices.Sorted(maps.Keys(printers)) {
		if !used[printer] {
			t.Errorf("%s does not print any more, so it needs no exception", printer)
		}
	}
}

// The rule itself: on the seven places of R-006 as they were, on similar ones, and on code that is right.
func TestPrintsFindsEachWayToPrint(t *testing.T) {
	for code, want := range map[string]string{
		`fmt.Fprintf(stderr, "spl: %v\n", err)`:                     "fmt.Fprintf",
		`fmt.Fprintf(stderr, "spl: warning: %v\n", missed)`:         "fmt.Fprintf",
		`fmt.Fprintf(stdout, "framework %s\n", directory)`:          "fmt.Fprintf",
		`out := json.NewEncoder(stdout); _ = out`:                   "json.NewEncoder",
		`fmt.Fprintf(s.Stderr, "spl: warning: unknown: %v\n", err)`: "fmt.Fprintf",
		`fmt.Fprintf(s.Stderr, "spl: %v\n", err)`:                   "fmt.Fprintf",
		`if _, err := io.WriteString(stdout, text); err != nil {}`:  "io.WriteString",
		`stdout.Write(out)`:                           "stdout.Write",
		`s.session.Stdout.WriteString(text)`:          "s.session.Stdout.WriteString",
		`os.Stderr.Write(nil)`:                        "os.Stderr.Write",
		`fmt.Println(text)`:                           "fmt.Println",
		`println(text)`:                               "println",
		`fmt.Print(text)`:                             "fmt.Print",
		`log.Print(text)`:                             "log.Print",
		`options.SetOutput(stderr)`:                   "options.SetOutput",
		`bufio.NewWriter(os.Stdout)`:                  "bufio.NewWriter",
		`io.WriteString(to, text)`:                    "io.WriteString",
		`strings.NewReader(text).WriteTo(stdout)`:     ".WriteTo",
		`func(out io.Writer) { out.Write(nil) }(nil)`: "out.Write",
		`show(stdout, "%s", text)`:                    "",
		`app.RunLoop(stdout, stderr)`:                 "",
		`term.IsTerminal(int(os.Stdout.Fd()))`:        "",
		`fmt.Fprintf(&out, "%s", text)`:               "",
		`s.startAs(cmd, stdout)`:                      "",
		`cmd.Stdout = stdout`:                         "",
		`other.Println(text); log := x; _ = log.Path`: "",
	} {
		function := "func f(to io.Writer) { "
		if strings.HasPrefix(code, "s.startAs") {
			function = "func (s session) f(to io.Writer) { "
		}
		source := "package x\n\nimport (\n\"fmt\"\n\"log\"\n\"" + module + "internal/app\"\n)\n\n" + function + code + " }\n"
		found, err := prints("x.go", source)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, one := range found {
			got += one.call
		}
		if got != want || got != "" && (found[0].function != "f" || found[0].line != 9) {
			t.Errorf("%s: found %+v, want %q in line 9", code, found, want)
		}
	}
}

// printed is a call that prints.
type printed struct {
	line           int
	function, call string
}

// prints has each call in a Go file that writes to stdout or stderr, or gives one of them to code that is not of spl.
// The code of spl that gets one is read itself. The source is nil to read the file.
func prints(path string, source any) ([]printed, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, source, 0)
	if err != nil {
		return nil, err
	}
	imported := map[string]string{} // the name of a package, and its path
	for _, one := range file.Imports {
		path := strings.Trim(one.Path.Value, `"`)
		name := path[strings.LastIndex(path, "/")+1:]
		if one.Name != nil {
			name = one.Name.Name
		}
		imported[name] = path
	}
	var found []printed
	for _, declaration := range file.Decls {
		in := scope{imported: imported}
		function := "a variable"
		if one, ok := declaration.(*ast.FuncDecl); ok {
			function = one.Name.Name
			in.addReceiver(one)
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			switch one := node.(type) {
			case *ast.FuncType: // of the function, or of one inside it
				in.addWriters(one)
			case *ast.CallExpr:
				if in.printing(one) {
					found = append(found, printed{files.Position(one.Pos()).Line, function, nameOf(one.Fun)})
				}
			}
			return true
		})
	}
	return found, nil
}

// scope is what the names in a function stand for.
type scope struct {
	imported map[string]string
	receiver string
	writers  []string // the parameters that are an io.Writer: each can be stdout
}

func (s *scope) addReceiver(function *ast.FuncDecl) {
	if function.Recv != nil && len(function.Recv.List[0].Names) > 0 {
		s.receiver = function.Recv.List[0].Names[0].Name
	}
}

func (s *scope) addWriters(function *ast.FuncType) {
	for _, parameter := range function.Params.List {
		if nameOf(parameter.Type) == "io.Writer" {
			for _, name := range parameter.Names {
				s.writers = append(s.writers, name.Name)
			}
		}
	}
}

// printing is false for a call of a function in the same package, and for one of a method of the receiver.
func (s *scope) printing(call *ast.CallExpr) bool {
	name := nameOf(call.Fun)
	of, method, isSelector := cutLast(name)
	if !isSelector {
		return name == "print" || name == "println"
	}
	switch path := s.imported[of]; {
	case path == "log", path == "fmt" && strings.HasPrefix(method, "Print"):
		return true
	case strings.HasPrefix(path, module), of != "" && of == s.receiver:
		return false
	}
	return s.isStream(of) && method != "Fd" ||
		slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return s.isStream(nameOf(arg)) })
}

// isStream says if a name is the one of stdout or stderr, such as os.Stdout or s.Stderr, or can be one of them.
func (s *scope) isStream(name string) bool {
	_, last, _ := cutLast(name)
	return slices.Contains(s.writers, name) || strings.EqualFold(last, "stdout") || strings.EqualFold(last, "stderr")
}

// cutLast cuts a name at its last dot. Without one, all of it is the last part.
func cutLast(name string) (before, last string, found bool) {
	at := strings.LastIndex(name, ".")
	if at < 0 {
		return "", name, false
	}
	return name[:at], name[at+1:], true
}

// nameOf is an expression such as s.session.Stdout as a text, and empty if it is another one.
func nameOf(expression ast.Expr) string {
	switch one := expression.(type) {
	case *ast.Ident:
		return one.Name
	case *ast.SelectorExpr:
		return fmt.Sprintf("%s.%s", nameOf(one.X), one.Sel.Name)
	}
	return ""
}
