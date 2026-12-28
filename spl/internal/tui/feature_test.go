package tui_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

const (
	projectFile = ".production-line/PROJECT.md"
	checkFile   = ".production-line/check.sh"
	billsPlace  = ".production-line/features/split-a-bill"

	forTheRequest = "What should be built?"
)

// names opens the screen that asks for the name of a new feature.
func names(t *testing.T, project string, size size) *person {
	t.Helper()
	p := use(t, project, size)
	p.press(letter('n'))
	contains(t, p.screen(), "New feature")
	return p
}

func onMain(t *testing.T) string {
	t.Helper()
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "main")
	return project
}

func TestNewFeatureViews(t *testing.T) {
	for name, test := range map[string]struct {
		project func(t *testing.T) string
		keys    []tea.KeyPressMsg
	}{
		"empty":   {onMain, nil},
		"typed":   {ready, typed("split-a-bill")},
		"refused": {onMain, append(typed("tips"), enter)},
		"error": {func(t *testing.T) string {
			project := onMain(t)
			write(t, project, "bill.go", "package bill\n")
			return project
		}, nil},
		"help": {func(t *testing.T) string {
			project := onMain(t)
			write(t, project, "bill.go", "package bill\n")
			return project
		}, []tea.KeyPressMsg{help}},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				p := use(t, test.project(t), size)
				p.press(letter('n'))
				p.press(test.keys...)
				golden.RequireEqual(t, p.screen()+"\n")
			})
		}
	}
}

// AC-02, and the request with which the conversation starts.
func TestANewFeatureGoesOnWithItsRequest(t *testing.T) {
	project, agent := newFeature(t, testagent.Step{Asks: whole})
	p := use(t, project, sizes[0])
	contains(t, p.screen(), toTalk)
	p.press(letter('n'))
	p.write("split-a-bilq")
	p.press(tea.KeyPressMsg{Code: tea.KeyBackspace}, letter('l'), enter)
	contains(t, p.screen(), "split-a-bill · 0-requirements · first", forTheRequest)
	p.says("Split a bill.")
	contains(t, p.screen(), whole)
	contains(t, text(t, project, billsPlace+"/REQUIREMENTS.md"), "> Split a bill.\n")
	if had := turns(t, agent); len(had) != 1 || had[0].Feature != billsPlace {
		t.Errorf("the turns are %+v", had)
	}
	p.press(escape)
	contains(t, p.screen(), "Branch  feature/split-a-bill", "Feature "+billsPlace, stillOpen)
}

// The new branch names the feature, whichever one the person has chosen before.
func TestANewFeatureAfterAnother(t *testing.T) {
	p := use(t, onMain(t), sizes[0])
	p.press(enter)
	contains(t, p.screen(), "Feature "+tips)
	p.press(letter('n'))
	p.write("split-a-bill")
	p.press(enter, escape, escape)
	contains(t, p.screen(), "Branch  feature/split-a-bill", "Feature "+billsPlace)
}

// spl feature new opens the app like this.
func TestTheAppOpensInANewFeature(t *testing.T) {
	project, _ := newFeature(t)
	p := &person{t, tui.NewIn(project, tips), sizes[0]}
	p.send(tea.WindowSizeMsg{Width: p.size.width, Height: p.size.height})
	p.run(p.app.Init())
	contains(t, p.screen(), "tips · 0-requirements · first", forTheRequest)
	p.press(escape, escape) // it leaves the text first
	contains(t, p.screen(), "Next action", stillOpen)
}

func TestLeavingTheNameOfAFeature(t *testing.T) {
	project := onMain(t)
	p := names(t, project, sizes[0])
	p.write("quit?")
	contains(t, p.screen(), "Name: quit?")
	p.press(escape)
	contains(t, p.screen(), "Features", "press n")
	p.press(letter('n'))
	lacks(t, p.screen(), "quit?")
	if _, err := os.Stat(filepath.Join(project, billsPlace)); err == nil {
		t.Error("there is a directory")
	}
}

// The answer of an earlier screen can come late.
func TestALateAnswerAboutANewFeature(t *testing.T) {
	project := onMain(t)
	write(t, project, "bill.go", "package bill\n")
	p := use(t, project, sizes[0])
	late := p.start(letter('n'))()
	p.press(escape)
	git(t, project, "checkout", "--", "bill.go")
	p.press(letter('n'))
	p.send(late)
	contains(t, p.screen(), "Name: ")
	lacks(t, p.screen(), "uncommitted changes")
}

// Only one agent can work, and it goes by the branch of its feature.
func TestNoNewFeatureWhileAnAgentWorks(t *testing.T) {
	project, _ := newFeature(t, testagent.Step{Asks: whole})
	p := talks(t, project, sizes[0])
	p.write(wish)
	answer := p.begins(ctrlS)
	p.press(escape, letter('n'))
	contains(t, p.screen(), "an agent works on "+tips)
	before := p.screen()
	for _, key := range []tea.KeyPressMsg{letter('q'), ctrlC} {
		p.goesOnAfterNo(key, before)
	}
	p.press(escape)
	p.run(answer)
	contains(t, p.screen(), stillOpen)
}

