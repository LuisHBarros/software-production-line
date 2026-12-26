// Package redact replaces secrets in what spl stores.
package redact

import "io"

// Mark stands where a secret was.
const Mark = "[redacted]"

// Secrets knows the values that must not be stored.
type Secrets struct{}

// New knows the secrets in an environment, which has the form of os.Environ.
func New(environment []string) *Secrets { return &Secrets{} }

// Text is a text without its secrets.
func (s *Secrets) Text(text string) string { return "" }

// Args are the arguments of a program without their secrets.
func (s *Secrets) Args(args []string) []string { return nil }

// Writer writes a text without its secrets.
type Writer struct{}

// NewWriter writes to another writer. Close writes the rest.
func (s *Secrets) NewWriter(to io.Writer) *Writer { return &Writer{} }

// Write takes the next part of the text.
func (w *Writer) Write(part []byte) (int, error) { return 0, nil }

// Close writes what Write held back.
func (w *Writer) Close() error { return nil }
