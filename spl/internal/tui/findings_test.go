package tui_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

const reviewFile = ".production-line/features/tips/REVIEW.md"

// finding is a part of a REVIEW.md.
func finding(id int, title string, fields ...string) string {
	return fmt.Sprintf("\n### R-%03d — %s\n\n%s\n", id, title, strings.Join(fields, "\n"))
}

// reviewed is a project with the review of two files. After it a fix adds a line above one finding,
// changes the line of another, and removes a file.
func reviewed(t *testing.T, more ...string) string {
	t.Helper()
	project := testrepo.New(t, "go")
	git(t, project, "switch", "-q", "-C", "feature/tips")
	write(t, project, "discount.go", rules)
	write(t, project, "old.go", "package bill\n")
	commit(t, project, "feat: discounts")
	write(t, project, reviewFile, "# Review\n\n- Reviewed commit: "+head(t, project)+"\n\n## Findings\n"+
		finding(1, "Names has the same name twice if two rules share it", "- Severity: P1", "- File: discount.go:22", "- Decision: PENDING")+
		finding(2, "Split loses cents", "- Severity: P2", "- File: bill.go:8", "- Decision: APPROVED")+
		finding(3, "Percent can be negative", "- Severity: P3", "- File: discount.go:7", "- Decision: REJECTED")+
		finding(4, "Nothing uses the file", "- Severity: P3", "- File: old.go:1", "- Decision: DEFERRED")+
		finding(5, "The plan says nothing about currencies")+
		strings.Join(more, ""))
	commit(t, project, "docs: review")
	write(t, project, "discount.go", strings.Replace(rules, "\tPercent int\n", "\tPercent uint\n\tReason  string\n", 1))
	if err := os.Remove(project + "/old.go"); err != nil {
		t.Fatal(err)
	}
	commit(t, project, "fix: negative discounts\n\nProduction-Line: tips/FIX-001 fix")
	return project
}

func head(t *testing.T, project string) string {
	t.Helper()
	text, err := os.ReadFile(project + "/.git/refs/heads/feature/tips")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(text))
}

// review opens the findings of a project.
func review(t *testing.T, project string, size size) *person {
	t.Helper()
	p := use(t, project, size)
	p.press(letter('f'))
	if !strings.Contains(p.screen(), "─ Findings ─") {
		t.Fatalf("f does not open the findings:\n%s", p.screen())
	}
	return p
}

func TestFindingsViews(t *testing.T) {
	project := reviewed(t)
	review(t, project, sizes[0]) // fails at once if there is no such screen
	for name, test := range map[string]struct {
		keys []tea.KeyPressMsg
		wait string // for what the app reads after the keys, if anything
	}{
		"list":   {nil, ""},
		"last":   {slices.Repeat([]tea.KeyPressMsg{down}, 4), ""},
		"moved":  {[]tea.KeyPressMsg{enter}, "R-001 stale"},
		"same":   {[]tea.KeyPressMsg{down, enter}, "R-002"},
		"points": {[]tea.KeyPressMsg{letter('p')}, "Compare to"},
		"help":   {[]tea.KeyPressMsg{help}, ""},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				s := open(t, project, size, "Blockers")
				s.press(letter('f'))
				s.waitFor("Split loses cents")
				s.press(test.keys...)
				if test.wait != "" {
					s.waitFor(test.wait)
				}
				s.press(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
				golden.RequireEqual(t, withoutSHAs(s.last()))
			})
		}
	}
}

// marked is the row with the mark of the finding.
func (p *person) marked() string {
	p.Helper()
	var found []string
	for i := firstRow; i < p.size.height-1; i++ {
		if row := p.row(i); strings.Contains(row, " >") || strings.Contains(row, "->") {
			found = append(found, row)
		}
	}
	if len(found) != 1 {
		p.Errorf("%d rows have the mark of the finding, want one:\n%s", len(found), p.screen())
		return ""
	}
	return found[0]
}

// The fix adds a line above, so the line of the finding is the next one. For a file without changes it is
// the same.
func TestJumpToTheLineOfAFinding(t *testing.T) {
	project := reviewed(t)
	for _, size := range append(sizes, size{60, 6}) {
		for _, test := range []struct {
			downs              int
			view, file, marked string
		}{
			{0, "── R-001 stale · unified ─", "2/3 discount.go", "22 23  >        names = append(names, rule.Name)"},
			{1, "── R-002 · unified ─", "2/4 bill.go", " 8  8  >        parts[i] = total / people"},
			{2, "── R-003 stale · unified ─", "2/3 discount.go", " 7    ->    Percent int"},
		} {
			p := review(t, project, sizes[0])
			p.resize(size)
			p.press(slices.Repeat([]tea.KeyPressMsg{down}, test.downs)...)
			p.press(enter)
			p.expectRow(viewRow, test.view)
			p.expectRow(fileRow, test.file)
			contains(t, p.row(pointsRow), "Reviewed commit ", " → HEAD ")
			if got := p.marked(); got != test.marked {
				t.Errorf("%s: the line of finding %d is %q, want %q", size, test.downs+1, got, test.marked)
			}
		}
	}
}

