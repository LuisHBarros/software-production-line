package loop

import (
	"bufio"
	"io"
	"os"
	"path/filepath"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// usageFile gets a line from the adapter for each session of one run. The loop starts a stage of a task at
// most once in a run, so the task and the stage say which attempt a line is about. Another run has another file.
// Beside it is the file for the routes, see routes.go.
type usageFile struct{ path string }

func newUsageFile(directory string) (*usageFile, error) {
	path, err := privateFile(directory, "usage")
	if err != nil {
		return nil, err
	}
	return &usageFile{path: path}, nil
}

// privateFile makes an empty file in a directory of its own, and only its owner can open them. Once that directory
// is gone, a session that outlives its loop cannot make the file again.
func privateFile(directory, name string) (string, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	private, err := os.MkdirTemp(directory, name+"-*")
	if err != nil {
		return "", err
	}
	path := filepath.Join(private, name+".jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		os.RemoveAll(private)
		return "", err
	}
	return path, nil
}

// remove ends the use of the file. What is left after an error is in the directory of the database.
func (f *usageFile) remove() {
	if f != nil {
		os.RemoveAll(filepath.Dir(f.path))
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
	if f == nil || attempt.Task == nil {
		return
	}
	usage, ok := f.find(*attempt.Task, attempt.Stage)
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
		if err != nil || usage.Task == nil || *usage.Task != task || usage.Stage == nil || *usage.Stage != stage {
			continue
		}
		if ok {
			return found, false
		}
		found, ok = usage, true
	}
}
