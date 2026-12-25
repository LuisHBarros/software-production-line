package tui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

const (
	rules = `// Package bill has the discounts of a bill.
package bill

// Rule is a discount.
type Rule struct {
	Name    string
	Percent int
}

// Apply takes the discounts from a total.
func Apply(rules []Rule, total int) int {
	for _, rule := range rules {
		total -= total * rule.Percent / 100
	}
	return total
}

// Names lists the discounts.
func Names(rules []Rule) []string {
	var names []string
	for _, rule := range rules {
		names = append(names, rule.Name)
	}
	return names
}
`
	style = "package bill\n\nfunc style() {\n  return\n}\n"
)

// discounts is the Go fixture with a feature that changes a file in two places, renames one, adds a
// picture and formats a file.
func discounts(t *testing.T) string {
	t.Helper()
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "main")
	write(t, project, "discount.go", rules)
	write(t, project, "style.go", style)
	commit(t, project, "feat: discounts")
	git(t, project, "switch", "-q", "-C", "feature/tips")
	changed := strings.NewReplacer(
		"\tPercent int\n", "\tPercent int\n\tReason  string // why the customer gets it, for example \"a birthday\" or \"a member\"\n",
		"\tvar names []string\n", "\tnames := make([]string, 0, len(rules))\n",
	).Replace(rules)
	write(t, project, "discount.go", changed)
	write(t, project, "logo.png", "\x89PNG\x00")
	write(t, project, "style.go", strings.ReplaceAll(style, "  return", "\treturn"))
	git(t, project, "mv", "bill_test.go", "split_test.go")
	commit(t, project, "feat: reasons\n\nProduction-Line: tips/FIX-001 fix")
	return project
}

func commit(t *testing.T, project, message string) {
	t.Helper()
	git(t, project, "add", "-A")
	git(t, project, "commit", "-q", "--allow-empty", "-m", message)
}

// letter is a key with a character.
func letter(char rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: char, Text: string(char)} }

var (
	left     = tea.KeyPressMsg{Code: tea.KeyLeft}
	right    = tea.KeyPressMsg{Code: tea.KeyRight}
	tab      = tea.KeyPressMsg{Code: tea.KeyTab}
	backTab  = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	pageUp   = tea.KeyPressMsg{Code: tea.KeyPgUp}
	pageDown = tea.KeyPressMsg{Code: tea.KeyPgDown}
	start    = tea.KeyPressMsg{Code: tea.KeyHome}
	end      = tea.KeyPressMsg{Code: tea.KeyEnd}
)

// person uses the app without a terminal: each key has its answer before the next one. So a test can
// look at the screen after each step, also at its colors.
type person struct {
	*testing.T
	app  tea.Model
	size size
}

func use(t *testing.T, project string, size size) *person {
	t.Helper()
	p := &person{t, tui.New(project), size}
	p.send(tea.WindowSizeMsg{Width: size.width, Height: size.height})
	p.run(p.app.Init())
	return p
}

// compare opens the diff of a project.
func compare(t *testing.T, project string, size size) *person {
	t.Helper()
	p := use(t, project, size)
	p.press(letter('d'))
	if !strings.Contains(p.screen(), "→") && !strings.Contains(p.screen(), "Compare from") {
		t.Fatalf("d does not open the diff:\n%s", p.screen())
	}
	return p
}

func (p *person) send(msg tea.Msg) {
	app, cmd := p.app.Update(msg)
	p.app = app
	p.run(cmd)
}

func (p *person) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil, tea.QuitMsg:
	case tea.BatchMsg:
		for _, cmd := range msg {
			p.run(cmd)
		}
	default:
		p.send(msg)
	}
}

func (p *person) press(keys ...tea.KeyPressMsg) {
	for _, key := range keys {
		p.send(key)
	}
}

func (p *person) write(text string) {
	for _, char := range text {
		p.press(letter(char))
	}
}

