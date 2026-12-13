// Package gui is the desktop window: the apps the booter starts and how the
// booter itself behaves.
package gui

import (
	"slices"
	"sync/atomic"
	"time"

	"OVR-Booter/internal/logs"
	"OVR-Booter/internal/overlay"
	"OVR-Booter/internal/state"
	"OVR-Booter/options"
	"OVR-Booter/pkg/apps"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu"
	"github.com/harukizmoe/mayu/components"
	"github.com/harukizmoe/mayu/theme"
	"go.uber.org/zap"
)

type page int

const (
	// pageApps is what the apps are doing, with what starts and stops them.
	pageApps page = iota
	// pageRegister is where apps are registered and set up.
	pageRegister
	pageLog
	pageSettings
)

type navEntry struct {
	page  page
	icon  *ui.SVG
	label string
}

var (
	navMain = []navEntry{
		{pageApps, iconApps, "アプリ"},
		{pageRegister, iconStatus, "アプリの登録"},
		{pageLog, iconList, "ログ"},
	}
	navFoot = navEntry{pageSettings, iconSettings, "設定"}
)

func (p page) title() string {
	for _, n := range navMain {
		if n.page == p {
			return n.label
		}
	}
	return navFoot.label
}

// saveDelay is how long a field rests before its text is written to disk.
const saveDelay = 400 * time.Millisecond

// Launcher is what the window needs of the launcher.
type Launcher interface {
	Start(id string) error
	Stop(id string)
}

// App is the window's state.
type App struct {
	opt *options.Options
	st  *state.Store
	l   Launcher
	// win is the window showing the app, nil while there is none: closed,
	// the app goes on without it. It is the main thread's; live is the same
	// window for the goroutines that have it redrawn.
	win        *mygo.Window
	live       atomic.Pointer[mygo.Window]
	subscribed bool

	// WindowButtons has the title bar draw the minimize, maximize and close
	// buttons: the window is frameless, and the system draws none.
	WindowButtons bool

	page      page
	collapsed bool
	themeIdx  int
	saveAt    time.Time

	// The list of installed apps to choose from, shown in place of the
	// page that registers apps: picking says it shows, and pickFor is the ID of the app
	// being chosen again, "" for a new one.
	picking    bool
	pickFor    string
	query      string
	entries    []apps.Entry
	entriesErr string
	listing    bool

	// expanded holds the IDs of the apps whose cards are unfolded on the
	// page that registers them.
	expanded map[string]bool
	// missing holds the IDs of the installed apps whose source was not
	// found when it was last read, and reading says it is being read.
	missing map[string]bool
	reading bool

	// browsing says a dialog of the system's is open, to open no second
	// one. changed says what it chose was put in the settings, which the
	// next frame applies.
	browsing bool
	changed  bool

	// PickPath has the user choose a file, or a folder with dir, in the
	// system's dialog opened at start, and gives "" when they chose none.
	// It is the system's unless a test sets another.
	PickPath func(title, start string, dir bool) (string, error)
	// ListApps lists the installed apps, and Resolve reads one of them
	// again. They are the system's unless a test sets others.
	ListApps func() ([]apps.Entry, error)
	Resolve  func(source string) (apps.Entry, error)
	// SystemDark reports whether the desktop is in its dark appearance, and
	// ThemeChanged is told the theme chosen, to have the window's frame
	// follow. Quit ends the booter. All are the host's.
	SystemDark   func() bool
	ThemeChanged func(theme string)
	Quit         func()
}

func New(opt *options.Options, st *state.Store, l Launcher) *App {
	return &App{opt: opt, st: st, l: l, themeIdx: indexOf(themes, opt.Appearance.Theme),
		ListApps: apps.List, Resolve: apps.Resolve}
}

// Attach gives the app its window, and has the window follow the shared
// state as it changes. A window closed is taken back with Detach, and
// another one attached as the app shows again.
func (a *App) Attach(win *mygo.Window) {
	a.win = win
	a.live.Store(win)
	if a.subscribed {
		return
	}
	a.subscribed = true
	a.st.Subscribe(a.Invalidate)
	// The log page follows the log as it is written.
	logs.Subscribe(a.Invalidate)
}

// Detach takes win back once it is closed, so that nothing of it is kept.
func (a *App) Detach(win *mygo.Window) {
	if a.win == win {
		a.win = nil
		a.live.Store(nil)
	}
}

// Invalidate has the window drawn again, if there is one. It is safe from
// any goroutine.
func (a *App) Invalidate() {
	if win := a.live.Load(); win != nil {
		win.Invalidate()
	}
}

var themes = []string{options.ThemeSystem, options.ThemeLight, options.ThemeDark}

func indexOf(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return 0
}

