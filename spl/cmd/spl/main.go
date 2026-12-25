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
	if len(args) != 1 || args[0] != "version" {
		fmt.Fprintln(stderr, "usage: spl version")
		return 2
	}
	fmt.Fprintf(stdout, "spl %s\n", app.Version())
	directory, err := app.FrameworkDir()
	if err != nil {
		fmt.Fprintf(stderr, "spl: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "framework %s\n", directory)
	return 0
}