func (p *person) search(text string) {
	p.press(letter('/'))
	p.write(text)
	p.press(enter)
}

func (p *person) resize(size size) {
	p.size = size
	p.send(tea.WindowSizeMsg{Width: size.width, Height: size.height})
}

// screen is what the person sees, without colors. It must fill the terminal and not be wider.
func (p *person) screen() string {
	p.Helper()
	text := ansi.Strip(p.colored())
	lines := strings.Split(text, "\n")
	if len(lines) != p.size.height {
		p.Errorf("%d lines in a terminal of %s", len(lines), p.size)
	}
	for _, line := range lines {
		if width := lipgloss.Width(line); width > p.size.width {
			p.Errorf("%d columns in a terminal of %s: %s", width, p.size, line)
		}
	}
	return text
}

func (p *person) colored() string { return p.app.View().Content }

// row is a line of the screen. The first ones of the diff say what is compared, the file, and the view.
func (p *person) row(i int) string { return strings.TrimRight(strings.Split(p.screen(), "\n")[i], " ") }

const (
	pointsRow = iota
	fileRow
	viewRow
	firstRow
)

func (p *person) expectRow(i int, want string) {
	p.Helper()
	if got := p.row(i); !strings.HasPrefix(got, want) {
		p.Errorf("line %d is %q, want %q\n%s", i, got, want, p.screen())
	}
}

// The SHAs are others each time.
var sha = regexp.MustCompile(`\b[0-9a-f]{7}\b`)

func withoutSHAs(screen string) string { return sha.ReplaceAllString(screen, "0000000") + "\n" }

func TestDiffViews(t *testing.T) {
	project := discounts(t)
	compare(t, project, sizes[0]) // fails at once if there is no such screen
	for name, test := range map[string]struct {
		size size
		keys []tea.KeyPressMsg
		wait string // for what the app reads after the keys, if anything
	}{
		"unified-60x20":       {sizes[0], nil, ""},
		"unified-120x40":      {sizes[1], nil, ""},
		"side-by-side-60x20":  {sizes[0], []tea.KeyPressMsg{letter('s')}, ""},
		"side-by-side-120x40": {sizes[1], []tea.KeyPressMsg{letter('s')}, ""},
		"search-60x20":        {sizes[0], append(typed("/names"), enter, letter('n')), ""},
		"search-120x40":       {sizes[1], append(typed("/names"), enter, letter('n')), ""},
		"typing-60x20":        {sizes[0], typed("/names"), ""},
		"points-60x20":        {sizes[0], []tea.KeyPressMsg{letter('p')}, "Compare from"},
		"points-120x40":       {sizes[1], []tea.KeyPressMsg{letter('p')}, "Compare from"},
		"help-60x20":          {sizes[0], []tea.KeyPressMsg{help}, ""},
		"help-120x40":         {sizes[1], []tea.KeyPressMsg{help}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := open(t, project, test.size, "Blockers")
			s.press(letter('d'))
			s.waitFor("Reason")
			s.press(test.keys...)
			if test.wait != "" {
				s.waitFor(test.wait)
			}
			s.press(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
			golden.RequireEqual(t, withoutSHAs(s.last()))
		})
	}
}

func typed(text string) []tea.KeyPressMsg {
	var keys []tea.KeyPressMsg
	for _, char := range text {
		keys = append(keys, letter(char))
	}
	return keys
}

func TestTheDiffNeedsAFeature(t *testing.T) {
	p := use(t, several("archive")(t), sizes[0])
	p.press(letter('d'))
	contains(t, p.screen(), "Choose one")
	lacks(t, p.screen(), "d diff")
	p.press(enter, letter('d'))
	contains(t, p.screen(), "→ HEAD", "added docs/archive/PLAN.md")

	project := ready(t)
	write(t, project, ".production-line/PROJECT.md", "# Project — bill\n\n- Status: PROPOSED\n")
	p = use(t, project, sizes[0])
	p.press(letter('d'))
	contains(t, p.screen(), "Next action")
	lacks(t, p.screen(), "d diff")
}

