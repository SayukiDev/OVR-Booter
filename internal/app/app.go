// Package app puts the booter together: the settings and the log, the
// launcher, the window, the dashboard overlay and the icon in the
// notification area.
package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"OVR-Booter/internal/gui"
	"OVR-Booter/internal/launcher"
	"OVR-Booter/internal/logs"
	"OVR-Booter/internal/overlay"
	"OVR-Booter/internal/state"
	"OVR-Booter/options"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"go.uber.org/zap"
)

// Name names the booter's folder under the user's config folder, where the
// settings, the log and the window's place are kept. The single instance
// lock and the icon in the notification area go by it too.
const Name = "OVR-Booter"

const (
	dataName = "config.json"
	logName  = "OVR-Booter.log"
	// windowBackground shows until the window's view is first drawn.
	windowBackground = "#111318"
	// vrConnectDelay is how long the booter started by SteamVR waits before
	// it connects: SteamVR is still coming up then.
	vrConnectDelay = 5 * time.Second
	// frameless has the window made without any frame, where hiding the
	// title bar is not enough: a Wayland compositor that decorates windows
	// itself (KWin) keeps its title bar over a hidden one. The view then
	// draws the window buttons (gui.App.WindowButtons).
	frameless = runtime.GOOS == "linux"
)

// Config is what the command line and the executable give the app.
type Config struct {
	// VR says SteamVR started the booter: it shows no window then, only
	// its tab in the dashboard and its icon in the notification area.
	VR bool
	// OverlayPreview shows the dashboard's panel in a desktop window too,
	// to try it without a headset.
	OverlayPreview bool
	// Quit ends the instance already running.
	Quit bool
	// Icon is the booter's icon, a PNG: in the notification area and in
	// the dashboard's bar.
	Icon []byte
}

// App is the running app.
type App struct {
	cfg Config
	log *zap.Logger
	dir string

	opt *options.Options
	st  *state.Store
	mgr *launcher.Manager
	ui  *gui.App

	ctx    context.Context
	cancel context.CancelFunc
	// hostDone is closed once the overlay's goroutine has left SteamVR.
	hostDone chan struct{}

	// These are the main thread's.
	win      *mygo.Window // nil while the window is closed
	quitting bool
	tray     bool // the icon is in the notification area
}

// dataDir is the booter's folder under the user's config folder, made if it
// is not there. Without one, it is the working folder.
func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return "."
	}
	dir := filepath.Join(base, Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "."
	}
	return dir
}

// Run runs the app until it quits. A second instance returns at once, after
// showing the first one's window, or ending it with cfg.Quit.
func Run(cfg Config) {
	// The name comes first: the lock and the window's place go by it.
	mygo.App.SetName(Name)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if cfg.Quit {
		return
	}

	dir := dataDir()
	if err := logs.Init(filepath.Join(dir, logName)); err != nil {
		logs.L().Warn("ログファイルを開けません", zap.Error(err))
	}
	defer logs.Close()
	log := logs.Named("app")
	log.Info("OVR Booter を起動しました", zap.String("data", dir), zap.Bool("vr", cfg.VR))

	a := &App{cfg: cfg, log: log, dir: dir}
	if !a.setup() {
		return
	}

	mygo.App.WhenReady(a.ready)
	mygo.App.OnQuit(a.shutdown)

	if err := mygo.App.Run(); err != nil {
		log.Error("OVR Booter が異常終了しました", zap.Error(err))
		return
	}
	log.Info("OVR Booter を終了しました")
}

// setup loads the settings and makes the launcher and the view. It reports
// whether the app can go on; what kept it from is in the log.
func (a *App) setup() bool {
	a.opt = options.NewOptions(filepath.Join(a.dir, dataName))
	if err := a.opt.Load(); err != nil {
		a.log.Error("設定を読み込めません", zap.Error(err))
		return false
	}
	a.log.Info("設定を読み込みました", zap.Int("apps", len(a.opt.Apps)), zap.Bool("follow_steamvr", a.opt.FollowSteamVR))

	a.st = state.New()
	a.mgr = launcher.New(a.st)
	a.mgr.SetApps(a.opt.AppList())
	// The launcher and the overlay read the apps from other goroutines:
	// they get a copy each time the settings change.
	a.opt.AddHook(func(o *options.Options) error {
		a.mgr.SetApps(o.AppList())
		return nil
	})

	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.ui = gui.New(a.opt, a.st, a.mgr)
	a.ui.SystemDark = mygo.Theme.IsDark
	a.ui.ThemeChanged = applyTheme
	a.ui.WindowButtons = frameless
	a.ui.Quit = mygo.App.Quit
	return true
}

