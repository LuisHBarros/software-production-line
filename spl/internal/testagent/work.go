package testagent

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LuisHBarros/software-production-line/spl/internal/artifacts"
	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/project"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// work is what a session does for its stage.
type work struct {
	in     *place // nil if the stage changes nothing
	answer string // what the agent says at the end
	edits  []edit
}

// edit is one change of files, with its commit if it has one.
type edit struct {
	in *place

	// A patch, or a file with its whole new text.
	patch []byte
	file  string // from the root of the project
	text  string

	commit string // the last word of the trailer, or empty
	tick   bool   // the box of the task too
	// The message of a commit without a trailer, or empty.
	subject string
}

// place is where a session works.
type place struct {
	root    string
	feature string // its directory, from the root
	task    string
}

const (
	tasksFile     = "TASKS.md"
	learningsFile = "LEARNINGS.md"
	projectFile   = "PROJECT.md"

	requirementsFile = "REQUIREMENTS.md"
)

// lastCommit is the placeholder for the commit before the one that has the text.
const lastCommit = "@LAST_COMMIT@"

// written are the files that a stage writes in the directory of the feature. The one with the learnings and PROJECT.md
// have their own places.
var written = map[string][]string{
	workflow.Requirements: {requirementsFile},
	workflow.Plan:         {"PLAN.md", tasksFile},
	workflow.Review:       {"REVIEW.md"},
	workflow.FixPlanning:  {tasksFile},
	workflow.Verification: {"VERIFICATION.md"},
	workflow.Learn:        {learningsFile},
	workflow.Discovery:    {projectFile},
}

const revParse = "rev-parse" // the command of Git

// prepare finds the work of a stage, and changes nothing.
func (s *session) prepare() (work, error) {
	version, err := s.agent.version(s.turn)
	if err != nil {
		return work{}, err
	}
	files, err := s.files(version)
	if err != nil {
		return work{}, err
	}
	answer := strings.TrimSpace(s.turn.Stage+" "+s.turn.Task) + " is done."
	if s.turn.Stage == workflow.Requirements {
		text, err := fs.ReadFile(files, "answer.md")
		if answer = string(text); err != nil || !s.turn.Direct {
			return work{answer: answer}, err
		}
	}
	if s.turn.Feature == "" && s.turn.Stage != workflow.ApplyLearning && s.turn.Stage != workflow.Discovery {
		return work{}, errors.New("the text names no feature directory")
	}
	in := &place{feature: s.turn.Feature, task: s.turn.Task}
	if in.root, err = git(".", nil, revParse, "--show-toplevel"); err != nil {
		return work{}, err
	}
	all := work{in: in, answer: answer}
	switch s.turn.Stage {
	case workflow.Test:
		all.edits, err = in.patches(files, edit{commit: "test"})
	case workflow.Build:
		all.edits, err = in.patches(files, edit{commit: "build", tick: true})
	case workflow.FixExecution:
		all.edits, err = in.patches(files, edit{commit: "test"}, edit{commit: "fix", tick: true})
	case workflow.ApplyLearning:
		all.edits, err = in.applies(files)
	default:
		all.edits, err = in.writes(files, s.turn.Stage)
	}
	return all, err
}

// applies has the two commits for the learnings that are APPROVED: their prevention, and what became of them.
func (p *place) applies(files fs.FS) ([]edit, error) {
	patch, err := fs.ReadFile(files, "prevention.patch")
	if err != nil {
		return nil, err
	}
	verified, err := fs.ReadFile(files, "verification.md")
	if err != nil {
		return nil, err
	}
	file, err := p.setting("Learnings")
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(p.path(file))
	if err != nil {
		return nil, err
	}
	enforced := strings.NewReplacer("- Status: APPROVED\n", "- Status: ENFORCED\n", "- Enforcement commit: none\n",
		"- Enforcement commit: "+lastCommit+"\n", "- Not implemented.\n", "- "+string(verified)).Replace(string(text))
	return []edit{{in: p, patch: patch, subject: "test: prevent L-001"},
		{in: p, file: file, text: enforced, subject: "docs: L-001 is enforced"}}, nil
}

