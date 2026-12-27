package store

// PrivateFile is a file for one run, in a directory of its own. The functions are empty so far.
type PrivateFile struct{ Path string }

func NewPrivateFile(directory, name string) (*PrivateFile, error) { return &PrivateFile{}, nil }
func (f *PrivateFile) Next() []string                             { return nil }
func (f *PrivateFile) Remove()                                    {}
