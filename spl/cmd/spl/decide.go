package main

import "os"

// decide runs spl decide with the arguments after that word.
func decide(args []string, stdout, stderr *os.File) int { return usage(stderr) }