func TestLeaveTheDiff(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	p.press(escape)
	contains(t, p.screen(), "Next action", "d diff")
	p.press(letter('d'), help)
	contains(t, p.screen(), "Keys", "next file")
	p.press(help)
	p.expectRow(fileRow, "1/4 discount.go")
}

func TestFilesOfADiff(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	for _, step := range []struct {
		key         tea.KeyPressMsg
		file, first string
	}{
		{right, "2/4 logo.png", "added logo.png (binary)"},
		{letter('l'), "3/4 split_test.go", "renamed bill_test.go → split_test.go"},
		{right, "4/4 style.go", "modified style.go"},
		{right, "4/4 style.go", "modified style.go"},
		{down, "4/4 style.go", "modified style.go"}, // all of it is on the screen
		{pageDown, "4/4 style.go", "modified style.go"},
		{end, "4/4 style.go", "modified style.go"},
		{left, "3/4 split_test.go", "renamed bill_test.go → split_test.go"},
		{letter('h'), "2/4 logo.png", "added logo.png (binary)"},
		{left, "1/4 discount.go", "modified discount.go"},
		{down, "1/4 discount.go", "@@ -5,6 +5,7 @@ package bill"},
		{left, "1/4 discount.go", "modified discount.go"},
		{left, "1/4 discount.go", "modified discount.go"},
	} {
		p.press(step.key)
		p.expectRow(fileRow, step.file)
		p.expectRow(firstRow, step.first)
	}
}

func TestHunksOfADiff(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	const first, second, third = "@@ -5,6 +5,7 @@", "@@ -17,7 +18,7 @@", "@@ -1,5 +1,5 @@"
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{
		{tab, first}, {tab, second}, {tab, third}, {tab, third},
		{backTab, second}, {down, "17 18"}, {backTab, second}, {backTab, first}, {backTab, first},
	} {
		p.press(step.key)
		if got := p.row(firstRow); !strings.HasPrefix(got, step.want) {
			t.Errorf("step %d: the first row is %q, want %q", i, got, step.want)
		}
	}
}

// numbered has a file with this many lines, of which the feature adds all.
func numbered(t *testing.T, lines int) string {
	t.Helper()
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	var text strings.Builder
	for i := range lines {
		fmt.Fprintf(&text, "line %d\n", i+1)
	}
	write(t, project, "a.txt", text.String())
	commit(t, project, "docs: lines")
	return project
}

// A page is 16 rows of 20: the file and the hunk have titles, and then come 100 lines.
func TestPagesOfADiff(t *testing.T) {
	p := compare(t, numbered(t, 100), sizes[0])
	line := func(i int) string { return fmt.Sprintf("    %3d + line %d", i, i) }
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{
		{pageDown, line(15)}, {tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, line(31)},
		{pageUp, line(15)}, {letter('b'), "added a.txt"}, {pageUp, "added a.txt"},
		{down, "@@"}, {letter('j'), line(1)}, {up, "@@"}, {letter('k'), "added a.txt"}, {up, "added a.txt"},
		{end, line(85)}, {down, line(85)}, {pageDown, line(85)}, {up, line(84)},
		{start, "added a.txt"}, {letter('G'), line(85)}, {letter('g'), "added a.txt"},
	} {
		p.press(step.key)
		if got := p.row(firstRow); !strings.HasPrefix(got, step.want) {
			t.Errorf("step %d: the first row is %q, want %q", i, got, step.want)
		}
	}
	p.press(end)
	p.expectRow(18, line(100))
}

