package workflow

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/route"
)

// Outside is a stage that runs in one session without the loop, and what that session may leave.
type Outside struct {
	Stage string

	repository gitx.Repository
	files      []string // that it may write, from the root of the project. None if it commits
	results    []string // the ones of them that are its result, of which it has to write one
	commits    bool     // its result is a commit
	turn       bool     // it is a turn of the conversation, which can also only ask something
	kept       []string // files that no session changes, except those above
	decided    []string // files that it changes and that can have decisions of a person
	features   string   // the directory of all features, or empty

	// Request is what the person asked for, as artifacts.RequestIn has it. No turn of stage 0 may change that.
	Request string

	before *gitx.Snapshot
	texts  map[string]string // the ones of the files with decisions. Those of a turn are from the last commit
}

// Left is what a session left.
type Left struct {
	Head string // the last commit
	// Problems say what the session may not leave, with the names of the files.
	Problems []string
	Files    []string // all that changed
	Missing  string   // what the session had to leave and did not, or empty
	History  bool     // it changed the commits, the branch or the settings of Git
	Request  string   // what a turn of stage 0 left of the request
	// Made are the commits of the session. Start is where HEAD was before it.
	Made  []string
	Start string
}

// ofAFeature has the artifacts of a feature.
var ofAFeature = []string{requirementsName, planName, tasksName, reviewName, verificationName}

const (
	projectName      = "PROJECT.md"
	requirementsName = "REQUIREMENTS.md"
	planName         = "PLAN.md"
	reviewName       = "REVIEW.md"
	tasksName        = "TASKS.md"
	verificationName = "VERIFICATION.md"
)

// Outside has what a stage may leave that runs without the loop. It is an error for the others. The feature is its
// directory from the root, and project-discovery has none.
func (s *Service) Outside(feature, stage string) (*Outside, error) {
	o := &Outside{Stage: stage, repository: gitx.Repository{Root: s.Root}}
	of := func(name string) string { return path.Join(feature, name) }
	switch stage {
	case Review:
		o.results, o.decided = []string{of(reviewName)}, []string{of(reviewName)}
	case FixPlanning:
		o.results = []string{of(tasksName)}
	case Verification:
		o.results = []string{of(verificationName)}
	case Learn, ApplyLearning:
		learnings, err := s.learnings()
		if err != nil {
			return nil, err
		}
		o.decided, o.commits = []string{learnings}, stage == ApplyLearning
		if !o.commits {
			o.results = []string{learnings}
		}
	case Discovery:
		if err := o.discovers(s.Root); err != nil {
			return nil, err
		}
	case Test, Build, FixExecution:
		return nil, fmt.Errorf("%s runs only in the loop", stage)
	case Requirements, Plan:
		return nil, fmt.Errorf("%s is a conversation, and no stage that runs alone", stage)
	default:
		return nil, fmt.Errorf("there is no stage %q", stage)
	}
	o.files = append(o.files, o.results...)
	o.kept = s.others(feature, o.files)
	if found, err := project.Find(s.Root); err == nil {
		o.features, _ = found.Setting("Features")
	}
	return o, nil
}

// others are the artifacts without these files.
func (s *Service) others(feature string, files []string) []string {
	return slices.DeleteFunc(s.artifacts(feature), func(name string) bool { return slices.Contains(files, name) })
}

// Turn has what one turn of stage 0 or 1 may leave. The feature is its directory from the root.
func (s *Service) Turn(feature, stage string) (*Outside, error) {
	o := &Outside{Stage: stage, turn: true, repository: gitx.Repository{Root: s.Root}}
	switch stage {
	case Requirements:
		o.files = []string{path.Join(feature, requirementsName)}
	case Plan:
		o.files = []string{path.Join(feature, planName), path.Join(feature, tasksName)}
	default:
		return nil, fmt.Errorf("%s is no part of the conversation", stage)
	}
	o.decided = o.files[:1]
	o.kept = s.others(feature, o.files)
	return o, nil
}

