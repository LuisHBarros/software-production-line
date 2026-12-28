package tui_test

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

const patience = 20 * time.Second

// The sizes of PLAN.md: the smallest that every screen works at, and a large one.
var sizes = []size{{60, 20}, {120, 40}}

type size struct{ width, height int }

func (s size) String() string { return fmt.Sprintf("%dx%d", s.width, s.height) }

// screen is the app in a terminal of a test.
type screen struct {
	*testing.T
	app  *teatest.TestModel
	size size
}

// open starts the app in a project, and waits until it shows this text.
func open(t *testing.T, project string, size size, text string) screen {
	t.Helper()
	model := tui.New(project)
	if model == nil {
		t.Fatal("spl has no app")
	}
	s := screen{t, teatest.NewTestModel(t, model, teatest.WithInitialTermSize(size.width, size.height)), size}
	s.waitFor(text)
	return s
}

// waitFor reads what the app drew since the last time.
func (s screen) waitFor(text string) {
	s.Helper()
	teatest.WaitFor(s, s.app.Output(), func(out []byte) bool {
		return bytes.Contains([]byte(ansi.Strip(string(out))), []byte(text))
	}, teatest.WithDuration(patience))
}

func (s screen) press(keys ...tea.KeyPressMsg) {
	for _, key := range keys {
		s.app.Send(key)
	}
}

// quit presses q, and returns the last screen without its colors. It must fill the terminal and not
// be wider.
func (s screen) quit() string {
	s.Helper()
	s.app.Type("q")
	return s.last()
}

func (s screen) last() string {
	s.Helper()
	view := s.app.FinalModel(s, teatest.WithFinalTimeout(patience)).View()
	if !view.AltScreen {
		s.Error("the app does not leave the terminal as it was")
	}
	text := ansi.Strip(view.Content)
	lines := strings.Split(text, "\n")
	if len(lines) != s.size.height {
		s.Errorf("%d lines in a terminal of %s", len(lines), s.size)
	}
	for _, line := range lines {
		if width := lipgloss.Width(line); width > s.size.width {
			s.Errorf("%d columns in a terminal of %s: %s", width, s.size, line)
		}
	}
	return text
}

var (
	up     = tea.KeyPressMsg{Code: tea.KeyUp}
	down   = tea.KeyPressMsg{Code: tea.KeyDown}
	enter  = tea.KeyPressMsg{Code: tea.KeyEnter}
	escape = tea.KeyPressMsg{Code: tea.KeyEscape}
	help   = tea.KeyPressMsg{Code: '?', Text: "?"}
)

func git(t *testing.T, project string, args ...string) {
	t.Helper()
	cmd, err := gitx.Command(project, args...)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func write(t *testing.T, project, name, text string) {
	t.Helper()
	name = filepath.Join(project, name)
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ready is the Go fixture on the branch of its feature, with nothing that stops the next action.
func ready(t *testing.T) string {
	t.Helper()
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	return project
}

// blocked is the same feature on a branch with its name that is protected, with changes.
func blocked(t *testing.T) string {
	t.Helper()
	project := ready(t)
	write(t, project, "go.mod", "module bill\n\ngo 1.23\n")
	write(t, project, "README.md", "# bill\n")
	git(t, project, "commit", "-qam", "chore: a newer Go")
	write(t, project, "bill.go", "package bill\n")
	write(t, project, "bill_test.go", "package bill\n")
	for i := range 6 {
		write(t, project, fmt.Sprintf("internal/discounts/rule_%d.go", i), "package discounts\n")
	}
	git(t, project, "add", "-A")
	return project
}

// several is a project with these features and a branch that names none of them.
func several(names ...string) func(t *testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		project := testrepo.New(t, "python")
		for _, name := range names {
			write(t, project, "docs/"+name+"/PLAN.md", "# "+name+"\n\n- Status: PROPOSED\n")
		}
		git(t, project, "add", "-A")
		git(t, project, "commit", "-qm", "docs: more plans")
		return project
	}
}

func TestHome(t *testing.T) {
	for name, test := range map[string]struct {
		project func(t *testing.T) string
		text    string
	}{
		"ready":    {ready, "Blockers"},
		"blocked":  {blocked, "Blockers"},
		"features": {several("archive", "search"), "Choose one"},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				golden.RequireEqual(t, open(t, test.project(t), size, test.text).quit()+"\n")
			})
		}
	}
}