func TestSideBySideNeeds100Columns(t *testing.T) {
	project := discounts(t)
	p := compare(t, project, size{100, 30})
	p.expectRow(viewRow, "── unified ─")
	p.press(letter('s'))
	p.expectRow(viewRow, "── side by side ─")
	contains(t, p.screen(), "20 -     var names []string", "│ 21 +     names := make(")

	p.resize(size{99, 30})
	p.expectRow(viewRow, "── unified: side by side needs 100 columns ─")
	contains(t, p.screen(), "20    -     var names []string")
	p.resize(size{100, 30})
	p.expectRow(viewRow, "── side by side ─")
	p.press(letter('s'))
	p.expectRow(viewRow, "── unified ─")
}

// The line that divides the versions has to be straight.
func TestSideBySideIsAligned(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "main")
	write(t, project, "a.txt", "料金料金料金\nsame "+strings.Repeat("料", 40)+"\n"+strings.Repeat("old ", 40)+"\n")
	commit(t, project, "docs: wide")
	git(t, project, "switch", "-q", "-C", "feature/tips")
	write(t, project, "a.txt", "é👨‍👩‍👧\tx\nsame "+strings.Repeat("料", 40)+"\nnew\r\nmore\x1b[31m\xff\n")
	commit(t, project, "docs: other")
	for width := 100; width < 104; width++ {
		p := compare(t, project, size{width, 30})
		p.press(letter('s'))
		rows := 0
		for _, line := range strings.Split(p.screen(), "\n")[firstRow+2:] {
			before, _, ok := strings.Cut(line, "│")
			if !ok {
				continue
			}
			rows++
			if got, want := lipgloss.Width(before), (width-3)/2+1; got != want {
				t.Errorf("width %d: the line is in column %d, want %d: %s", width, got, want, line)
			}
		}
		if rows < 6 {
			t.Errorf("width %d: only %d rows have two versions:\n%s", width, rows, p.screen())
		}
	}
}

// All of a long line can be read, in both views.
func TestLongLinesOfADiff(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	long := strings.Repeat("abcdefghij", 30)
	write(t, project, strings.Repeat("deep/", 14)+"a.txt", long+"\n")
	commit(t, project, "docs: long")
	others := regexp.MustCompile("[^a-j]")
	for _, size := range sizes {
		p := compare(t, project, size)
		for range 2 {
			contains(t, others.ReplaceAllString(p.screen(), ""), long)
			if got := p.row(fileRow); !strings.HasSuffix(got, "deep/a.txt") {
				t.Errorf("%s: the file is %q, want the end of its path", size, got)
			}
			p.press(letter('s'))
		}
	}
}

// A line is broken after a word, but not after the spaces before the first one.
func TestLinesBreakAfterAWord(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, "a.txt", "\t"+strings.Repeat("x", 60)+"\n"+strings.Repeat("word ", 12)+"\n")
	commit(t, project, "docs: words")
	p := compare(t, project, sizes[0]) // which leaves 54 columns for the text
	for i, want := range []string{
		"  1 +     " + strings.Repeat("x", 50), "      " + strings.Repeat("x", 10),
		"  2 + word", "      word word",
	} {
		p.expectRow(firstRow+2+i, want)
	}
}

func TestSearchInADiff(t *testing.T) {
	p := compare(t, discounts(t), size{60, 12})
	p.search("names")
	contains(t, p.screen(), "n/N 1 of 6", `── unified · "names" ─`, "// Names lists the discounts.")
	for _, step := range []struct {
		key  rune
		want string
	}{{'n', "2 of 6"}, {'n', "3 of 6"}, {'N', "2 of 6"}, {'N', "1 of 6"}, {'N', "6 of 6"}, {'n', "1 of 6"}} {
		p.press(letter(step.key))
		contains(t, p.screen(), "n/N "+step.want)
	}

	// Capitals count if the text has one.
	p.search("Names")
	contains(t, p.screen(), "1 of 2")
	// The name of a file and a line that was removed have matches too.
	p.search("logo")
	contains(t, p.screen(), "1 of 1", "added logo.png")
	p.search("var names")
	contains(t, p.screen(), "1 of 1", "-     var names []string")
	// No character is special.
	p.search("[]string,")
	contains(t, p.screen(), "1 of 1")
	p.search("nowhere")
	contains(t, p.screen(), "n/N no match", `"nowhere"`, "names := make")
	p.press(letter('n'), letter('N'))
	contains(t, p.screen(), "names := make")
	// An empty text ends the search.
	p.search("")
	contains(t, p.screen(), "tab hunk")
	lacks(t, p.screen(), "match")
}

