package loop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/redact"
)

// tooLong is when a test gives up.
const tooLong = 20 * time.Second

// quickly fails if something waits for the disk.
func quickly(t *testing.T, what string, do func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		do()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(tooLong):
		t.Fatalf("%s waits", what)
	}
}

func logFile(t *testing.T) *os.File {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func logged(t *testing.T, file *os.File) string {
	t.Helper()
	text, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func TestALogHasEveryLineWithoutSecrets(t *testing.T) {
	file := logFile(t)
	log := newLog(file, redact.New([]string{"A_KEY=made-up-value"}))
	log.add("one")
	log.add("the key is made-up-")
	log.add("value")
	log.add("")
	log.end()
	log.add("too late")
	if err := log.finish(nil); err != nil {
		t.Error(err)
	}
	if got, want := logged(t, file), "one\nthe key is [redacted]\n\n"; got != want {
		t.Errorf("the log is %q, want %q", got, want)
	}
}

// A disk that hangs is here a pipe that nobody reads.
func TestALogDoesNotWaitForTheDisk(t *testing.T) {
	_, file := pipe(t)
	log := newLog(file, redact.New(nil))
	line := strings.Repeat("a line ", 150_000)
	quickly(t, "add", func() {
		for range 200 {
			log.add(line)
		}
	})
	log.end()
	if held := cap(log.next(nil)); held > 4*mostWaiting {
		t.Errorf("%d bytes wait", held)
	}
	stopped := make(chan struct{})
	time.AfterFunc(100*time.Millisecond, func() { close(stopped) })
	quickly(t, "finish", func() {
		if err := log.finish(stopped); err == nil || !strings.Contains(err.Error(), file.Name()) {
			t.Errorf("finish returns %v, want an error with the path", err)
		}
	})
}

// After a gap nobody could tell what belongs to a private key, so the log ends there and says so.
func TestALogEndsWhereTheOutputIsTooFast(t *testing.T) {
	reader, file := pipe(t)
	log := newLog(file, redact.New(nil))
	text := make(chan string)
	filler := strings.Repeat("a line ", 150_000)
	log.add("the first line")
	for range 200 {
		log.add(filler)
	}
	log.add("after the gap")
	log.end()
	go func() {
		all, buffer := []byte{}, make([]byte, 1<<20)
		for {
			n, err := reader.Read(buffer)
			all = append(all, buffer[:n]...)
			if err != nil {
				text <- string(all)
				return
			}
		}
	}()
	if err := log.finish(nil); err == nil || !strings.Contains(err.Error(), file.Name()) {
		t.Fatalf("finish returns %v, want an error with the path", err)
	}
	got := <-text
	if !strings.HasPrefix(got, "the first line\n") || strings.Contains(got, "after the gap") ||
		!strings.HasSuffix(got, "\n"+tooFast+"\n") {
		t.Errorf("the log has %d bytes, from %.20q to %q", len(got), got, got[max(0, len(got)-100):])
	}
}

// A line that was cut could begin in the middle of a secret. See longest.
func TestALogLeavesOutAnEndlessLine(t *testing.T) {
	file := logFile(t)
	log := newLog(file, redact.New(nil))
	log.add("one")
	log.add(strings.Repeat("x", longest/2))
	log.add("two")
	log.end()
	if err := log.finish(nil); err != nil {
		t.Error(err)
	}
	if got, want := logged(t, file), "one\n[a line of 8388608 bytes is left out]\ntwo\n"; got != want {
		t.Errorf("the log is %.100q, want %q", got, want)
	}
}

func TestALogOnAFullDisk(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("there is no /dev/full here")
	}
	log := newLog(full, redact.New(nil))
	for range 1000 {
		log.add("a line")
	}
	log.end()
	if err := log.finish(nil); err == nil || !strings.Contains(err.Error(), "/dev/full") {
		t.Errorf("finish returns %v, want an error with the path", err)
	}
}
