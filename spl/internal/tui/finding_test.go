package tui_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/tui"
)

// undecided is the project with the review, which passes the artifact check, and a person at a terminal.
func undecided(t *testing.T, more ...string) string {
	t.Helper()
	project := reviewed(t, more...)
	atTerminal(t)
	replace(t, project, reviewFile, "- File: discount.go:22\n- Decision: PENDING\n", "- File: discount.go:22\n- Decision: PENDING\n\n"+
		"**Problem** — Two rules can share a name.\n**Impact** — The bill lists it twice.\n")
	replace(t, project, reviewFile, "currencies\n", "currencies\n\n- Decision: PENDING\n")
	commit(t, project, "docs: say more")
	return project
}

// beside opens the diff of the first finding.
func beside(t *testing.T, project string, size size) *person {
	t.Helper()
	p := review(t, project, size)
	p.press(enter)
	p.expectRow(viewRow, "── R-001 stale")
	if !strings.Contains(p.screen(), "a approve • r reject • d defer") {
		t.Fatalf("the diff has no keys for the decision:\n%s", p.screen())
	}
	return p
}

// files are the ones that the last commit changes.
func files(t *testing.T, project string) string {
	t.Helper()
	cmd, err := gitx.Command(project, "diff", "--name-only", "HEAD~1", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// hook writes a hook of the project.
func hook(t *testing.T, project, name, does string) {
	t.Helper()
	name = ".git/hooks/" + name
	write(t, project, name, "#!/bin/sh\n"+does+"\n")
	if err := os.Chmod(filepath.Join(project, name), 0o755); err != nil {
		t.Fatal(err)
	}
}

const (
	question1 = "── R-001 of tips · now "
	theLine   = "22 23  >        names = append(names, rule.Name)"
)

// Those of the review and of a decision are longer than the others, and also new each time.
var longSHA = regexp.MustCompile(`\b([0-9a-f]{40}|[0-9a-f]{10})\b`)

func TestFindingBesideItsDiffViews(t *testing.T) {
	beside(t, undecided(t), sizes[0]) // fails at once if there is no such screen
	for name, keys := range map[string][]tea.KeyPressMsg{
		"open":    nil,
		"split":   {letter('s')},
		"decided": {letter('d')},
		"whole":   {enter},
		"help":    {help},
	} {
		for _, size := range sizes {
			t.Run(name+"-"+size.String(), func(t *testing.T) {
				p := beside(t, undecided(t), size)
				p.press(keys...)
				golden.RequireEqual(t, longSHA.ReplaceAllString(withoutSHAs(p.screen()), "<SHA>"))
			})
		}
	}
}

func TestDecideAFindingFromItsDiff(t *testing.T) {
	for char, want := range map[rune][2]string{
		'a': {"docs: approve R-001 of tips", "APPROVED"},
		'r': {"docs: reject R-001 of tips", "REJECTED"},
		'd': {"docs: defer R-001 of tips", "DEFERRED"},
	} {
		t.Run(want[1], func(t *testing.T) {
			project := undecided(t)
			before := text(t, project, reviewFile)
			s := open(t, project, sizes[0], "Blockers")
			s.press(letter('f'))
			s.waitFor("Split loses cents")
			s.press(enter)
			s.waitFor("a approve")
			s.press(letter(char))
			s.waitFor("✓ " + want[0])
			screen := s.quit() // it can still be reading the review again
			contains(t, screen, "── R-001 stale · unified ─", theLine)
			lacks(t, screen, "Findings")

			if got := message(t, project); !strings.HasPrefix(got, want[0]) {
				t.Errorf("the message is %q, want %q", got, want[0])
			}
			if got := files(t, project); got != reviewFile {
				t.Errorf("the commit has %q, want only %s", got, reviewFile)
			}
			if got := text(t, project, reviewFile); got != strings.Replace(before, "PENDING", want[1], 1) {
				t.Errorf("the review is\n%s", got)
			}
		})
	}
}

// The list and the home screen know the decision when the person comes back to them.
func TestGoOnAfterADecisionInTheDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	p.press(letter('a'), escape)
	contains(t, p.screen(), "> R-001", "P1 · APPROVED · discount.go:22")
	p.press(down, down, enter)
	p.expectRow(viewRow, "── R-003 stale")
	contains(t, p.screen(), "── R-003 of tips · now REJECTED ─")
	lacks(t, p.screen(), "✓")
	p.press(letter('d'), escape, escape)
	contains(t, p.screen(), "Next action", "Decided", "docs: defer R-003 of tips (")
	contains(t, message(t, project), "docs: defer R-003 of tips")
}

// A key that is held down decides once, and another one changes the decision.
func TestDecideAgainInTheDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[0])
	p.press(letter('a'))
	first := head(t, project)
	p.press(letter('a'), letter('a'))
	if head(t, project) != first {
		t.Error("the same key decides twice")
	}
	contains(t, p.screen(), "✓ docs: approve R-001 of tips", "r reject • d defer • esc back")
	lacks(t, p.screen(), "Nothing was decided", "a approve")
	p.press(letter('d'))
	contains(t, p.screen(), "✓ docs: defer R-001 of tips", "a approve • r reject • esc back")
	contains(t, message(t, project), "docs: defer R-001 of tips")
}

