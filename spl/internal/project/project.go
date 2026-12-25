// Package project finds PROJECT.md and reads its settings, with the same rules as scripts/lib.sh.
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// spaces are the ones that every awk removes, whatever the locale is.
const spaces = " \t\n\v\f\r"

// Project is a project that has a PROJECT.md.
type Project struct {
	// Dir is the directory of PROJECT.md: relative to the root of the project if it is inside it.
	Dir string

	root string
}

// Find looks for PROJECT.md in the project with this root: in $PRODUCTION_LINE_DIR if that is
// set, else in .production-line/, else in docs/.
func Find(root string) (*Project, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if dir := os.Getenv("PRODUCTION_LINE_DIR"); dir != "" {
		// Relative, because the callers compare it with the paths of Git.
		dir = strings.TrimPrefix(strings.TrimSuffix(dir, "/"), root+"/")
		p := &Project{Dir: dir, root: root}
		if !p.exists() {
			return nil, fmt.Errorf("no PROJECT.md in %s, the value of PRODUCTION_LINE_DIR", dir)
		}
		return p, nil
	}
	for _, dir := range []string{".production-line", "docs"} {
		if p := (&Project{Dir: dir, root: root}); p.exists() {
			return p, nil
		}
	}
	return nil, errors.New(
		"no PROJECT.md in .production-line/ or docs/: run project-discovery first")
}

// Text is the whole PROJECT.md, for callers that need the line of a setting, and its name.
func (p *Project) Text() (file, text string, err error) {
	content, err := os.ReadFile(p.path())
	return p.file(), string(content), err
}

// Setting is the value of the first line "- key: value", without backticks. It is an error if
// the value is missing, empty or still a <placeholder>.
func (p *Project) Setting(key string) (string, error) {
	file, text, err := p.Text()
	if err != nil {
		return "", err
	}
	value, _ := SettingIn(text, key)
	if value == "" {
		return "", fmt.Errorf("%s: the setting %s is missing", file, key)
	}
	return value, nil
}

// SettingIn has the value of the first line "- key: value" of a text, and the number of this line.
// The value is empty if it is a <placeholder>, and the number is 0 if there is no such line.
func SettingIn(text, key string) (value string, line int) {
	for current := range strings.Lines(text) {
		line++
		if rest, ok := strings.CutPrefix(current, "- "+key+":"); ok {
			value = strings.Trim(strings.ReplaceAll(rest, "`", ""), spaces)
			if isPlaceholder(value) {
				value = ""
			}
			return value, line
		}
	}
	return "", 0
}

// List has the items of a setting that is a list separated by commas.
func (p *Project) List(key string) ([]string, error) {
	value, err := p.Setting(key)
	if err != nil {
		return nil, err
	}
	return Items(value), nil
}

// Items has the items of a list separated by commas.
func Items(list string) []string {
	var items []string
	for item := range strings.SplitSeq(list, ",") {
		if item = strings.Trim(item, spaces); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func isPlaceholder(value string) bool {
	return len(value) > 1 && value[0] == '<' && value[len(value)-1] == '>'
}

// file is PROJECT.md as the messages name it.
func (p *Project) file() string { return p.Dir + "/PROJECT.md" }

// path is where PROJECT.md is, also if spl runs in another directory.
func (p *Project) path() string {
	if file := p.file(); filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(p.root, p.file())
}

func (p *Project) exists() bool {
	file, err := os.Stat(p.path())
	return err == nil && file.Mode().IsRegular()
}