func TestAFindingSideBySide(t *testing.T) {
	p := review(t, reviewed(t), sizes[1])
	p.press(enter, letter('s'))
	contains(t, p.screen(), "22  >        names = append(names, rule.Name)", "│ 23  >        names = append")
	p.press(escape, down, down, enter, letter('s'))
	contains(t, p.screen(), " 7 ->    Percent int", "│  7 +     Percent uint")
}

// The unified view has a row more above the line, so that it would leave the screen.
func TestTheLineOfAFindingStaysOnTheScreen(t *testing.T) {
	p := review(t, reviewed(t), size{100, 40})
	p.press(enter, letter('s'), left)
	contains(t, p.row(firstRow+21), "22  >") // the finding is below that
	contains(t, p.row(firstRow+22), "── R-001 of tips")
	p.press(letter('s'))
	contains(t, p.marked(), "22 23  >")

	// But a person can scroll away.
	p.resize(size{100, 12})
	contains(t, p.marked(), "22 23  >")
	p.press(left, letter('s'), letter('s'))
	p.expectRow(firstRow, "modified discount.go")
}

// It is the line of the reviewed commit, whatever the person does with the diff.
func TestTheMarkStaysWithTheFinding(t *testing.T) {
	p := review(t, reviewed(t), sizes[1])
	p.press(enter)
	line := p.marked()
	p.press(letter('w'))
	p.expectRow(viewRow, "── R-001 stale · unified · spaces ignored ─")
	if got := p.marked(); got != line {
		t.Errorf("without spaces the line is %q, want %q", got, line)
	}
	p.press(letter('w'))
	p.resize(sizes[0])
	if got := p.marked(); got != line {
		t.Errorf("in a smaller terminal the line is %q, want %q", got, line)
	}

	// Other points have nothing to do with the finding.
	p.press(letter('p'), escape)
	p.expectRow(viewRow, "── R-001 stale")
	p.press(letter('p'), enter, enter)
	p.expectRow(viewRow, "── unified ─")
	lacks(t, p.screen(), " >", "bill.go")
}

func TestAFindingThatNamesOnlyAFile(t *testing.T) {
	project := reviewed(t, finding(6, "Two rules", "- File: discount.go, `Names`"), finding(7, "Comments", "- File: bill.go"))
	p := review(t, project, sizes[0])
	p.press(slices.Repeat([]tea.KeyPressMsg{down}, 5)...)
	contains(t, p.screen(), "> R-006", "stale: discount.go changed")
	p.press(enter)
	p.expectRow(firstRow, "modified discount.go")
	lacks(t, p.screen(), " >")
	p.press(escape, down, enter)
	p.expectRow(firstRow, "unchanged bill.go")
	p.expectRow(firstRow+2, " 1  1   // Package bill")
}

// Of these there is no line to show. The reason is there, and enter does nothing.
func TestAFindingThatCannotBeOpened(t *testing.T) {
	p := review(t, reviewed(t), sizes[1])
	contains(t, p.screen(), "stale: old.go is gone", "no severity · no decision · no file", "stale: the finding names no file", "enter diff")
	p.press(down, down, down)
	for _, name := range []string{"> R-004", "> R-005"} {
		contains(t, p.screen(), name)
		lacks(t, p.screen(), "enter")
		p.press(enter)
		contains(t, p.screen(), name)
		p.press(down)
	}
}

func TestMoveInTheFindings(t *testing.T) {
	p := review(t, reviewed(t), sizes[0])
	for i, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{
		{up, "> R-001"}, {down, "> R-002"}, {letter('j'), "> R-003"}, {letter('k'), "> R-002"},
		{down, "> R-003"}, {down, "> R-004"}, {down, "> R-005"}, {down, "> R-005"}, {up, "> R-004"},
	} {
		p.press(step.key)
		if !strings.Contains(p.screen(), step.want) {
			t.Errorf("step %d: %q is not there:\n%s", i, step.want, p.screen())
		}
	}
	// The way back is the one that the person came, and the same finding is still chosen.
	p.press(up, up, enter)
	p.expectRow(viewRow, "── R-002 ")
	p.press(escape)
	contains(t, p.screen(), "> R-002", "↑/↓ choose")
	p.press(escape)
	contains(t, p.screen(), "Next action", "d diff", "f findings")
	p.press(letter('d'))
	p.expectRow(viewRow, "── unified ─")
	p.press(escape)
	contains(t, p.screen(), "Next action")
}

// The person chooses what the reviewed commit is compared with.
func TestChooseThePointOfTheFindings(t *testing.T) {
	project := reviewed(t)
	write(t, project, "bill.go", "// new\npackage bill\n")
	p := review(t, project, sizes[1])
	contains(t, p.screen(), "Reviewed commit ", " → HEAD ")
	lacks(t, p.screen(), "bill.go changed")

	p.press(letter('p'))
	contains(t, p.screen(), "Compare to", "From Reviewed commit", "> HEAD", "  Worktree")
	lacks(t, p.screen(), "Merge base") // it is older than the review
	p.press(escape)
	contains(t, p.screen(), "→ HEAD ", "> R-001")

	p.press(down, letter('p'), down, enter)
	contains(t, p.screen(), "→ Worktree", "> R-002", "stale: bill.go changed, and line 8 is gone or different")
	p.press(enter)
	contains(t, p.row(pointsRow), "→ Worktree")
	p.expectRow(viewRow, "── R-002 stale")
	p.press(escape, letter('p'))
	contains(t, p.screen(), "> Worktree")
}

