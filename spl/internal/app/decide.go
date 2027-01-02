package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/diffs"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// Question is something that a person decides, with the files that the decision commits, as they are shown for it.
type Question struct {
	What    string // "the plan of tips", for example
	Value   string // the one of now
	Note    string // what the person has to know before, or empty
	Choices []Choice
	Files   []ShownFile // the first one has the decision
	// Besides is what else the commit changes in a file with many findings or learnings, or empty.
	Besides string
	Title   string // of the finding or the learning
	// Changes are what is new in the first file, if the decision is about that and not about a value in it.
	Changes []Hunk
	// Since is what changed in the files since a session of a loop that was killed and looks at it only after this decision, or
	// in PROJECT.md since the person approved it.
	Since []SinceSession
	// Settings are the ones of PROJECT.md that a person looks at first, or nil if it is about another file.
	Settings []Setting

	root, of string
	feature  string // its directory, and empty for what all features share
	oldPlan  bool   // the requirements have an approved plan already
	asked    bool   // the requirements have a criterion, or it is about something else
	before   string // the text of the first file in the last commit, if Changes or Besides are about that
}

// SinceSession is what changed in a file since a session began or since an approval, whoever did that.
type SinceSession struct {
	Title string // the file and since when
	Hunks []Hunk
}

// Choice is a value that a person can give.
type Choice struct {
	Value       string // PROPOSED asks for changes
	NeedsReason bool
}

// ShownFile is a file as the person sees it.
type ShownFile struct {
	Name string // from the root of the project
	Text string
	Line int // the one with the decision, or 0
	// Start is the line where the part begins that the decision is about. It is 1 if that is the whole file.
	Start int
	End   int // the last line of that part with a text, or 0 if it goes on to the end of the file
}

// SameAs says if a person sees the same in both, so that a key can still be about what they saw.
func (q *Question) SameAs(other *Question) bool {
	return slices.Equal(q.Files, other.Files) && q.before == other.before
}

// Lines has the lines of the text as they can be on a screen.
func (f ShownFile) Lines() []string {
	text := strings.ReplaceAll(f.Text, "\r\n", "\n")
	return strings.Split(VisibleLines(strings.TrimSuffix(text, "\n")), "\n")
}

// Decided is a decision that is in Git.
type Decided struct {
	What  string // "approve the plan of tips", for example
	Value string
	SHA   string
	// Problem is what went wrong after the commit, and what the person has to do. It is empty if nothing did.
	Problem string
}

// The values that a person gives.
const (
	Approved = "APPROVED"
	Rejected = "REJECTED"
	Deferred = "DEFERRED"
	Proposed = "PROPOSED" // asks for changes
)

// verbs say what a value does, in the subject of the commit.
var verbs = map[string]string{
	Approved: "approve", Rejected: "reject", Deferred: "defer", Proposed: "request changes to",
}

// The files with the decisions about a feature. artifacts.Decisions knows the same.
const (
	projectName      = "PROJECT.md" // for all of them
	requirementsName = "REQUIREMENTS.md"
	planName         = "PLAN.md"
	tasksName        = "TASKS.md"
	reviewName       = "REVIEW.md"
)

// ErrChanged says that a file is not as it was shown, so nothing was decided.
var ErrChanged = errors.New("changed since it was shown")

// MayDecide is an error unless a person can have pressed the key. No setting turns this off.
func MayDecide() error {
	for _, name := range []string{"PL_TASK", "PL_STAGE"} {
		if _, set := os.LookupEnv(name); set {
			return fmt.Errorf("%s is set, so this is a session of an agent. Only a person decides", name)
		}
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("the input is no terminal. Only a person decides, with a key")
	}
	return nil
}

// ReadQuestion reads what a person decides in a file: its Status, or the finding or learning with this ID. The file is
// relative to the root of the project that has the directory.
func ReadQuestion(ctx context.Context, directory, file, of string) (*Question, error) {
	root, err := rootOf(ctx, directory)
	if err != nil {
		return nil, err
	}
	if file, err = placeOf(root, file); err != nil {
		return nil, err
	}
	// The decision would be a commit on top of it.
	unknown, err := nothingUnseen(ctx, root)
	if err != nil {
		return nil, err
	}
	var killed []workflow.Killed
	locked, err := gitx.Repository{Root: root}.Locked()
	if err == nil && !locked {
		killed, err = nothingWaits(root, file)
	}
	if err != nil {
		return nil, err
	}
	q := &Question{root: root, of: of, asked: true}
	if err := q.read(file); err != nil {
		return nil, err
	}
	if locked { // a person can read the question, and the key waits for the end of the session
		return q, nil
	}
	if err := q.aboutTheKilled(killed); err != nil {
		return nil, err
	}
	if err := q.aboutTheApproved(); err != nil {
		return nil, err
	}
	return q, q.aboutTheLastSession(ctx, unknown)
}