// A PROJECT.md starts with what the sessions may run. AC-01.
func TestApproveAProject(t *testing.T) {
	for _, size := range sizes {
		t.Run(size.String(), func(t *testing.T) {
			project := onMain(t)
			atTerminal(t)
			replace(t, project, projectFile, "- Status: APPROVED", "- Status: PROPOSED")
			git(t, project, "rm", "-q", "--cached", checkFile)
			git(t, project, "commit", "-qam", "docs: propose")
			p := use(t, project, size)
			p.press(enter)
			discovered := regexp.MustCompile("[0-9a-f]{40}")
			golden.RequireEqual(t, discovered.ReplaceAllString(p.screen(), strings.Repeat("0", 40))+"\n")
			p.press(letter('a'))
			contains(t, message(t, project), "docs: approve PROJECT.md")
			contains(t, strings.Join(strings.Fields(strings.ReplaceAll(p.screen(), "│", " ")), " "), "the loop also runs "+checkFile+". spl commits no scripts")
		})
	}
}

// The settings are first also if there is nothing else to know.
func TestTheDecisionAboutAProjectStartsWithItsSettings(t *testing.T) {
	project := onMain(t)
	replace(t, project, projectFile, "- Status: APPROVED", "- Status: PROPOSED")
	commit(t, project, "docs: propose")
	p := use(t, project, sizes[0])
	p.press(enter)
	p.expectRow(1, "╭─ What the sessions may run, and may not change")
	lacks(t, p.screen(), "Before you approve")
}

func TestHomeWithoutAProject(t *testing.T) {
	project := onMain(t)
	git(t, project, "rm", "-qr", ".production-line")
	git(t, project, "commit", "-qm", "a new project")
	p := use(t, project, sizes[0])
	contains(t, p.screen(), "project-discovery", "spl init on the command line does that")
	p.press(letter('n'))
	contains(t, p.screen(), "Next action")
}

func TestAProjectWithoutFeatures(t *testing.T) {
	project := onMain(t)
	git(t, project, "rm", "-qr", tips)
	git(t, project, "commit", "-qm", "no feature")
	p := use(t, project, sizes[0])
	contains(t, p.screen(), "There is no feature yet", "n starts one", "n new")
}

// While spl makes the feature, neither a key nor a paste does something, and the screen stays.
func TestKeysWhileAFeatureIsMade(t *testing.T) {
	project, _ := newFeature(t)
	p := names(t, project, sizes[0])
	p.write("split-a-bill")
	made := p.start(enter)
	before := p.screen()
	for _, key := range []tea.KeyPressMsg{letter('x'), letter('q'), help, escape, enter} {
		app, cmd := p.app.Update(key)
		if p.app = app; cmd != nil {
			t.Errorf("%s does something", key)
		}
	}
	p.send(tea.PasteMsg{Content: "-and-more"})
	if now := p.screen(); now != before {
		t.Errorf("the screen is\n%s\nand was\n%s", now, before)
	}
	p.run(made)
	contains(t, p.screen(), "split-a-bill · 0-requirements · first", forTheRequest)
}

func TestPasteTheNameOfAFeature(t *testing.T) {
	p := names(t, onMain(t), sizes[0])
	p.send(tea.PasteMsg{Content: "split-a-bill"})
	contains(t, p.screen(), "Name: split-a-bill", billsPlace)
}

// The loop has the branch of its feature, and goes on until somebody cancels it.
func TestNoNewFeatureWhileTheLoopRuns(t *testing.T) {
	project := ready(t)
	s := follow(t, project, loops(t, project, simulated(t, testagent.Step{Halfway: true, Hangs: true}).Adapter(t, "first")), sizes[0], "edit")
	s.press(escape)
	s.waitFor("Next action")
	s.press(letter('n'))
	s.waitFor("T01 2-test is still running. A new feature needs")
	s.press(letter('q'))
	s.waitFor(asks)
	s.leave()
}

// The agent of a feature that was just made is cancelled only after a question, also while it only starts.
func TestLeavingANewFeatureWhileItsAgentWorks(t *testing.T) {
	for name, opens := range map[string]func(t *testing.T, project string) *person{
		"n": func(t *testing.T, project string) *person {
			p := names(t, project, sizes[0])
			p.write("split-a-bill")
			p.press(enter)
			return p
		},
		"spl feature new": func(t *testing.T, project string) *person {
			p := &person{t, tui.NewIn(project, tips), sizes[0]}
			p.send(tea.WindowSizeMsg{Width: p.size.width, Height: p.size.height})
			p.run(p.app.Init())
			return p
		},
	} {
		t.Run(name, func(t *testing.T) {
			project, _ := newFeature(t, testagent.Step{Asks: whole})
			p := opens(t, project)
			p.write(wish)
			starts := p.start(ctrlS)
			p.goesOnAfterNo(ctrlC, p.screen())
			app, answer := p.app.Update(starts())
			p.app = app
			p.goesOnAfterNo(ctrlC, p.screen())
			p.run(answer)
			contains(t, p.screen(), whole)
			if !p.quits(ctrlC) {
				t.Error("the app does not end")
			}
		})
	}
}
