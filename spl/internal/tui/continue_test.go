package tui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

const (
	canStart  = "y start it"
	continues = "enter goes on with it"
	afterEnd  = "What to do now"
	firstTask = "T01 2-test"

	nextAction     = "Next action"
	canApprove     = "a approve"
	canCancel      = "x cancel"
	nothingStarted = "Nothing was started"

	stage4      = "4-review"
	reviewRuns  = stage4 + " is running"
	cancelledIt = "CANCELLED " + stage4

	agentVariable = "PRODUCTION_LINE_AGENT"
)

// proceeds is a feature whose plan is approved, with an agent that plays these steps and a person at a terminal. The loop
// gets the adapter of the environment, because a rule for its stages needs a program that does what spl does.
func proceeds(t *testing.T, rules string, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	project = ready(t)
	agent = framework(t, testagent.Script{Fixture: "go", Steps: steps})
	t.Setenv(agentVariable, "first")
	atTerminal(t)
	write(t, project, runFile, "# Run\n\n## Routing\n\n"+rules)
	commit(t, project, "docs: routes")
	return project, agent
}

// reviews is the same with all tasks done, so a stage without the loop is next.
func reviews(t *testing.T, steps ...testagent.Step) (project string, agent testagent.Agent) {
	t.Helper()
	project, agent = proceeds(t, "- Stage 4-review: second, small, low; first, large, high\n", steps...)
	tasks, _, _ := strings.Cut(text(t, project, tasksFile), "\n## Review fixes")
	write(t, project, tasksFile, strings.Replace(tasks, "- [ ] T01", "- [x] T01", 1))
	git(t, project, "rm", "-q", reviewFile)
	commit(t, project, "docs: T01 is done")
	return project, agent
}

// opens uses the app as a program does, while its sessions go on.
func opens(t *testing.T, app tea.Model, size size) *watcher {
	t.Helper()
	w := &watcher{&person{t, app, size}, make(chan tea.Msg, 100)}
	w.goOn(w.app.Init())
	w.send(tea.WindowSizeMsg{Width: size.width, Height: size.height})
	return w
}

// starts goes on with the next action, which has to be this one, and says yes to it.
func (w *watcher) starts(name string) {
	w.Helper()
	w.until(continues)
	w.send(enter)
	w.until(canStart)
	contains(w.T, w.row(0), "Next: "+name)
	w.send(letter('y'))
}

// holds holds a key down until this text is there, and then for two seconds more. A slow machine takes its time to read.
func (w *watcher) holds(key tea.KeyPressMsg, text string) {
	w.Helper()
	until := time.Now().Add(patience)
	for there := false; time.Now().Before(until); {
		w.send(key)
		w.goesOnFor(30 * time.Millisecond)
		if !there && strings.Contains(w.screen(), text) {
			there, until = true, time.Now().Add(2*time.Second)
		}
	}
}

// finishes waits for the end of the session, and goes back to the home screen.
func (w *watcher) finishes(outcome string) {
	w.Helper()
	w.until(afterEnd)
	contains(w.T, w.screen(), outcome)
	w.send(escape)
	w.until(nextAction)
}

// approves opens the decision that is next, and approves it.
func (w *watcher) approves(what string) {
	w.Helper()
	w.send(enter)
	w.until(canApprove)
	contains(w.T, w.screen(), what)
	w.send(letter('a'))
}

