"""terminal.py <file> <command>…: runs a command in a pseudo-terminal and presses Ctrl-C.

It waits for the file first. It prints the output, and returns the exit code of the command,
or 124 if the command did not end within 5 seconds after Ctrl-C.
"""
import os
import pty
import select
import signal
import sys
import termios
import time

ready, command = sys.argv[1], sys.argv[2:]
pid, terminal = pty.fork()
if pid == 0:
    # The tests run in the background, where Bash ignores Ctrl-C. A program inherits that.
    signal.signal(signal.SIGINT, signal.SIG_DFL)
    attributes = termios.tcgetattr(0)
    attributes[3] &= ~termios.ECHO  # no ^C in the output
    termios.tcsetattr(0, termios.TCSANOW, attributes)
    os.execvp(command[0], command)

pressed = False
deadline = time.monotonic() + 15
while time.monotonic() < deadline:
    if not pressed and os.path.exists(ready):
        os.write(terminal, b"\x03")
        pressed = True
        deadline = time.monotonic() + 5
    if select.select([terminal], [], [], 0.05)[0]:
        try:
            output = os.read(terminal, 65536)
        except OSError:  # Linux: every process has closed the terminal
            output = b""
        sys.stdout.buffer.write(output.replace(b"\r\n", b"\n"))
        sys.stdout.flush()
    done, status = os.waitpid(pid, os.WNOHANG)
    if done:
        sys.exit(os.waitstatus_to_exitcode(status) % 256)

os.kill(pid, signal.SIGKILL)
sys.exit(124)
