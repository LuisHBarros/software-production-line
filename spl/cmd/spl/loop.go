package main

import (
	"fmt"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// loop runs spl loop with the arguments after that word, which are those of ralph.sh. The loop itself says
// what is wrong with them.
func loop(args []string, stdout, stderr *os.File) int {
	spl, err := os.Executable()
	if err != nil {
		spl = "" // then the tokens and the costs are unknown
	}
	code, missed, err := app.RunLoop(".", args, spl, os.Stdin, stdout, stderr)
	if err != nil {
		return failed(stderr, err)
	}
	if missed != nil {
		fmt.Fprintf(stderr, "spl: warning: this run is not recorded, or not all of it: %v\n", missed)
	}
	return code
}

// session runs spl usage <tool> <command>…, which only the adapters start. They become this command, so it does
// what the agent would do.
func session(args []string, stdout, stderr *os.File) int {
	code, err := app.RunSession(args[0], args[1:], os.Stdin, stdout, stderr)
	if err != nil {
		return failed(stderr, err)
	}
	return code
}