// After scrolling, the next match is the one below the top of the screen.
func TestSearchGoesOnFromTheScreen(t *testing.T) {
	p := compare(t, numbered(t, 100), sizes[0])
	p.search("0") // 10, 20, …, 90, and two in 100
	contains(t, p.screen(), "1 of 11", "line 10")
	p.press(end, letter('n'))
	contains(t, p.screen(), "9 of 11", "line 90")
	p.press(start, letter('N'))
	contains(t, p.screen(), "11 of 11", "line 100")
	p.press(start, pageDown, pageDown, letter('N'))
	contains(t, p.screen(), "3 of 11", "line 30")
	p.press(end)
	p.search("line 3")
	contains(t, p.screen(), "1 of 11", "line 3")
}

func TestTypeASearch(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	p.press(letter('/'))
	p.write("q?dx")
	p.press(tea.KeyPressMsg{Code: tea.KeyBackspace})
	contains(t, p.screen(), "/q?d", "enter search", "esc cancel")
	p.press(escape)
	contains(t, p.screen(), "tab hunk")
	p.press(letter('/'))
	lacks(t, p.screen(), "q?d")
	p.send(tea.PasteMsg{Content: "Percent"})
	p.press(enter)
	contains(t, p.screen(), "1 of 1")
	p.write("/" + strings.Repeat("long", 40))
	p.press(enter)
	contains(t, p.screen(), "no match", "q quit")
}

// A match can go over the end of a row, and both parts are marked.
func TestAMatchInALongLine(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, "a.txt", strings.Repeat("\n", 40)+strings.Repeat("x", 200)+"needle\n")
	commit(t, project, "docs: long")
	for width := 60; width < 70; width++ {
		p := compare(t, project, size{width, 10})
		p.search("needle")
		var marked strings.Builder
		for _, piece := range reversed.FindAllStringSubmatch(p.colored(), -1) {
			marked.WriteString(piece[1])
		}
		if marked.String() != "needle" {
			t.Errorf("width %d: %q is marked:\n%s", width, marked.String(), p.screen())
		}
	}
}

var reversed = regexp.MustCompile(`\x1b\[7m([^\x1b]*)\x1b`)

func TestIgnoreSpaces(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	p.press(right, letter('w'))
	p.expectRow(viewRow, "── unified · spaces ignored ─")
	p.expectRow(fileRow, "2/3 logo.png")
	p.press(right, right)
	p.expectRow(fileRow, "3/3 split_test.go")
	p.press(letter('w'))
	p.expectRow(viewRow, "── unified ─")
	p.expectRow(fileRow, "3/4 split_test.go")
	p.press(right)
	p.expectRow(fileRow, "4/4 style.go")
	p.press(letter('w')) // which has the only other change of the file
	p.expectRow(fileRow, "1/3 discount.go")
}

// The line at the top stays there in another view, another width and without spaces.
func TestTheDiffKeepsItsPlace(t *testing.T) {
	p := compare(t, discounts(t), size{120, 12})
	p.press(tab, tab, down, down, down, down)
	const line = "20    -     var names []string"
	p.expectRow(firstRow, line)
	p.press(letter('s'))
	p.expectRow(firstRow, "20 -     var names []string")
	p.resize(size{60, 12})
	p.expectRow(firstRow, line)
	p.press(letter('s'), letter('w'))
	p.expectRow(firstRow, line)
}

func TestTheDiffFillsATerminalThatGrows(t *testing.T) {
	p := compare(t, numbered(t, 30), sizes[0])
	p.press(end)
	p.resize(size{60, 40})
	p.expectRow(firstRow, "added a.txt")
}