// artifacts are the files that the next stage goes by: each PROJECT.md that the scripts would find, the file that says
// which agent the next session gets, and those of the feature.
func (s *Service) artifacts(feature string) []string {
	names := []string{".production-line/" + projectName, "docs/" + projectName, route.File}
	if found, err := project.Find(s.Root); err == nil {
		if name, err := place(s.Root, found.Dir+"/"+projectName); err == nil {
			names = append(names, name)
		}
	}
	if feature != "" {
		for _, name := range ofAFeature {
			names = append(names, path.Join(feature, name))
		}
	}
	return names
}

func (s *Service) learnings() (string, error) {
	found, err := project.Find(s.Root)
	if err != nil {
		return "", err
	}
	setting, err := found.Setting("Learnings")
	if err != nil {
		return "", err
	}
	return place(s.Root, setting)
}

// discovers has what the skill project-discovery writes: PROJECT.md in one of its places, or where it is already, and
// two scripts beside it.
func (o *Outside) discovers(root string) error {
	directories := []string{".production-line", "docs"}
	if directory := os.Getenv("PRODUCTION_LINE_DIR"); directory != "" {
		directories = []string{directory}
	} else if found, err := project.Find(root); err == nil {
		directories = []string{found.Dir}
	}
	for _, directory := range directories {
		name, err := place(root, directory+"/"+projectName)
		if err != nil {
			return err
		}
		o.results, o.decided = append(o.results, name), append(o.decided, name)
		o.files = append(o.files, path.Join(path.Dir(name), "check.sh"), path.Join(path.Dir(name), "test-report.sh"))
	}
	return nil
}

// place is a file from the root of the project, as Git names it: without links in its directory.
func place(root, file string) (string, error) {
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	directory, err := filepath.EvalSymlinks(filepath.Dir(file))
	if errors.Is(err, fs.ErrNotExist) {
		directory, err = filepath.Dir(file), nil
	}
	if err != nil {
		return "", err
	}
	name, err := filepath.Rel(root, filepath.Join(directory, filepath.Base(file)))
	if err != nil || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%s is outside of the project", file)
	}
	return name, nil
}

// Blockers has what stops one of these stages, as Next has it for the next action. It is an error without an approved
// PROJECT.md, because only that approves the commands of a session. Nothing but a session stops project-discovery.
func (s *Service) Blockers(ctx context.Context, feature, stage string) ([]Blocker, error) {
	if stage == Discovery {
		return nil, ctx.Err()
	}
	found, err := project.Find(s.Root)
	if err != nil {
		return nil, err
	}
	f, err := s.facts(found)
	if err != nil {
		return nil, err
	}
	if status := f.setting(theStatus); status.Text != approved {
		return nil, errors.New(notApproved(status))
	}
	f.read(feature)
	f.keep(ctx.Err())
	blockers := f.blockers(NextAction{Stage: stage})
	return blockers, f.err
}

// HasDecidedProject says if there is a PROJECT.md that is APPROVED and as in the last commit.
func (s *Service) HasDecidedProject() bool {
	found, err := project.Find(s.Root)
	if err != nil {
		return false
	}
	f, err := s.facts(found)
	return err == nil && f.setting(theStatus).Text == approved && f.isCommitted(f.projectFile) && f.ok()
}

// Writes says if the stage has this file for its result, also in a commit.
func (o *Outside) Writes(name string) bool {
	return slices.Contains(o.files, name) || slices.Contains(o.decided, name)
}

