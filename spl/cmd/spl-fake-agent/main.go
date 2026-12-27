// Command spl-fake-agent is an agent for the tests of spl, which plays every stage without a real one. An adapter that
// testagent makes starts it:
//
//	spl-fake-agent <tool> <directory> [arguments of the agent]
//
// The directory has the script. See spl/internal/testagent.
package main

func main() {}