// AC-03, AC-04 and AC-06: only Continue, messages and decisions, from the request to the last learning.
func TestContinueUntilNothingIsLeft(t *testing.T) {
	for stack, feature := range map[string]string{"go": tips, "python": "docs/unique-slugs", "typescript": ".production-line/features/format-duration"} {
		t.Run(stack, func(t *testing.T) {
			project, agent := plannedFor(t, feature, toTheAgent+"- Stage 4-review: second, small, low\n- Stage 7-verification: second, -, -\n", testagent.Script{Fixture: stack})
			t.Setenv(agentVariable, "first")
			w := opens(t, tui.New(project), sizes[1])

			w.until(toTalk)
			w.send(enter)
			w.until("What should be built?")
			for _, char := range wish {
				w.send(letter(char))
			}
			w.send(ctrlS)
			w.until("REQUIREMENTS.md is there")
			w.approves("the requirements of ")
			w.until("PLAN.md is there")
			w.approves("the plan of ")

			w.starts(firstTask)
			w.finishes("DONE")
			w.starts(stage4)
			w.finishes("DONE: 4-review")
			w.approves("R-001")
			w.starts("5-fix-planning")
			w.finishes("DONE: 5-fix-planning")
			w.approves("FIX-001")
			w.starts("FIX-001 6-fix-execution")
			w.finishes("DONE")
			w.starts("7-verification")
			w.finishes("DONE: 7-verification")
			w.starts("8-learn")
			w.finishes("DONE: 8-learn")
			w.approves("L-001")
			w.starts("9-apply-learnings")
			w.finishes("DONE: 9-apply-learnings")
			w.until(nothingLeft)
			w.send(enter)
			contains(t, w.screen(), nothingLeft)

			var had []string
			for _, turn := range turns(t, agent) {
				had = append(had, strings.TrimSpace(turn.Stage[:1]+" "+turn.Task)+" "+turn.Tool)
			}
			if got, want := strings.Join(had, ", "), "0 first, 1 first, 2 T01 first, 3 T01 first, 4 second, 5 first, 6 FIX-001 first, 7 second, 8 first, 9 first"; got != want {
				t.Errorf("the sessions are %s, want %s", got, want)
			}
			if got := outcomes(t, project); strings.Contains(got, "FAILED") || strings.Contains(got, "running") {
				t.Errorf("the record is %s", got)
			}
		})
	}
}

func TestContinueViews(t *testing.T) {
	for name, test := range map[string]struct {
		change func(t *testing.T, project string)
		keys   []tea.KeyPressMsg
	}{
		"loop": {nil, nil},
		"help": {nil, []tea.KeyPressMsg{help}},
		"blocked": {func(t *testing.T, project string) {
			write(t, project, "bill.go", "package bill\n")
		}, nil},
		"stage": {func(t *testing.T, project string) {
			replace(t, project, tasksFile, "- [ ] T01", "- [x] T01")
			replace(t, project, tasksFile, "- [ ] FIX-001", "- [x] FIX-001")
			commit(t, project, "docs: done")
			write(t, project, tips+"/VERIFICATION.md", "# Verification\n")
			git(t, project, "rm", "-q", reviewFile)
			git(t, project, "commit", "-qm", "docs: another review")
		}, nil},
		"error": {func(t *testing.T, project string) {
			replace(t, project, runFile, "second, small, low;", "second, small;")
			commit(t, project, "docs: a mistake")
		}, nil},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				project, _ := proceeds(t, "- Stage 4-review: second, small, low; first, large, high\n")
				if test.change != nil {
					test.change(t, project)
				}
				p := use(t, project, size)
				p.press(enter)
				p.press(test.keys...)
				golden.RequireEqual(t, withoutSHAs(p.screen()))
			})
		}
	}
}

// Only y starts a session, and only once the person can see what it would start.
func TestOnlyOneKeyStartsASession(t *testing.T) {
	project, agent := proceeds(t, "")
	p := use(t, project, sizes[1])
	answer := p.start(enter)
	contains(t, p.screen(), "Reading the project")
	p.press(letter('y'), enter, letter('y')) // typed too early
	p.run(answer)
	contains(t, p.screen(), "Next: "+firstTask, "T01 3-build", canStart, "first (")
	for _, key := range []tea.KeyPressMsg{enter, enter, letter(' '), letter('a'), letter('c'), letter('d'), letter('r'), letter('Y'), tab, down, end} {
		p.press(key)
		contains(t, p.screen(), canStart)
	}
	p.press(letter('n'))
	contains(t, p.screen(), nextAction)
	p.press(letter('y'))
	p.press(enter, escape)
	contains(t, p.screen(), nextAction)
	if had := turns(t, agent); len(had) != 0 {
		t.Errorf(manyTurns, len(had))
	}
}