// nothingWaits is an error while the loop waits for a person to look at a session, because a decision is a commit on top,
// and the loop would take that for the look. It returns the sessions at which the loop looks only after a decision about this
// file.
func nothingWaits(root, file string) ([]workflow.Killed, error) {
	waiting, err := (&workflow.Service{Root: root}).Waiting(file)
	if err == nil && waiting.Reason != "" {
		err = errors.New(waiting.Reason)
	}
	return waiting.Killed, err
}

// aboutTheKilled shows what nobody has looked at yet and the decision commits or approves.
func (q *Question) aboutTheKilled(sessions []workflow.Killed) error {
	repository := gitx.Repository{Root: q.root}
	for _, one := range slices.Backward(sessions) {
		q.notes(one.Note)
	}
	for _, one := range sessions {
		if there, err := repository.Exists(one.Before); err != nil || !there {
			return err // the note says it
		}
		for _, file := range q.Files {
			before, _, err := repository.File(one.Before, file.Name)
			if err != nil {
				return err
			}
			hunks, err := diffs.CompareTexts(q.root, file.Name, before, file.Text)
			if err != nil {
				return err
			}
			if len(hunks) > 0 {
				q.Since = append(q.Since, SinceSession{file.Name + " since " + one.Session + " began", newHunks(hunks)})
			}
		}
	}
	return nil
}

// aboutTheLastSession adds to the note what a person has to know of the session that can have written the file. What spl
// does not know about its commits is unknown.
func (q *Question) aboutTheLastSession(ctx context.Context, unknown string) error {
	_, head, err := gitx.Repository{Root: q.root}.Head()
	if err != nil {
		return err
	}
	said := unknown
	if said == "" {
		if said, err = lastStage(ctx, q.root, head); err != nil {
			said = noLastStage(err)
		}
	}
	if said != "" {
		approved, err := q.approvedProject()
		if err != nil {
			return err
		}
		if approved != "" && approved != q.Files[0].Text {
			said = strings.TrimSuffix(said, ".") + ". " + takesItBack(q.Files[0].Name)
		}
	}
	q.notes(said)
	return nil
}

// notes puts this before the rest of the note.
func (q *Question) notes(said string) {
	if said != "" {
		q.Note = strings.TrimSpace(strings.TrimSuffix(Visible(said), ".") + ". " + q.Note)
	}
}

func (q *Question) read(file string) error {
	names, err := q.about(file)
	if err != nil {
		return err
	}
	for _, name := range names {
		text, err := readRegular(q.root, name)
		if err != nil {
			return err
		}
		q.Files = append(q.Files, ShownFile{Name: name, Text: text, Start: 1})
	}
	if q.isAboutTasks() {
		return q.aboutTheTasks()
	}
	now, err := artifacts.DecisionIn(file, q.Files[0].Text, q.of)
	if err != nil {
		return err
	}
	q.Value, q.Files[0].Line = oneLine(now.Value), now.Line
	if q.of != wholeFile {
		q.Files[0].Start, q.Files[0].End, q.Title = headingAbove(q.Files[0]), lastText(q.Files[0], now.End), now.Title
		if err := q.aboutTheRest(); err != nil {
			return err
		}
	}
	if path.Base(file) == requirementsName {
		q.aboutThePlan()
	}
	if q.What == projectName {
		return q.aboutTheProject()
	}
	return nil
}

// CanDecide is an error if there is no such question, or if the value is none of its choices.
func CanDecide(ctx context.Context, directory, file, of, value string) error {
	q, err := ReadQuestion(ctx, directory, file, of)
	if err != nil {
		return err
	}
	_, err = q.choice(value)
	return err
}