// The keys decide only what is on the screen beside its diff.
func TestTheKeysOfAFindingNeedIt(t *testing.T) {
	project := undecided(t)
	keys := []tea.KeyPressMsg{letter('a'), letter('r'), letter('d')}
	before := head(t, project)
	for name, test := range map[string]struct {
		size size
		open []tea.KeyPressMsg
		want string
	}{
		"list":         {sizes[0], []tea.KeyPressMsg{letter('f')}, "> R-001"},
		"other diff":   {sizes[0], []tea.KeyPressMsg{letter('d')}, "── unified"},
		"other points": {sizes[0], []tea.KeyPressMsg{letter('f'), enter, letter('p'), enter, enter}, "── unified"},
		"points":       {sizes[0], []tea.KeyPressMsg{letter('f'), enter, letter('p')}, "Compare from"},
		"search":       {sizes[0], []tea.KeyPressMsg{letter('f'), enter, letter('/')}, "/ard"},
		"help":         {sizes[0], []tea.KeyPressMsg{letter('f'), enter, help}, "Keys"},
		"low":          {size{60, 12}, []tea.KeyPressMsg{letter('f'), enter}, "── R-001 stale"},
	} {
		t.Run(name, func(t *testing.T) {
			p := use(t, project, test.size)
			p.press(test.open...)
			p.press(keys...)
			contains(t, p.screen(), test.want)
			lacks(t, p.screen(), "✓", "Nothing was decided")
			if head(t, project) != before {
				t.Fatalf("it commits %q", message(t, project))
			}
		})
	}
}

// All of the file that gets into the commit is one key away, also in a terminal with no room beside the diff.
func TestReadTheWholeFinding(t *testing.T) {
	for _, size := range []size{sizes[0], {60, 12}} {
		t.Run(size.String(), func(t *testing.T) {
			project := undecided(t)
			p := review(t, project, size)
			p.press(enter, down, down)
			before := p.screen()
			p.press(enter)
			contains(t, p.screen(), "R-001 of tips · now PENDING", "a approve • r reject • d defer • esc back")
			lacks(t, p.screen(), "── R-001 stale")
			p.press(start)
			contains(t, p.screen(), "# Review")
			p.press(end)
			contains(t, p.screen(), "### R-005")
			p.press(escape)
			if got := p.screen(); got != before {
				t.Errorf("after esc the diff is\n%s\nwant\n%s", got, before)
			}
			p.press(enter, letter('r'))
			contains(t, p.screen(), "── R-001 stale")
			contains(t, message(t, project), "docs: reject R-001 of tips")
			p.press(escape)
			contains(t, p.screen(), "> R-001", "P1 · REJECTED")
		})
	}
}

