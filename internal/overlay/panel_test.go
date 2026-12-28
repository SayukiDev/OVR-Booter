package overlay

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"OVR-Booter/internal/state"
	"OVR-Booter/options"

	"github.com/egoist/mygo/ui"
)

type fakeLauncher struct {
	st      *state.Store
	apps    []options.App
	started []string
	stopped []string
}

func (f *fakeLauncher) Apps() []options.App { return f.apps }

func (f *fakeLauncher) Start(id string) error {
	f.started = append(f.started, id)
	f.st.SetApp(id, state.AppStatus{Running: true})
	return nil
}

func (f *fakeLauncher) Stop(id string) {
	f.stopped = append(f.stopped, id)
	f.st.SetApp(id, state.AppStatus{Note: "停止しました"})
}

func snapshot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("GUI_SNAPSHOT_DIR")
	if dir == "" {
		return
	}
	tt.Frame()
	tt.Advance(time.Second)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestPanelStartsAndStops(t *testing.T) {
	st := state.New()
	l := &fakeLauncher{st: st}
	p := &Panel{L: l, St: st}
	tt := ui.NewTesterWith(p.View, Width, Height, ui.TesterOptions{Dark: true})
	tt.SetScale(Scale)
	tt.Frame()
	if !tt.HasText("アプリが登録されていません") {
		t.Fatal("the empty panel does not say so")
	}
	snapshot(t, tt, "panel-empty")

	l.apps = []options.App{
		{ID: "a", Name: "VRCX"},
		{ID: "b", Name: "OSC Router", AutoStart: true},
		{ID: "c", Name: "Face Tracking"},
		{ID: "d", Name: "Recorder"},
		{ID: "e", Name: "Hook", Event: true},
	}
	st.SetApp("c", state.AppStatus{Note: "異常終了しました (終了コード 1)", Failed: true})
	tt.Frame()
	if !tt.HasText("0 / 4 実行中") || !tt.HasText("停止中 ・ 自動起動") || !tt.HasText("異常終了しました (終了コード 1)") {
		t.Fatalf("texts = %q", tt.Texts())
	}

	if tt.HasText("Hook") {
		t.Error("the event app has a tile")
	}

	if err := tt.Click("VRCX"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(l.started) != 1 || l.started[0] != "a" {
		t.Fatalf("started = %v", l.started)
	}
	if !tt.HasText("1 / 4 実行中") || !tt.HasText("実行中 ・ 押すと停止") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	// The pointer rests on a tile, as the laser does.
	r, _ := tt.Find("Recorder")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	snapshot(t, tt, "panel-apps")

	if err := tt.Click("VRCX"); err != nil {
		t.Fatal(err)
	}
	if len(l.stopped) != 1 || l.stopped[0] != "a" {
		t.Fatalf("stopped = %v", l.stopped)
	}
}

func TestManifest(t *testing.T) {
	for goos, key := range map[string]string{"linux": "binary_path_linux", "windows": "binary_path_windows"} {
		data, err := manifestJSON("/opt/booter/ovr-booter", goos)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Applications []map[string]any `json:"applications"`
		}
		if err := json.Unmarshal(data, &m); err != nil || len(m.Applications) != 1 {
			t.Fatalf("%s: %v", data, err)
		}
		app := m.Applications[0]
		if app["app_key"] != AppKey || app["launch_type"] != "binary" || app["arguments"] != VRArg ||
			app["is_dashboard_overlay"] != true || app[key] != "/opt/booter/ovr-booter" {
			t.Errorf("%s: %v", goos, app)
		}
	}

	dir := t.TempDir()
	path, err := writeManifest(dir, "linux")
	if err != nil || filepath.Dir(path) != dir {
		t.Fatalf("path = %q, %v", path, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
