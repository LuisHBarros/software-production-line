package gitx_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// L-008 in docs/LEARNINGS.md: exec.Command("git") runs the first git in PATH, also one that
// somebody else put there. Code of spl starts a program by its path, and Git with gitx.Command.
func TestNoProgramIsLookedUpInPATH(t *testing.T) {
	read := 0
	err := filepath.WalkDir("../..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		read++
		found, err := lookups(path, nil)
		for _, call := range found {
			t.Errorf("%s: a program that is looked up in PATH", call)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if read == 0 {
		t.Error("no Go file was read")
	}
}

// The rule itself, on the original mistake and its variants, and on code that is right.
func TestLookupsFindsEachBareName(t *testing.T) {
	for code, want := range map[string][]string{
		`exec.Command("git", "status")`:             {`x.go:3:12: exec.Command("git")`},
		`exec.CommandContext(ctx, "git", "status")`: {`x.go:3:12: exec.CommandContext("git")`},
		"exec.Command(`git`)":                       {"x.go:3:12: exec.Command(`git`)"},
		`exec.LookPath("git")`:                      {`x.go:3:12: exec.LookPath`},
		`exec.LookPath(name)`:                       {`x.go:3:12: exec.LookPath`},
		`exec.Command("/usr/bin/git", "status")`:    nil,
		`exec.Command(path, "git")`:                 nil,
		`gitx.Command("directory", "status")`:       nil,
	} {
		got, err := lookups("x.go", "package x\n\nfunc _() { "+code+" }\n")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: found %q, want %q", code, got, want)
		}
	}
}

// lookups has the position of each call in a Go file that looks up a program in PATH. The source
// is nil to read the file.
func lookups(path string, source any) ([]string, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, source, 0)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if text := lookup(call); text != "" {
				found = append(found, fmt.Sprintf("%s: %s", files.Position(call.Pos()), text))
			}
		}
		return true
	})
	return found, nil
}

// lookup describes the call if it looks up a program in PATH, and is empty if it does not.
func lookup(call *ast.CallExpr) string {
	function, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if from, ok := function.X.(*ast.Ident); !ok || from.Name != "exec" {
		return ""
	}
	switch function.Sel.Name {
	case "LookPath":
		return "exec.LookPath"
	case "Command":
		return withBareName("exec.Command", call.Args, 0)
	case "CommandContext":
		return withBareName("exec.CommandContext", call.Args, 1)
	}
	return ""
}

// withBareName is the function with this argument, or empty if that is no text or has a slash:
// then exec does not look in PATH.
func withBareName(function string, args []ast.Expr, position int) string {
	if len(args) <= position {
		return ""
	}
	text, ok := args[position].(*ast.BasicLit)
	if !ok || strings.Contains(text.Value, "/") {
		return ""
	}
	return function + "(" + text.Value + ")"
}
