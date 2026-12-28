package gui

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"OVR-Booter/internal/logs"
	"OVR-Booter/internal/state"
	"OVR-Booter/options"
	"OVR-Booter/pkg/apps"

	"github.com/egoist/mygo/ui"
	"go.uber.org/zap"
)

// fakeLauncher records what the window asked of the launcher.
type fakeLauncher struct {
	st      *state.Store
	started []string
	stopped []string
	fail    error
}

func (f *fakeLauncher) Start(id string) error {
	if f.fail != nil {
		return f.fail
	}
	f.started = append(f.started, id)
	f.st.SetApp(id, state.AppStatus{Running: true})
	return nil
}

func (f *fakeLauncher) Stop(id string) {
	f.stopped = append(f.stopped, id)
	f.st.SetApp(id, state.AppStatus{Note: "停止しました"})
}

// dataPath is where the app under test keeps its settings.
var dataPath string

func newApp(t *testing.T) (*App, *fakeLauncher, *ui.Tester) {
	t.Helper()
	dataPath = filepath.Join(t.TempDir(), "config.json")
	opt := options.NewOptions(dataPath)
	st := state.New()
	l := &fakeLauncher{st: st}
	a := New(opt, st, l)
	a.ListApps = func() ([]apps.Entry, error) {
		return []apps.Entry{
			{Source: "editor.desktop", Name: "Editor", Path: "editor", Args: []string{"--new"}},
			{Source: "game.desktop", Name: "Game", Path: "steam", Args: []string{"steam://rungameid/1"}},
		}, nil
	}
	a.Resolve = func(source string) (apps.Entry, error) {
		list, _ := a.ListApps()
		for _, e := range list {
			if e.Source == source {
				return e, nil
			}
		}
		return apps.Entry{}, apps.ErrNotFound
	}
	// Nothing is chosen in the system's dialog unless a test chooses.
	a.PickPath = func(title, start string, dir bool) (string, error) { return "", nil }
	return a, l, ui.NewTesterWith(a.View, 900, 1100, ui.TesterOptions{Dark: true})
}

// snapshot writes the frame to GUI_SNAPSHOT_DIR, to look at the window
// without opening it.
func snapshot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("GUI_SNAPSHOT_DIR")
	if dir == "" {
		return
	}
	// What moves has arrived.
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

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	tt.Advance(time.Second)
}

func TestRegisterBothKinds(t *testing.T) {
	a, _, tt := newApp(t)
	tt.Frame()
	if !tt.HasText("アプリが登録されていません") || !tt.HasText("SteamVR を待っています") {
		t.Fatal("the empty page does not say so")
	}
	snapshot(t, tt, "gui-empty")

	// The empty apps page leads to the page that registers them.
	click(t, tt, "登録する")
	if a.page != pageRegister {
		t.Fatalf("page = %v", a.page)
	}

	// A command.
	click(t, tt, "コマンドを追加")
	if len(a.opt.Apps) != 1 || a.opt.Apps[0].Kind != options.KindCommand || a.opt.Apps[0].ID == "" {
		t.Fatalf("apps = %+v", a.opt.Apps)
	}
	if !tt.HasText(workDirLabel) {
		t.Fatal("the command's card is not there")
	}

	// An installed app, chosen from the list.
	click(t, tt, "アプリを選ぶ")
	if !tt.HasText("Editor") || !tt.HasText("Game") {
		t.Fatal("the installed apps are not listed")
	}
	snapshot(t, tt, "gui-pick")
	click(t, tt, "Editor")
	if len(a.opt.Apps) != 2 {
		t.Fatalf("apps = %+v", a.opt.Apps)
	}
	got := a.opt.Apps[1]
	if got.Kind != options.KindApp || got.Source != "editor.desktop" || got.Name != "Editor" || got.Path != "editor" {
		t.Fatalf("chosen app = %+v", got)
	}
	if !tt.HasText("実行内容: editor --new") {
		t.Fatal("the app's card does not say what it runs")
	}
	snapshot(t, tt, "gui-register")

	// Both are saved as they are registered.
	saved := options.NewOptions(dataPath)
	if err := saved.Load(); err != nil || len(saved.Apps) != 2 {
		t.Fatalf("saved apps = %+v, %v", saved.Apps, err)
	}

	// An app that hands its start over is marked as one.
	click(t, tt, "アプリを選ぶ")
	click(t, tt, "Game")
	if !tt.HasText("このアプリは別のランチャー経由で起動するため、実行状態の表示と停止、Booter の終了に合わせた停止はできません。") {
		t.Fatal("no warning for the Steam game")
	}
}

