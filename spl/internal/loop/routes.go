package loop

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// How the recorder learns which route a session got. The adapter that asks spl for it starts another program, which
// writes it to a file before the agent starts.

const (
	// RouteVariable is the file that gets a line for the route of each session. Without it nobody asks.
	RouteVariable = "PL_ROUTE_FILE"
	// SplVariable is the path of spl for the adapter that asks for the route.
	SplVariable = "PL_SPL"
	// FeatureVariable is the directory of the feature for that adapter. The loop does not tell it.
	FeatureVariable = "PL_ROUTE_FEATURE"
)

// SessionRoute is the line about a session: what it is asked for. The model and the effort are empty if the tool itself
// decides.
type SessionRoute struct {
	Task   string `json:"task"`
	Stage  string `json:"stage"`
	Tool   string `json:"tool"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
	Rule   string `json:"rule"` // that chose the tool
}

// AppendTo adds the line to a file in one step. It does not make the file: without one nobody wants the line any more.
func (s SessionRoute) AppendTo(path string) error {
	line, err := json.Marshal(s)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.Write(append(line, '\n'))
	return errors.Join(err, file.Close())
}

// routes is the path of the file for the routes.
func (f *usageFile) routes() string { return filepath.Join(filepath.Dir(f.path), "routes.jsonl") }

// routing adds to an environment what the adapter needs to ask for a route, if the loop has routes. Nothing in it is
// from somebody else.
func (f *usageFile) routing(variables []string, l Loop) []string {
	variables = slices.DeleteFunc(variables, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return name == RouteVariable || name == SplVariable || name == FeatureVariable
	})
	if !l.Routed {
		return variables
	}
	if l.Spl != "" {
		variables = append(variables, SplVariable+"="+l.Spl)
	}
	if l.Feature != "" {
		variables = append(variables, FeatureVariable+"="+l.Feature)
	}
	if f == nil || os.WriteFile(f.routes(), nil, 0o600) != nil {
		return variables // then the routes of the attempts are unknown
	}
	return append(variables, RouteVariable+"="+f.routes())
}

// route is the first line about a session. The one of the adapter is there before anything of the session runs.
func (f *usageFile) route(task, stage string) (SessionRoute, bool) {
	if f == nil {
		return SessionRoute{}, false
	}
	file, err := os.Open(f.routes())
	if err != nil {
		return SessionRoute{}, false
	}
	defer file.Close()
	for lines := bufio.NewReader(file); ; {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return SessionRoute{}, false // a line without an end is not complete
		}
		var found SessionRoute
		if json.Unmarshal(line, &found) == nil && found.Task == task && found.Stage == stage && found.Tool != "" {
			return found, true
		}
	}
}

// findsRoute gives the last session its route, once the adapter has written it down. It is false if there is nothing
// new.
func (r *Recorder) findsRoute() bool {
	if !r.about.Routed || r.current == nil || r.current.routed {
		return false
	}
	route, ok := r.reports.route(r.current.task, r.current.attempt.Stage)
	if !ok {
		return false
	}
	r.current.routed = true
	attempt := &r.current.attempt
	attempt.Tool, attempt.RouteRule = &route.Tool, unlessEmpty(route.Rule)
	attempt.Model, attempt.Effort = unlessEmpty(route.Model), unlessEmpty(route.Effort)
	return true
}
