package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// Follow is the app with the log of a session on the screen. The feature is its directory from the root of the project,
// or empty if it is about none.
func Follow(directory, feature string, one *app.Session) tea.Model { return New(directory) }
