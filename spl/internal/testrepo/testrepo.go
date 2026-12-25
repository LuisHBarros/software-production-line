// Package testrepo makes throwaway repositories for the tests of spl.
package testrepo

import "testing"

// New copies the fixture of a stack into a Git repository that ends with the test, and returns
// its directory.
func New(t testing.TB, stack string) string {
	t.Helper()
	t.Fatal("testrepo.New is not implemented")
	return ""
}