// Nobody has seen the new text yet, so no key decides until enter.
func TestAFindingThatChangedBesideItsDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	before := head(t, project)
	replace(t, project, reviewFile, "Two rules can share a name.", "Something else.")
	p.press(letter('a'), letter('a'), letter('r'), letter('d'))
	p.expectRow(viewRow, "── R-001 stale")
	contains(t, p.screen(), "Nothing was decided", "changed since it was shown", "enter decide on the new version", " more ─")
	lacks(t, p.screen(), more) // enter does something else now
	if head(t, project) != before {
		t.Fatalf("it commits %q", message(t, project))
	}
	p.press(enter)
	p.expectRow(viewRow, "── R-001 stale")
	contains(t, p.screen(), question1+"PENDING", "### R-001", "Something else.", "a approve")
	p.press(letter('a'))
	contains(t, message(t, project), "docs: approve R-001 of tips")
}

func TestARefusedDecisionBesideTheDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[0])
	t.Setenv("PL_TASK", "T01")
	p.press(letter('d'))
	p.expectRow(viewRow, "── R-001 stale")
	contains(t, p.screen(), "Nothing was decided", "PL_TASK is set", "a approve", theLine)
	contains(t, text(t, project, reviewFile), "- Decision: PENDING\n")
	p.press(escape)
	contains(t, p.screen(), "> R-001", "P1 · PENDING")
}

// The decision is in Git, and the person sees what is left to do.
func TestAProblemAfterADecisionBesideTheDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	hook(t, project, "reference-transaction", `[ "$1" != committed ] || touch .git/index.lock`)
	p.press(letter('a'))
	contains(t, message(t, project), "docs: approve R-001 of tips")
	contains(t, p.screen(), "✓ docs: approve R-001 of tips", "✗ the index still has the old text")
	lacks(t, p.screen(), "Nothing was decided")
}

// The review names no decision for it, so there is nothing to change. The diff is still there.
func TestAFindingWithoutADecision(t *testing.T) {
	project := reviewed(t, finding(6, "Comments", "- File: bill.go:8"))
	atTerminal(t)
	p := review(t, project, sizes[0])
	p.press(down, down, down, down, down, enter)
	p.expectRow(viewRow, "── R-006")
	contains(t, p.screen(), "Error", "R-006 has", `no line "- Decision:"`, "esc back")
	lacks(t, p.screen(), "a approve")
	before := head(t, project)
	p.press(letter('a'), letter('d'))
	p.expectRow(viewRow, "── R-006")
	if head(t, project) != before {
		t.Errorf("it commits %q", message(t, project))
	}
}

