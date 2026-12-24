// Package rules checks conventions that the compiler does not know. A rule is one entry in
// the table: a folder and a pattern that no line of its code may match.
package rules

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var rules = []struct {
	name    string
	folder  string
	pattern *regexp.Regexp
}{
	{"internal packages return errors and do not print", "internal", regexp.MustCompile(`\bfmt\.Print`)},
}

func TestRules(t *testing.T) {
	for _, rule := range rules {
		err := filepath.WalkDir(filepath.Join("../..", rule.folder), func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			code, err := os.ReadFile(path)
			for i, line := range strings.Split(string(code), "\n") {
				if rule.pattern.MatchString(line) {
					t.Errorf("%s:%d: %s", path, i+1, rule.name)
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