// The footer has room for all keys that do something, also at 60 columns.
func TestTheKeysFitBesideTheFeatures(t *testing.T) {
	p := use(t, several("archive")(t), size{60, 9})
	p.press(enter)
	contains(t, p.screen(), "d diff • f findings • m metrics • esc back • ? help • q quit")
	lacks(t, p.screen(), "none") // there is more below
	p.resize(size{80, 7})
	contains(t, p.screen(), "↑/↓ scroll • d diff • f findings • m metrics • esc features • ? help • q quit")
}

func TestFindingsWithoutAReview(t *testing.T) {
	project := reviewed(t)
	write(t, project, reviewFile, "# Review\n\n- Reviewed commit: HEAD\n\n## Findings\n\nNo confirmed findings\n")
	p := review(t, project, sizes[0])
	contains(t, p.screen(), "The review has no findings")
	p.press(enter, letter('p'), down, escape)
	contains(t, p.screen(), "Next action")

	if err := os.Remove(project + "/" + reviewFile); err != nil {
		t.Fatal(err)
	}
	p.press(letter('f'))
	contains(t, p.screen(), "There is no review yet", "esc back")
	p.press(enter, letter('p'), down)
	contains(t, p.screen(), "There is no review yet")
}

func TestFindingsOfACommitThatIsGone(t *testing.T) {
	project := reviewed(t)
	write(t, project, reviewFile, "# Review\n\n- Reviewed commit: 0123456789abcdef0123456789abcdef01234567\n"+
		finding(1, "Split loses cents", "- File: bill.go:8"))
	p := review(t, project, sizes[0])
	contains(t, p.screen(), "REVIEW.md:3: there is", "no commit 0123", "stale: there is no reviewed commit")
	p.press(letter('p'), enter)
	contains(t, p.screen(), "> R-001")
}

func TestTheFindingsShowAnError(t *testing.T) {
	project := reviewed(t)
	p := use(t, project, sizes[0])
	hidden := project + "-hidden"
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	move(project, hidden)
	p.press(letter('f'))
	contains(t, p.screen(), "Error", "esc back")
	lacks(t, p.screen(), "choose")
	p.press(down, up, enter, letter('p'))
	contains(t, p.screen(), "Error")
	move(hidden, project)
	p.press(escape, letter('f'))
	contains(t, p.screen(), "> R-001")

	move(project, hidden)
	p.press(letter('p'))
	contains(t, p.screen(), "Error")
	p.press(escape)
	move(hidden, project)
	p.press(letter('f'))
	move(project, hidden)
	p.press(enter)
	contains(t, p.screen(), "Error", "esc back")
	move(hidden, project)
	p.press(escape)
	contains(t, p.screen(), "> R-001")
	p.press(enter)
	p.expectRow(viewRow, "── R-001 stale")
}

// The points come after the person went on to the diff. They must not hide the findings later.
func TestOldPointsDoNotHideTheFindings(t *testing.T) {
	p := review(t, reviewed(t), sizes[0])
	app, points := p.app.Update(letter('p'))
	if p.app = app; points == nil {
		t.Fatal("p asks for nothing")
	}
	p.press(enter)
	p.run(points)
	p.expectRow(viewRow, "── R-001 stale")
	p.press(escape)
	contains(t, p.screen(), "> R-001")
}

func TestHelpOfTheFindings(t *testing.T) {
	p := review(t, reviewed(t), sizes[1])
	p.press(help)
	contains(t, p.screen(), "Keys", "open the diff at the line of the finding")
	p.press(escape)
	contains(t, p.screen(), "> R-001")
}

func TestManyFindingsWithLongTexts(t *testing.T) {
	var more []string
	for i := range 30 {
		more = append(more, finding(i+6, strings.Repeat("料金 ", 40)+"red\x1b[31m", "- File: "+strings.Repeat("deep/", 30)+"a.go:8"))
	}
	p := review(t, reviewed(t, more...), sizes[0])
	for i := range 34 {
		p.press(down)
		contains(t, p.screen(), "stale: ")
		if i > 4 {
			contains(t, p.screen(), "red?[31m")
		}
	}
	p.press(down)
	contains(t, p.screen(), "╰")
}

func TestTheFindingsInATinyTerminal(t *testing.T) {
	p := review(t, reviewed(t), sizes[0])
	for _, tiny := range []size{{1, 1}, {5, 2}, {20, 5}, {200, 1}, {0, 0}} {
		p.send(tea.WindowSizeMsg{Width: tiny.width, Height: tiny.height})
		p.press(down, up, letter('p'), escape, enter, letter('s'), letter('w'), escape, help, help)
		p.colored()
	}
	p.resize(sizes[0])
	contains(t, p.screen(), "> R-001")
}