// files are those that were prepared for the stage: the ones of this version, or else the last one before it.
func (s *session) files(version int) (fs.FS, error) {
	directory := path.Join("testdata", s.script.Fixture, s.turn.Stage)
	for ; version > 1; version-- {
		name := fmt.Sprintf("%s-%d", directory, version)
		if _, err := prepared.ReadDir(name); err == nil {
			return fs.Sub(prepared, name)
		}
	}
	if _, err := prepared.ReadDir(directory); err != nil || s.turn.Stage == "" {
		return nil, fmt.Errorf("nothing is prepared for the stage %q", s.turn.Stage)
	}
	return fs.Sub(prepared, directory)
}

// patches has an edit for each of these commits.
func (p *place) patches(files fs.FS, edits ...edit) ([]edit, error) {
	for i := range edits {
		name := p.task + "-" + edits[i].commit + ".patch"
		patch, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("nothing is prepared for the task %q: %w", p.task, err)
		}
		edits[i].in, edits[i].patch = p, patch
	}
	return edits, nil
}

// writes has an edit for each file that the stage writes.
func (p *place) writes(files fs.FS, stage string) ([]edit, error) {
	var edits []edit
	for _, name := range written[stage] {
		text, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		one := edit{in: p, file: path.Join(p.feature, name)}
		switch stage {
		case workflow.Learn:
			one.file, err = p.setting("Learnings")
		case workflow.Discovery:
			one.file = p.projectFile(string(text))
		}
		if err != nil {
			return nil, err
		}
		if one.text, err = p.fill(string(text)); err != nil {
			return nil, err
		}
		if stage == workflow.FixPlanning {
			if one.text, err = p.added(one.file, one.text); err != nil {
				return nil, err
			}
		}
		edits = append(edits, one)
	}
	return edits, nil
}

// added is the text of TASKS.md with these tasks at its end. The tasks before them do not change, and without a new
// one nothing does.
func (p *place) added(file, tasks string) (string, error) {
	text, err := os.ReadFile(p.path(file))
	if err != nil {
		return "", err
	}
	before := string(text)
	there := map[string]bool{}
	for _, task := range artifacts.TasksIn(file, before) {
		there[task.ID] = true
	}
	for _, task := range artifacts.TasksIn(file, tasks) {
		if !there[task.ID] {
			return before + tasks, nil
		}
	}
	return before, nil
}

// projectFile is where project-discovery writes this PROJECT.md: over the old one, and else beside the features.
func (p *place) projectFile(text string) string {
	directory := ".production-line"
	if features, _ := project.SettingIn(text, "Features"); features == "docs" {
		directory = features
	}
	if found, err := project.Find(p.root); err == nil {
		directory = found.Dir
	}
	return path.Join(directory, projectFile)
}

func (p *place) path(file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(p.root, file)
}

func (p *place) setting(key string) (string, error) {
	found, err := project.Find(p.root)
	if err != nil {
		return "", err
	}
	return found.Setting(key)
}

func (p *place) git(input []byte, args ...string) (string, error) { return git(p.root, input, args...) }