func TestHelp(t *testing.T) {
	for _, size := range sizes {
		t.Run(size.String(), func(t *testing.T) {
			s := open(t, ready(t), size, "Blockers")
			s.press(help)
			golden.RequireEqual(t, s.quit()+"\n")
		})
	}
}

func contains(t *testing.T, screen string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen does not have %q:\n%s", want, screen)
		}
	}
}

func lacks(t *testing.T, screen string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if strings.Contains(screen, text) {
			t.Errorf("the screen has %q:\n%s", text, screen)
		}
	}
}

func TestHelpClosesWithBothKeys(t *testing.T) {
	for name, key := range map[string]tea.KeyPressMsg{"the same": help, "esc": escape} {
		t.Run(name, func(t *testing.T) {
			s := open(t, ready(t), sizes[0], "Blockers")
			s.press(help, key)
			screen := s.quit()
			contains(t, screen, "Next action", "? help")
			lacks(t, screen, "Keys")
		})
	}
}

func TestCtrlCQuits(t *testing.T) {
	s := open(t, ready(t), sizes[0], "Blockers")
	s.press(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	contains(t, s.last(), "Next action")
}

// The panels are below each other until there is room for two.
func TestPanelsStackBelow80Columns(t *testing.T) {
	project := ready(t)
	for width, beside := range map[int]bool{79: false, 80: true} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			first, _, _ := strings.Cut(open(t, project, size{width, 24}, "Blockers").quit(), "\n")
			if strings.Contains(first, "Status") == false || strings.Contains(first, "Next action") != beside {
				t.Errorf("the first line is %q, want the next action in it: %v", first, beside)
			}
		})
	}
}

// What does not fit can be scrolled to, and not further.
func TestScroll(t *testing.T) {
	last := "project-discovery"
	s := open(t, blocked(t), sizes[0], "Blockers")
	s.press(slices.Repeat([]tea.KeyPressMsg{down}, 50)...)
	end := s.quit()
	contains(t, end, last, "╰", "↑/↓ more • d diff • f findings • m metrics • ? help • q quit")
	lacks(t, end, "Status")

	s = open(t, blocked(t), sizes[0], "Blockers")
	s.press(slices.Repeat([]tea.KeyPressMsg{down}, 50)...)
	s.press(slices.Repeat([]tea.KeyPressMsg{up}, 49)...)
	top := s.quit()
	contains(t, top, "Status")
	lacks(t, top, last)
}

// A screen starts at its first line, however far the one before was scrolled.
func TestEachScreenStartsAtItsTop(t *testing.T) {
	far := slices.Repeat([]tea.KeyPressMsg{down}, 50)
	t.Run("help", func(t *testing.T) {
		s := open(t, blocked(t), sizes[0], "Blockers")
		s.press(append(far, help)...)
		contains(t, s.quit(), "Keys")
	})
	t.Run("feature", func(t *testing.T) {
		s := open(t, several("archive")(t), size{60, 10}, "Choose one")
		s.press(enter)
		s.waitFor("Next action")
		s.press(append(far, escape)...)
		s.waitFor("Choose one")
		s.press(enter)
		s.waitFor("Next action")
		contains(t, s.quit(), "╭─ Status")
	})
}

func TestScrollEndsWhenTheTerminalGrows(t *testing.T) {
	s := open(t, blocked(t), sizes[0], "Blockers")
	s.press(slices.Repeat([]tea.KeyPressMsg{down}, 50)...)
	s.size = sizes[1]
	s.app.Send(tea.WindowSizeMsg{Width: s.size.width, Height: s.size.height})
	screen := s.quit()
	contains(t, screen, "Status", "project-discovery")
	lacks(t, screen, "scroll")
}