// Dark reports whether the window shows in its dark appearance.
func (a *App) Dark() bool {
	switch a.opt.Appearance.Theme {
	case options.ThemeLight:
		return false
	case options.ThemeSystem:
		if a.SystemDark != nil {
			return a.SystemDark()
		}
	}
	return true
}

// async runs work off the main thread and done on it, with the window
// redrawn after. Without a window, as in a test, both run at once.
func (a *App) async(work func() func()) {
	if a.win == nil {
		work()()
		return
	}
	// The window as it is now: closed meanwhile, done still runs.
	win := a.win
	go func() {
		done := work()
		win.Update(done)
	}()
}

// pickPath is the system's dialog on the window.
func (a *App) pickPath(title, start string, dir bool) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.live.Load(), Title: title, DefaultPath: start, Directory: dir})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// browse opens the system's dialog without holding the window up, and
// gives then what was chosen, "" for nothing.
func (a *App) browse(title, start string, dir bool, then func(path string)) {
	if a.browsing {
		return
	}
	a.browsing = true
	pick := a.PickPath
	if pick == nil {
		pick = a.pickPath
	}
	a.async(func() func() {
		path, err := pick(title, start, dir)
		return func() {
			a.browsing = false
			if err != nil {
				zap.S().Named("gui").Warnf("ダイアログを開けませんでした: %v", err)
				path = ""
			}
			then(path)
		}
	})
}

// apply saves the settings and has the app follow them now.
func (a *App) apply(c *ui.Context) {
	a.saveAt = time.Time{}
	if err := a.opt.Apply(); err != nil {
		a.toastError(c, "設定を適用できませんでした", err)
	}
}

// applySoon has the app follow the settings now and writes them to disk
// once the field rests: a text being typed changes with every key.
func (a *App) applySoon(c *ui.Context) {
	if err := a.opt.Updated(); err != nil {
		a.toastError(c, "設定を適用できませんでした", err)
	}
	a.saveAt = time.Now().Add(saveDelay)
}

func (a *App) toastError(c *ui.Context, title string, err error) {
	mayu.ShowToast(c, mayu.ToastOptions{Title: title, Description: err.Error(), Kind: mayu.ToastError, Close: true})
}

func (a *App) show(p page) {
	a.page = p
	a.picking = false
	if p == pageRegister {
		a.reread()
	}
}

// reread reads what the installed apps run again from their sources, each
// time the page that shows it is opened: an app updated since may start
// another program, or with other arguments. What it says replaces what was
// kept, which the app starts by once its source is gone.
func (a *App) reread() {
	if a.reading {
		return
	}
	type asked struct{ id, source string }
	var list []asked
	for _, app := range a.opt.Apps {
		if app.Kind == options.KindApp {
			list = append(list, asked{app.ID, app.Source})
		}
	}
	if len(list) == 0 {
		a.missing = nil
		return
	}
	a.reading = true
	resolve := a.Resolve
	a.async(func() func() {
		got := make([]apps.Entry, len(list))
		missing := map[string]bool{}
		for i, q := range list {
			e, err := resolve(q.source)
			if err != nil {
				missing[q.id] = true
			}
			got[i] = e
		}
		return func() {
			a.reading = false
			a.missing = missing
			changed := false
			for i, q := range list {
				if missing[q.id] {
					continue
				}
				for j := range a.opt.Apps {
					// The app may have been chosen again meanwhile.
					app := &a.opt.Apps[j]
					if app.ID != q.id || app.Source != q.source {
						continue
					}
					if app.Path != got[i].Path || !slices.Equal(app.Args, got[i].Args) {
						app.Path, app.Args = got[i].Path, got[i].Args
						changed = true
					}
				}
			}
			if changed {
				if err := a.opt.Apply(); err != nil {
					logs.Named("gui").Warn("設定を保存できませんでした", zap.Error(err))
				}
			}
		}
	})
}