func git(directory string, input []byte, args ...string) (string, error) {
	cmd, err := gitx.Command(directory, args...)
	if err != nil {
		return "", err
	}
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", args[0], err, out)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// fill replaces the placeholders in a prepared text.
func (p *place) fill(text string) (string, error) {
	for placeholder, value := range map[string]func() (string, error){
		"@FEATURE@": func() (string, error) { return path.Base(p.feature), nil },
		"@HEAD@":    func() (string, error) { return p.git(nil, revParse, "HEAD") },
		"@BASE@":    func() (string, error) { return p.setting("Base branch") },
		"@MERGE_BASE@": func() (string, error) {
			base, err := p.setting("Base branch")
			if err != nil {
				return "", err
			}
			return p.git(nil, "merge-base", base, "HEAD")
		},
		"@REVIEWED@": p.reviewed,
		"@REQUEST@":  p.request,
	} {
		if !strings.Contains(text, placeholder) {
			continue
		}
		found, err := value()
		if err != nil {
			return "", err
		}
		text = strings.ReplaceAll(text, placeholder, found)
	}
	return text, nil
}

// request is what the person asked for.
func (p *place) request() (string, error) {
	text, err := os.ReadFile(p.path(path.Join(p.feature, requirementsFile)))
	return artifacts.RequestIn(string(text)), err
}

// reviewed is the commit that the review looked at.
func (p *place) reviewed() (string, error) {
	learnings, err := p.setting("Learnings")
	if err != nil {
		return "", err
	}
	found, err := artifacts.Read(p.root, p.feature, learnings)
	if err != nil {
		return "", err
	}
	if found.Review == nil {
		return "", errors.New("there is no REVIEW.md")
	}
	return found.Review.ReviewedCommit.Text, nil
}

// all does the edit, and commits it if it has a commit.
func (e edit) all() error {
	if e.patch == nil {
		return e.writes()
	}
	if _, err := e.in.git(e.patch, "apply", "--index"); err != nil {
		return err
	}
	if e.subject != "" {
		_, err := e.in.git(nil, "commit", "-qm", e.subject)
		return err
	}
	if e.tick {
		if err := e.ticks(); err != nil {
			return err
		}
	}
	_, err := e.in.git(nil, "commit", "-qm", e.commit+": "+e.in.task,
		"-m", "Production-Line: "+path.Base(e.in.feature)+"/"+e.in.task+" "+e.commit)
	return err
}

// writes writes the file, and commits it if it has a message.
func (e edit) writes() error {
	if strings.Contains(e.text, lastCommit) {
		head, err := e.in.git(nil, revParse, "HEAD")
		if err != nil {
			return err
		}
		e.text = strings.ReplaceAll(e.text, lastCommit, head)
	}
	if err := e.write(e.text); err != nil || e.subject == "" {
		return err
	}
	if _, err := e.in.git(nil, "add", "--", e.file); err != nil {
		return err
	}
	_, err := e.in.git(nil, "commit", "-qm", e.subject)
	return err
}

func (e edit) write(text string) error {
	path := e.in.path(e.file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// strays does what a stage may not do, if the step says so.
func (w work) strays(step Step) error {
	if len(step.Writes) == 0 && !step.Commits {
		return nil
	}
	if w.in == nil {
		return errors.New("the stage has no work, so nothing can come after it")
	}
	for _, file := range slices.Sorted(maps.Keys(step.Writes)) {
		if err := (edit{in: w.in, file: file}).write(step.Writes[file]); err != nil {
			return err
		}
	}
	if !step.Commits {
		return nil
	}
	if _, err := w.in.git(nil, "add", "--all"); err != nil {
		return err
	}
	_, err := w.in.git(nil, "commit", "-qm", "a commit of the agent")
	return err
}

// ticks ticks the box of the task.
func (e edit) ticks() error {
	e.file = path.Join(e.in.feature, tasksFile)
	text, err := os.ReadFile(e.in.path(e.file))
	if err != nil {
		return err
	}
	if err := e.write(strings.Replace(string(text), "- [ ] "+e.in.task+" ", "- [x] "+e.in.task+" ", 1)); err != nil {
		return err
	}
	_, err = e.in.git(nil, "add", "--", e.file)
	return err
}

// half does the first half of the first edit: the last of its files ends in the middle, and nothing is staged.
func (w work) half() error {
	if len(w.edits) == 0 {
		return errors.New("the stage changes no file, so it cannot stop halfway")
	}
	first := w.edits[0]
	if first.patch == nil {
		return first.write(first.text[:len(first.text)/2])
	}
	if _, err := first.in.git(first.patch, "apply"); err != nil {
		return err
	}
	changed, err := first.in.git(first.patch, "apply", "--numstat")
	if err != nil {
		return err
	}
	first.file = changed[strings.LastIndex(changed, "\t")+1:]
	text, err := os.ReadFile(first.in.path(first.file))
	if err != nil {
		return err
	}
	return first.write(string(text[:len(text)/2]))
}
