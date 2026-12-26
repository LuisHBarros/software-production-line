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
type usageFile struct{ path string }

// newUsageFile makes the file in a directory of its own. Once that is gone, a session that outlives its loop
// cannot make the file again.
func newUsageFile(directory string) (*usageFile, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	private, err := os.MkdirTemp(directory, "usage-*") // only the owner can open it
	if err != nil {
		return nil, err
	}
	f := &usageFile{path: filepath.Join(private, "usage.jsonl")}
	if err := os.WriteFile(f.path, nil, 0o600); err != nil {
		f.remove()
		return nil, err
	}
	return f, nil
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
	// The name that the arguments ask for stays, so that a session that crashed has the same.
	if attempt.Model == nil && usage.Model != nil && *usage.Model != "" {
		attempt.Model = usage.Model
	}
	attempt.TokensIn, attempt.TokensOut = tokens(usage.TokensIn), tokens(usage.TokensOut)
	cost, ok := usage.Cost()
	if !ok || usage.CostSource == nil {
		return
	}
	if source := store.CostSource(*usage.CostSource); source == store.Reported || source == store.Estimated {
		attempt.CostNanoUSD, attempt.CostSource = &cost, &source
	}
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