// View is the window's view.
func (a *App) View(c *ui.Context) {
	// The color the host set for the panel in VR too, so the two match.
	t := mayu.Use(c, mayu.ThemeOptions{SeedColor: overlay.Seed(), Dark: a.Dark(), Density: mayu.DensityCompact})
	snap := a.st.Get()

	if a.changed {
		a.changed = false
		a.apply(c)
	}
	if !a.saveAt.IsZero() {
		if wait := time.Until(a.saveAt); wait <= 0 {
			a.saveAt = time.Time{}
			if err := a.opt.Save(); err != nil {
				a.toastError(c, "設定を保存できませんでした", err)
			}
		} else {
			c.After(wait)
		}
	}

	mayu.ToastHostWith(c, mayu.ToastHostOptions{Placement: mayu.ToastBottomEnd})

	// The list to choose from is a page of its own, as far as the motion
	// between pages goes.
	key := int(a.page)
	if a.page == pageRegister && a.picking {
		key = -1
	}

	ui.Column(c).Fill().Background(t.Scheme.SurfaceContainerLow).Children(func() {
		a.titleBar(c, t)

		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			a.sidebar(c, t)

			ui.Box(c).Grow(1).FillHeight().Background(t.Scheme.Surface).
				Border(1, t.Scheme.OutlineVariant).Radius(theme.CornerMedium, 0, 0, 0).Children(func() {
				ui.Scroll(c).Fill().Key(key).Transition(pageMotion).Children(func() {
					ui.Column(c).FillWidth().Padding(20, 24, 24, 28).Gap(12).Children(func() {
						switch {
						case a.page == pageSettings:
							a.settingsPage(c, t, snap)
						case a.page == pageLog:
							a.logPage(c, t)
						case a.page == pageRegister && a.picking:
							a.pickPage(c, t)
						case a.page == pageRegister:
							a.registerPage(c, t)
						default:
							a.appsPage(c, t, snap)
						}
					})
				})
			})
		})
	})
}

// titleBar is the window's own title bar: the window has no system one. It
// moves the window, and keeps clear of the minimize, maximize and close
// buttons the system still draws at the corner, or draws them itself where
// the window is frameless (WindowButtons).
func (a *App) titleBar(c *ui.Context, t *theme.Theme) {
	bar := c.TitleBar()
	ui.Row(c).FillWidth().Height(max(bar.Height, 32)).Shrink(0).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).FillHeight().
			Padding(0, bar.Right+12, 0, bar.Left+14).Gap(8).AlignItems(ui.Center).
			DragWindow().Children(func() {
			ui.Icon(c, iconHeadset).Size(14, 14).TextColor(t.Scheme.OnSurfaceVariant)
			ui.Text(c, "OVR Booter").FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
		})
		if win := a.win; a.WindowButtons && win != nil {
			if windowButton(c, t, iconMinimize, "最小化", false) {
				win.Minimize()
			}
			icon, label := iconMaximize, "最大化"
			if win.IsMaximized() {
				icon, label = iconRestore, "元に戻す"
			}
			if windowButton(c, t, icon, label, false) {
				win.ToggleMaximize()
			}
			if windowButton(c, t, iconClose, "閉じる", true) {
				win.Close()
			}
		}
	})
}

// windowButton is one of the title bar's buttons, as tall as the bar. The
// one that closes the window turns red under the pointer.
func windowButton(c *ui.Context, t *theme.Theme, icon *ui.SVG, label string, closes bool) bool {
	b := ui.ButtonBase(c).Width(44).FillHeight().Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Label(label)
	bg, fg := ui.Transparent, t.Scheme.OnSurfaceVariant
	if closes && (b.Hovered() || b.Pressed()) {
		bg, fg = t.Scheme.Error, t.Scheme.OnError
	} else {
		bg = components.ApplyStateLayer(bg, fg, b.Hovered(), false, b.Pressed())
	}
	b.Background(b.AnimateColor("bg", bg, motionColor)).TextColor(b.AnimateColor("fg", fg, motionColor))
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14)
	})
	return b.Clicked()
}

func (a *App) sidebar(c *ui.Context, t *theme.Theme) {
	target := float32(1)
	if a.collapsed {
		target = 0
	}
	// The sidebar folds and unfolds with a spring; open is how far it is.
	col := ui.Column(c).Shrink(0).FillHeight().Padding(8, sidebarPad, 12, sidebarPad).Gap(4).Clip()
	open := min(max(col.AnimateTo("open", target, ui.Smooth), 0), 1)
	col.Width(sidebarNarrow + (sidebarWide-sidebarNarrow)*open).Children(func() {
		for _, n := range navMain {
			if navItem(c, t, n.icon, n.label, a.page == n.page, open) {
				a.show(n.page)
			}
		}

		ui.Spacer(c)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			icon, tip := iconLeft, "サイドバーをたたむ"
			if a.collapsed {
				icon, tip = iconRight, "サイドバーをひらく"
			}
			btn := outlinedIconButton(c, icon).OnClick(func() { a.collapsed = !a.collapsed })
			mayu.Tooltip(c, btn.Element, tip)
		})
		ui.Spacer(c)

		if navItem(c, t, navFoot.icon, navFoot.label, a.page == navFoot.page, open) {
			a.show(navFoot.page)
		}
	})
}

// header is the top of a page: its title, and its actions on the right.
func (a *App) header(c *ui.Context, t *theme.Theme, title string, actions func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(sizePageTitle).FontWeight(500).
			TextColor(t.Scheme.OnSurface).SingleLine()
		ui.Spacer(c)
		if actions != nil {
			actions()
		}
	})
}
