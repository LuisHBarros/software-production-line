// Package project finds PROJECT.md and reads its settings, with the same rules as scripts/lib.sh.
package project

import "errors"

// Project is a project that has a PROJECT.md.
type Project struct {
	// Dir is the directory of PROJECT.md: relative to the root of the project if it is inside it.
	Dir string
}

// Find looks for PROJECT.md in the project with this root.
func Find(root string) (*Project, error) {
	return nil, errors.New("not implemented")
}

// Setting is the value of the first line "- key: value".
func (p *Project) Setting(key string) (string, error) {
	return "", errors.New("not implemented")
}

// List has the items of a setting that is a list separated by commas.
func (p *Project) List(key string) ([]string, error) {
	return nil, errors.New("not implemented")
}
