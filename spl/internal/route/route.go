// Package route reads which tool, model and effort a session gets: from RUN.md, from the field Route of a task, and
// from the settings of the person. It changes none of them.
package route

import (
	"errors"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
)

// Route is a tool with the model and the effort that it gets. An empty one is a "-" in the file: another rule or the
// tool itself decides it.
type Route struct{ Tool, Model, Effort string }

// Rule says for some sessions which routes they can take.
type Rule struct {
	artifacts.Source
	Name       string  // as in the file: Planning, Risk High or Stage 4-review. For a task: Task T03
	Candidates []Route // the first one runs, and the others are the fallbacks in their order
}

// RunFile is a RUN.md.
type RunFile struct{ Rules []Rule }

// UserConfig has the settings of the person.
type UserConfig struct {
	File     string    // empty if there is no home directory
	Default  []Route   // nil without a default
	Warnings []Problem // the keys that spl does not know
}

// Problem is a mistake in a file. Its line is 0 if only the file is known.
type Problem struct {
	artifacts.Source
	Text string
}

// Problems is the error for a file that can be read but has mistakes.
type Problems []Problem

func (p Problems) Error() string { return "" }

// Stages are the ones that a rule can name.
var Stages []string

var errMissing = errors.New("not implemented")

// ReadRun reads the RUN.md of the project with this root. Without the file there are no rules.
func ReadRun(root string) (RunFile, error) { return RunFile{}, errMissing }

// ForTask is the rule in the field Route of a task, and nil without one.
func ForTask(task artifacts.Task) (*Rule, error) { return nil, errMissing }

// ReadUser reads ~/.config/spl/config.toml. Without the file there is no default.
func ReadUser() (UserConfig, error) { return UserConfig{}, errMissing }