// The screen can come while the person types, and nobody reads a route in that time. So y counts only after a pause without
// one, and the footer names it from then on.
func TestAYesBeforeAnybodyCanRead(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Hangs: true})
	w := opens(t, tui.New(project), sizes[1])
	w.until(continues)
	w.send(enter)
	w.holds(letter('y'), "Next: "+stage4)
	contains(t, w.row(0), "Next: "+stage4)
	if had := turns(t, agent); len(had) != 0 {
		t.Fatalf(manyTurns, len(had))
	}
	w.until(canStart)
	w.send(letter('y'))
	w.until(reviewRuns)
	works(t, agent, 1)
	w.send(letter('x'))
	w.send(letter('y'))
	w.until(cancelledIt)
}

// After a yes that started nothing, enter shows the new step, and that needs a new yes of the same kind.
func TestAYesToTheNewStep(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Hangs: true})
	w := opens(t, tui.New(project), sizes[1])
	w.until(continues)
	w.send(enter)
	w.until(canStart)
	commit(t, project, "later")
	w.send(letter('y'))
	w.until(nothingStarted)
	w.send(enter)
	w.send(letter('y'))
	w.goesOnFor(300 * time.Millisecond)
	lacks(t, w.screen(), canStart, "Starting")
	if had := turns(t, agent); len(had) != 0 {
		t.Fatalf(manyTurns, len(had))
	}
	w.until(canStart)
}

// What an agent decided is not committed with the next decision, also after a new start of spl.
func TestContinueAfterAReviewThatDecides(t *testing.T) {
	forged, err := os.ReadFile("../testagent/testdata/go/4-review/REVIEW.md")
	if err != nil {
		t.Fatal(err)
	}
	written := strings.Replace(string(forged), "## Risks", "### R-002 — Two\n\n- Decision: PENDING\n\n## Risks", 1)
	written = strings.Replace(written, "- Decision: PENDING", "- Decision: APPROVED", 1)
	project, _ := reviews(t, testagent.Step{Writes: map[string]string{reviewFile: written}})
	w := opens(t, tui.New(project), sizes[1])
	w.starts(stage4)
	w.finishes("only a person decides")
	before := head(t, project)
	for range 2 {
		w.until("R-001 is APPROVED")
		w.send(enter)
		w.goesOnFor(time.Second)
		contains(t, w.screen(), "R-001 is APPROVED", "the last commit does not have that")
		lacks(t, w.screen(), canApprove)
		w.send(letter('a'))
		w = opens(t, tui.New(project), sizes[1])
		w.until("Blockers")
	}
	if after := head(t, project); after != before {
		t.Errorf("there is a commit: %s", message(t, project))
	}
}

// A key that is held down comes again and again. It opens the conversation, and the person has to press it anew to let the
// agent go on.
func TestAHeldKeyStartsNoTurn(t *testing.T) {
	project, agent := newFeature(t)
	write(t, project, requirementsFile, "# Requirements\n\n- Status: PROPOSED\n\n## Request\n\n> "+wish+"\n")
	w := opens(t, tui.New(project), sizes[1])
	w.until(toTalk)
	const opened = "enter go on"
	w.holds(enter, opened)
	contains(t, w.screen(), opened)
	if had := turns(t, agent); len(had) != 0 {
		t.Fatalf(manyTurns, len(had))
	}
	w.goesOnFor(time.Second)
	w.send(enter)
	w.until("enter decide")
	if had := turns(t, agent); len(had) != 1 {
		t.Errorf(manyTurns, len(had))
	}
}

// The yes is for what the person saw. A key that is held down must not say it to the next version.
func TestAStepThatChangesOnTheScreen(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Hangs: true})
	p := use(t, project, sizes[1])
	p.press(enter)
	contains(t, p.screen(), "second (stage 4-review), small (stage 4-review)")
	replace(t, project, runFile, "second, small", "second, huge-1")
	commit(t, project, "docs: another model")
	p.press(letter('y'), letter('y'), letter('y'))
	contains(t, p.screen(), nothingStarted, "huge-1 (stage 4-review)", "enter go on with this one")
	lacks(t, p.screen(), canStart)
	if had := turns(t, agent); len(had) != 0 {
		t.Fatalf(manyTurns, len(had))
	}
	p.press(enter)
	contains(t, p.screen(), canStart)
	lacks(t, p.screen(), nothingStarted)
	answer := p.start(letter('y'))
	started := answer()
	works(t, agent, 1)
	if had := turns(t, agent); had[0].Model != "huge-1" {
		t.Errorf("the session is %+v", had[0])
	}
	p.app, answer = p.app.Update(started)
	p.press(letter('x'), letter('y'))
	p.run(answer)
	contains(t, p.screen(), cancelledIt)
}