// TestAppsPage is the page of the apps' states: it starts and stops them,
// and holds none of their settings.
func TestAppsPage(t *testing.T) {
	a, l, tt := newApp(t)
	a.opt.Apps = []options.App{
		{ID: "one", Kind: options.KindCommand, Name: "One", Command: "one", AutoStart: true},
		{ID: "two", Kind: options.KindCommand, Name: "Two", Command: "two", Detached: true},
		{ID: "three", Kind: options.KindApp, Name: "Three", Path: "three"},
	}
	a.st.SetVR(state.VRConnected, nil)
	a.st.SetApp("three", state.AppStatus{Note: "異常終了しました (終了コード 1)", Failed: true})
	tt.Frame()
	for _, want := range []string{"SteamVR に接続しています", "0 / 3 実行中", "自動起動", "別プロセス", "異常終了しました (終了コード 1)"} {
		if !tt.HasText(want) {
			t.Errorf("no %q on the apps page", want)
		}
	}
	for _, not := range []string{"コマンドを追加", "アプリを選ぶ", "削除", "自動的に起動する", "コマンド"} {
		if tt.HasText(not) {
			t.Errorf("%q belongs to the page that registers apps", not)
		}
	}

	click(t, tt, "起動")
	if len(l.started) != 1 || l.started[0] != "one" {
		t.Fatalf("started = %v", l.started)
	}
	if !tt.HasText("実行中") || !tt.HasText("1 / 3 実行中") {
		t.Fatal("the row does not follow the state")
	}
	snapshot(t, tt, "gui-apps")
	click(t, tt, "停止")
	if len(l.stopped) != 1 || l.stopped[0] != "one" {
		t.Fatalf("stopped = %v", l.stopped)
	}

	// An app that waits out its delay counts down, and starts now or not
	// at all from its row.
	a.st.SetApp("two", state.AppStatus{StartAt: time.Now().Add(90 * time.Second)})
	tt.Frame()
	if !tt.HasText("起動待ち (あと 90 秒)") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	snapshot(t, tt, "gui-apps-waiting")
	click(t, tt, "今すぐ起動")
	if len(l.started) != 2 || l.started[1] != "two" {
		t.Fatalf("started = %v", l.started)
	}
	a.st.SetApp("two", state.AppStatus{StartAt: time.Now().Add(90 * time.Second)})
	tt.Frame()
	click(t, tt, "取り消す")
	if len(l.stopped) != 2 || l.stopped[1] != "two" || tt.HasText("今すぐ起動") {
		t.Fatalf("stopped = %v", l.stopped)
	}

	// A start that fails says so and starts nothing.
	l.fail = errors.New("コマンドが空です")
	click(t, tt, "起動")
	if len(l.started) != 2 || !tt.HasText("起動できませんでした") {
		t.Fatal("the failed start is not reported")
	}
}

// flip clicks the switch of the first setting row with a title: it is at
// the right end of the row, level with the middle of the title and the
// description under it.
func flip(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	r, ok := tt.Find(title)
	if !ok {
		t.Fatalf("no row %q", title)
	}
	tt.ClickAt(900-28-30, r.Y+r.H+4)
	tt.Advance(time.Second)
}