// While spl writes, only Ctrl+C does something: it takes the decision back and quits.
func TestQuittingDuringADecisionBesideTheDiff(t *testing.T) {
	project := undecided(t)
	before := text(t, project, reviewFile)
	p := beside(t, project, sizes[0])
	hook(t, project, "pre-commit", "sleep 60")
	writing := p.start(letter('a'))
	for _, key := range []tea.KeyPressMsg{letter('q'), letter('d'), escape, enter, letter('p')} {
		if _, cmd := p.app.Update(key); cmd != nil {
			t.Errorf("%s does something while spl writes", key)
		}
	}
	contains(t, p.screen(), "Writing the decision", "ctrl+c take it back and quit", theLine)
	p.press(ctrlC)
	_, cmd := p.app.Update(writing())
	if cmd == nil {
		t.Fatal("it does not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("it does not quit")
	}
	if got := text(t, project, reviewFile); got != before {
		t.Errorf("the review is\n%s", got)
	}
}

// The points that the person asked for before the decision come too late, and do not hide what became of it.
func TestOldPointsDoNotHideTheDecision(t *testing.T) {
	p := beside(t, undecided(t), sizes[0])
	points := p.start(letter('p'))
	p.press(letter('a'))
	p.run(points)
	p.expectRow(viewRow, "── R-001 stale")
	contains(t, p.screen(), "✓ docs: approve R-001 of tips")
}

// The finding is under its diff only where both have room, and stays at its title.
func TestTheFindingInEachTerminal(t *testing.T) {
	p := beside(t, undecided(t), sizes[0])
	for _, size := range []size{{1, 1}, {5, 2}, {20, 5}, {200, 1}, {60, 15}, {60, 16}, {100, 17}, {30, 200}, {60, 20}} {
		p.resize(size)
		p.press(letter('x'), down, up, enter, end, escape, help, help)
		if size.width >= 60 && size.height > 4 { // a smaller one cuts the lines
			p.screen()
		}
		shown := strings.Contains(p.colored(), "R-001 of tips")
		if shown != (size.height >= 16) {
			t.Errorf("in a terminal of %s the finding is there: %v", size, shown)
		}
	}
	contains(t, p.row(12), question1+"PENDING")
	contains(t, p.row(13), "### R-001")
}

// It is the same for the screen with the whole review.
func TestOldPointsDoNotHideTheReview(t *testing.T) {
	p := beside(t, undecided(t), sizes[0])
	points := p.start(letter('p'))
	p.press(enter)
	p.run(points)
	contains(t, p.screen(), "R-001 of tips · now PENDING", "### R-002")
	p.press(escape)
	p.expectRow(viewRow, "── R-001 stale")
}

// Somebody opens the finding again while spl commits, so the same value is a decision again.
func TestAFindingThatIsOpenAgainAfterItsDecision(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	hook(t, project, "reference-transaction", `[ "$1" != committed ] || sed -i.old "0,/^- Decision: APPROVED/s//- Decision: PENDING/" `+reviewFile)
	p.press(letter('a'))
	contains(t, p.screen(), "✓ docs: approve R-001 of tips", "- Decision: PENDING", "a approve • r reject • d defer")
}

// The next decision has the whole screen, also after the small one beside a diff.
func TestTheNextDecisionAfterAFinding(t *testing.T) {
	project := undecided(t)
	replace(t, project, planFile, "- Status: APPROVED", "- Status: PROPOSED")
	p := beside(t, project, sizes[1])
	p.press(escape, escape)
	contains(t, p.screen(), "enter opens the decision")
	p.press(enter)
	contains(t, p.screen(), "the plan of tips · now PROPOSED")
}

// Without a finding there is no review to show, also if one was open before.
func TestEnterInADiffWithoutAFinding(t *testing.T) {
	p := beside(t, undecided(t), sizes[0])
	p.press(letter('p'), enter, enter)
	p.expectRow(viewRow, "── unified")
	p.press(enter)
	p.expectRow(viewRow, "── unified")
	p.press(escape, escape, letter('d'), enter)
	p.expectRow(viewRow, "── unified")
}

// The commit has the whole file, so a line above the finding says what else is in it. The finding stays in view.
func TestTheDiffSaysWhatElseTheDecisionCommits(t *testing.T) {
	for _, size := range sizes {
		t.Run(size.String(), func(t *testing.T) {
			project := undecided(t)
			replace(t, project, reviewFile, "- Severity: P3", "- Severity: P2")
			p := beside(t, project, size)
			contains(t, p.screen(), question1+"PENDING", "Also commits: R-003", "### R-001", "a approve")
			p.press(enter)
			contains(t, p.screen(), "Also commits: R-003", "### R-001")
			p.press(escape, letter('a'))
			contains(t, p.screen(), "✓ docs: approve R-001 of tips", "### R-001")
			lacks(t, p.screen(), "Also commits")
		})
	}
}

// theirs is the commit of somebody else.
const theirs = "docs: theirs"

// Somebody else commits the review, and the file on the disk does not have that. A second key would take it back.
func TestADecisionThatTakesACommitBack(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	ours := text(t, project, reviewFile)
	replace(t, project, reviewFile, "- Severity: P3", "- Severity: P2")
	commit(t, project, theirs)
	write(t, project, reviewFile, ours)
	p.press(letter('a'), letter('a'), letter('r'))
	contains(t, message(t, project), theirs)
	contains(t, p.screen(), "Nothing was decided", "there is another commit of it", "Also commits: R-003", "enter decide on the new version")
	p.press(enter)
	contains(t, p.screen(), "### R-001", "Also commits: R-003", "a approve")
	p.press(letter('a'))
	contains(t, message(t, project), "docs: approve R-001 of tips")
}

// If what somebody else commits is another decision, the old file would take that back, and the person has to look first.
func TestADecisionThatTakesAnotherOneBack(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	ours := text(t, project, reviewFile)
	replace(t, project, reviewFile, "- Decision: REJECTED", "- Decision: APPROVED")
	commit(t, project, theirs)
	write(t, project, reviewFile, ours)
	p.press(letter('a'), enter, letter('a'))
	contains(t, message(t, project), theirs)
	contains(t, p.screen(), "R-003 is REJECTED, and the last commit does not have that")
}

// swapped gives the first two findings the ID of each other, in a commit, so that no decision of them is a new one.
func swapped(t *testing.T, project string) {
	t.Helper()
	changed := strings.NewReplacer("### R-001", "### R-002", "### R-002", "### R-001").Replace(text(t, project, reviewFile))
	write(t, project, reviewFile, changed)
	commit(t, project, "docs: other IDs")
}

const another = "has another finding R-001 now"

// The diff on the screen is the one of the finding that the person chose, and never stands above another one.
func TestAFindingWithTheIDOfAnother(t *testing.T) {
	project := undecided(t)
	p := review(t, project, sizes[1])
	swapped(t, project)
	before := head(t, project)
	p.press(enter)
	p.expectRow(viewRow, "── R-001 stale")
	contains(t, p.screen(), another, "Split loses cents", "esc back")
	lacks(t, p.screen(), "a approve", "### R-001", "· now ") // that is the value of the other one
	p.press(letter('a'), letter('r'), letter('d'))
	if head(t, project) != before {
		t.Fatalf("it commits %q", message(t, project))
	}
	p.press(enter)
	contains(t, p.screen(), another)
	p.press(escape, escape)
	contains(t, p.screen(), "> R-002 — Names has", "  R-001 — Split loses cents")
	p.press(enter)
	contains(t, p.screen(), "── R-002 of tips · now PENDING", "### R-002 — Names has", "a approve")
}

func TestAFindingThatGetsAnotherIDBesideItsDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[1])
	swapped(t, project)
	before := head(t, project)
	p.press(letter('a'), enter, letter('a'), escape, letter('a'))
	contains(t, p.screen(), another)
	if head(t, project) != before {
		t.Fatalf("it commits %q", message(t, project))
	}
	p.press(escape)
	contains(t, p.screen(), "> R-002 — Names has")
}

