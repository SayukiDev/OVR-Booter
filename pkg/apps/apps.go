// Package apps lists the apps installed on the system: the desktop entries
// of Linux, and the shortcuts of the Start menu of Windows.
package apps

import (
	"errors"
	"sort"
	"strings"
)

// Entry is one installed app and how it is started.
type Entry struct {
	// Source names the entry, for Resolve to read it again later: the ID of
	// a desktop entry, or the path of a shortcut.
	Source string
	Name   string
	// Path is the program, either a full path or a name to look up in PATH,
	// and Args what it is given.
	Path string
	Args []string
	// WorkDir is where the app wants to start, or "".
	WorkDir string
}

// ErrNotFound says the source names no app that can be started.
var ErrNotFound = errors.New("apps: no such app")

// Indirect reports whether the entry only hands the start over to something
// else, as a Steam game's does: the app itself then belongs to another
// process, and whoever started the entry can neither tell whether it runs
// nor stop it.
func (e Entry) Indirect() bool {
	name := strings.ToLower(e.Path)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	switch strings.TrimSuffix(name, ".exe") {
	case "steam", "xdg-open", "gtk-launch", "explorer":
		return true
	}
	return false
}

// sorted orders the entries by name, as a list to choose from.
func sorted(list []Entry) []Entry {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := strings.ToLower(list[i].Name), strings.ToLower(list[j].Name)
		if a != b {
			return a < b
		}
		return list[i].Source < list[j].Source
	})
	return list
}
