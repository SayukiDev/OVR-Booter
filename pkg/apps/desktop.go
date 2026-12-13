package apps

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The desktop entries of the freedesktop.org specification: an app is a
// .desktop file in the applications folder of one of the data folders, and
// a folder earlier in the list hides the entries of the same ID after it.

// desktopEntry is what a .desktop file says of its app.
type desktopEntry struct {
	name    string
	exec    string
	path    string
	app     bool // Type=Application
	hidden  bool // Hidden or NoDisplay: not to be listed
	deleted bool // Hidden: as if the entry were not there at all
}

// unescape undoes the escapes of a string value.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 's':
			b.WriteByte(' ')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// parseDesktop reads the Desktop Entry group of a .desktop file. locales are
// the names to take a translated Name by, the most wanted first, as "ja_JP"
// then "ja".
func parseDesktop(path string, locales []string) (desktopEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return desktopEntry{}, err
	}
	defer f.Close()

	var (
		e       desktopEntry
		inGroup bool
		// best is the place in locales of the Name taken so far.
		best = len(locales) + 1
	)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			if inGroup {
				// The groups after it are the entry's actions.
				break
			}
			inGroup = line == "[Desktop Entry]"
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !inGroup || !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "Type":
			e.app = value == "Application"
		case "Exec":
			e.exec = unescape(value)
		case "Path":
			e.path = unescape(value)
		case "Hidden":
			if value == "true" {
				e.hidden, e.deleted = true, true
			}
		case "NoDisplay":
			e.hidden = e.hidden || value == "true"
		case "Name":
			if best > len(locales) {
				e.name, best = unescape(value), len(locales)
			}
		default:
			if locale, ok := strings.CutPrefix(key, "Name["); ok {
				locale = strings.TrimSuffix(locale, "]")
				for i, want := range locales {
					if i < best && want == locale {
						e.name, best = unescape(value), i
					}
				}
			}
		}
	}
	return e, sc.Err()
}

// splitExec splits the Exec of an entry into the program and its arguments,
// as the specification quotes them, without the field codes: nothing is
// opened with the app, so the files and URLs they stand for are none.
func splitExec(exec, name, file string) ([]string, error) {
	var (
		args    []string
		cur     strings.Builder
		started bool // cur holds an argument, possibly an empty quoted one
		quoted  bool
	)
	flush := func() {
		if started {
			args = append(args, cur.String())
		}
		cur.Reset()
		started = false
	}
	for i := 0; i < len(exec); i++ {
		ch := exec[i]
		switch {
		case quoted:
			switch ch {
			case '"':
				quoted = false
			case '\\':
				if i+1 < len(exec) {
					i++
					cur.WriteByte(exec[i])
				}
			default:
				cur.WriteByte(ch)
			}
		case ch == '"':
			quoted, started = true, true
		case ch == ' ' || ch == '\t':
			flush()
		case ch == '%' && i+1 < len(exec):
			i++
			switch exec[i] {
			case '%':
				cur.WriteByte('%')
				started = true
			case 'c':
				cur.WriteString(name)
				started = true
			case 'k':
				cur.WriteString(file)
				started = true
			}
			// The others stand for files, URLs and the icon: nothing.
		default:
			cur.WriteByte(ch)
			started = true
		}
	}
	if quoted {
		return nil, errors.New("apps: unclosed quote in Exec")
	}
	flush()
	if len(args) == 0 {
		return nil, errors.New("apps: empty Exec")
	}
	return args, nil
}

// desktopID is the ID of the entry at rel, a path under an applications
// folder: the folders on the way are joined to the name with dashes.
func desktopID(rel string) string {
	return strings.ReplaceAll(filepath.ToSlash(rel), "/", "-")
}

