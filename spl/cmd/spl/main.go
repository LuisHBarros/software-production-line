// Command spl shows where a feature of the production line stands.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns the exit code: 1 if the command failed, and 2 if it does not exist.
func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "version":
		return version(stdout, stderr)
	case len(args) > 0 && args[0] == "status":
		return status(args[1:], stdout, stderr)
	}
	return usage(stderr)
}

func version(stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "spl %s\n", app.Version())
	directory, err := app.FrameworkDir()
	if err != nil {
		return failed(stderr, err)
	}
	fmt.Fprintf(stdout, "framework %s\n", directory)
	return 0
}

func usage(stderr io.Writer) int {
	fmt.Fprintln(stderr, "usage: spl version\n       spl status [--json] [feature-dir]")
	return 2
}

func failed(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "spl: %v\n", err)
	return 1
}
