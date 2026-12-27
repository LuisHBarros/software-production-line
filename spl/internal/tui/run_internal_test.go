package tui

import (
	"context"
	"testing"
)

// The app can end at once, for example if it cannot draw any more. Then nobody would wait for the decision.
func TestTheEndWaitsForTheDecision(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	now := &writing{stop: stop, done: make(chan struct{})}
	go func() {
		defer close(now.done)
		<-ctx.Done()
		now.answer.err = context.Cause(ctx)
	}()
	m := model{directory: t.TempDir(), deciding: true}
	m.decision.writing = now
	m = m.settle()
	if m.decision.writing != nil || m.decision.notice != context.Canceled.Error() || m.decided.text != "" || m.left() != nil {
		t.Errorf("the decision is %+v and %+v", m.decision, m.decided)
	}
}