func TestChooseAFeature(t *testing.T) {
	project := several("archive", "search")(t) // and unique-slugs of the fixture
	for name, test := range map[string]struct {
		keys []tea.KeyPressMsg
		want string
	}{
		"the first":           {nil, "docs/archive"},
		"down":                {[]tea.KeyPressMsg{down}, "docs/search"},
		"down and up":         {[]tea.KeyPressMsg{down, down, up}, "docs/search"},
		"letters":             {[]tea.KeyPressMsg{letter('j'), letter('j'), letter('k')}, "docs/search"},
		"not above the first": {[]tea.KeyPressMsg{up, up, down}, "docs/search"},
		"not below the last":  {[]tea.KeyPressMsg{down, down, down, down, up}, "docs/search"},
	} {
		t.Run(name, func(t *testing.T) {
			s := open(t, project, sizes[0], "Choose one")
			s.press(append(test.keys, enter)...)
			s.waitFor("Blockers")
			screen := s.quit()
			contains(t, screen, "Feature "+test.want, test.want+"/", "esc back")
			lacks(t, screen, "Choose one")
		})
	}
}

func TestGoBackToTheFeatures(t *testing.T) {
	s := open(t, several("archive", "search")(t), sizes[0], "Choose one")
	s.press(down, enter)
	s.waitFor("Blockers")
	s.press(escape)
	screen := s.quit()
	contains(t, screen, "Choose one", "> docs/search")
	lacks(t, screen, "esc", "Blockers")
}

// The chosen feature stays on the screen, however long the list is.
func TestLongListOfFeatures(t *testing.T) {
	var names []string
	for i := range 40 {
		names = append(names, fmt.Sprintf("feature-%02d", i))
	}
	project := several(names...)(t)
	for _, presses := range []int{0, 7, 20, 39, 45} {
		t.Run(strconv.Itoa(presses), func(t *testing.T) {
			s := open(t, project, sizes[0], "Choose one")
			s.press(slices.Repeat([]tea.KeyPressMsg{down}, presses)...)
			want, below := "> docs/unique-slugs", "╰"
			if presses < len(names)-1 {
				want, below = "> docs/"+names[presses], "  docs/"+names[presses+1]
			} else if presses < len(names) {
				want, below = "> docs/"+names[presses], "  docs/unique-slugs"
			}
			contains(t, s.quit(), want, below)
		})
	}
}

func TestHomeWithoutAnyFeature(t *testing.T) {
	project := testrepo.New(t, "go")
	if err := os.RemoveAll(filepath.Join(project, ".production-line/features")); err != nil {
		t.Fatal(err)
	}
	git(t, project, "checkout", "-q", "--detach")
	s := open(t, project, sizes[0], "There is no feature yet")
	s.press(down, enter)
	screen := s.quit()
	contains(t, screen, "none, HEAD is detached", "There is no feature yet")
	lacks(t, screen, "choose", "open")
}

func TestHomeWithNothingLeft(t *testing.T) {
	project := ready(t)
	tips := filepath.Join(project, ".production-line/features/tips")
	if err := os.RemoveAll(tips); err != nil {
		t.Fatal(err)
	}
	write(t, tips, "REVIEW.md", "# Review\n\n## Findings\n\nNone.\n")
	contains(t, open(t, project, sizes[0], "Blockers").quit(), "Nothing is left")
}

func TestHomeShowsAnError(t *testing.T) {
	project := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(project))
	screen := open(t, project, sizes[0], "Error").quit()
	contains(t, screen, "not a git", "q quit")
}

// Git can say what to do about it in the lines below.
func TestHomeShowsEveryLineOfAnError(t *testing.T) {
	project := ready(t)
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	screen := open(t, project, sizes[1], "Error").quit()
	contains(t, screen, "dubious ownership", "│ To add an exception", " git config --global")
}

// A feature can disappear while the app shows the list.
func TestGoBackFromAnError(t *testing.T) {
	project := several("archive")(t)
	s := open(t, project, sizes[0], "Choose one")
	if err := os.RemoveAll(filepath.Join(project, "docs/archive")); err != nil {
		t.Fatal(err)
	}
	s.press(enter)
	s.waitFor("Error")
	s.press(escape)
	screen := s.quit()
	contains(t, screen, "Choose one")
	lacks(t, screen, "Error")
}

