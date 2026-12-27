package session

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A process has no variables for a moment while it starts another program in its place.
func TestAProcessThatReplacesItselfIsFound(t *testing.T) {
	script := filepath.Join(t.TempDir(), "again.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec \"$0\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	const many = 100
	left := 0
	for i := range many {
		mark := newMark()
		one := exec.Command(script)
		one.Env = append(os.Environ(), mark.variable())
		if err := one.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(i) * 100 * time.Microsecond) // each time at another moment
		if err := mark.clean(0); err != nil {
			t.Error(err)
		}
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", one.Process.Pid))
		if err == nil && !bytes.HasPrefix(stat[bytes.LastIndexByte(stat, ')')+1:], []byte(" Z")) {
			left++
		}
		one.Process.Signal(syscall.SIGKILL)
		one.Wait()
		if err != nil {
			t.Skip("only Linux says which processes have a variable")
		}
	}
	if left > 0 {
		t.Errorf("%d of %d still run", left, many)
	}
}