// choice is the one with this value.
func (q *Question) choice(value string) (Choice, error) {
	var values []string
	for _, one := range q.Choices {
		if one.Value == value {
			return one, nil
		}
		values = append(values, one.Value)
	}
	return Choice{}, fmt.Errorf("%s cannot be %s: use %s", q.What, value, strings.Join(values, ", "))
}

// headingAbove is the line with the title of the finding or learning that has the decision.
func headingAbove(file ShownFile) int {
	lines := file.Lines()
	for line := file.Line; line > 1; line-- {
		if strings.HasPrefix(lines[line-1], "##") {
			return line
		}
	}
	return 1
}

// lastText is the last line up to this one that is not empty.
func lastText(file ShownFile, line int) int {
	lines := file.Lines()
	for line > file.Line && strings.TrimSpace(lines[line-1]) == "" {
		line--
	}
	return line
}

// placeOf is the file from the root of the project, without links in its directory, as Git knows it.
func placeOf(root, file string) (string, error) {
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	directory, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return "", noFile(strings.TrimPrefix(file, root+"/"))
	}
	name, err := filepath.Rel(root, filepath.Join(directory, filepath.Base(file)))
	if err != nil || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%s is outside of the project", file)
	}
	return name, nil
}

func noFile(name string) error {
	return fmt.Errorf("there is no file %s (path from the root of the repository)", name)
}

// readRegular does not follow a link, because the decision would replace it.
func readRegular(root, name string) (string, error) {
	info, err := os.Lstat(filepath.Join(root, name))
	if err != nil {
		return "", noFile(name)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is no regular file", name)
	}
	text, err := os.ReadFile(filepath.Join(root, name))
	return string(text), err
}

// about finds out what the file is, and has the files that belong to a decision in it.
func (q *Question) about(file string) (names []string, err error) {
	withReasons := []Choice{{Approved, false}, {Proposed, true}, {Rejected, true}}
	each := []Choice{{Approved, false}, {Rejected, false}, {Deferred, false}}
	projectFile, learnings := sharedFiles(q.root)
	switch file {
	case projectFile:
		q.What, q.Choices = projectName, []Choice{{Approved, false}}
		return []string{file}, nil
	case learnings:
		q.What, q.Choices = q.of, each
		return []string{file}, nil
	}
	directory := path.Dir(file)
	name := path.Base(directory)
	if directory == "." { // the root is no feature
		return nil, notDecided(file)
	}
	q.feature = directory
	switch path.Base(file) {
	case requirementsName:
		q.What, q.Choices = "the requirements of "+name, withReasons
	case planName:
		q.What, q.Choices = "the plan of "+name, withReasons
		return []string{file, directory + "/" + tasksName}, nil // the loop needs both
	case tasksName:
		q.Choices = []Choice{{Approved, false}}
	case reviewName:
		q.What, q.Choices = q.of+" of "+name, each
	default:
		return nil, notDecided(file)
	}
	return []string{file}, nil
}

func notDecided(file string) error { return fmt.Errorf("%s has nothing that a person decides", file) }

// sharedFiles are PROJECT.md and the one with the learnings, from the root, and empty if the project does not say it.
func sharedFiles(root string) (projectFile, learnings string) {
	found, err := project.Find(root)
	if err != nil {
		return "", ""
	}
	if projectFile, err = placeOf(root, found.Dir+"/PROJECT.md"); err != nil {
		projectFile = ""
	}
	setting, err := found.Setting("Learnings")
	if err != nil {
		return projectFile, ""
	}
	if learnings, err = placeOf(root, setting); err != nil {
		learnings = ""
	}
	return projectFile, learnings
}

// aboutThePlan finds out what matters for a decision about the requirements.
func (q *Question) aboutThePlan() {
	q.asked = len(artifacts.CriteriaIn(q.Files[0].Name, q.Files[0].Text)) > 0
	plan := q.feature + "/" + planName
	text, err := readRegular(q.root, plan)
	if err != nil {
		return // there is none yet
	}
	if status, err := artifacts.DecisionIn(plan, text, q.of); err == nil && status.Value == Approved {
		q.oldPlan = true
		q.Note = plan + " is still APPROVED, and its open tasks go on after this. If it has to be another plan, ask for changes to it too"
	}
}

// InConversation says what a decision leads to while an agent waits for it.
func (q *Question) InConversation() {
	if q.oldPlan {
		q.Note = q.feature + "/" + planName + " is still APPROVED. After your approval the agent plans again and replaces it"
	}
}

