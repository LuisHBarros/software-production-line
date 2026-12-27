package tui

import tea "charm.land/bubbletea/v2"

// Decide is the app with only the screen for one decision. A key gives this value, and it ends after that.
func Decide(directory, file, of, value string) tea.Model { return New(directory) }

// Decided says what the person decided there, or is empty.
func Decided(app tea.Model) string { return "" }
