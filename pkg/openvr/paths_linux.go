package openvr

import (
	"os"
	"path/filepath"
)

const libraryName = "libopenvr_api.so"

// libraryCandidates lists where libopenvr_api.so may be: next to the
// executable first, then the SteamVR installations. Only full paths: a bare
// name would have the loader look through the system's libraries, for one
// that is not SteamVR's.
func libraryCandidates() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), libraryName))
	}
	home, _ := os.UserHomeDir()
	// SteamVR registers its runtime under ~/.config/openvr.
	var configs []string
	if dir, err := os.UserConfigDir(); err == nil {
		configs = append(configs, dir)
	}
	// Steam roots: the usual one, the link Steam keeps to it, and Flatpak's.
	var roots []string
	if home != "" {
		flatpak := filepath.Join(home, ".var", "app", "com.valvesoftware.Steam")
		configs = append(configs, filepath.Join(flatpak, ".config"))
		roots = append(roots,
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(flatpak, ".local", "share", "Steam"),
		)
	}
	for _, dir := range configs {
		for _, rt := range runtimePaths(filepath.Join(dir, "openvr")) {
			out = append(out, filepath.Join(rt, "bin", "linux64", libraryName))
		}
	}
	for _, root := range roots {
		out = append(out, filepath.Join(root, "steamapps", "common", "SteamVR", "bin", "linux64", libraryName))
	}
	return out
}