func TestChooseThePoints(t *testing.T) {
	project := discounts(t)
	write(t, project, "bill.go", "package bill\n")
	commit(t, project, "more\n\nProduction-Line: tips/FIX-001 fix")
	write(t, project, "new.txt", "new\n")
	p := compare(t, project, sizes[1])

	p.press(letter('p'))
	contains(t, p.screen(), "Compare from", "> Merge base", "  Reviewed commit", "  Worktree")
	if fixes := regexp.MustCompile(`FIX-001 [0-9a-f]{7}`).FindAllString(p.screen(), -1); len(fixes) != 2 || fixes[0] == fixes[1] {
		t.Errorf("the fixes are %q, want two that a person can tell apart", fixes)
	}
	p.press(down, down, enter)
	contains(t, p.screen(), "Compare to", "From FIX-001", "> HEAD")
	p.press(down, down, enter)
	p.expectRow(pointsRow, "FIX-001 ")
	contains(t, p.row(pointsRow), "→ Worktree")
	p.expectRow(fileRow, "1/2 bill.go")

	// It remembers both.
	p.press(letter('p'))
	contains(t, p.screen(), "> FIX-001")
	p.press(up, up, up, enter)
	contains(t, p.screen(), "> Worktree")
	p.press(escape)
	contains(t, p.screen(), "Compare from", "> Merge base")
	p.press(escape)
	p.expectRow(pointsRow, "FIX-001 ")
	p.expectRow(fileRow, "1/2 bill.go")

	// Two fixes can have the same name, and it is the one that was chosen.
	p.press(letter('p'), down, enter, enter)
	second := p.row(pointsRow)[:len("FIX-001 0000000")]
	p.press(letter('p'))
	contains(t, p.screen(), "> "+second)
	p.press(escape)

	// The newer point can come first.
	p.press(letter('p'), end, down, down, down, down, enter, up, up, up, up, up, up, enter)
	p.expectRow(pointsRow, "Worktree → Merge base")
	contains(t, p.screen(), "deleted")
}

func TestAPointWithAProblemCannotBeChosen(t *testing.T) {
	project := discounts(t)
	review := ".production-line/features/tips/REVIEW.md"
	write(t, project, review, "# Review\n\n- Reviewed commit: 0123456789abcdef0123456789abcdef01234567\n")
	p := compare(t, project, sizes[0])
	p.press(letter('p'))
	contains(t, p.screen(), "Reviewed commit: cannot be compared", "REVIEW.md:3: there is", "no commit")
	p.press(down)
	contains(t, p.screen(), "> FIX-001")
	p.press(up)
	contains(t, p.screen(), "> Merge base")
}

// Without a merge base there is nothing to start with, so the person chooses.
func TestTheDiffWithoutAMergeBase(t *testing.T) {
	project := discounts(t)
	git(t, project, "checkout", "-q", "--orphan", "alone")
	commit(t, project, "start again")
	git(t, project, "branch", "-q", "-M", "feature/tips")
	p := compare(t, project, sizes[0])
	contains(t, p.screen(), "Compare from", "have no history in", "> Reviewed commit")
	p.press(escape)
	contains(t, p.screen(), "Next action")
	p.press(letter('d'), down, enter, enter)
	contains(t, p.screen(), "HEAD", "→ Worktree", "Nothing differs")
	p.press(down, tab, right, letter('n'), letter('s'), letter('w'), end)
	p.search("x")
	contains(t, p.screen(), "Nothing differs")
}

func TestManyPoints(t *testing.T) {
	project := discounts(t)
	for i := range 40 {
		commit(t, project, fmt.Sprintf("fix\n\nProduction-Line: tips/FIX-%03d fix", i+2))
	}
	p := compare(t, project, sizes[0])
	p.press(letter('p'))
	p.press(slices.Repeat([]tea.KeyPressMsg{down}, 22)...)
	contains(t, p.screen(), "> FIX-021", "  FIX-022")
	p.press(slices.Repeat([]tea.KeyPressMsg{down}, 40)...)
	contains(t, p.screen(), "> Worktree", "╰")
}

