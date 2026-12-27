package diffs_test

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func TestCompareTexts(t *testing.T) {
	const name = "docs/a list.md"
	for what, test := range map[string]struct{ attributes, before, after, want string }{
		"new lines": {"", "one\ntwo\n", "one\ntwo\nthree\n", `
@@ 1,2 1,3 ""
1 1  "one"
2 2  "two"
0 3 +"three"
`},
		"another line": {"", "one\n", "two\n", `
@@ 1,1 1,1 ""
1 0 -"one"
0 1 +"two"
`},
		"two places": {"", "one\n2\n3\n4\n5\n6\n7\n8\n9\n", "1\n2\n3\n4\n5\n6\n7\n8\n9\nten\n", `
@@ 1,4 1,4 ""
1 0 -"one"
0 1 +"1"
2 2  "2"
3 3  "3"
4 4  "4"
@@ 7,3 7,4 "one"
7 7  "7"
8 8  "8"
9 9  "9"
0 10 +"ten"
`},
		"a new file":   {"", "", "one\n", "\n@@ 0,0 1,1 \"\"\n0 1 +\"one\"\n"},
		"the same":     {"", "one\n", "one\n", "\n"},
		"no last line": {"", "one\n", "one\ntwo", "\n@@ 1,1 1,2 \"\"\n1 1  \"one\"\n0 2 +\"two\" end\n"},
		// Git would only say that it is binary, and nobody could see what they approve.
		"a zero byte": {"", "one\n", "one\n\x00\n", "\n@@ 1,1 1,2 \"\"\n1 1  \"one\"\n0 2 +\"\\x00\"\n"},
		// The commit has what Git makes of the file, and that is what the person has to see.
		"line ends of Windows":   {"*.md text\n", "one\n", "one\r\ntwo\r\n", "\n@@ 1,1 1,2 \"\"\n1 1  \"one\"\n0 2 +\"two\"\n"},
		"a filter that asks Git": {"*.md filter=asks\n", "one\n", "two\n", "\n@@ 1,1 1,1 \"\"\n1 0 -\"one\"\n0 1 +\"2\"\n"},
		"without a diff":         {"*.md -diff\n", "one\n", "two\n", "\n@@ 1,1 1,1 \"\"\n1 0 -\"one\"\n0 1 +\"two\"\n"},
	} {
		t.Run(what, func(t *testing.T) {
			root := testrepo.New(t, "go")
			git(t, root, "config", "filter.asks.clean", "git cat-file -e HEAD:bill.go && sed s/two/2/")
			if test.attributes != "" {
				write(t, root, ".gitattributes", test.attributes)
			}
			before := contents(t, filepath.Join(root, ".git"))
			hunks, err := diffs.CompareTexts(root, name, test.before, test.after)
			if err != nil {
				t.Fatal(err)
			}
			expectText(t, what, []diffs.File{{Hunks: hunks}}, "\n \"\" \"\"  "+test.want)
			if after := contents(t, filepath.Join(root, ".git")); !maps.Equal(after, before) {
				t.Error("the Git directory is not as before")
			}
		})
	}
}
