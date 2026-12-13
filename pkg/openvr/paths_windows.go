package openvr

import (
	"os"
	"path/filepath"
)

const libraryName = "openvr_api.dll"

// libraryCandidates lists where openvr_api.dll may be: next to the executable
// first, then the SteamVR installations. Only full paths: a bare name would
// have Windows look in the working directory too.
func libraryCandidates() []string {
	var out []string
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), libraryName))
	}
	// SteamVR registers its runtime under %LOCALAPPDATA%\openvr.
	for _, rt := range runtimePaths(filepath.Join(os.Getenv("LOCALAPPDATA"), "openvr")) {
		out = append(out, filepath.Join(rt, "bin", "win64", libraryName))
	}
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if root != "" {
			out = append(out, filepath.Join(root, "Steam", "steamapps", "common", "SteamVR", "bin", "win64", libraryName))
		}
	}
	return out
}
