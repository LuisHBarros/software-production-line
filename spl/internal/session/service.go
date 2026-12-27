package session

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/gitx"
	"github.com/LuisHBarros/software-production-line/spl/internal/store"
)

// ErrBusy says that the worktree has a session already.
var ErrBusy = errors.New("another session is still running in this worktree")

// Service starts the sessions of a program. The zero value is ready.
type Service struct {
	// How long a stage and a loop have to end after Stop, before they are killed. 0 is the default.
	StagePatience, LoopPatience time.Duration

	mutex   sync.Mutex
	running map[string]bool // by the Git directory of the worktree
}

const (
	// stagePatience is what the loop gives a session too.
	stagePatience = 3 * time.Second
	// loopPatience is much longer than the loop needs to end its session and to put its changes away, because a loop that
	// is killed leaves both to the next one.
	loopPatience = time.Minute
	// ending is how long the lock of a session that is just ending may still be there. The loop waits as long.
	ending = time.Second
)

func (s *Service) stagePatience() time.Duration { return cmp.Or(s.StagePatience, stagePatience) }
func (s *Service) loopPatience() time.Duration  { return cmp.Or(s.LoopPatience, loopPatience) }

// claim keeps other sessions of this program out of a worktree until release is called.
func (s *Service) claim(worktree string) (release func(), err error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.running[worktree] {
		return nil, ErrBusy
	}
	if s.running == nil {
		s.running = map[string]bool{}
	}
	s.running[worktree] = true
	return func() {
		s.mutex.Lock()
		defer s.mutex.Unlock()
		delete(s.running, worktree)
	}, nil
}

// lock takes the lock that scripts/ralph.sh takes, in the Git directory of the worktree. The processes of a session get
// the open file, so the lock also holds while one of them survives spl.
func lock(directory string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(directory, "production-line.lock"), os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return nil, err
	}
	if err := store.Lock(file, ending); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = ErrBusy
		}
		return nil, err
	}
	return file, nil
}

// unlock lets others in again, also if something that nobody found has the file open.
func unlock(file *os.File) { syscall.Flock(int(file.Fd()), syscall.LOCK_UN) }

// privateFile is the file for the events of the agents of a session.
func privateFile(root string) (*store.PrivateFile, error) {
	directory, err := store.Directory(root)
	if err != nil {
		return nil, err
	}
	return store.NewPrivateFile(directory, "session")
}

func gitDirectory(root string) (string, error) { return gitx.Repository{Root: root}.Directory() }