// If somebody else did the next action in the meantime, Continue does the one after it.
func TestTheHomeScreenWasOld(t *testing.T) {
	project, _ := reviews(t)
	p := use(t, project, sizes[1])
	contains(t, p.screen(), stage4)
	decide(t, project, "PENDING")
	p.press(enter)
	contains(t, p.screen(), canApprove, "R-001")
	p.press(escape)
	decide(t, project, "REJECTED")
	p.press(enter)
	p.press(escape)
	contains(t, p.screen(), nothingLeft)
}

// While spl gets a session ready, it can take seconds. Nothing starts after a cancel, and nothing ends spl without a question.
func TestCancelWhileASessionStarts(t *testing.T) {
	for name, key := range map[string]tea.KeyPressMsg{"x": letter('x'), "q": letter('q'), "Ctrl+C": ctrlC} {
		t.Run(name, func(t *testing.T) {
			project, agent := reviews(t)
			p := use(t, project, sizes[0])
			p.press(enter)
			starts := p.start(letter('y'))
			contains(t, p.screen(), "Starting 4-review…")
			p.press(escape, enter, letter('y'), letter('n'))
			contains(t, p.screen(), "Starting 4-review…")

			for _, answer := range []rune{'n', 'y'} {
				if name == "x" {
					p.press(key)
				} else if p.quits(key) {
					t.Fatal("the app ends without a question")
				}
				contains(t, p.screen(), "Cancel 4-review? "+asks)
				p.press(letter(answer))
				lacks(t, p.screen(), asks)
			}
			contains(t, p.screen(), "Cancelling")
			p.run(starts)
			contains(t, p.screen(), nothingStarted, "cancelled before it started")
			if had := turns(t, agent); len(had) != 0 {
				t.Errorf(manyTurns, len(had))
			}
			expectFree(t, project)
			if !p.quits(letter('q')) {
				t.Errorf("q does not end the app:\n%s", p.screen())
			}
		})
	}
}

// The question can be on the screen when the session starts, and then it is about that.
func TestTheQuestionStaysWhenTheSessionStarts(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Hangs: true})
	w := opens(t, tui.New(project), sizes[0])
	w.until(continues)
	w.send(enter)
	w.until(canStart)
	w.send(letter('y'))
	w.send(letter('q'))
	w.until("● 4-review")
	contains(t, w.screen(), "Cancel 4-review? "+asks)
	works(t, agent, 1)
	w.send(letter('y'))
	w.until(cancelledIt)
	w.until(afterEnd)
	expectFree(t, project)
	if got := outcomes(t, project); got != "CANCELLED cancelled" {
		t.Errorf("the record is %s", got)
	}
}

// Enter shows a session that runs, and starts no second one.
func TestContinueWhileASessionRuns(t *testing.T) {
	project, agent := proceeds(t, "", testagent.Step{Hangs: true})
	w := opens(t, tui.New(project), sizes[0])
	w.starts(firstTask)
	w.until(firstTask + " is running")
	works(t, agent, 1)
	w.send(escape)
	w.until("a loop is running")
	lacks(t, w.screen(), continues)
	w.send(enter)
	contains(t, w.screen(), canCancel)
	w.goesOnFor(500 * time.Millisecond)
	contains(t, w.screen(), canCancel)
	w.send(letter('x'))
	w.send(letter('y'))
	w.until("CANCELLED T01 2-test")
	if had := turns(t, agent); len(had) != 1 {
		t.Errorf(manyTurns, len(had))
	}
}