// Begin looks at the project before the session starts.
func (o *Outside) Begin() (err error) {
	if o.before, err = o.repository.Snapshot(slices.Concat(o.files, o.kept)...); err != nil {
		return err
	}
	o.texts = map[string]string{}
	for _, name := range o.decided {
		if o.turn {
			o.texts[name], _, err = o.repository.File("HEAD", name)
		} else {
			o.texts[name], err = o.read(name)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// IsWhole says if the session left a result that can be checked. A turn can end before that, with a question.
func (o *Outside) IsWhole(left *Left) bool {
	return !o.turn || len(left.Files) > 0 && !slices.ContainsFunc(o.files, func(name string) bool {
		_, err := os.Stat(filepath.Join(o.repository.Root, name))
		return err != nil
	})
}

// read is the text of a file, and empty if there is none.
func (o *Outside) read(name string) (string, error) {
	text, err := os.ReadFile(filepath.Join(o.repository.Root, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(text), err
}

// Left compares the project with how it was at the beginning.
func (o *Outside) Left() (*Left, error) {
	changes, err := o.repository.ChangesSince(o.before)
	if err != nil {
		return nil, err
	}
	left := &Left{Head: changes.Head, Files: changes.Files(),
		History: len(changes.Commits) > 0 || changes.Branch || changes.Rewritten || changes.Settings}
	add := func(format string, args ...any) { left.Problems = append(left.Problems, fmt.Sprintf(format, args...)) }
	if changes.Settings {
		add("the Git configuration or a hook changed")
	}
	if changes.Branch {
		add("the branch changed")
	}
	if changes.Rewritten {
		add("history was rewritten%s", with(changes.Committed))
	}
	if o.commits {
		o.committed(changes, left, add)
	} else {
		o.written(changes, left, add)
	}
	left.Start, left.Made = o.before.Head, changes.Made
	if o.turn {
		return left, o.ofATurn(left, add)
	}
	for _, name := range common(o.decided, left.Files) {
		text, err := o.read(name)
		if err != nil {
			return nil, err
		}
		if problem := o.decides(name, text); problem != "" {
			add("%s: %s", name, problem)
		}
	}
	return left, nil
}

// ofATurn looks at the words of the person, and at the status that only they set. The commits know what they decided, and
// so a turn is not accepted as long as the file says something else.
func (o *Outside) ofATurn(left *Left, add problems) error {
	name := o.decided[0]
	text, err := o.read(name)
	if err != nil {
		return err
	}
	if o.Stage == Requirements {
		if left.Request = artifacts.RequestIn(text); left.Request != o.Request {
			add("%s: the session changed the request, which has the words of the person", name)
		}
	}
	committed := o.texts[name]
	for _, one := range valuesIn(name, text) {
		if text != committed && (one.Value != rejected || !slices.Contains(valuesIn(name, committed), one)) {
			add("%s: only a person decides, but the Status is %s without a commit of a person", name, one.Value)
		}
	}
	return nil
}

type problems func(format string, args ...any)

// committed is about a stage that commits.
func (o *Outside) committed(changes *gitx.Changes, left *Left, add problems) {
	if len(changes.Commits) == 0 {
		left.Missing = "nothing was committed"
	}
	if len(changes.Loose) > 0 {
		add("changes that are not committed: %s", strings.Join(changes.Loose, ", "))
	}
	if kept := slices.DeleteFunc(slices.Clone(changes.Committed), func(name string) bool { return !o.keeps(name) }); len(kept) > 0 {
		add("changed protected files: %s", strings.Join(kept, ", "))
	}
	if len(changes.Earlier) > 0 {
		add("committed changes that were there before the session: %s", strings.Join(changes.Earlier, ", "))
	}
}

// keeps says if a file has to stay as it is: also the artifacts of the other features.
func (o *Outside) keeps(name string) bool {
	return slices.Contains(o.kept, name) ||
		o.features != "" && strings.HasPrefix(name, path.Clean(o.features)+"/") && slices.Contains(ofAFeature, path.Base(name))
}

// written is about a stage that only writes its files.
func (o *Outside) written(changes *gitx.Changes, left *Left, add problems) {
	made := slices.Clone(changes.Commits)
	for _, commit := range changes.Made { // also if they are not on this branch
		if !slices.Contains(made, commit) {
			made = append(made, commit)
		}
	}
	if len(made) > 0 {
		var short []string
		for _, commit := range made {
			short = append(short, commit[:7])
		}
		add("%s may not commit, but it made %s%s", o.Stage, strings.Join(short, ", "), with(changes.Committed))
	}
	others := slices.DeleteFunc(slices.Clone(changes.Loose), func(name string) bool { return slices.Contains(o.files, name) })
	if len(others) > 0 {
		add("%s may write only %s, but these changed: %s", o.Stage, strings.Join(o.files, ", "), strings.Join(others, ", "))
	}
	for _, name := range common(changes.Loose, o.files) {
		// A person decides about the file itself, and not about what is behind a link.
		if info, err := os.Lstat(filepath.Join(o.repository.Root, name)); err != nil || !info.Mode().IsRegular() {
			add("%s is no regular file any more", name)
		}
	}
	if !o.turn && len(common(left.Files, o.results)) == 0 {
		left.Missing = "the session did not write " + strings.Join(o.results, " or ")
	}
}

// with names the files of a commit, if it has some.
func with(files []string) string {
	if len(files) == 0 {
		return ""
	}
	return ", with changes in " + strings.Join(files, ", ")
}

// common are the names of the first list that the other one has too.
func common(names, others []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !slices.Contains(others, name) })
}

// decides says what a session did with the decisions of a person in a file, or nothing.
func (o *Outside) decides(name, text string) string {
	was, is := valuesIn(name, o.texts[name]), valuesIn(name, text)
	switch {
	case o.Stage == Review && len(was) > 0:
		return "it had decisions of a person already, so a new report has to go somewhere else"
	case o.Stage == Discovery: // whatever it changes has to be approved again
		was = nil
	}
	var set, applied, lost []string
	for _, one := range is {
		switch {
		case slices.Contains(was, one):
		case one.Value != enforced:
			set = append(set, one.Of+" "+one.Value)
		case o.Stage != ApplyLearning || !slices.Contains(was, value{one.Of, approved}):
			applied = append(applied, one.Of)
		}
	}
	for _, one := range was {
		// Stage 9 makes ENFORCED of an approval, and nothing else.
		if !slices.Contains(is, one) && !(o.Stage == ApplyLearning && one.Value == approved && slices.Contains(is, value{one.Of, enforced})) {
			lost = append(lost, one.Of+" "+one.Value)
		}
	}
	switch {
	case len(set) > 0:
		return "only a person decides, but the session set " + strings.Join(set, ", ")
	case len(applied) > 0:
		return "only stage 9 sets ENFORCED, and only for a learning that is APPROVED, but the session set it for " + strings.Join(applied, ", ")
	case len(lost) > 0:
		return "the session took back decisions of a person: " + strings.Join(lost, ", ")
	}
	return ""
}

// value is a decision of a person, or the ENFORCED that stage 9 makes of one.
type value struct{ Of, Value string }

// Strays says which decisions in a file are not those of its last commit, without the one of a finding or a learning that a
// person decides now. Nobody may commit them with that one: a session can have written them. It is empty if there are none.
func Strays(file, committed, text, of string) string {
	was, is := valuesIn(file, committed), valuesIn(file, text)
	var found []string
	for _, one := range is {
		if one.Of != of && !slices.Contains(was, one) {
			found = append(found, one.Of+" is "+one.Value)
		}
	}
	for _, one := range was {
		if one.Of != of && !slices.ContainsFunc(is, func(now value) bool { return now.Of == one.Of }) {
			found = append(found, one.Of+" is not "+one.Value+" any more")
		}
	}
	if len(found) == 0 {
		return ""
	}
	open := "a learning without a decision is PROPOSED"
	if path.Base(file) == reviewName {
		open = "a finding without a decision is PENDING"
	}
	return fmt.Sprintf("%s: %s, and the last commit does not have that. Take it back in the file (%s), or commit it yourself if it is yours",
		file, strings.Join(found, ", "), open)
}

func valuesIn(file, text string) []value {
	var found []value
	for _, one := range artifacts.Decisions(file, text) {
		found = append(found, value{one.Of, one.Value})
	}
	if path.Base(file) == projectName || slices.Contains(ofAFeature, path.Base(file)) {
		return found
	}
	for _, learning := range artifacts.LearningsIn(file, text) {
		if learning.Status.Text == enforced {
			found = append(found, value{learning.ID, enforced})
		}
	}
	return found
}