// entryOf makes the entry of a desktop file, or reports false for one that
// is not an app to start by itself. An app that asks for a terminal is one
// all the same: what it would write there is not needed to run it, and the
// tools that register AppImages mark them so (WayVR is one).
func entryOf(id, file string, locales []string) (Entry, bool) {
	d, err := parseDesktop(file, locales)
	if err != nil || !d.app || d.hidden || d.name == "" || d.exec == "" {
		return Entry{}, false
	}
	args, err := splitExec(d.exec, d.name, file)
	if err != nil {
		return Entry{}, false
	}
	return Entry{Source: id, Name: d.name, Path: args[0], Args: args[1:], WorkDir: d.path}, true
}

// listDesktop lists the apps of the applications folders in dirs. A folder
// hides the entries of the same ID in those after it, the ones it marks as
// deleted too.
func listDesktop(dirs []string, locales []string) []Entry {
	var list []Entry
	seen := map[string]bool{}
	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(path string, de fs.DirEntry, err error) error {
			if err != nil || de.IsDir() || !strings.HasSuffix(path, ".desktop") {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return nil
			}
			id := desktopID(rel)
			if seen[id] {
				return nil
			}
			seen[id] = true
			if e, ok := entryOf(id, path, locales); ok {
				list = append(list, e)
			}
			return nil
		})
	}
	return sorted(list)
}

// resolveDesktop finds the entry with an ID in the applications folders.
func resolveDesktop(dirs []string, locales []string, id string) (Entry, error) {
	for _, dir := range dirs {
		var found string
		// The ID's dashes may be folders: the file is looked for by its ID.
		if _, err := os.Stat(filepath.Join(dir, id)); err == nil {
			found = filepath.Join(dir, id)
		} else {
			_ = filepath.WalkDir(dir, func(path string, de fs.DirEntry, err error) error {
				if err != nil || de.IsDir() || found != "" {
					return nil
				}
				if rel, err := filepath.Rel(dir, path); err == nil && desktopID(rel) == id {
					found = path
				}
				return nil
			})
		}
		if found == "" {
			continue
		}
		// The first folder that has the ID decides, as it does in the list.
		if e, ok := entryOf(id, found, locales); ok {
			return e, nil
		}
		return Entry{}, ErrNotFound
	}
	return Entry{}, ErrNotFound
}

// isAppImage reports whether a file is named as an AppImage.
func isAppImage(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".appimage")
}

// appImageName is the name of the app of an AppImage, from its file's:
// of "WayVR-v26.8.0-x86_64.AppImage", "WayVR".
func appImageName(file string) string {
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	// The version and the architecture follow the name, after a dash or an
	// underscore.
	for i := 1; i < len(name)-1; i++ {
		if name[i] != '-' && name[i] != '_' {
			continue
		}
		next := name[i+1:]
		digit := next[0] >= '0' && next[0] <= '9'
		version := len(next) > 1 && (next[0] == 'v' || next[0] == 'V') && next[1] >= '0' && next[1] <= '9'
		arch := false
		for _, a := range []string{"x86_64", "amd64", "x64", "aarch64", "arm64", "linux"} {
			arch = arch || strings.HasPrefix(strings.ToLower(next), a)
		}
		if digit || version || arch {
			return name[:i]
		}
	}
	return name
}

// appImageEntry makes the entry of the AppImage at file, which is its own
// source, or reports false when there is no such program.
func appImageEntry(file string) (Entry, bool) {
	info, err := os.Stat(file)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return Entry{}, false
	}
	return Entry{Source: file, Name: appImageName(file), Path: file}, true
}

// listAppImages lists the AppImages lying in dirs that no entry of known
// starts: one put there by hand has no desktop entry.
func listAppImages(dirs []string, known []Entry) []Entry {
	have := map[string]bool{}
	for _, e := range known {
		have[e.Path] = true
		// An entry may start its AppImage through another program.
		for _, arg := range e.Args {
			if isAppImage(arg) {
				have[arg] = true
			}
		}
	}
	var list []Entry
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			path := filepath.Join(dir, f.Name())
			if !isAppImage(f.Name()) || have[path] {
				continue
			}
			if e, ok := appImageEntry(path); ok {
				have[path] = true
				list = append(list, e)
			}
		}
	}
	return list
}
