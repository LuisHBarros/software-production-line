package main_test

import (
	"os"
	"testing"
)

func TestLoopSaysIfSplRanInATerminal(t *testing.T) {
	program := build(t)
	project := quick(t)
	starts(t, project, program, "loop", "--agent", player(t, "exit 3"), tips)

	inTerminal(t, project, program, "ready", func(person *os.File, _ *os.Process) { person.WriteString("\x03") },
		"loop", "--agent", player(t, hangs), tips)
	starts(t, project, program, "loop", "--agent", player(t, "work"), tips)

	expect(t, "the interventions", interventions(t, project), []string{
		"restart inferred: run 2 started after run 1 had FAILED, and spl ran in a terminal",
		"cancel inferred: run 2 was interrupted, and spl ran in a terminal"})
}

func TestLoopSaysIfAProgramInterruptedIt(t *testing.T) {
	program := build(t)
	project := quick(t)
	agent := player(t, `kill -TERM "$(ps -o ppid= -p $PPID | tr -d ' ')"; sleep 30 & wait`)

	starts(t, project, program, "loop", "--agent", agent, tips)

	expect(t, "the end", onlyRecord(t, project).ending(), cancelled)
	expect(t, "the interventions", interventions(t, project), []string{"cancel inferred: run 1 was interrupted, and " + noTerminal})
}
