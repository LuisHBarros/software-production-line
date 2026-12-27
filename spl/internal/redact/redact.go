// Package redact replaces secrets in what spl stores: the values of variables whose names say that they
// are secret, bearer tokens, private key blocks and keys with a known prefix.
//
// It cannot find a secret that looks like nothing special, for example a password that only a file has,
// or one that is encoded as a whole, as in base64.
package redact

import (
	"bytes"
	"cmp"
	"io"
	"slices"
	"strings"
)

// Mark stands where a secret was.
const Mark = "[redacted]"

// Secrets knows the values that must not be stored. Several goroutines may use it.
type Secrets struct {
	values []value
	// longest is how many bytes the longest value can take in a text, in every form.
	longest int
}

// New knows the secrets in an environment, which has the form of os.Environ.
func New(environment []string) *Secrets {
	secrets := &Secrets{}
	seen := map[string]bool{}
	for _, entry := range environment {
		name, text, _ := strings.Cut(entry, "=")
		if !isSecret(name) {
			continue
		}
		for _, text := range worthHiding(text) {
			if seen[text] {
				continue
			}
			seen[text] = true
			for _, one := range valuesOf(text) {
				secrets.values = append(secrets.values, one)
				secrets.longest = max(secrets.longest, one.widest())
			}
		}
	}
	return secrets
}

// Text is a text without its secrets.
func (s *Secrets) Text(text string) string {
	found, _ := s.find(text, true)
	return string(replace(nil, text, found))
}

// Args are the arguments of a program without their secrets.
func (s *Secrets) Args(args []string) []string {
	hidden := make([]string, len(args))
	for i, arg := range args {
		hidden[i] = s.Text(arg)
		if i > 0 && strings.HasSuffix(strings.ToLower(args[i-1]), "bearer") {
			hidden[i] = Mark // nobody quoted the header
		}
	}
	return hidden
}

// span is a part of a text.
type span struct{ start, end int }

// spans are found from left to right by one search, so that many that touch need no memory.
type spans []span

func (s *spans) add(start, end int) {
	if last := len(*s) - 1; last >= 0 && start >= (*s)[last].start && start <= (*s)[last].end {
		(*s)[last].end = max(end, (*s)[last].end)
		return
	}
	*s = append(*s, span{start, end})
}

// find has the secrets of a text in their order, without overlaps. Every search reads the text as it is,
// so one secret cannot hide a part of another.
func (s *Secrets) find(text string, complete bool) (found spans, keys blocks) {
	keys = privateKeys(text, complete)
	all := append(slices.Clone(keys.found), tokens(text)...)
	broken := withoutBreaks(text)
	for _, value := range s.values {
		all = append(all, value.in(text)...)
		all = append(all, broken.find(value)...)
	}
	slices.SortFunc(all, func(a, b span) int { return cmp.Compare(a.start, b.start) })
	for _, one := range all {
		found.add(one.start, one.end)
	}
	return found, keys
}

// replace appends a text with marks to what is there.
func replace(to []byte, text string, found spans) []byte {
	at := 0
	for _, one := range found {
		to = append(append(to, text[at:one.start]...), Mark...)
		at = one.end
	}
	return append(to, text[at:]...)
}

// Writer writes a text without its secrets, also if one comes in several parts. It holds back the last
// lines, because a secret can begin there.
type Writer struct {
	secrets *Secrets
	to      io.Writer
	held    []byte
	enough  int   // how much has to be there for the next search, so that a long rest is not searched all the time
	err     error // after it nothing is written any more
}

// NewWriter writes to another writer. Close writes the rest.
func (s *Secrets) NewWriter(to io.Writer) *Writer { return &Writer{secrets: s, to: to} }

// Write takes the next part of the text.
func (w *Writer) Write(part []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	w.held = append(w.held, part...)
	if len(w.held) > w.enough && bytes.IndexByte(part, '\n') >= 0 {
		w.pass(false, w.secrets.longest)
	}
	if w.err != nil {
		return 0, w.err
	}
	return len(part), nil
}

// Close writes what Write held back. It does not close the other writer.
func (w *Writer) Close() error {
	if w.err == nil {
		w.pass(true, 0)
	}
	return w.err
}

// Flush writes the whole lines that Write held back, for a person who waits for them. Only a private key without an end
// stays. It is for a time in which nothing comes: a value that a program breaks into lines is found only if all of them
// are there.
func (w *Writer) Flush() error {
	if w.err == nil && len(w.held) > 0 {
		w.pass(false, 0)
	}
	return w.err
}

// pass writes all lines that no later text can change. The rest is searched again with what follows. A value can still
// begin in the margin at the end.
func (w *Writer) pass(complete bool, margin int) {
	text := string(w.held)
	found, keys := w.secrets.find(text, complete)
	end := len(text)
	if !complete {
		end = w.secrets.safeEnd(text, found, keys, margin)
	}
	found = slices.DeleteFunc(found, func(one span) bool { return one.start >= end })
	_, w.err = w.to.Write(replace(nil, text[:end], found))
	w.held = append(w.held[:0], text[end:]...)
	w.enough = max(w.secrets.longest, len(w.held)+len(w.held)/4)
}

// safeEnd is a place that no secret goes over, and from which the rest can be searched alone.
func (s *Secrets) safeEnd(text string, found spans, keys blocks, margin int) int {
	end := lineAt(text, max(0, min(keys.undecided, len(text)-margin)))
	for {
		before := end
		if one, ok := found.over(end); ok {
			if len(text)-one.start > s.longest+2*widestKey {
				return one.end // one secret after the other, without an end
			}
			end = lineAt(text, one.start)
		}
		// The last start of a key is enough, because all are searched equally far.
		if one, ok := keys.open.over(end); ok {
			end = lineAt(text, one.start)
		}
		if end == before {
			return end
		}
	}
}

// over is the last span that begins before a place, if it ends after it.
func (s spans) over(place int) (span, bool) {
	next, _ := slices.BinarySearchFunc(s, place, func(one span, at int) int { return one.start - at })
	if next == 0 || s[next-1].end <= place {
		return span{}, false
	}
	return s[next-1], true
}

// lineAt is where the line of a place begins.
func lineAt(text string, place int) int { return strings.LastIndexByte(text[:place], '\n') + 1 }