// A name can be longer than a line, or have wide characters. One that controls the terminal must not
// get there.
func TestNamesOfFilesFitAndDoNoHarm(t *testing.T) {
	names := []string{strings.Repeat("x", 90), strings.Repeat("料金", 30), "red\x1b[31m.go"}
	for _, size := range sizes {
		t.Run(size.String(), func(t *testing.T) {
			project := ready(t)
			for _, name := range names {
				write(t, project, name, "")
			}
			git(t, project, "add", "-A")
			screen := open(t, project, size, "Blockers").quit()
			contains(t, strings.NewReplacer("│", "", " ", "", "\n", "").Replace(screen),
				names[0], names[1], "red?[31m.go")
		})
	}
}

// Nothing fits in such a terminal, but it can grow again.
func TestATinyTerminal(t *testing.T) {
	s := open(t, blocked(t), sizes[0], "Blockers")
	for _, tiny := range []size{{1, 1}, {5, 2}, {200, 1}, {1, 200}, sizes[1]} {
		s.app.Send(tea.WindowSizeMsg{Width: tiny.width, Height: tiny.height})
		s.press(down, help, down, up, help)
	}
	s.size = sizes[1]
	contains(t, s.quit(), "Status", "Next action", "Blockers")
}

// settled is a feature with a review that leaves nothing to do, until a person opens a decision again.
func settled(t *testing.T) string {
	t.Helper()
	project := ready(t)
	if err := os.RemoveAll(filepath.Join(project, filepath.Dir(reviewFile))); err != nil {
		t.Fatal(err)
	}
	decide(t, project, "REJECTED")
	commit(t, project, "docs: review")
	return project
}

func decide(t *testing.T, project, decision string) {
	t.Helper()
	write(t, project, reviewFile, "# Review\n\n- Reviewed commit: HEAD\n\n## Findings\n"+
		finding(1, "Split loses cents", "- Severity: P2", "- File: bill.go:8", "- Decision: "+decision))
}

// hide takes the project away, so that nothing can be read. The function it returns brings it back.
func hide(t *testing.T, project string) (show func()) {
	t.Helper()
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	move(project, project+"-hidden")
	return func() { t.Helper(); move(project+"-hidden", project) }
}

// start presses a key, and returns what the app then does in the background instead of waiting for it.
func (p *person) start(key tea.KeyPressMsg) tea.Cmd {
	p.Helper()
	app, cmd := p.app.Update(key)
	if p.app = app; cmd == nil {
		p.Fatalf("%s asks for nothing", key)
	}
	return cmd
}

const (
	nothingLeft = "Nothing is left"
	toDecide    = "│ decide "
)

func TestTheWayBackReadsTheStatusAgain(t *testing.T) {
	for name, screen := range map[string]rune{"findings": 'f', "metrics": 'm', "diff": 'd'} {
		t.Run(name, func(t *testing.T) {
			project := settled(t)
			p := use(t, project, sizes[0])
			contains(t, p.screen(), nothingLeft)
			p.press(letter(screen))
			decide(t, project, "PENDING")
			p.press(escape)
			contains(t, p.screen(), toDecide)
			lacks(t, p.screen(), nothingLeft)
		})
	}
}

// The diff of a finding is over the findings, so its way back is not the one to the home screen.
func TestTheWayBackFollowsTheBranch(t *testing.T) {
	project := reviewed(t)
	p := use(t, project, sizes[0])
	p.press(letter('f'), enter)
	git(t, project, "switch", "-q", "--detach")
	p.press(escape)
	contains(t, p.screen(), "> R-001")
	p.press(enter, escape, escape)
	contains(t, p.screen(), "none, HEAD is detached")
}

func TestReadTheStatusAgain(t *testing.T) {
	project := settled(t)
	p := use(t, project, sizes[0])
	decide(t, project, "PENDING")
	contains(t, p.screen(), nothingLeft)
	reading := p.start(letter('r'))
	contains(t, p.screen(), nothingLeft) // until the new one is there
	p.run(reading)
	contains(t, p.screen(), toDecide)
	lacks(t, p.screen(), nothingLeft)
}

