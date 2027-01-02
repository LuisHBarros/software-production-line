package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"reflect"
	"slices"
	"syscall"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// onboard runs spl init: an agent writes PROJECT.md if there is none or if it is outdated, and then a person approves it.
func onboard(stdout, stderr *os.File) int {
	// Before a session that costs something.
	if err := canDecide(); err != nil {
		return failed(stderr, err)
	}
	now, err := app.ReadOnboarding(context.Background(), ".")
	if err != nil {
		return failed(stderr, err)
	}
	if now.Decided && !now.NeedsSession() {
		show(stdout, "%s is approved already. Go on with spl feature new <slug>\n", now.File)
		return 0
	}
	if now.NeedsSession() {
		if err := discover(now, stdout, stderr); err != nil {
			return failed(stderr, err)
		}
		if now, err = app.ReadOnboarding(context.Background(), "."); err != nil {
			return failed(stderr, err)
		}
	}
	if code := decides(now.File, "Status", app.Approved, stdout, stderr); code != 0 {
		say(stderr, "%s waits for your approval. spl init shows it again", now.File)
		return code
	}
	// The version of a person can be as old as the one before.
	if now, err := app.ReadOnboarding(context.Background(), "."); err == nil && now.Outdated != "" {
		show(stdout, "%s\nNext: spl init refreshes it\n", app.Visible(now.Outdated))
		return 0
	}
	show(stdout, "Next: spl feature new <slug>\n")
	return 0
}

// discover shows the session that writes PROJECT.md until its end. An error says why there is nothing to approve.
func discover(now app.Onboarding, stdout, stderr *os.File) error {
	route, err := app.PreviewRoute(context.Background(), ".", app.RouteQuestion{Stage: app.Discovery})
	if err != nil {
		return err
	}
	does := "The agent reads the project, runs its checks, and writes PROJECT.md for your approval."
	if now.Outdated != "" {
		show(stdout, "%s\nThe loop does not start with it, so it needs a refresh.\n\n", app.Visible(now.Outdated))
		does = "The agent reads what changed, runs the checks of the project, and corrects PROJECT.md for your approval.\n" +
			"Your approved version stays in Git until then."
	}
	show(stdout, "%s", previewText(route))
	for _, warning := range slices.Concat(route.Warnings, now.Before) {
		say(stderr, "warning: %s", warning)
	}
	show(stdout, "\n%s\n", does)
	if err := waitForEnter(stdout, "enter starts it, and ctrl+c ends spl: "); err != nil {
		return err
	}
	// The agent would write over what somebody has changed since then.
	if again, err := app.ReadOnboarding(context.Background(), "."); err != nil || !reflect.DeepEqual(again, now) {
		return fmt.Errorf("nothing was started: %w", cmp.Or(err, app.ErrMoved))
	}
	if err := follow(now, stdout, stderr); err != nil {
		return err
	}
	// The screen of the decision hides what the agent said, so the person says when.
	return waitForEnter(stdout, "\nenter opens PROJECT.md for your approval: ")
}

// follow prints what the agent says. A signal stops the session, and spl goes on only after its end.
func follow(now app.Onboarding, stdout, stderr *os.File) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stop()
	spl, err := os.Executable()
	if err != nil {
		spl = "" // then nobody can read what a real agent says, and its session fails with a reason
	}
	turn, err := app.StartDiscovery(ctx, ".", spl)
	if err != nil {
		return err
	}
	show(stdout, "The agent works. ctrl+c stops it\n") // some adapters say nothing before the end
	ends := context.AfterFunc(ctx, func() { turn.Stop() })
	defer ends()
	tool := ""
	for goesOn := true; goesOn; {
		var said []app.Said
		said, goesOn = turn.Next(context.Background())
		for _, one := range said {
			tool = tell(one, tool, stdout, stderr)
		}
	}
	if turn.Failed() != nil {
		return now.Refused(context.Background(), ".")
	}
	return context.Cause(ctx) // the signal came too late for the session
}

// tell prints what somebody says, and has the name of the tool that the agent uses after it. Often that is the same one many
// times, which one line says.
func tell(one app.Said, tool string, stdout, stderr *os.File) string {
	switch {
	case one.By == app.Problem:
		say(stderr, "%s", one.Text)
	case one.By != app.Tool:
		show(stdout, "\n%s\n", one.Text)
	case one.Text != tool:
		show(stdout, "[%s]\n", one.Text)
	}
	if one.By == app.Tool {
		return one.Text
	}
	return ""
}

// waitForEnter reads one line that the person types after they have seen the text. What they typed before is gone, because
// one of these keys could be the one that decides on the next screen.
func waitForEnter(stdout *os.File, text string) error {
	if err := forget(os.Stdin); err != nil {
		return err
	}
	show(stdout, "%s", text)
	key := make([]byte, 1)
	for key[0] != '\n' {
		if n, err := os.Stdin.Read(key); n == 0 || err != nil {
			show(stdout, "\n")
			return errors.New("spl got no enter, so nothing was started or decided")
		}
	}
	return nil
}
