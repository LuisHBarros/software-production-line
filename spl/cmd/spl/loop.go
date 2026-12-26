package main

import (
	"fmt"
	"os"

	"github.com/LuisHBarros/software-production-line/spl/internal/app"
)

// loop runs spl loop with the arguments after that word, which are those of ralph.sh. The loop itself says
// what is wrong with them.
func loop(args []string, stdout, stderr *os.File) int {
	code, missed, err := app.RunLoop(".", args, os.Stdin, stdout, stderr)
	if err != nil {
		return failed(stderr, err)
	}
	if missed != nil {
		fmt.Fprintf(stderr, "spl: warning: this run is not recorded, or not all of it: %v\n", missed)
	}
	return code
}
