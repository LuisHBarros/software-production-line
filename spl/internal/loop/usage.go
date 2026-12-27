package loop

import (
	"bufio"
	"io"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// usageFile gets a line from the adapter for each session of one run. The loop starts a stage of a task at
// most once in a run, so the task and the stage say which attempt a line is about. Another run has another file.
// Beside it is the file for the routes, see routes.go.
type usageFile struct {
	path    string
	private *store.PrivateFile
}

func newUsageFile(directory string) (*usageFile, error) {
	file, err := store.NewPrivateFile(directory, "usage")
	if err != nil {
		return nil, err
	}
	return &usageFile{path: file.Path, private: file}, nil
}

// remove ends the use of the file.
func (f *usageFile) remove() {
	if f != nil {
		f.private.Remove()
	}
}

// environment is the one of the loop: with the file and the path of spl, which an adapter needs to read what
// its agent prints. Without a file nobody reports, also not to a file of somebody else.
func (f *usageFile) environment(spl string) []string {
	variables := agents.WithoutUsage(os.Environ())
	if f == nil {
		return variables
	}
	return append(variables, agents.FileVariable+"="+f.path, agents.ReaderVariable+"="+spl)
}

// mostUsage is much more than the lines of a run take. A file with more is not from the adapter alone.
const mostUsage = 4 << 20

// fill adds what the file says about an attempt. Everything else stays unknown, also if two lines are about it:
// nobody can tell which one is right.
func (f *usageFile) fill(attempt *store.Attempt) {
	if f == nil {
		return
	}
	usage, ok := f.find(textOf(attempt.Task), attempt.Stage)
	if !ok {
		return
	}
	attempt.ReportedTool, attempt.ReportedModel = unlessNothing(usage.Tool), unlessNothing(usage.Model)
	attempt.TokensIn, attempt.TokensOut = tokens(usage.TokensIn), tokens(usage.TokensOut)
	cost, ok := usage.Cost()
	if !ok || usage.CostSource == nil {
		return
	}
	if source := store.CostSource(*usage.CostSource); source == store.Reported || source == store.Estimated {
		attempt.CostNanoUSD, attempt.CostSource = &cost, &source
	}
}

// textOf is empty for a value that is not there. A stage outside the loop has no task.
func textOf(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

func unlessNothing(text *string) *string {
	if text == nil {
		return nil
	}
	return unlessEmpty(*text)
}

func tokens(count *int64) *int64 {
	if count == nil || *count < 0 {
		return nil
	}
	return count
}

// find is the line about a session, if there is exactly one.
func (f *usageFile) find(task, stage string) (found agents.Usage, ok bool) {
	file, err := os.Open(f.path)
	if err != nil {
		return found, false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || info.Size() > mostUsage {
		return found, false
	}
	lines := bufio.NewReader(io.LimitReader(file, mostUsage))
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return found, ok // a line without an end is not complete
		}
		usage, err := agents.ReadUsage(line)
		if err != nil || textOf(usage.Task) != task || textOf(usage.Stage) != stage {
			continue
		}
		if ok {
			return found, false
		}
		found, ok = usage, true
	}
}
