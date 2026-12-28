package app

import (
	"cmp"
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
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
	"github.com/LuisHBarros/software-production-line/spl/internal/session"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// ConversationStart is what a person says to start a conversation about a feature. It has no arguments for the agent,
// because one of them could go on with another conversation.
type ConversationStart struct {
	Feature string // its directory, or empty if the branch says which one it is
	Agent   string // as after --agent, or empty
	Spl     string // the path of a program that does RunSession, which an adapter starts
}

// Conversation is the one in which a person and an agent work out the requirements and the plan of a feature: stages 0
// and 1. All its turns have the route with which it began. What is decided and what is missing comes from the files and
// Git, and never from what somebody says in it.
//
// It does one thing at a time, so nobody may call a method before the last one has returned and its turn is over.
type Conversation struct {
	directory, root, framework string
	feature                    string
	question                   RouteQuestion
	secrets                    *redact.Secrets
	stage                      session.Stage // of every turn, but for the message
	about                      AboutConversation
	first                      Route

	id    string // the one that the tool gave it, or empty
	turn  *Turn  // the last one, until spl has looked at what it left
	knows string // the stage whose text the agent has got, or empty
	heard string // the commit with the last decision that the agent knows

	request string  // what the person asked for, as artifacts.RequestIn has it
	forged  *string // what a turn made of that, until the next one
	planned string  // the last commit of the plan when stage 0 began, or empty
	last    string  // the stage of the last turn
	stuck   *stuck  // what a turn did with Git until a person has looked at it, or nil
	moved   []moved // the turns that moved HEAD, also those of earlier conversations
}

// stuck is a turn that changed the branch or the settings of Git.
type stuck struct {
	at     place             // where it left HEAD
	before *workflow.Outside // knows how it was before the turn, or nil if that was before this start of spl
}

// AboutConversation is what a person sees before the first session starts. It does not change.
type AboutConversation struct {
	Feature   string
	Tool      string
	Route     string   // the tool, the model and the effort, with the rule of each
	Fallbacks []string // they are only shown
	Warnings  []string // about the files with the rules
	// Screen says that the agent has no turns, so it gets the whole terminal.
	Screen bool
}

// Standing is where the conversation is.
type Standing struct {
	Stage string // 0-requirements or 1-plan, and empty if the plan is approved
	// What a person decides now, for ReadQuestion. Both are empty as long as something is missing.
	File, Of string
	Missing  string // what is missing before that, or why this stage is next
	// NeedsRequest says that the next message is the feature request.
	NeedsRequest bool
	Request      string // the words of the person that REQUIREMENTS.md has
	// Due says that there is something for the agent to do that it does not know yet: a stage, or a decision. Then the
	// person can go on without a message.
	Due bool
}

const (
	directions = "\n---\n\nThe person adds:\n\n"
)

// OpenConversation gets a conversation ready with the route that PreviewRoute shows, and starts nothing. It is an error if
// an adapter of the route cannot do what it asks for, or if a person cannot talk with it.
func OpenConversation(ctx context.Context, directory string, start ConversationStart) (*Conversation, error) {
	c := &Conversation{directory: directory, secrets: redact.New(os.Environ())}
	if err := c.open(ctx, start); err != nil {
		return nil, withoutSecrets(err, c.secrets)
	}
	return c, nil
}

func (c *Conversation) open(ctx context.Context, start ConversationStart) (err error) {
	if c.root, err = rootOf(ctx, c.directory); err != nil {
		return err
	}
	if c.framework, err = FrameworkDir(); err != nil {
		return err
	}
	c.question = RouteQuestion{Stage: workflow.Requirements, Feature: start.Feature, Agent: start.Agent}
	if c.feature, err = featureOf(c.root, c.question); err != nil {
		return err
	}
	c.question.Feature = c.feature
	standing, err := c.look(ctx)
	if err != nil {
		return err
	}
	warnings := c.remember(ctx)
	if standing.Stage == "" {
		return cmp.Or(c.isStuck(), errors.New(standing.Missing))
	}
	c.question.Stage = standing.Stage
	if err := isFree(ctx, workflow.Service{Root: c.root}, c.question); err != nil && !errors.Is(err, session.ErrBusy) {
		return err
	}
	begin := SessionStart{RouteQuestion: c.question, Spl: start.Spl, talks: true}
	if c.stage, c.first, err = stageOf(ctx, c.directory, begin, c.secrets); err != nil {
		return err
	}
	preview, err := resolve(c.root, c.question)
	if err != nil {
		return err
	}
	c.about = AboutConversation{Feature: c.feature, Tool: c.secrets.Text(c.first.Tool), Route: c.secrets.Text(RouteText(c.first)),
		Warnings: append(preview.Warnings, warnings...), Screen: c.stage.Screen}
	for _, one := range preview.Candidates[1:] {
		c.about.Fallbacks = append(c.about.Fallbacks, c.secrets.Text(RouteText(one)))
	}
	c.request = standing.Request
	return nil
}

// remember looks if an earlier conversation left a commit that nobody has looked at. The warning says that nobody knows it.
func (c *Conversation) remember(ctx context.Context) (warnings []string) {
	turns, err := recordedMoves(ctx, c.root)
	if err != nil {
		return []string{c.secrets.Text(cannotSay(err))}
	}
	c.moved = turns
	return nil
}

// About is what the person sees before the first session starts.
func (c *Conversation) About() AboutConversation { return c.about }

func (c *Conversation) name(file string) string { return path.Join(c.feature, file) }

// Look says where the conversation is now, after its last turn or after a decision.
func (c *Conversation) Look(ctx context.Context) (Standing, error) {
	c.learn()
	standing, err := c.look(ctx)
	if err != nil {
		return standing, withoutSecrets(err, c.secrets)
	}
	if err := c.isStuck(); err != nil {
		standing.File, standing.Of, standing.Missing, standing.Due = "", "", err.Error(), false
		if standing.Stage == "" { // the plan is approved, but maybe not by a person
			standing.Stage = c.last
		}
	}
	return standing, nil
}

// learn takes what the last turn says about the conversation.
func (c *Conversation) learn() {
	turn := c.turn
	if turn == nil {
		return
	}
	c.turn = nil
	c.last = turn.stage
	end := turn.session.Wait()
	if id := turn.session.ID(); id != "" {
		c.id = id
	}
	if end.Code == 0 {
		c.knows, c.heard = turn.stage, turn.tells
	}
	left := turn.watcher.left
	if left == nil {
		return
	}
	if turned := movedIn(left); !turned.isNothing() {
		c.moved = append(c.moved, turned)
	}
	if left.History {
		at, _ := headOf(c.root) // an error comes again with the next question to Git
		c.stuck = &stuck{place{at.branch, left.Head}, turn.watcher.outside}
	}
	if turn.stage == workflow.Requirements && left.Request != c.request {
		c.forged = &left.Request
	}
}

// look asks the files and Git.
func (c *Conversation) look(ctx context.Context) (Standing, error) {
	next, err := (&workflow.Service{Root: c.root}).Next(ctx, c.feature)
	if err != nil {
		return Standing{}, err
	}
	requirements, err := c.status(requirementsName)
	if err != nil {
		return Standing{}, err
	}
	plan, err := c.status(planName, tasksName)
	if err != nil {
		return Standing{}, err
	}
	standing := Standing{Missing: next.Reason, Request: artifacts.RequestIn(requirements.text)}
	switch {
	case requirements.forged != "":
		standing.Stage, standing.Missing = workflow.Requirements, requirements.forged
	case next.Stage == workflow.Requirements:
		standing.Stage, standing.NeedsRequest = workflow.Requirements, !requirements.there && c.forged == nil
	case next.Stage == workflow.Decide && next.File == c.name(requirementsName):
		c.asks(&standing, workflow.Requirements, next, requirements)
	case next.Stage == workflow.Plan:
		standing.Stage = workflow.Plan
	case next.Stage == workflow.Decide && next.File == c.name(planName):
		c.asks(&standing, workflow.Plan, next, plan)
	case c.knows == workflow.Plan && plan.forged != "":
		standing.Stage, standing.Missing = workflow.Plan, plan.forged
	case c.planned != "" && c.planned == plan.last.SHA:
		standing.Stage, standing.Missing = workflow.Plan, c.name(planName)+": it is still the plan from before these requirements"
	default:
		return standing, ctx.Err()
	}
	if c.forged != nil && *c.forged == standing.Request && standing.Stage == workflow.Requirements {
		standing.File, standing.Of = "", ""
		standing.Missing = c.name(requirementsName) + ": the session changed your request. Your next message puts it back first"
	}
	file := requirements
	if standing.Stage == workflow.Plan {
		file = plan
	}
	standing.Due = !standing.NeedsRequest && (c.stage.Screen || c.knows != standing.Stage || c.news(file) != "")
	return standing, ctx.Err()
}

// asks lets a person decide, if the file waits for that.
func (c *Conversation) asks(standing *Standing, stage string, next workflow.NextAction, file artifact) {
	standing.Stage = stage
	if file.status == Proposed {
		standing.File, standing.Of = next.File, next.Of
	} else {
		standing.Missing = fmt.Sprintf("%s: the Status is not PROPOSED, but %q", file.name, file.status)
	}
}

// artifact is a file whose status is about one of the two stages.
type artifact struct {
	name   string
	there  bool
	text   string
	status string
	saved  bool   // all files are as in the last commit
	forged string // why the status does not count, or empty
	last   gitx.Entry
}

// status reads the first of these files, which are decided together.
func (c *Conversation) status(files ...string) (artifact, error) {
	found := artifact{name: c.name(files[0])}
	text, err := os.ReadFile(filepath.Join(c.root, found.name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return found, err
	}
	found.there, found.text = err == nil, string(text)
	if one, err := artifacts.DecisionIn(found.name, found.text, wholeFile); err == nil {
		found.status = one.Value
	}
	repository := gitx.Repository{Root: c.root}
	var names []string
	found.saved = true
	for _, file := range files {
		same, err := repository.AsCommitted(c.name(file))
		if err != nil {
			return found, err
		}
		found.saved = found.saved && same
		names = append(names, c.name(file))
	}
	if !found.saved && (found.status == Approved || found.status == Rejected) {
		found.forged = fmt.Sprintf("%s: the Status is %s, but not in the last commit. Only you decide: have the agent set it "+
			"back to PROPOSED, or commit the file if this is your decision", found.name, found.status)
	}
	found.last, _, err = repository.Last(names...)
	return found, err
}

// news is the commit with a decision that asks for another version, if there is none yet and the agent does not know it.
// Otherwise it is empty.
func (c *Conversation) news(file artifact) string {
	asks := file.status == Rejected || slices.Contains(artifacts.RequestedIn(file.last.Message), file.name)
	if !file.saved || !asks || file.last.SHA == c.heard {
		return ""
	}
	return file.last.SHA
}

// isStuck is an error if the last turn did something with Git and nobody has looked at that. The loop has the same rule.
func (c *Conversation) isStuck() error {
	if err := lastUnseen(c.root, c.moved); err != nil {
		return err
	}
	if c.stuck == nil {
		return nil
	}
	now, err := headOf(c.root)
	if err != nil {
		return err
	}
	if c.stuck.at == now && !c.stuck.isTakenBack() {
		return errors.New("the last turn changed the branch or the settings of Git, which it may not do. " + lookAtIt)
	}
	c.stuck = nil
	return nil
}

// isTakenBack says if Git is as it was before the turn.
func (s *stuck) isTakenBack() bool {
	if s.before == nil {
		return false
	}
	left, err := s.before.Left()
	return err == nil && !left.History
}

// Send starts the next turn with what the person wrote. The first message for a new feature is its request, which gets into
// REQUIREMENTS.md. If the agent has to start with a stage or does not know a decision yet, the turn begins with that, and
// the text can be empty.
func (c *Conversation) Send(ctx context.Context, text string) (*Turn, error) {
	turn, err := c.send(ctx, strings.TrimSpace(VisibleLines(strings.ReplaceAll(text, "\r\n", "\n"))))
	if err != nil {
		return nil, withoutSecrets(err, c.secrets)
	}
	return turn, nil
}

func (c *Conversation) send(ctx context.Context, text string) (*Turn, error) {
	c.learn()
	standing, err := c.look(ctx)
	if err == nil {
		err = c.isStuck()
	}
	if err != nil {
		return nil, err
	}
	question := c.question
	question.Stage = standing.Stage
	switch {
	case standing.Stage == "":
		return nil, errors.New("the plan is approved, so this conversation is over")
	case text == "" && standing.NeedsRequest:
		return nil, errors.New("there is no feature request yet")
	case text == "" && !standing.Due:
		return nil, errors.New("there is nothing to send")
	}
	if err := isFree(ctx, workflow.Service{Root: c.root}, question); err != nil {
		return nil, err
	}
	timeout, err := stageTimeout(c.root)
	if err != nil {
		return nil, err
	}
	if c.stage.Screen {
		timeout.Duration = 0 // it would end the agent while the person writes. They can leave it at any time
	}
	next := c.stage
	if next.Commands, err = allowedCommands(c.framework, c.root, standing.Stage); err != nil { // of the PROJECT.md of now
		return nil, err
	}
	if standing.Stage == workflow.Requirements {
		err = c.keepRequest(standing.Request)
	}
	if standing.NeedsRequest {
		err = c.writeRequest(artifacts.Quote(text))
		text = ""
	}
	if err != nil {
		return nil, err
	}
	turn := &Turn{stage: standing.Stage}
	if err := c.message(ctx, question, text, turn); err != nil {
		return nil, err
	}
	service := workflow.Service{Root: c.root}
	outside, err := service.Turn(c.feature, standing.Stage)
	if err != nil {
		return nil, err
	}
	outside.Request = c.request
	turn.watcher = newStageWatcher(outside, timeout, c.framework, question, c.root, c.first, c.secrets)
	next.Stage, next.Message, next.Timeout, next.Watcher = standing.Stage, turn.message, timeout.Duration, turn.watcher
	if next.Resume = c.id; next.Screen {
		next.Resume = ""
	}
	if turn.session, err = sessions.Start(next); err != nil {
		return nil, err
	}
	c.turn = turn
	return turn, nil
}

// writeRequest makes the REQUIREMENTS.md, which has only the words of the person yet.
func (c *Conversation) writeRequest(request string) error {
	name := filepath.Join(c.root, c.name(requirementsName))
	template, err := os.ReadFile(filepath.Join(c.framework, "templates", requirementsName))
	if err != nil {
		return err
	}
	whole, err := artifacts.NewRequirements(string(template), path.Base(c.feature), request)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.WriteString(whole)
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, os.Remove(name)) // or half of it would be the request
	}
	c.request = artifacts.RequestIn(whole)
	return nil
}