// ready opens the window and starts what runs behind it, once the app can
// make windows. It runs on the main thread.
func (a *App) ready() {
	applyTheme(a.opt.Appearance.Theme)
	// The colors of the window and of the panel in VR are set here, as the
	// settings change and as the desktop's change, not by the window as it
	// draws: started by SteamVR there is no window, and the panel kept the
	// default colors.
	look := func() { applyLook(a.opt.Appearance) }
	look()
	a.opt.AddHook(func(o *options.Options) error {
		applyLook(o.Appearance)
		return nil
	})
	// The accent color or the appearance of the desktop changed.
	mygo.Theme.OnUpdated(func() {
		look()
		a.ui.Invalidate()
	})

	a.keepInTray()
	// Started by SteamVR the booter stays out of the way, unless there is
	// no icon to open its window from.
	if !a.cfg.VR || !a.tray {
		a.openMain()
	}

	// The apps set to start with the booter, whether SteamVR runs or not.
	go a.mgr.AutoStart(options.StartOnBooter)

	host := overlay.NewHost(a.opt, a.st, a.mgr)
	host.Dir = a.dir
	host.Icon = a.cfg.Icon
	host.VR = a.cfg.VR
	if a.cfg.VR {
		host.Delay = vrConnectDelay
	}
	// The other apps start once SteamVR is there for them: the first time
	// only, not to bring back what was stopped since as a session is made
	// again. With the apps set to stop as SteamVR is gone, they start
	// again the next time it is there. Both run on the overlay's goroutine.
	var stopOnLost atomic.Bool
	stopOnLost.Store(a.opt.StopAppsOnVRLost)
	a.opt.AddHook(func(o *options.Options) error {
		stopOnLost.Store(o.StopAppsOnVRLost)
		return nil
	})
	started := false
	host.Connected = func() {
		if !started {
			started = true
			a.mgr.AutoStart(options.StartOnSteamVR)
		}
	}
	host.Lost = func() {
		if stopOnLost.Load() {
			a.log.Info("SteamVR との接続が切れたため、アプリを停止します")
			a.mgr.StopForVR()
			started = false
		}
	}
	// SteamVR quit: the booter goes with it, and so do the apps tied to it.
	host.Quit = func() { mygo.RunOnMain(mygo.App.Quit) }
	a.hostDone = make(chan struct{})
	go func() {
		defer close(a.hostDone)
		host.Run(a.ctx)
	}()

	if a.cfg.OverlayPreview {
		a.openPreview()
	}
}

// shutdown stops what runs behind the window, as the app quits: the apps
// that are not detached stop here.
func (a *App) shutdown() {
	a.cancel()
	if a.hostDone != nil {
		<-a.hostDone
	}
	a.mgr.Shutdown()
}

// applyLook sets what the themes of the window and of the panel in VR grow
// from. The color is the desktop's accent color with dynamic color on and
// an accent to take, the app's own blue otherwise; the panel is dark or
// light as the window is. The desktop is asked on the main thread only.
func applyLook(ap options.Appearance) {
	seed := overlay.DefaultSeed
	if ap.DynamicColor {
		if accent := mygo.Theme.Preferences().Accent; accent.A != 0 {
			seed = ui.RGB(accent.R, accent.G, accent.B)
		}
	}
	overlay.SetSeed(seed)
	switch ap.Theme {
	case options.ThemeLight:
		overlay.SetDark(false)
	case options.ThemeSystem:
		overlay.SetDark(mygo.Theme.IsDark())
	default:
		overlay.SetDark(true)
	}
}

// applyTheme has the window's frame follow the theme chosen.
func applyTheme(theme string) {
	switch theme {
	case options.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case options.ThemeSystem:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	default:
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
}

// openMain opens the window. Closed, the window is let go with all it held,
// and showMain opens another: the app goes on without one.
func (a *App) openMain() {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "OVR Booter",
		Width:     860,
		Height:    680,
		MinWidth:  620,
		MinHeight: 440,
		StateKey:  "main",
		// No system title bar: the view draws its own.
		TitleBarStyle:   mygo.TitleBarHidden,
		Frameless:       frameless,
		BackgroundColor: windowBackground,
		Content:         ui.View(a.ui.View),
	})
	a.win = win
	a.ui.Attach(win)
	win.OnClosed(func() {
		a.ui.Detach(win)
		if a.win == win {
			a.win = nil
		}
		if !a.quitting && a.tray {
			a.log.Info("ウィンドウを閉じました。通知領域で動作を続けます")
		}
	})
}

// showMain brings the window to the front, opening it again if it was
// closed.
func (a *App) showMain() {
	if a.win == nil || a.win.IsDestroyed() {
		a.openMain()
		return
	}
	a.win.Show()
	a.win.Focus()
}

// openPreview shows the dashboard's panel in a desktop window.
func (a *App) openPreview() {
	panel := &overlay.Panel{L: a.mgr, St: a.st}
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{
		Title:  "OVR Booter Dashboard (preview)",
		Width:  overlay.Width,
		Height: overlay.Height,
		// The panel is drawn at this size: the frame goes around it.
		UseContentSize: true,
		DisableResize:  true,
		Content:        ui.View(panel.View),
	})
	// The panel follows the apps as the real one does.
	a.st.Subscribe(func() {
		if !win.IsDestroyed() {
			win.Invalidate()
		}
	})
}

// keepInTray leaves the app running as its window is closed: it goes on
// from its icon in the notification area, whose menu opens the window again
// and quits. Starting the app again opens the window too.
func (a *App) keepInTray() {
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      Name,
		Icon:    a.cfg.Icon,
		ToolTip: "OVR Booter",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "ウィンドウを表示", Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
			{Type: mygo.MenuItemSeparator},
			{Label: "終了", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		}),
	})
	if err != nil {
		// Without an icon there is no way back to a closed window: the
		// last window closing quits.
		a.log.Warn("通知領域にアイコンを置けません。ウィンドウを閉じると終了します", zap.Error(err))
	} else {
		a.tray = true
		// With no window left, the app goes on.
		mygo.App.OnWindowAllClosed(func() {})
		mygo.App.OnQuit(tray.Destroy)
	}
	mygo.App.OnSecondInstance(a.secondInstance)
}

// secondInstance answers the app started again with args: -quit ends this
// instance, anything else shows its window.
func (a *App) secondInstance(args []string, _ string) {
	for _, arg := range args {
		if arg == "-quit" || arg == "--quit" {
			mygo.App.Quit()
			return
		}
	}
	a.showMain()
}
