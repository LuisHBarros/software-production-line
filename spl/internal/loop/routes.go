package loop

import "path/filepath"

// SessionRoute is the line about a session: what it is asked for.
type SessionRoute struct{ Task, Stage, Tool, Model, Effort, Rule string }

// routes is the path of the file for the routes.
func (f *usageFile) routes() string { return filepath.Join(filepath.Dir(f.path), "usage.jsonl") }

// routing adds to an environment what the adapter needs to ask for a route.
func (f *usageFile) routing([]string, Loop) []string { return nil }

// route is the first line about a session.
func (f *usageFile) route(string, string) (SessionRoute, bool) { return SessionRoute{}, false }