// Decide writes the decision and commits the files of the question, if they are still as they were shown. Otherwise
// nothing changes.
func (q *Question) Decide(ctx context.Context, value, reason string) (*Decided, error) {
	if err := MayDecide(); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(VisibleLines(strings.ReplaceAll(reason, "\r\n", "\n")))
	if err := q.allows(value, reason); err != nil {
		return nil, err
	}
	text, err := q.with(value)
	if err != nil {
		return nil, err
	}
	if err := q.canCommit(ctx, text); err != nil {
		return nil, err
	}
	what := verbs[value] + " " + Visible(q.What)
	sha, err := q.commit(ctx, text, "docs: "+what+q.body(value, reason))
	if sha == "" {
		return nil, err
	}
	decided := &Decided{What: what, Value: value, SHA: sha}
	if err != nil {
		decided.Problem = err.Error()
	} else if q.What == projectName {
		decided.Problem = q.leftToCommit()
	}
	return decided, nil
}

// with is the text of the file with the decision after it.
func (q *Question) with(value string) (string, error) {
	if q.isAboutTasks() { // their approval is only the commit
		return q.Files[0].Text, nil
	}
	return artifacts.Decide(q.Files[0].Name, q.Files[0].Text, q.of, value)
}

func (q *Question) allows(value, reason string) error {
	choice, err := q.choice(value)
	switch {
	case err != nil:
		return err
	case choice.NeedsReason && reason == "":
		return fmt.Errorf("to %s %s needs a reason", verbs[value], q.What)
	case value == Approved && !q.asked:
		return fmt.Errorf("%s has no acceptance criteria yet, so there is nothing to approve", q.Files[0].Name)
	}
	return nil
}

func (q *Question) names() []string {
	var names []string
	for _, file := range q.Files {
		names = append(names, file.Name)
	}
	return names
}

func (q *Question) contents() []gitx.Content {
	var contents []gitx.Content
	for _, file := range q.Files {
		contents = append(contents, gitx.Content{Name: file.Name, Text: file.Text})
	}
	return contents
}

// canCommit finds what stops a commit of these files before anything is written.
func (q *Question) canCommit(ctx context.Context, text string) error {
	if err := q.unchanged(q.Files[0].Text); err != nil {
		return err
	}
	repository, names := gitx.Repository{Root: q.root}, q.names()
	locked, err := repository.Locked()
	if err != nil {
		return err
	}
	if locked {
		return errors.New("a loop is running, or a session that outlived it. Decide after its end")
	}
	if _, err := nothingUnseen(ctx, q.root); err != nil {
		return err
	}
	if err := takesADecision(repository, names[0], names, func(file string) bool { return slices.Contains(names, file) }); err != nil {
		return err
	}
	if text != q.Files[0].Text {
		return nil
	}
	differ, err := repository.Differ(names)
	switch {
	case err != nil || differ:
		return err
	case q.Value == Proposed:
		return errors.New("this version is as in the last commit, so there is nothing to send back. " +
			"Reject it instead: that takes a reason too, and leads to a new version")
	}
	return fmt.Errorf("this version is as in the last commit, and %s already", q.Value)
}

// takesADecision is an error if the last commit is no place for one about this file, which commits all of these. Other files that are staged would
// be in its way, but not those that belong to it.
func takesADecision(repository gitx.Repository, about string, names []string, belongs func(file string) bool) error {
	branch, _, err := repository.Head()
	if err != nil {
		return err
	}
	if branch == "" {
		return errors.New("HEAD is on no branch, so the commit would get lost. Go back to one first")
	}
	staged, err := repository.Staged()
	if err != nil {
		return err
	}
	if staged = slices.DeleteFunc(staged, belongs); len(staged) > 0 {
		return fmt.Errorf("other files are staged: %s. Commit them, or take them back with git restore --staged",
			strings.Join(staged, ", "))
	}
	if _, err := nothingWaits(repository.Root, about); err != nil {
		return err
	}
	return repository.CanCommit(names)
}

// unchanged compares the files with what the person saw. The one with the decision can have another text by now.
func (q *Question) unchanged(first string) error {
	if err := q.isStill(q.Files[0].Name, first); err != nil {
		return err
	}
	for _, file := range q.Files[1:] {
		if err := q.isStill(file.Name, file.Text); err != nil {
			return err
		}
	}
	return q.isStillBefore()
}