func TestSwitchesAndRemoval(t *testing.T) {
	a, _, tt := newApp(t)
	a.opt.Apps = []options.App{
		{ID: "one", Kind: options.KindCommand, Name: "One", Command: "one"},
		{ID: "two", Kind: options.KindCommand, Name: "Two", Command: "two"},
	}
	tt.Frame()
	click(t, tt, "アプリの登録")

	// The cards are folded: a line each, with none of the settings.
	if tt.HasText("自動的に起動する") || tt.HasText("削除") || !tt.HasText("one") || !tt.HasText("two") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	snapshot(t, tt, "gui-register-folded")
	click(t, tt, "One")
	if !tt.HasText("自動的に起動する") {
		t.Fatal("the card did not unfold")
	}
	// The arrow folds it again.
	click(t, tt, "たたむ")
	if tt.HasText("自動的に起動する") {
		t.Fatal("the card did not fold")
	}
	click(t, tt, "ひらく")

	flip(t, tt, "自動的に起動する")
	if !a.opt.Apps[0].AutoStart || a.opt.Apps[1].AutoStart {
		t.Fatalf("auto start = %v, %v", a.opt.Apps[0].AutoStart, a.opt.Apps[1].AutoStart)
	}
	flip(t, tt, "別プロセスで起動する")
	if !a.opt.Apps[0].Detached {
		t.Fatal("the app is not detached")
	}
	if !tt.HasText("one ・ 自動起動 ・ 別プロセス") {
		t.Fatalf("texts = %q", tt.Texts())
	}

	// The delay is a setting of an app that starts with the booter: only
	// digits count, and no more than the longest wait.
	click(t, tt, "遅延 (秒)")
	tt.Type("4x5")
	tt.Advance(time.Second)
	if a.opt.Apps[0].StartDelay != 45 || !tt.HasText("one ・ 自動起動 (45 秒後) ・ 別プロセス") {
		t.Fatalf("delay = %d, texts = %q", a.opt.Apps[0].StartDelay, tt.Texts())
	}
	snapshot(t, tt, "gui-register-delay")
	tt.Type("000")
	tt.Advance(time.Second)
	if a.opt.Apps[0].StartDelay != options.MaxStartDelay {
		t.Fatalf("delay = %d", a.opt.Apps[0].StartDelay)
	}
	// It starts once SteamVR is there unless set to start with the booter.
	if a.opt.Apps[0].StartsOn() != options.StartOnSteamVR {
		t.Fatalf("start on = %q", a.opt.Apps[0].StartOn)
	}
	click(t, tt, "Booter の起動時")
	if a.opt.Apps[0].StartOn != options.StartOnBooter || !tt.HasText("one ・ 自動起動 (Booter 起動時 ・ 3600 秒後) ・ 別プロセス") {
		t.Fatalf("start on = %q, texts = %q", a.opt.Apps[0].StartOn, tt.Texts())
	}
	snapshot(t, tt, "gui-register-start-on")
	click(t, tt, "SteamVR に接続したあと")
	if a.opt.Apps[0].StartOn != options.StartOnSteamVR {
		t.Fatalf("start on = %q", a.opt.Apps[0].StartOn)
	}
	flip(t, tt, "自動的に起動する")
	if tt.HasText("起動を遅らせる") {
		t.Fatal("the delay shows for an app that does not start with the booter")
	}
	flip(t, tt, "自動的に起動する")

	click(t, tt, "削除")
	if len(a.opt.Apps) != 1 || a.opt.Apps[0].ID != "two" {
		t.Fatalf("apps = %+v", a.opt.Apps)
	}
}