// Commits can come and go while the app is open.
func TestTheDiffShowsAnError(t *testing.T) {
	project := discounts(t)
	p := compare(t, project, sizes[0])
	hidden := project + "-hidden"
	if err := os.Rename(project, hidden); err != nil {
		t.Fatal(err)
	}
	p.press(letter('w'))
	contains(t, p.screen(), "Error", "esc back")
	p.press(down, letter('p'))
	contains(t, p.screen(), "Error")
	if err := os.Rename(hidden, project); err != nil {
		t.Fatal(err)
	}
	p.press(letter('p'))
	contains(t, p.screen(), "Compare from")
	p.press(escape)
	p.expectRow(fileRow, "1/3 discount.go")
	p.press(letter('w'))
	p.expectRow(fileRow, "1/4 discount.go")
}

// The diff is still there behind an error of the points, but its keys must not change what nobody sees.
func TestAnErrorHasItsOwnKeys(t *testing.T) {
	project := discounts(t)
	p := compare(t, project, sizes[0])
	hidden := project + "-hidden"
	if err := os.Rename(project, hidden); err != nil {
		t.Fatal(err)
	}
	p.press(letter('p'))
	contains(t, p.screen(), "Error", "p points", "esc back")
	lacks(t, p.screen(), "hunk", "search")
	p.press(right, letter('s'), letter('/'))
	contains(t, p.screen(), "p points")
	p.press(letter('w'))
	if err := os.Rename(hidden, project); err != nil {
		t.Fatal(err)
	}
	p.press(letter('p'), escape)
	p.expectRow(viewRow, "── unified ─")
	p.expectRow(fileRow, "1/4 discount.go")
}

// waiting presses a key whose answer has not come yet, and then starts a search.
func (p *person) waiting(key tea.KeyPressMsg) (answer tea.Cmd) {
	p.Helper()
	app, answer := p.app.Update(key)
	p.app = app
	if answer == nil {
		p.Fatal("the key asks for nothing")
	}
	p.press(letter('/'))
	contains(p.T, p.screen(), "enter search")
	return answer
}

// The list of points takes the keys when it opens, and not the search that it hides.
func TestThePointsEndASearch(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	p.run(p.waiting(letter('p')))
	contains(t, p.screen(), "> Merge base", "↑/↓ choose")
	p.press(down)
	contains(t, p.screen(), "> Reviewed commit")
}

func TestAnErrorEndsASearch(t *testing.T) {
	for _, key := range []rune{'p', 'w'} {
		t.Run(string(key), func(t *testing.T) {
			project := discounts(t)
			p := compare(t, project, sizes[0])
			answer := p.waiting(letter(key))
			if err := os.Rename(project, project+"-hidden"); err != nil {
				t.Fatal(err)
			}
			p.run(answer)
			if !strings.Contains(p.screen(), "p points") {
				t.Fatalf("the error does not have its own keys:\n%s", p.screen())
			}
			p.write("x")
			p.press(enter)
			contains(t, p.screen(), "Error", "p points")
		})
	}
}

// An answer that comes after the one to a later key is an old one.
func TestAnOldAnswerDoesNotCount(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	var answers []tea.Msg
	for range 2 { // without spaces, and with them again
		app, cmd := p.app.Update(letter('w'))
		p.app = app
		if cmd == nil {
			t.Fatal("w asks for nothing")
		}
		answers = append(answers, cmd())
	}
	p.send(answers[1])
	p.send(answers[0])
	p.expectRow(fileRow, "1/4 discount.go")
	p.expectRow(viewRow, "── unified ─")
}

