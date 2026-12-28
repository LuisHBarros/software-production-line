package session

import (
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/agents"
	"github.com/LuisHBarros/software-production-line/spl/internal/loop"
	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

// Loop is a start of scripts/ralph.sh as a session.
type Loop struct {
	loop.Loop        // a stream that is nil is /dev/null. The service sets the fields for whoever watches
	Root      string // of the worktree, or empty if the directory is in none. Then the loop says so
	Recorder  *loop.Recorder
	Missed    error // why there is no recorder
}

// StartLoop starts the loop. It is an error if this program has a session in the worktree. If another one has, the loop
// itself refuses to run, and says so. An error also means that the loop could not start.
func (s *Service) StartLoop(l Loop) (*Session, error) {
	worktree := l.Directory
	if l.Root != "" {
		if directory, err := gitDirectory(l.Root); err == nil {
			worktree = directory
		}
	}
	release, err := s.claim(worktree)
	if err != nil {
		return nil, err
	}
	session, err := s.runLoop(l, release)
	if err != nil {
		release()
	}
	return session, err
}

func (s *Service) runLoop(l Loop, release func()) (*Session, error) {
	nothing, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	unseen := l.Stdout == nil
	for _, stream := range []**os.File{&l.Stdin, &l.Stdout, &l.Stderr} {
		if *stream == nil {
			*stream = nothing
		}
	}
	session := newSession(nil, redact.New(os.Environ()))
	file, _ := privateFile(l.Root) // without one only the events of the agents are missing
	mark := newMark()
	l.Variables = append(slices.Clone(l.Variables), mark.variable())
	if file != nil {
		l.Variables = append(l.Variables, agents.EventsVariable+"="+file.Path)
	}
	feed := newFeed(session, file, l.Recorder != nil)
	l.Heard = feed.hears
	if unseen {
		l.Printed = feed.prints
	}
	stop := make(chan os.Signal, 2)
	l.Stop = stop
	session.clean = func() error { return mark.clean(0) }
	session.ask = func() {
		stop <- syscall.SIGTERM
		time.AfterFunc(s.loopPatience(), func() { stop <- syscall.SIGKILL })
	}
	started, failed := make(chan struct{}), make(chan error, 1)
	l.Started = func() { close(started) }
	go func() {
		defer nothing.Close()
		code, missed, err := l.Run(l.Recorder)
		if err != nil {
			file.Remove()
			failed <- err
			return
		}
		end := End{Code: code, Stopped: session.stopped.Load(), Missed: missed}
		if l.Missed != nil {
			end.Missed = l.Missed
		}
		// A loop that ends by itself leaves nothing. One that was killed could not see to that.
		if end.Stopped {
			end.Problem = mark.clean(0)
		} else if code > 128 {
			end.Problem = mark.left() // its session goes on, as without spl, and Stop can still end it
		}
		feed.finish()
		file.Remove()
		release()
		session.ends(feed, end)
	}()
	select {
	case err := <-failed:
		return nil, err
	case <-started:
		go feed.run()
		return session, nil
	}
}