func TestARefusalAfterADecisionInTheDiff(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[0])
	p.press(letter('a'))
	t.Setenv("PL_TASK", "T01")
	p.press(letter('d'))
	contains(t, p.screen(), "Nothing was decided", question1+"APPROVED", "a approve • r reject • d defer")
	lacks(t, p.screen(), "✓")
}

func TestScrollAnErrorOfTheWholeReview(t *testing.T) {
	project := reviewed(t, finding(6, "Comments", "- File: bill.go:8"))
	p := review(t, project, sizes[0])
	p.press(down, down, down, down, down, enter)
	p.resize(size{60, 4})
	p.press(enter)
	contains(t, p.screen(), "╭─ Error", "↑/↓ scroll")
	p.press(down, down)
	contains(t, p.screen(), "╰")
	lacks(t, p.screen(), "╭─ Error")
}

// The value is the text of somebody, and can have what a terminal would obey.
func TestTheTitleOfAFindingDoesNoHarm(t *testing.T) {
	project := undecided(t)
	replace(t, project, reviewFile, "- Decision: PENDING", "- Decision: \x1b[2JPENDING")
	p := beside(t, project, sizes[1])
	contains(t, p.screen(), question1+"?[2JPENDING")
	if strings.Contains(p.colored(), "\x1b[2J") {
		t.Error("the terminal gets it as it is")
	}
	p.press(enter)
	contains(t, p.screen(), "R-001 of tips · now ?[2JPENDING")

	// So can the name of the feature.
	other := strings.Replace(reviewFile, "tips", "ti\x1b[2Jps", 1)
	write(t, project, other, text(t, project, reviewFile))
	commit(t, project, "docs: another feature")
	p = &person{t, tui.Decide(project, other, "R-001", "APPROVED"), sizes[0]}
	p.resize(sizes[0])
	p.run(p.app.Init())
	contains(t, p.screen(), "R-001 of ti?[2Jps · now")
	if strings.Contains(p.colored(), "\x1b[2J") {
		t.Error("the terminal gets the name as it is")
	}
}