// What comes late from a session that is over does not get into the log of the next one, and does not end it.
func TestMessagesOfAnEarlierSession(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Cause: "quota"}, testagent.Step{Hangs: true})
	w := opens(t, tui.New(project), sizes[1])
	var old []tea.Msg
	w.starts(stage4)
	for late := time.After(patience); !strings.Contains(w.screen(), afterEnd); {
		select {
		case msg := <-w.answers:
			if strings.HasSuffix(fmt.Sprintf("%T", msg), ".newsMsg") {
				old = append(old, msg)
			}
			w.send(msg)
		case <-late:
			t.Fatalf("the session does not end:\n%s", w.screen())
		}
	}
	contains(t, w.screen(), "FAILED 4-review", "The quota is used up")
	w.send(escape)
	w.starts(stage4)
	w.until(reviewRuns)
	works(t, agent, 2)
	w.goesOnFor(500 * time.Millisecond)
	before := w.screen()
	if len(old) == 0 {
		t.Fatal("there are no old messages")
	}
	for _, msg := range old {
		w.send(msg)
	}
	if after := w.screen(); after != before {
		t.Errorf("the screen is\n%s\nand was\n%s", after, before)
	}
	lacks(t, before, "The quota is used up")
	w.send(letter('x'))
	w.send(letter('y'))
	w.until(cancelledIt)
}

// The answer to a cancel can come after the end of that session, and then another one can run already.
func TestALateAnswerToACancel(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Hangs: true}, testagent.Step{Hangs: true})
	w := opens(t, tui.New(project), sizes[1])
	w.starts(stage4)
	w.until(reviewRuns)
	works(t, agent, 1)
	w.send(letter('x'))
	w.send(letter('y'))
	var late tea.Msg
	for late == nil || !strings.Contains(w.screen(), afterEnd) {
		msg := <-w.answers
		if strings.HasSuffix(fmt.Sprintf("%T", msg), ".stoppedMsg") {
			late = msg
			continue
		}
		w.send(msg)
	}
	w.send(escape)
	w.starts(stage4)
	w.until(reviewRuns)
	works(t, agent, 2)
	w.send(late)
	contains(t, w.screen(), canCancel, reviewRuns)
	w.send(letter('x'))
	w.send(letter('y'))
	w.until(cancelledIt)
}

// After a stage that committed, Continue starts nothing and opens no decision until the person has looked, also after a new
// start of spl.
func TestContinueStopsAfterACommitOfTheAgent(t *testing.T) {
	project, agent := reviews(t, testagent.Step{Commits: true})
	w := opens(t, tui.New(project), sizes[1])
	w.starts(stage4)
	w.finishes("may not commit")
	for range 2 {
		w.until("unseen: the last commit")
		w.send(enter)
		w.goesOnFor(time.Second)
		contains(t, w.screen(), "git commit --allow-empty")
		lacks(t, w.screen(), canApprove, canStart)
		w.send(letter('a'))
		w.send(letter('y'))
		w = opens(t, tui.New(project), sizes[1])
		w.until("Blockers")
	}
	if had := turns(t, agent); len(had) != 1 || message(t, project) != "a commit of the agent" {
		t.Errorf("there are %d turns, and the last commit is %q", len(had), message(t, project))
	}
	commit(t, project, "seen")
	w.send(letter('r'))
	w.until("│ none")
	w.approves("R-001")
	w.until("5-fix-planning")
}

// spl continue goes to the next action at once, whatever that is.
func TestTheAppThatContinues(t *testing.T) {
	t.Run("a session", func(t *testing.T) {
		project, agent := reviews(t)
		w := opens(t, tui.Continue(project, tips), sizes[0])
		w.until(canStart)
		contains(t, w.row(0), "Next: 4-review")
		w.send(escape)
		w.until(continues)
		w.goesOnFor(300 * time.Millisecond)
		contains(t, w.screen(), nextAction)
		if had := turns(t, agent); len(had) != 0 {
			t.Errorf(manyTurns, len(had))
		}
	})
	t.Run("a decision", func(t *testing.T) {
		opens(t, tui.Continue(proposed(t), ""), sizes[0]).until(canApprove)
	})
	t.Run("a conversation", func(t *testing.T) {
		project, _ := newFeature(t)
		opens(t, tui.Continue(project, ""), sizes[0]).until("What should be built?")
	})
	t.Run("nothing", func(t *testing.T) {
		w := opens(t, tui.Continue(settled(t), ""), sizes[0])
		w.until(nothingLeft)
	})
	t.Run("a choice", func(t *testing.T) {
		project := several("archive")(t)
		w := opens(t, tui.Continue(project, ""), sizes[0])
		w.until("Choose one")
		w.send(enter) // the first one is archive, which has only a plan
		w.until("archive · 1-plan")
	})
}