func (q *Question) isStill(name, text string) error {
	now, err := readRegular(q.root, name)
	if err != nil {
		return fmt.Errorf("%s %w: %v", name, ErrChanged, err)
	}
	if now != text {
		return fmt.Errorf("%s %w", name, ErrChanged)
	}
	return nil
}

// body is the rest of the message. A reason is quoted, so no line in it counts as a trailer.
func (q *Question) body(value, reason string) string {
	text := ""
	if reason != "" {
		text = "\n\n> " + strings.ReplaceAll(strings.ReplaceAll(reason, "\n", "\n> "), "\n> \n", "\n>\n")
	}
	if value == Proposed {
		text += "\n\n" + artifacts.ChangesRequested + ": " + Visible(q.Files[0].Name)
	}
	if q.isAboutTasks() {
		text += "\n\n" + artifacts.FixesApproved + ": " + Visible(q.Files[0].Name)
	}
	return text + "\n"
}

// commit writes the text if it is another one, checks the artifacts and commits what was shown, whatever somebody saves
// from then on. If it returns no SHA, the file is as before. With one, an error is about something after the commit.
func (q *Question) commit(ctx context.Context, text, message string) (string, error) {
	framework, err := FrameworkDir()
	if err = errors.Join(err, ctx.Err()); err != nil {
		return "", err
	}
	writes := text != q.Files[0].Text
	if writes {
		if err := q.write(text, func() error { return q.unchanged(q.Files[0].Text) }); err != nil {
			return "", err
		}
	}
	sha, err := "", checkArtifacts(ctx, framework, q.root, q.feature)
	if err == nil {
		sha, err = q.commitUnchanged(ctx, text, message)
	}
	if sha == "" && writes {
		err = errors.Join(err, q.restore(text))
	}
	return sha, err
}

// commitUnchanged looks at the files a last time. What somebody else commits after that is not taken back, because the
// commit has to follow the one that was the last before this look.
func (q *Question) commitUnchanged(ctx context.Context, text, message string) (string, error) {
	repository := gitx.Repository{Root: q.root}
	_, parent, err := repository.Head()
	if err != nil {
		return "", err
	}
	if err := q.unchanged(text); err != nil {
		return "", err
	}
	contents := q.contents()
	contents[0].Text = text
	return repository.Commit(ctx, parent, message, contents)
}

// ErrHalf means that a decision did not get into Git and could not be taken out of the file either.
var ErrHalf = errors.New("so the decision can still be in it, without a commit")

// restore takes the decision back. What somebody else has saved in the meantime stays.
func (q *Question) restore(written string) error {
	name := q.Files[0].Name
	now, err := readRegular(q.root, name)
	before := q.Files[0].Text
	if err == nil && now != written {
		before, err = artifacts.Decide(name, now, q.of, q.Value)
	}
	if err == nil {
		err = q.write(before, func() error { return q.isStill(name, now) })
	}
	if err != nil {
		return fmt.Errorf("%s stays as it is, %w: %w", name, ErrHalf, err)
	}
	return nil
}

// checkArtifacts runs scripts/artifacts.sh of the framework. The problems that it finds are the error.
func checkArtifacts(ctx context.Context, framework, root, feature string) error {
	var args []string
	if feature != "" {
		args = append(args, feature)
	}
	cmd := exec.CommandContext(ctx, filepath.Join(framework, "scripts", "artifacts.sh"), args...)
	cmd.Dir = root
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if text := strings.TrimSpace(string(out)); err != nil && text != "" {
		return errors.New(text)
	}
	if err != nil {
		return fmt.Errorf("artifacts.sh: %w", errors.Join(context.Cause(ctx), err))
	}
	return nil
}

// write puts another text in the place of the file with the decision, all at once. It looks a last time before that.
func (q *Question) write(text string, last func() error) error {
	return replaceFile(filepath.Join(q.root, q.Files[0].Name), text, last)
}

// replaceFile gives a file another text, all at once.
func replaceFile(name, text string, last func() error) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(name), ".spl-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // it is gone after the rename
	_, err = file.WriteString(text)
	err = errors.Join(err, file.Chmod(info.Mode().Perm()), file.Sync(), file.Close())
	if err == nil {
		err = last()
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}