func TestColorsOfADiff(t *testing.T) {
	project := discounts(t)
	write(t, project, "words.unknown", "func main\n")
	commit(t, project, "docs: words")
	p := compare(t, project, sizes[1])
	screen := p.colored()
	const magenta, green, red, reset = "\x1b[35m", "\x1b[32m", "\x1b[31m", "\x1b[m"
	contains(t, screen,
		magenta+"func"+reset, // also in a line that did not change
		green+"   21 + "+reset, red+"20    - "+reset+"    "+magenta+"var"+reset)
	if strings.Count(ansi.Strip(screen), "func main") != 1 || strings.Contains(screen, magenta+"func"+reset+" main") {
		t.Errorf("a file of an unknown type has colors:\n%q", screen)
	}
	p.press(letter('s'))
	contains(t, p.colored(), magenta+"func"+reset, green+"21 + "+reset, red+"20 - "+reset)
	p.search("names")
	contains(t, p.colored(), "\x1b[7mNames"+reset, "\x1b[30;43mnames"+reset)
}

// Nothing in a file or its name controls the terminal, or makes code look like other code.
func TestTheDiffDoesNoHarm(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, "red\x1b[31m\u202e.go", "package a // \x1b]0;title\x07 \u202e tricked\n")
	commit(t, project, "docs: tricks")
	p := compare(t, project, sizes[1])
	p.expectRow(fileRow, "1/1 red?[31m?.go")
	contains(t, p.screen(), "added red?[31m?.go", "// ^[]0;title^G <U+202E> tricked")
	if strings.ContainsAny(p.colored(), "\u202e\x07") || strings.Contains(p.colored(), "\x1b]") {
		t.Errorf("the terminal gets it: %q", p.colored())
	}
}

func TestTheDiffInATinyTerminal(t *testing.T) {
	p := compare(t, discounts(t), sizes[0])
	for _, tiny := range []size{{1, 1}, {5, 2}, {20, 5}, {200, 1}, {0, 0}} {
		p.send(tea.WindowSizeMsg{Width: tiny.width, Height: tiny.height})
		p.press(down, end, letter('s'), tab, right, letter('/'), letter('a'), enter, letter('n'), letter('p'), escape, help, help)
		p.colored()
	}
	p.resize(sizes[0])
	p.press(start)
	p.expectRow(firstRow, "modified discount.go")
}

// A large diff must not make the app slow: a key works only with what is on the screen.
func TestALargeDiff(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, "large.go", "package large\n"+strings.Repeat("var x = \"some text\" // and more\n", 50_000))
	commit(t, project, "feat: large")
	p := compare(t, project, sizes[1])
	allocated := testing.AllocsPerRun(20, func() {
		p.press(pageDown)
		p.colored()
	})
	if allocated > 20_000 {
		t.Errorf("a page costs %.0f allocations, as if all of the diff was drawn", allocated)
	}
	p.press(end)
	contains(t, p.screen(), "50001 + var x")
	// The colors of such a hunk would take too long.
	lacks(t, p.colored(), "\x1b[35mvar")
}

// A minified file can be one line with more than a thousand rows. A key must not go through all of it for
// each of them.
func TestAVeryLongLine(t *testing.T) {
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-c", "feature/tips")
	write(t, project, "a.min.js", strings.Repeat("function f(b,c){return b+c*2};", 3_000)+"\n")
	commit(t, project, "feat: minified")
	p := compare(t, project, sizes[1])
	contains(t, p.colored(), "\x1b[35mfunction") // the colors are there before it starts to count
	const keys = 10
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range keys {
		p.press(down)
		p.colored()
	}
	runtime.ReadMemStats(&after)
	if each := (after.TotalAlloc - before.TotalAlloc) / keys; each > 5_000_000 {
		t.Errorf("a key needs %d bytes, as if the colors of the whole line were copied for each row", each)
	}
}

func TestTheDiffOfTheDirectoryBelowTheRoot(t *testing.T) {
	p := compare(t, filepath.Join(discounts(t), ".production-line"), sizes[0])
	p.expectRow(fileRow, "1/4 discount.go")
}
