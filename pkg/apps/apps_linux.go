package apps

import (
	"os"
	"path/filepath"
	"strings"
)

// dataDirs are the applications folders, the user's own first.
func dataDirs() []string {
	home, _ := os.UserHomeDir()
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" && home != "" {
		base = filepath.Join(home, ".local", "share")
	}
	shared := os.Getenv("XDG_DATA_DIRS")
	if shared == "" {
		shared = "/usr/local/share:/usr/share"
	}
	all := append([]string{base}, filepath.SplitList(shared)...)
	// Flatpak's exports are in XDG_DATA_DIRS of a desktop session, but not
	// of a process SteamVR started.
	if home != "" {
		all = append(all, filepath.Join(home, ".local", "share", "flatpak", "exports", "share"))
	}
	all = append(all, "/var/lib/flatpak/exports/share")

	var dirs []string
	seen := map[string]bool{}
	for _, d := range all {
		if d == "" {
			continue
		}
		d = filepath.Join(filepath.Clean(d), "applications")
		if !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// locales are the names a translated Name is taken by: of "ja_JP.UTF-8",
// "ja_JP" and then "ja".
func locales() []string {
	lang := ""
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang = os.Getenv(key); lang != "" {
			break
		}
	}
	lang, _, _ = strings.Cut(lang, ".")
	lang, _, _ = strings.Cut(lang, "@")
	if lang == "" || lang == "C" || lang == "POSIX" {
		return nil
	}
	if short, _, ok := strings.Cut(lang, "_"); ok {
		return []string{lang, short}
	}
	return []string{lang}
}

// appImageDirs are the folders AppImages are kept in by convention.
func appImageDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, "Applications"),
		filepath.Join(home, "AppImages"),
		filepath.Join(home, ".local", "bin"),
	}
}

// List lists the installed apps by name: those with a desktop entry, and
// the AppImages without one.
func List() ([]Entry, error) {
	list := listDesktop(dataDirs(), locales())
	return sorted(append(list, listAppImages(appImageDirs(), list)...)), nil
}

// Resolve reads the app a source names again.
func Resolve(source string) (Entry, error) {
	// An AppImage without a desktop entry is its own source.
	if filepath.IsAbs(source) {
		if e, ok := appImageEntry(source); ok && isAppImage(source) {
			return e, nil
		}
		return Entry{}, ErrNotFound
	}
	return resolveDesktop(dataDirs(), locales(), source)
}
