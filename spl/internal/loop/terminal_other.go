//go:build !linux

package loop

import "errors"

// openTerminal works only on Linux so far. Elsewhere the loop prints to a pipe, as in ralph.sh | cat.
func (o *output) openTerminal() error { return errors.ErrUnsupported }
