package tui

import tea "charm.land/bubbletea/v2"

// NewIn is the app with the conversation about a feature that has only its directory yet.
func NewIn(directory, feature string) tea.Model { return New(directory) }
