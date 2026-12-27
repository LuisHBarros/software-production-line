package main_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/LuisHBarros/software-production-line/spl/internal/testagent"
	"github.com/LuisHBarros/software-production-line/spl/internal/workflow"
)

// terminal makes a terminal: what is written to person is typed in it.
func terminal(t *testing.T) (person, program *os.File) {
	t.Helper()
	person, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { person.Close() })
	number, err := unix.IoctlGetInt(int(person.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(int(person.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	program, err = os.OpenFile("/dev/pts/"+strconv.Itoa(number), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { program.Close() })
	return person, program
}

// The agent uses the terminal itself, so its one session has all turns.
func TestAConversationOnTheScreen(t *testing.T) {
	script := testagent.Script{Fixture: "go", Steps: []testagent.Step{{Asks: whole}, {Asks: refuse}, {Asks: whole}}}
	for typed, want := range map[string]struct{ said, messages []string }{
		"Yes.\nYes, too.\nNo.\nnobody reads this\n": {
			[]string{whole, refuse, whole, "Do you approve these requirements?"}, []string{"Yes.", "Yes, too.", "No."}},
		"Yes.\n\x04": {[]string{whole, refuse}, []string{"Yes."}}, // the person leaves
	} {
		p := newProject(t, script)
		text := p.text(workflow.Requirements)
		usage := filepath.Join(t.TempDir(), "usage")
		cmd := p.command("first", text, "PL_STAGE="+workflow.Requirements, "PL_INTERACTIVE=screen", "PL_MODEL=large",
			"PL_USAGE_FILE="+usage)
		person, program := terminal(t)
		if _, err := person.WriteString(typed); err != nil {
			t.Fatal(err)
		}
		cmd.ExtraFiles = []*os.File{program} // is 3 in the session
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 3}

		got := finish(t, cmd)

		if got.code != 0 || got.stderr != "" {
			t.Fatalf("the session ends with %+v", got)
		}
		var said, messages []string
		for line := range strings.Lines(got.stdout) {
			if strings.HasSuffix(line, "?\n") {
				said = append(said, strings.TrimSpace(line))
			}
		}
		expect(t, "what the agent asks", said, want.said)
		for _, turn := range p.turns() {
			expect(t, "the session of a turn", turn.Session, "first-1")
			messages = append(messages, turn.Message)
		}
		expect(t, "the messages", messages, append([]string{text}, want.messages...))
		// Nothing can read what an agent draws on a screen.
		expect(t, "the usage", read(t, usage), `{"task":null,"stage":"0-requirements","tool":"first","model":null,`+
			`"tokens_in":null,"tokens_out":null,"cost_usd":null,"cost_source":null}`+"\n")
		if _, err := os.Stat(p.events); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("there are events of a screen: %v", err)
		}
	}
}