// A project without a PROJECT.md gets it from a session, and then the person approves it.
func TestContinueInANewProject(t *testing.T) {
	project := testrepo.New(t, "go")
	agent := framework(t, testagent.Script{Fixture: "go"})
	t.Setenv(agentVariable, "first")
	atTerminal(t)
	git(t, project, "rm", "-q", filepath.Join(".production-line", "PROJECT.md"))
	commit(t, project, "a new project")
	w := opens(t, tui.New(project), sizes[1])
	w.starts("project-discovery")
	w.finishes("DONE: project-discovery")
	w.approves("PROJECT.md")
	w.until("docs: approve PROJECT.md")
	if had := turns(t, agent); len(had) != 1 || had[0].Tool != "first" {
		t.Errorf("the turns are %+v", had)
	}
}

// A session can also write the scripts of the checks. The person commits them after the approval, and Continue says so and
// goes on then. As the skill says, a new script is no source of the PROJECT.md.
func TestContinueAfterTheScriptsOfANewProject(t *testing.T) {
	const script = ".production-line/check.sh"
	project := ready(t)
	checks := text(t, project, script)
	git(t, project, "rm", "-q", projectFile, script)
	commit(t, project, "a new project")
	settings, err := os.ReadFile("../testagent/testdata/go/project-discovery/PROJECT.md")
	if err != nil {
		t.Fatal(err)
	}
	written := strings.NewReplacer("README.md, "+script, "README.md", "@HEAD@", head(t, project)).Replace(string(settings))
	framework(t, testagent.Script{Fixture: "go", Steps: []testagent.Step{{Writes: map[string]string{projectFile: written, script: checks}}}})
	t.Setenv(agentVariable, "first")
	atTerminal(t)
	w := opens(t, tui.New(project), sizes[1])
	w.starts("project-discovery")
	w.finishes("DONE: project-discovery")
	w.approves("PROJECT.md")
	w.until(script + ": not committed. The loop runs it, so read it and commit it yourself")
	w.send(enter)
	w.until("r refresh")
	contains(t, w.row(0), "Next: "+firstTask)
	contains(t, w.screen(), script+": not committed. The loop runs it, so read it and commit it yourself")
	if err := os.Chmod(filepath.Join(project, script), 0o755); err != nil { // the simulated agent writes only texts
		t.Fatal(err)
	}
	git(t, project, "add", script)
	commit(t, project, "chore: the checks")
	w.send(letter('r'))
	w.until(canStart)
	w.send(letter('y'))
	w.until(firstTask + " is running")
	w.send(letter('x'))
	w.send(letter('y'))
	w.until("CANCELLED")
}

func TestContinueInATinyTerminal(t *testing.T) {
	project, _ := proceeds(t, "")
	for _, size := range []size{{20, 6}, {7, 3}, {1, 1}} {
		p := use(t, project, size)
		p.press(enter, end, start, tab, down)
		p.app.View()
	}
}

// Who goes back before the answer is there stays on the home screen, and sees what is next then the time after.
func TestAnAnswerAboutAnEarlierStep(t *testing.T) {
	project, _ := reviews(t)
	p := use(t, project, sizes[1])
	late := p.start(enter)
	p.press(escape)
	p.run(late)
	contains(t, p.screen(), nextAction, continues)
	late = p.start(enter)
	old := late()
	p.press(escape)
	replace(t, project, runFile, "second, small", "second, huge-1")
	commit(t, project, "docs: another model")
	now := p.start(enter)
	p.send(old)
	lacks(t, p.screen(), canStart)
	p.run(now)
	contains(t, p.screen(), canStart, "huge-1 (stage 4-review)")
}

// The answer can come while the help is open, and what is next then waits below it.
func TestTheNextStepBelowTheHelp(t *testing.T) {
	project, _ := reviews(t)
	p := use(t, project, sizes[1])
	decide(t, project, "PENDING")
	answer := p.start(enter)
	p.press(help)
	p.run(answer)
	contains(t, p.screen(), "Keys")
	p.press(help)
	contains(t, p.screen(), "Next: decide", "enter go on with this one")
	p.press(enter)
	contains(t, p.screen(), canApprove, "R-001")
}
