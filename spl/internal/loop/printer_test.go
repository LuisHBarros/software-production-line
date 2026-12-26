package loop

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LuisHBarros/software-production-line/spl/internal/testrepo"
)

func pipe(t *testing.T) (reader, writer *os.File) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		reader.Close()
		writer.Close()
	})
	return reader, writer
}

// Nobody reads for a while, and there is more than the printer holds. It has to stop there, and to print
// everything in its order later.
func TestThePrinterHoldsOnlySoMuch(t *testing.T) {
	reader, writer := pipe(t)
	printer := newPrinter(writer, func() { t.Error("the printer gave up") })
	var want bytes.Buffer
	for number := 0; want.Len() < 5*ahead; number++ {
		fmt.Fprintln(&want, number)
	}
	added := make(chan int, want.Len())
	longest := make(chan time.Duration, 1)
	go func() {
		var waited time.Duration
		for piece := range bytes.Lines(want.Bytes()) {
			waited = max(waited, printer.add(piece))
			added <- len(piece)
		}
		longest <- waited
		printer.end()
		writer.Close()
	}()

	time.Sleep(500 * time.Millisecond)
	total := 0
	for range len(added) {
		total += <-added
	}
	// One part waits, another is being printed, and the pipe has some of that.
	if total < ahead || total > 2*ahead+100<<10 {
		t.Errorf("it took %d bytes, and it may hold %d", total, ahead)
	}
	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, want.Bytes()) {
		t.Errorf("%v: it printed %d bytes, want the same %d", err, len(got), want.Len())
	}
	if waited := <-longest; waited < 100*time.Millisecond {
		t.Errorf("it says that nobody waited for more than %v", waited)
	}
}

func TestThePrinterGivesUpWhenNobodyCanRead(t *testing.T) {
	reader, writer := pipe(t)
	refused := make(chan struct{})
	printer := newPrinter(writer, func() { close(refused) })
	reader.Close()
	printer.add([]byte("one\n"))
	select {
	case <-refused:
	case <-time.After(10 * time.Second):
		t.Fatal("the loop does not see that nobody reads")
	}
	for range 3 {
		printer.add(make([]byte, ahead)) // and does not wait
	}
	printer.end()
}

// If a session starts while nobody can hear it, its state file is gone afterwards.
func TestALateSessionIsReported(t *testing.T) {
	for _, late := range []bool{true, false} {
		root := testrepo.New(t, "go")
		recorder, err := NewRecorder(About{Root: root, Feature: ".production-line/features/tips", Adapter: "agent"})
		if err != nil {
			t.Fatal(err)
		}
		recorder.started(time.Now())
		recorder.output("== T01 2-test", late)
		recorder.output("ralph: DONE: no open tasks", late)
		err = recorder.ended(0, 0)
		if late != (err != nil && strings.Contains(err.Error(), "may be missing")) {
			t.Errorf("if late is %t, the error is %v", late, err)
		}
	}
}