// TestInstalledAppIsReadAgain opens the page that registers apps: what an
// installed app runs is read from its source each time, not kept from when
// it was chosen.
func TestInstalledAppIsReadAgain(t *testing.T) {
	a, _, tt := newApp(t)
	a.opt.Apps = []options.App{
		// The app was updated since it was chosen.
		{ID: "e", Kind: options.KindApp, Name: "Editor", Source: "editor.desktop", Path: "editor-old", Args: []string{"--old"}},
		{ID: "g", Kind: options.KindApp, Name: "Removed", Source: "removed.desktop", Path: "removed"},
	}
	tt.Frame()
	click(t, tt, "アプリの登録")
	if got := a.opt.Apps[0]; got.Path != "editor" || len(got.Args) != 1 || got.Args[0] != "--new" {
		t.Fatalf("the app was not read again: %+v", got)
	}
	// Folded, the cards say what the apps run now, and which one is gone.
	if !tt.HasText("editor --new") || !tt.HasText("元のアプリが見つかりません") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	click(t, tt, "Editor")
	click(t, tt, "Removed")
	if !tt.HasText("実行内容: editor --new") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	// One whose source is gone keeps what it had, and says so.
	if a.opt.Apps[1].Path != "removed" || !tt.HasText("実行内容: removed") ||
		!tt.HasText("元のアプリが見つかりません。登録したときの内容で起動します。") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	saved := options.NewOptions(dataPath)
	if err := saved.Load(); err != nil || len(saved.Apps) != 2 || saved.Apps[0].Path != "editor" {
		t.Fatalf("saved apps = %+v, %v", saved.Apps, err)
	}

	// It is read again each time the page opens.
	a.ListApps = func() ([]apps.Entry, error) {
		return []apps.Entry{{Source: "editor.desktop", Name: "Editor", Path: "editor2"}}, nil
	}
	click(t, tt, "アプリ")
	click(t, tt, "アプリの登録")
	if !tt.HasText("実行内容: editor2") {
		t.Fatalf("texts = %q", tt.Texts())
	}
}

func TestLogPage(t *testing.T) {
	_, _, tt := newApp(t)
	logs.Clear()
	tt.Frame()
	click(t, tt, "ログ")
	if !tt.HasText("ログはまだありません。") {
		t.Fatal("the empty log does not say so")
	}
	logs.Named("launcher").Info("アプリを起動しました", zap.String("name", "VRCX"))
	logs.Named("vr").Error("SteamVR に接続できません")
	tt.Frame()
	if _, ok := tt.Find("launcher"); !ok {
		t.Fatalf("texts = %q", tt.Texts())
	}
	if !tt.HasText(`アプリを起動しました  {"name": "VRCX"}`) || !tt.HasText("エラー: SteamVR に接続できません") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	snapshot(t, tt, "gui-log")

	click(t, tt, "クリア")
	if len(logs.Entries(10)) != 0 || !tt.HasText("ログはまだありません。") {
		t.Fatal("the log is not cleared")
	}
}

func TestSettingsPage(t *testing.T) {
	a, _, tt := newApp(t)
	tt.Frame()
	click(t, tt, "設定")
	if a.page != pageSettings || !tt.HasText("SteamVR と一緒に起動する") {
		t.Fatalf("page = %v", a.page)
	}
	if !tt.HasText("この設定は、次に SteamVR へ接続したときに SteamVR に登録されます。") {
		t.Fatal("no note for the setting waiting for SteamVR")
	}
	snapshot(t, tt, "gui-settings")

	if a.opt.FollowSteamVR {
		t.Fatal("following SteamVR should start off")
	}
	flip(t, tt, "SteamVR と一緒に起動する")
	if !a.opt.FollowSteamVR {
		t.Fatal("the switch did not turn following on")
	}
	if !a.opt.QuitOnVRError {
		t.Fatal("quitting as the connection is lost should start on")
	}
	flip(t, tt, "接続が切れたら終了する")
	if a.opt.QuitOnVRError {
		t.Fatal("the switch did not turn quitting off")
	}
	flip(t, tt, "接続が切れたらアプリを停止する")
	if !a.opt.StopAppsOnVRLost {
		t.Fatal("the switch did not turn stopping the apps on")
	}

	a.st.SetVR(state.VRConnected, nil)
	a.st.SetAutoLaunchErr(errors.New("denied"))
	tt.Frame()
	if !tt.HasText("SteamVR に登録できませんでした: denied") {
		t.Fatal("the failure to register is not shown")
	}

	quit := false
	a.Quit = func() { quit = true }
	click(t, tt, "OVR Booter を終了")
	if !quit {
		t.Fatal("the quit button does not quit")
	}
}