// keepRequest puts the words of the person back if a turn has changed them. If they are other ones since then, a person has
// changed them, and those count from now on.
func (c *Conversation) keepRequest(now string) error {
	forged := c.forged
	c.forged = nil
	if forged == nil || *forged != now {
		c.request = now
		return nil
	}
	name := filepath.Join(c.root, c.name(requirementsName))
	text, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return c.writeRequest(c.request)
	}
	if err != nil {
		return err
	}
	return replaceFile(name, artifacts.WithRequest(string(text), c.request), func() error { return nil })
}

// longestArgument is what Linux takes for one argument of a program. On its own screen an agent gets the text as one.
const longestArgument = 128<<10 - 1

// message is what the turn begins with: the text of the stage if the agent does not have it yet, the decision that it does
// not know, and what the person wrote.
func (c *Conversation) message(ctx context.Context, question RouteQuestion, text string, turn *Turn) error {
	var parts []string
	files := []string{requirementsName}
	if turn.stage == workflow.Plan {
		files = []string{planName, tasksName}
	}
	file, err := c.status(files...)
	if err != nil {
		return err
	}
	fresh := c.knows != turn.stage || c.stage.Screen
	if fresh {
		stage, err := sessionText(ctx, c.framework, c.root, question)
		if err != nil {
			return err
		}
		parts = append(parts, stage)
	} else if c.id == "" {
		return fmt.Errorf("the adapter %s did not say which conversation this is, so nothing can go on with it. Start spl again for "+
			"a new one, and tell it all that it has to know", c.about.Tool)
	}
	turn.tells = file.last.SHA
	if c.news(file) != "" {
		parts = append(parts, decidedBy(file))
	}
	if text != "" {
		parts = append(parts, text)
	}
	turn.message = strings.Join(parts, directions)
	if c.stage.Screen && len(turn.message) > longestArgument {
		return fmt.Errorf("the text of the session has %d bytes, and an agent with its own screen can get only %d", len(turn.message), longestArgument)
	}
	if turn.stage == workflow.Requirements && fresh {
		last, err := c.status(planName, tasksName)
		if err != nil {
			return err
		}
		c.planned = last.last.SHA
	}
	return nil
}

// decidedBy says what the person decided about a file, with the reason that is in the message of the commit.
func decidedBy(file artifact) string {
	decision := "I ask for changes to"
	if file.status == Rejected {
		decision = "I reject"
	}
	subject, body, _ := strings.Cut(file.last.Message, "\n")
	reason := artifacts.Unquote(body)
	if reason == "" { // it is a commit by hand
		reason = strings.TrimSpace(subject + "\n" + body)
	}
	return fmt.Sprintf("%s `%s`. Correct it, with the Status PROPOSED. The reason:\n\n%s", decision, file.name, reason)
}