func TestReadTheStatusAgainAfterAnError(t *testing.T) {
	project := settled(t)
	show := hide(t, project)
	p := use(t, project, sizes[0])
	contains(t, p.screen(), "Error", "r refresh")
	p.press(letter('r'))
	contains(t, p.screen(), "Error")
	show()
	p.press(letter('r'))
	contains(t, p.screen(), nothingLeft)
	lacks(t, p.screen(), "Error")

	// The error can also come later.
	show = hide(t, project)
	p.press(letter('r'))
	contains(t, p.screen(), "Error", "r refresh")
	lacks(t, p.screen(), nothingLeft)
	show()
	decide(t, project, "PENDING")
	p.press(letter('r'))
	contains(t, p.screen(), toDecide)
	lacks(t, p.screen(), "Error")
}

func TestTheChosenFeatureStaysChosen(t *testing.T) {
	project := several("archive", "search")(t)
	p := use(t, project, sizes[1])
	p.press(down, enter)
	contains(t, p.screen(), "Feature docs/search")
	p.press(letter('r'))
	contains(t, p.screen(), "Feature docs/search")
	p.press(letter('m'), escape)
	contains(t, p.screen(), "Feature docs/search")

	show := hide(t, project)
	p.press(letter('r'))
	contains(t, p.screen(), "Error", "esc features")
	show()
	p.press(letter('r'))
	contains(t, p.screen(), "Feature docs/search")
}

// The answer comes after the person went on to another screen, which stays as it is.
func TestTheStatusDoesNotDisturbAnotherScreen(t *testing.T) {
	for name, screen := range map[string]rune{"findings": 'f', "metrics": 'm', "diff": 'd', "help": '?'} {
		t.Run(name, func(t *testing.T) {
			project := settled(t)
			p := use(t, project, size{60, 8})
			p.stays(screen, func() { decide(t, project, "PENDING") })
		})
		t.Run(name+", with an error", func(t *testing.T) {
			project := settled(t)
			p := use(t, project, size{60, 8})
			show := func() { t.Error("the project was not hidden") }
			p.stays(screen, func() { show = hide(t, project) })
			show()
			if screen != '?' { // the way back from the help does not read the status again
				p.press(escape)
				contains(t, p.screen(), "Next action")
			}
		})
	}
}

// stays opens a screen before the status is there, and compares what it shows before and after the answer.
func (p *person) stays(screen rune, change func()) {
	p.Helper()
	reading := p.start(letter('r'))
	p.press(letter(screen), down)
	before := p.colored()
	change()
	p.run(reading)
	if after := p.colored(); after != before {
		p.Errorf("the screen was\n%s\nand is\n%s", before, after)
	}
}

// The branch names no feature by now, but the findings are still the ones of theirs.
func TestTheFindingsKeepTheirFeature(t *testing.T) {
	project := reviewed(t)
	p := use(t, project, sizes[0])
	reading := p.start(letter('r'))
	p.press(letter('f'))
	git(t, project, "switch", "-q", "--detach")
	p.run(reading)
	p.press(enter)
	p.expectRow(viewRow, "── R-001 stale")
	p.press(letter('p'))
	contains(t, p.screen(), "Compare from", "Reviewed commit")
}

func TestAnEarlierStatusChangesNothing(t *testing.T) {
	project := settled(t)
	p := use(t, project, sizes[0])
	early := p.start(letter('r'))()
	show := hide(t, project)
	failed := p.start(letter('r'))()
	show()
	decide(t, project, "PENDING")
	p.press(letter('r'))
	contains(t, p.screen(), toDecide)
	for _, late := range []tea.Msg{early, failed} {
		p.send(late)
		contains(t, p.screen(), toDecide)
	}
}

// An answer about the list must not close the feature that was chosen since then.
func TestAnEarlierListChangesNothing(t *testing.T) {
	p := use(t, several("archive")(t), sizes[1])
	list := p.start(letter('r'))()
	p.press(enter)
	p.send(list)
	contains(t, p.screen(), "Feature docs/archive")

	feature := p.start(letter('r'))()
	p.press(escape)
	p.send(feature)
	contains(t, p.screen(), "Choose one")
}

