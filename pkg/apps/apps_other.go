//go:build !windows && !linux

package apps

// List lists nothing: the installed apps of this system are not known.
func List() ([]Entry, error) { return nil, nil }

// Resolve reports ErrNotFound.
func Resolve(source string) (Entry, error) { return Entry{}, ErrNotFound }