// more says that the finding goes on below its panel.
const more = " enter: more ─"

func TestTheFindingSaysThatItGoesOn(t *testing.T) {
	project := undecided(t)
	for size, goesOn := range map[size]bool{{60, 16}: true, {60, 20}: true, {60, 22}: true, {80, 24}: false, {60, 32}: false, {120, 40}: false} {
		p := beside(t, project, size)
		if got := strings.Contains(p.screen(), more); got != goesOn {
			t.Errorf("in a terminal of %s it says that the finding goes on: %v\n%s", size, got, p.screen())
		}
	}
	// It also says so with what became of a decision.
	p := beside(t, project, sizes[0])
	p.press(letter('d'))
	contains(t, p.screen(), "✓ docs: defer R-001 of tips (", more)

	// The one in the template does not fit in 80 columns and 24 lines.
	replace(t, project, reviewFile, "- Severity: P1\n", "- Severity: P1\n- Confidence: High\n- Requirement: AC-01\n")
	contains(t, beside(t, project, size{80, 24}).screen(), more)
}

// The panel starts at the finding, also if less than a panel comes after it.
func TestTheLastFindingStartsAtItsTitle(t *testing.T) {
	for _, size := range sizes {
		project := undecided(t, finding(6, "Comments", "- File: bill.go:8", "- Decision: PENDING"))
		p := review(t, project, size)
		p.press(down, down, down, down, down, enter)
		title := size.height*2/3 - 1
		contains(t, p.row(title), "── R-006 of tips")
		contains(t, p.row(title+1), "### R-006 — Comments")
		p.press(enter, end, escape)
		contains(t, p.row(title+1), "### R-006 — Comments")
		p.press(letter('a'))
		contains(t, p.row(title+1), "### R-006 — Comments")
	}
}

func TestTheKeysOfAFindingAfterASearch(t *testing.T) {
	project := undecided(t)
	p := beside(t, project, sizes[0])
	p.search("names")
	contains(t, p.screen(), "a/r/d decide • n/N ", " • esc back • ? help • q quit")
	p.press(letter('r'))
	contains(t, message(t, project), "docs: reject R-001 of tips")
	contains(t, p.screen(), "a/d decide • n/N ")
	p.resize(sizes[1])
	contains(t, p.screen(), "a approve • d defer • n/N ", " • / search • esc back")
}

const narrow = 20

func TestALongErrorBesideTheDiff(t *testing.T) {
	project := reviewed(t, finding(6, "Comments", "- File: bill.go:8"))
	p := review(t, project, sizes[0])
	p.press(down, down, down, down, down, enter)
	p.resize(size{narrow, 16})
	contains(t, p.screen(), "╭─ Error", more)
	lacks(t, p.screen(), "╰")
}