func TestThePlaceInTheListStays(t *testing.T) {
	project := several("archive", "search")(t)
	remove := func(name string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(project, "docs", name)); err != nil {
			t.Fatal(err)
		}
	}
	p := use(t, project, sizes[0])
	p.press(down, letter('r'))
	contains(t, p.screen(), "> docs/search")
	p.press(letter('m'), escape)
	contains(t, p.screen(), "> docs/search")
	write(t, project, "docs/billing/PLAN.md", "# billing\n")
	p.press(letter('r'))
	contains(t, p.screen(), "docs/billing", "> docs/search")

	// The way back from a feature reads the list too.
	p.press(enter)
	remove("archive")
	p.press(escape)
	contains(t, p.screen(), "> docs/search")
	lacks(t, p.screen(), "docs/archive", "esc")

	// Without the chosen one, another one is chosen.
	p.press(down)
	contains(t, p.screen(), "> docs/unique-slugs")
	remove("unique-slugs")
	p.press(letter('r'))
	contains(t, p.screen(), "> docs/search")
}

// The branch can name a feature by now.
func TestTheWayBackToTheListFollowsTheBranch(t *testing.T) {
	project := several("archive", "search")(t)
	p := use(t, project, sizes[1])
	p.press(enter)
	git(t, project, "switch", "-q", "-c", "feature/search")
	p.press(escape)
	contains(t, p.screen(), "Feature docs/search")
	lacks(t, p.screen(), "Choose one", "esc")
}

// The error is over the list, so the keys for the list do nothing.
func TestAnErrorHidesTheList(t *testing.T) {
	project := several("archive", "search")(t)
	p := use(t, project, sizes[0])
	show := hide(t, project)
	p.press(letter('r'))
	contains(t, p.screen(), "Error")
	lacks(t, p.screen(), "enter", "esc")
	p.press(down, enter)
	contains(t, p.screen(), "Error")
	show()
	p.press(letter('r'))
	contains(t, p.screen(), "> docs/archive")
}

func TestTheScrolledLinesStay(t *testing.T) {
	project := blocked(t)
	p := use(t, project, sizes[0])
	p.press(down, down, down)
	before := p.screen()
	p.press(letter('r'))
	if after := p.screen(); after != before {
		t.Errorf("the screen was\n%s\nand is\n%s", before, after)
	}

	// Fewer lines are left. A screen with something else starts at its top.
	p.resize(size{60, 4})
	p.press(slices.Repeat([]tea.KeyPressMsg{down}, 50)...)
	git(t, project, "reset", "-q", "--hard")
	p.press(letter('r'))
	p.expectRow(p.size.height-2, "╰")
	lacks(t, p.screen(), "─ Status ─")
	show := hide(t, project)
	p.press(letter('r'))
	contains(t, p.screen(), "─ Error ─")
	p.press(slices.Repeat([]tea.KeyPressMsg{down}, 50)...)
	show()
	p.press(letter('r'))
	contains(t, p.screen(), "─ Status ─")
}

// The footer has room for one more key only on a wide screen, or beside an error.
func TestTheKeyToReadAgainInTheFooter(t *testing.T) {
	project := several("archive")(t)
	p := use(t, project, size{99, 7})
	p.press(enter)
	lacks(t, p.screen(), "refresh")
	p.resize(size{100, 7})
	contains(t, p.screen(), "↑/↓ scroll • d diff • f findings • m metrics • n new • r refresh • esc features • ? help • q quit")
	hide(t, project)
	p.press(letter('r'))
	p.resize(sizes[0])
	contains(t, p.screen(), "r refresh • esc back • ? help • q quit")
}

// The rules of the workflow stay in the services, which app calls for every interface.
func TestTheTUICallsOnlyApp(t *testing.T) {
	const internal = "github.com/LuisHBarros/software-production-line/spl/internal/"
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if name, ok := strings.CutPrefix(path, internal); ok && !slices.Contains(found, name) {
				found = append(found, name)
			}
		}
	}
	if !slices.Equal(found, []string{"app"}) {
		t.Errorf("internal/tui imports %q from internal, want only app", found)
	}
}