func TestCommandFromDialog(t *testing.T) {
	a, _, tt := newApp(t)
	a.page = pageRegister
	tt.Frame()

	var asked []string
	pick := func(path string) {
		a.PickPath = func(title, start string, dir bool) (string, error) {
			asked = append(asked, start)
			return path, nil
		}
	}

	// The program chosen is the command, and names it.
	pick("/opt/My Tool/tool.sh")
	click(t, tt, "コマンドを追加")
	if len(a.opt.Apps) != 1 {
		t.Fatalf("apps = %+v", a.opt.Apps)
	}
	app := &a.opt.Apps[0]
	if app.Command != "'/opt/My Tool/tool.sh'" || app.Name != "tool" || app.WorkDir != "" {
		t.Fatalf("app = %+v", *app)
	}
	if !tt.HasText("tool") {
		t.Fatal("the card is not there")
	}
	snapshot(t, tt, "gui-command")

	// Chosen again, the dialog opens at the program, and a name given by
	// hand stays.
	app.Name = "My Tool"
	pick("/usr/bin/other")
	click(t, tt, "ファイルを選ぶ")
	app = &a.opt.Apps[0]
	if app.Command != "/usr/bin/other" || app.Name != "My Tool" {
		t.Fatalf("app = %+v", *app)
	}
	if asked[len(asked)-1] != "/opt/My Tool/tool.sh" {
		t.Errorf("the dialog opened at %q", asked[len(asked)-1])
	}

	// The working folder's dialog opens beside the program.
	pick("/srv/data")
	click(t, tt, "フォルダを選ぶ")
	if app = &a.opt.Apps[0]; app.WorkDir != "/srv/data" {
		t.Fatalf("app = %+v", *app)
	}
	if asked[len(asked)-1] != "/usr/bin" {
		t.Errorf("the dialog opened at %q", asked[len(asked)-1])
	}

	// Nothing chosen changes nothing.
	pick("")
	click(t, tt, "ファイルを選ぶ")
	click(t, tt, "フォルダを選ぶ")
	if app = &a.opt.Apps[0]; app.Command != "/usr/bin/other" || app.WorkDir != "/srv/data" {
		t.Fatalf("app = %+v", *app)
	}
}

// TestEventMode sets an app to event mode: its arguments are set apart, and
// the apps page shows it with nothing to work it by.
func TestEventMode(t *testing.T) {
	a, _, tt := newApp(t)
	a.opt.Apps = []options.App{{ID: "one", Kind: options.KindCommand, Name: "One", Command: "one"}}
	a.page = pageRegister
	tt.Frame()
	click(t, tt, "One")
	flip(t, tt, "イベントモード")
	app := &a.opt.Apps[0]
	if !app.Event || tt.HasText("自動的に起動する") || !tt.HasText("開始時に実行するタイミング") {
		t.Fatalf("app = %+v, texts = %q", *app, tt.Texts())
	}
	// The text goes in under the field's label.
	fill := func(label, text string) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no field %q", label)
		}
		tt.ClickAt(r.X+20, r.Y+r.H+8)
		tt.Type(text)
	}
	fill("開始時 (Start) の引数", "--on")
	fill("終了時 (Exit) の引数", "--off")
	tt.Advance(time.Second)
	if app.StartArgs != "--on" || app.ExitArgs != "--off" {
		t.Fatalf("app = %+v", *app)
	}
	snapshot(t, tt, "gui-register-event")

	click(t, tt, "アプリ")
	if !tt.HasText("未実行") || !tt.HasText("イベント") ||
		slices.Contains(tt.Texts(), "起動") || tt.HasText("0 / 1 実行中") {
		t.Fatalf("texts = %q", tt.Texts())
	}
	snapshot(t, tt, "gui-apps-event")
}
