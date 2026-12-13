package overlay

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// AppKey names the booter to SteamVR, as an application and as an overlay.
const AppKey = "sayukidev.ovrbooter"

// AppName is what SteamVR shows for the booter.
const AppName = "OVR Booter"

// VRArg is the argument SteamVR starts the booter with.
const VRArg = "-vr"

type manifestApp struct {
	AppKey             string                       `json:"app_key"`
	LaunchType         string                       `json:"launch_type"`
	BinaryPathWindows  string                       `json:"binary_path_windows,omitempty"`
	BinaryPathLinux    string                       `json:"binary_path_linux,omitempty"`
	Arguments          string                       `json:"arguments"`
	IsDashboardOverlay bool                         `json:"is_dashboard_overlay"`
	Strings            map[string]map[string]string `json:"strings"`
}

type manifest struct {
	Source       string        `json:"source"`
	Applications []manifestApp `json:"applications"`
}

// manifestJSON is the application manifest that tells SteamVR how to start
// the program at exe, which is the booter's own, as a dashboard overlay.
func manifestJSON(exe, goos string) ([]byte, error) {
	app := manifestApp{
		AppKey:             AppKey,
		LaunchType:         "binary",
		Arguments:          VRArg,
		IsDashboardOverlay: true,
		Strings: map[string]map[string]string{
			"en_us": {"name": AppName, "description": "Starts the apps you registered, with SteamVR or from the dashboard."},
			"ja_jp": {"name": AppName, "description": "登録したアプリを SteamVR と一緒に、またはダッシュボードから起動します。"},
		},
	}
	if goos == "windows" {
		app.BinaryPathWindows = exe
	} else {
		app.BinaryPathLinux = exe
	}
	return json.MarshalIndent(manifest{Source: "builtin", Applications: []manifestApp{app}}, "", "  ")
}

// writeManifest writes the manifest for the running program into dir and
// returns its path. It is written again each time: the program may have
// been moved since.
func writeManifest(dir, goos string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	data, err := manifestJSON(exe, goos)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "manifest.vrmanifest")
	if old, err := os.ReadFile(path); err == nil && string(old) == string(data) {
		return path, nil
	}
	return path, os.WriteFile(path, data, 0o644)
}
