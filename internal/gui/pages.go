package gui

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"OVR-Booter/internal/logs"
	"OVR-Booter/internal/state"
	"OVR-Booter/options"
	"OVR-Booter/pkg/apps"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu"
	"github.com/harukizmoe/mayu/components"
	"github.com/harukizmoe/mayu/theme"
	"go.uber.org/zap/zapcore"
)

// vrBanner says where the SteamVR connection is.
func vrBanner(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	switch snap.VR {
	case state.VRConnected:
		banner(c, t, bannerSuccess, "SteamVR に接続しています",
			"ダッシュボードの「OVR Booter」タブからアプリを起動・停止できます。")
	case state.VRError:
		banner(c, t, bannerError, "SteamVR に接続できません", snap.VRErr)
	default:
		banner(c, t, bannerInfo, "SteamVR を待っています",
			"SteamVR が起動すると、ダッシュボードに「OVR Booter」タブが追加されます。アプリはこのウィンドウからも起動できます。")
	}
}

// appsPage is what the apps are doing: a row for each, with what starts
// and stops it. Registering them and setting them up is another page's.
func (a *App) appsPage(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	// The event apps are not worked by hand, and not counted.
	running, all := 0, 0
	for _, app := range a.opt.Apps {
		if app.Event {
			continue
		}
		all++
		if snap.Apps[app.ID].Running {
			running++
		}
	}
	a.header(c, t, pageApps.title(), func() {
		if all > 0 {
			ui.Text(c, strconv.Itoa(running)+" / "+strconv.Itoa(all)+" 実行中").
				FontSize(sizeBody).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
		}
	})
	vrBanner(c, t, snap)

	if len(a.opt.Apps) == 0 {
		card(c, t, iconApps, "アプリが登録されていません", "起動するアプリを「アプリの登録」で登録します。", func() {
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				filledButton(c, "登録する").Icon(iconPlus).OnClick(func() { a.show(pageRegister) })
			})
		})
		return
	}

	// The seconds an app still waits count down as they pass.
	next := time.Duration(0)
	for _, s := range snap.Apps {
		if left := time.Until(s.StartAt); s.Waiting() && left > 0 {
			if tick := left - (secondsLeft(left)-1)*time.Second; next == 0 || tick < next {
				next = tick
			}
		}
	}
	if next > 0 {
		c.After(next)
	}

	ui.Column(c).FillWidth().Radius(theme.CornerMedium).Background(t.Scheme.SurfaceContainerLow).
		Padding(6, 0).Children(func() {
		for i := range a.opt.Apps {
			app := &a.opt.Apps[i]
			if i > 0 {
				ui.Box(c.Key("line-" + app.ID)).FillWidth().Height(1).Shrink(0).Background(t.Scheme.OutlineVariant)
			}
			a.appRow(c, t, app, snap.Apps[app.ID])
		}
	})
}

// secondsLeft is a wait in whole seconds, the one that has begun counted.
func secondsLeft(d time.Duration) time.Duration {
	return (d + time.Second - 1) / time.Second
}

// statusText says what became of an app.
func statusText(s state.AppStatus) string {
	switch {
	case s.Running && s.External:
		return "実行中 (すでに起動済み)"
	case s.Running:
		return "実行中"
	case s.Waiting():
		if left := time.Until(s.StartAt); left > 0 {
			return "起動待ち (あと " + strconv.Itoa(int(secondsLeft(left))) + " 秒)"
		}
		return "まもなく起動します"
	case s.Note != "":
		return s.Note
	}
	return "停止中"
}

// traits are the settings of an app that say when it starts and stops, as
// the small print of its row.
func traits(app *options.App) string {
	var parts []string
	if app.AutoStart || app.Event {
		var when []string
		if app.StartsOn() == options.StartOnBooter {
			when = append(when, "Booter 起動時")
		}
		if app.StartDelay > 0 {
			when = append(when, strconv.Itoa(app.StartDelay)+" 秒後")
		}
		text := "自動起動"
		if app.Event {
			text = "イベント"
		}
		if len(when) > 0 {
			text += " (" + strings.Join(when, " ・ ") + ")"
		}
		parts = append(parts, text)
	}
	if app.Detached {
		parts = append(parts, "別プロセス")
	}
	return strings.Join(parts, " ・ ")
}

func appTitle(app *options.App) string {
	if app.Name == "" {
		return "(名前なし)"
	}
	return app.Name
}

// appRow is one app of the apps page: its state, and the button that
// starts it, or stops it while it runs. An event app has no button.
func (a *App) appRow(c *ui.Context, t *theme.Theme, app *options.App, s state.AppStatus) {
	ui.Row(c.Key(app.ID)).FillWidth().MinHeight(60).Padding(8, 18).Gap(14).AlignItems(ui.Center).Children(func() {
		dot, fg := t.Scheme.Outline, t.Scheme.OnSurfaceVariant
		switch {
		case s.Running:
			dot, fg = t.Scheme.Primary, t.Scheme.Primary
		case s.Waiting():
			dot, fg = t.Scheme.Tertiary, t.Scheme.Tertiary
		case s.Failed:
			dot, fg = t.Scheme.Error, t.Scheme.Error
		}
		ui.Box(c).Size(10, 10).Radius(5).Shrink(0).Background(dot)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, appTitle(app)).FontSize(sizeTitle).FontWeight(600).TextColor(t.Scheme.OnSurface).SingleLine()
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				status := statusText(s)
				if app.Event && s == (state.AppStatus{}) {
					status = "未実行"
				}
				ui.Text(c, status).FontSize(sizeSmall).TextColor(fg).SingleLine()
				if tr := traits(app); tr != "" {
					ui.Text(c, tr).FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
				}
			})
		})
		if app.Event {
			return
		}
		id := app.ID
		start := func() {
			if err := a.l.Start(id); err != nil {
				a.toastError(c, "起動できませんでした", err)
			}
		}
		switch {
		case s.Running:
			tonalButton(c, "停止").Icon(iconStop).OnClick(func() { a.l.Stop(id) })
		case s.Waiting():
			// Stopping an app that waits calls its start off.
			textButton(c, "取り消す").OnClick(func() { a.l.Stop(id) })
			filledButton(c, "今すぐ起動").Icon(iconPlay).OnClick(start)
		default:
			filledButton(c, "起動").Icon(iconPlay).OnClick(start)
		}
	})
}

// registerPage is where the apps are registered and set up: a card for
// each, with all its settings.
func (a *App) registerPage(c *ui.Context, t *theme.Theme) {
	a.header(c, t, pageRegister.title(), func() {
		outlinedButton(c, "コマンドを追加").Icon(iconTerminal).OnClick(func() {
			// The program is chosen first. With none chosen the card is
			// still added, for a command line typed by hand.
			a.browse("起動するプログラムを選ぶ", "", false, func(path string) {
				app := options.App{ID: options.NewID(), Kind: options.KindCommand, Name: newCommandName}
				setProgram(&app, path)
				a.opt.Apps = append(a.opt.Apps, app)
				// A new app's card is unfolded, to be filled in.
				a.unfold(app.ID)
				a.changed = true
			})
		})
		filledButton(c, "アプリを選ぶ").Icon(iconPlus).OnClick(func() { a.openPicker("") })
	})

	if len(a.opt.Apps) == 0 {
		card(c, t, iconApps, "アプリが登録されていません",
			"「コマンドを追加」でコマンドラインを、「アプリを選ぶ」でインストール済みのアプリを登録します。", nil)
		return
	}

	// What a card's buttons ask for is done after the cards are built: it
	// changes the list they are built from.
	var after func()
	for i := range a.opt.Apps {
		app := &a.opt.Apps[i]
		ui.Column(c.Key(app.ID)).FillWidth().Children(func() {
			a.appCard(c, t, i, app, &after)
		})
	}
	if after != nil {
		after()
		a.apply(c)
	}
}

// workDirLabel names the field of a command's working folder, and says
// where the command starts with the field left empty.
const workDirLabel = "作業ディレクトリ (空ならコマンドのあるフォルダ)"

// newCommandName is what a command is called until it is given a name.
const newCommandName = "新しいコマンド"

// setProgram has a command run the program at path, and takes the
// program's name for one that has none of its own yet.
func setProgram(app *options.App, path string) {
	if path == "" {
		return
	}
	app.Command = options.QuoteCommand(path)
	if app.Name == "" || app.Name == newCommandName {
		base := filepath.Base(path)
		if name := strings.TrimSuffix(base, filepath.Ext(base)); name != "" {
			base = name
		}
		app.Name = base
	}
}

// command gives the app with an ID to do, if it is still there and still a
// command, and has the settings applied after.
func (a *App) command(id string, do func(app *options.App)) {
	for i := range a.opt.Apps {
		if app := &a.opt.Apps[i]; app.ID == id && app.Kind != options.KindApp {
			do(app)
			a.changed = true
			return
		}
	}
}

// pathRow is a text field with the button that fills it from the system's
// dialog beside it.
func pathRow(c *ui.Context, t *theme.Theme, value *string, label, button string, browse func()) bool {
	changed := false
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			changed = textField(c, t, value, label, "").input.Changed()
		})
		outlinedButton(c, button).OnClick(browse)
	})
	return changed
}

// unfold has the card of the app with an ID show all its settings.
func (a *App) unfold(id string) {
	if a.expanded == nil {
		a.expanded = map[string]bool{}
	}
	a.expanded[id] = true
}

// commandLine is what an installed app runs, to show.
func commandLine(app *options.App) string {
	parts := append([]string{app.Path}, app.Args...)
	for i, p := range parts {
		if p == "" || strings.ContainsAny(p, " \t") {
			parts[i] = `"` + p + `"`
		}
	}
	return strings.Join(parts, " ")
}

// summary is what a folded card says of its app: what it runs, and when it
// starts and stops.
func summary(app *options.App) string {
	text := strings.TrimSpace(app.Command)
	if app.Kind == options.KindApp {
		text = commandLine(app)
	}
	if text == "" {
		text = "(コマンドが空です)"
	}
	if tr := traits(app); tr != "" {
		text += " ・ " + tr
	}
	return text
}

// startOns are the occasions an app starts by itself on, in the order the
// card shows them.
var startOns = []string{options.StartOnSteamVR, options.StartOnBooter}

// appCard is one app of the page that registers them. Folded, it is a line:
// the app's name and what it runs. Its title unfolds it into all the app's
// settings.
func (a *App) appCard(c *ui.Context, t *theme.Theme, i int, app *options.App, after *func()) {
	icon := iconTerminal
	if app.Kind == options.KindApp {
		icon = iconWindow
	}
	id := app.ID
	open := a.expanded[id]
	toggleOpen := func() {
		if a.expanded == nil {
			a.expanded = map[string]bool{}
		}
		a.expanded[id] = !open
	}

	ui.Column(c).FillWidth().Radius(theme.CornerMedium).Background(t.Scheme.SurfaceContainerLow).
		Clip().Transition(blockMotion).Children(func() {
		// The title: it folds and unfolds the card, beside what moves the
		// card among the others.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(0, 14, 0, 0).Children(func() {
			head := ui.ButtonBase(c).Grow(1).MinWidth(0).MinHeight(60).Padding(10, 8, 10, 18).Gap(14).
				AlignItems(ui.Center).Justify(ui.Start).Label(appTitle(app))
			bg := components.ApplyStateLayer(ui.Transparent, t.Scheme.OnSurface, head.Hovered(), head.Focused(), head.Pressed())
			head.Background(head.AnimateColor("bg", bg, motionColor))
			head.Children(func() {
				ui.Icon(c, icon).Size(20, 20).Shrink(0).TextColor(t.Scheme.OnSurfaceVariant)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, appTitle(app)).FontSize(sizeTitle).FontWeight(600).TextColor(t.Scheme.OnSurface).SingleLine()
					sub, fg := summary(app), t.Scheme.OnSurfaceVariant
					if a.missing[id] {
						sub, fg = "元のアプリが見つかりません", t.Scheme.Error
					}
					ui.Text(c, sub).FontSize(sizeSmall).TextColor(fg).SingleLine()
				})
			})
			if head.Clicked() {
				toggleOpen()
			}
			if i > 0 {
				up := outlinedIconButton(c, iconMoveUp).OnClick(func() {
					*after = func() { a.opt.Apps[i-1], a.opt.Apps[i] = a.opt.Apps[i], a.opt.Apps[i-1] }
				})
				mayu.Tooltip(c, up.Element, "上へ")
			}
			if i < len(a.opt.Apps)-1 {
				down := outlinedIconButton(c, iconMoveDown).OnClick(func() {
					*after = func() { a.opt.Apps[i+1], a.opt.Apps[i] = a.opt.Apps[i], a.opt.Apps[i+1] }
				})
				mayu.Tooltip(c, down.Element, "下へ")
			}
			// The arrow turns over as the card unfolds.
			tip := "ひらく"
			if open {
				tip = "たたむ"
			}
			fold := ui.ButtonBase(c).Size(36, 36).Radius(18).Shrink(0).Center().Label(tip)
			fold.Background(components.ApplyStateLayer(ui.Transparent, t.Scheme.OnSurface, fold.Hovered(), fold.Focused(), fold.Pressed()))
			turn := fold.AnimateTo("turn", flag(open), ui.Snappy)
			fold.Children(func() {
				ui.Icon(c, iconDown).Size(18, 18).TextColor(t.Scheme.OnSurfaceVariant).Rotate(180 * turn)
			})
			if fold.Clicked() {
				toggleOpen()
			}
		})

		if !open {
			return
		}
		ui.Column(c.Key("body")).FillWidth().Padding(4, 18, 16, 52).Gap(10).Transition(blockMotion).Children(func() {
			if textField(c, t, &app.Name, "名前", "").input.Changed() {
				a.applySoon(c)
			}
			if app.Kind == options.KindApp {
				meta(c, t, "実行内容: "+commandLine(app))
				if a.missing[id] {
					ui.Text(c, "元のアプリが見つかりません。登録したときの内容で起動します。").
						FontSize(sizeSmall).TextColor(t.Scheme.Error)
				}
				if (apps.Entry{Path: app.Path}).Indirect() {
					ui.Text(c, "このアプリは別のランチャー経由で起動するため、実行状態の表示と停止、Booter の終了に合わせた停止はできません。").
						FontSize(sizeSmall).TextColor(t.Scheme.Tertiary)
				}
			} else {
				// The dialogs open where the command is now.
				program := options.CommandPath(app.Command)
				if pathRow(c, t, &app.Command, "コマンド", "ファイルを選ぶ", func() {
					a.browse("起動するプログラムを選ぶ", program, false, func(path string) {
						a.command(id, func(app *options.App) { setProgram(app, path) })
					})
				}) {
					a.applySoon(c)
				}
				start := app.WorkDir
				if start == "" && program != "" {
					start = filepath.Dir(program)
				}
				if pathRow(c, t, &app.WorkDir, workDirLabel, "フォルダを選ぶ", func() {
					a.browse("作業ディレクトリを選ぶ", start, true, func(path string) {
						if path != "" {
							a.command(id, func(app *options.App) { app.WorkDir = path })
						}
					})
				}) {
					a.applySoon(c)
				}
			}

			settingRow(c, t, "イベントモード",
				"OVR Booter の開始時と終了時に 1 回ずつだけ実行します。手動では操作できず、ダッシュボードにも表示しません。", func() {
					if toggle(c, t, &app.Event) {
						a.apply(c)
					}
				})
			if app.Event {
				ui.Column(c.Key("event-args")).FillWidth().Gap(10).Children(func() {
					if textField(c, t, &app.StartArgs, "開始時 (Start) の引数", "").input.Changed() {
						a.applySoon(c)
					}
					if textField(c, t, &app.ExitArgs, "終了時 (Exit) の引数", "").input.Changed() {
						a.applySoon(c)
					}
					meta(c, t, "上の実行内容の後ろに付けて実行します。空なら引数を付けずに実行します。")
				})
			} else {
				settingRow(c, t, "自動的に起動する", "手で起動しなくても、下で選んだタイミングでこのアプリを起動します。", func() {
					if toggle(c, t, &app.AutoStart) {
						a.apply(c)
					}
				})
			}
			if app.AutoStart || app.Event {
				ui.Column(c.Key("start-on")).FillWidth().Gap(6).Padding(2, 0).Children(func() {
					title := "起動するタイミング"
					if app.Event {
						title = "開始時に実行するタイミング"
					}
					ui.Text(c, title).FontSize(sizeBody).TextColor(t.Scheme.OnSurface)
					on := 0
					if app.StartsOn() == options.StartOnBooter {
						on = 1
					}
					before := on
					segmented(c, t, &on, "SteamVR に接続したあと", "Booter の起動時")
					if on != before {
						app.StartOn = startOns[on]
						a.apply(c)
					}
					desc := "OVR Booter が SteamVR に接続してから起動します。SteamVR が起動していない間は起動しません。"
					if on == 1 {
						desc = "OVR Booter が起動した時点で起動します。SteamVR の有無は問いません。"
					}
					meta(c, t, desc)
				})
				settingRow(c, t, "起動を遅らせる",
					"上のタイミングから、ここで指定した秒数だけ待ってから起動します。0 ならすぐに起動します。次の Booter の起動から反映されます。", func() {
						if secondsField(c, t, &app.StartDelay, options.MaxStartDelay, "遅延 (秒)") {
							a.applySoon(c)
						}
					})
			}
			detached := "ON: OVR Booter を終了してもアプリは動き続けます。OFF: OVR Booter の終了と一緒に必ず停止します。次の起動から反映されます。"
			if app.Event {
				detached = "ON: 終了時の実行の完了を待たずに OVR Booter を終了します。OFF: 完了を最大 10 秒待ち、終わらなければ停止します。開始時に実行したものも、OFF なら OVR Booter の終了と一緒に停止します。"
			}
			settingRow(c, t, "別プロセスで起動する",
				detached, func() {
					if toggle(c, t, &app.Detached) {
						a.apply(c)
					}
				})

			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if app.Kind == options.KindApp {
					textButton(c, "選び直す").OnClick(func() { a.openPicker(id) })
				}
				textButton(c, "削除").Icon(iconTrash).OnClick(func() {
					*after = func() { a.opt.Apps = append(a.opt.Apps[:i:i], a.opt.Apps[i+1:]...) }
				})
			})
		})
	})
}

// openPicker shows the installed apps to choose one from: a new app, or the
// app with the ID again.
func (a *App) openPicker(id string) {
	a.picking, a.pickFor, a.query = true, id, ""
	if a.listing {
		return
	}
	a.listing = true
	list := a.ListApps
	a.async(func() func() {
		entries, err := list()
		return func() {
			a.listing = false
			a.entries, a.entriesErr = entries, ""
			if err != nil {
				a.entriesErr = err.Error()
			}
		}
	})
}

// choose registers an installed app, or puts it in the place of the one
// being chosen again.
func (a *App) choose(c *ui.Context, e apps.Entry) {
	a.picking = false
	// Just read from its source, the app is not missing.
	delete(a.missing, a.pickFor)
	set := func(app *options.App) {
		app.Kind, app.Source, app.Path, app.Args = options.KindApp, e.Source, e.Path, e.Args
		app.Command, app.WorkDir = "", ""
	}
	for i := range a.opt.Apps {
		if app := &a.opt.Apps[i]; a.pickFor != "" && app.ID == a.pickFor {
			set(app)
			app.Name = e.Name
			a.unfold(app.ID)
			a.apply(c)
			return
		}
	}
	app := options.App{ID: options.NewID(), Name: e.Name}
	set(&app)
	a.opt.Apps = append(a.opt.Apps, app)
	a.unfold(app.ID)
	a.apply(c)
}

// pickMax is how many apps the list shows at once: the search narrows it.
const pickMax = 150

func (a *App) pickPage(c *ui.Context, t *theme.Theme) {
	a.header(c, t, "アプリを選ぶ", func() {
		outlinedButton(c, "戻る").Icon(iconLeft).OnClick(func() { a.picking = false })
	})
	textField(c, t, &a.query, "検索", "アプリの名前")

	switch {
	case a.listing:
		meta(c, t, "インストール済みのアプリを読み込んでいます…")
		return
	case a.entriesErr != "":
		banner(c, t, bannerError, "アプリの一覧を読み込めませんでした", a.entriesErr)
		return
	}

	query := strings.ToLower(strings.TrimSpace(a.query))
	shown, more := 0, 0
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for _, e := range a.entries {
			if query != "" && !strings.Contains(strings.ToLower(e.Name), query) &&
				!strings.Contains(strings.ToLower(e.Path), query) {
				continue
			}
			if shown == pickMax {
				more++
				continue
			}
			shown++
			if a.pickRow(c, t, e) {
				a.choose(c, e)
			}
		}
	})
	switch {
	case shown == 0:
		meta(c, t, "該当するアプリがありません。")
	case more > 0:
		meta(c, t, "ほかにもあります。検索で絞り込んでください。")
	}
}

// pickRow is one installed app of the list. It reports whether it was
// chosen.
func (a *App) pickRow(c *ui.Context, t *theme.Theme, e apps.Entry) bool {
	b := ui.ButtonBase(c.Key(e.Source)).FillWidth().MinHeight(48).Shrink(0).Radius(theme.CornerSmall).
		Padding(6, 14).Gap(12).AlignItems(ui.Center).Justify(ui.Start).Label(e.Name)
	bg := components.ApplyStateLayer(ui.Transparent, t.Scheme.OnSurface, b.Hovered(), b.Focused(), b.Pressed())
	b.Background(b.AnimateColor("bg", bg, motionColor))
	b.Children(func() {
		ui.Icon(c, iconWindow).Size(18, 18).Shrink(0).TextColor(t.Scheme.OnSurfaceVariant)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, e.Name).FontSize(sizeBody).TextColor(t.Scheme.OnSurface).SingleLine()
			ui.Text(c, e.Path).FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
		})
	})
	return b.Clicked()
}

// logMax is how many entries the log page shows.
const logMax = 300

// logPage is what the booter wrote to its log, the newest first: what it
// started and stopped, and where the SteamVR connection is.
func (a *App) logPage(c *ui.Context, t *theme.Theme) {
	entries := logs.Entries(logMax)
	a.header(c, t, pageLog.title(), func() {
		outlinedButton(c, "クリア").Icon(iconTrash).Disabled(len(entries) == 0).OnClick(logs.Clear)
	})
	if len(entries) == 0 {
		meta(c, t, "ログはまだありません。")
		return
	}

	ui.Column(c).FillWidth().Radius(theme.CornerMedium).Background(t.Scheme.SurfaceContainerLow).
		Padding(10, 16).Gap(6).Children(func() {
		for i := len(entries) - 1; i >= 0; i-- {
			e := entries[i]
			fg, level := t.Scheme.OnSurface, ""
			switch {
			case e.Level >= zapcore.ErrorLevel:
				fg, level = t.Scheme.Error, "エラー"
			case e.Level >= zapcore.WarnLevel:
				fg, level = t.Scheme.Tertiary, "警告"
			}
			ui.Row(c.Key(i)).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
				ui.Text(c, e.Time.Format("15:04:05")).FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant).
					SingleLine().Shrink(0).Width(56)
				ui.Text(c, e.Name).FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant).
					SingleLine().Shrink(0).Width(60)
				text := e.Text
				if level != "" {
					text = level + ": " + text
				}
				ui.Text(c, text).FontSize(sizeSmall).TextColor(fg).Grow(1).MinWidth(0)
			})
		}
	})
	meta(c, t, "ファイルにはすべてのログが残ります (設定フォルダの OVR-Booter.log)。")
}

func (a *App) settingsPage(c *ui.Context, t *theme.Theme, snap state.Snapshot) {
	a.header(c, t, pageSettings.title(), nil)
	o := a.opt

	card(c, t, iconHeadset, "SteamVR", "", func() {
		settingRow(c, t, "SteamVR と一緒に起動する",
			"SteamVR の起動時に OVR Booter を自動的に起動します。SteamVR を終了すると OVR Booter も終了します。", func() {
				if toggle(c, t, &o.FollowSteamVR) {
					a.apply(c)
				}
			})
		switch {
		case snap.VR != state.VRConnected:
			meta(c, t, "この設定は、次に SteamVR へ接続したときに SteamVR に登録されます。")
		case snap.AutoLaunchErr != "":
			ui.Text(c, "SteamVR に登録できませんでした: "+snap.AutoLaunchErr).FontSize(sizeSmall).TextColor(t.Scheme.Error)
		default:
			meta(c, t, "SteamVR に登録済みです。")
		}
		settingRow(c, t, "接続が切れたら終了する",
			"SteamVR から起動された場合に、SteamVR のクラッシュなどで接続がエラーで切れると OVR Booter を終了します。OFF のときや手動で起動したときは、SteamVR を待ち直します。", func() {
				if toggle(c, t, &o.QuitOnVRError) {
					a.apply(c)
				}
			})
		settingRow(c, t, "接続が切れたらアプリを停止する",
			"OVR Booter が終了せずに SteamVR を待ち直すとき、起動中のアプリを停止します。別プロセスのアプリと Booter 起動時に自動起動するアプリは対象外です。", func() {
				if toggle(c, t, &o.StopAppsOnVRLost) {
					a.apply(c)
				}
			})
	})

	card(c, t, iconPalette, "外観", "", func() {
		before := a.themeIdx
		segmented(c, t, &a.themeIdx, "システム", "ライト", "ダーク")
		if a.themeIdx != before {
			o.Appearance.Theme = themes[a.themeIdx]
			if a.ThemeChanged != nil {
				a.ThemeChanged(o.Appearance.Theme)
			}
			a.apply(c)
		}
		settingRow(c, t, "動的カラー", "デスクトップのアクセントカラーから配色を作ります。", func() {
			if toggle(c, t, &o.Appearance.DynamicColor) {
				a.apply(c)
			}
		})
	})

	card(c, t, iconPower, "終了", "ウィンドウを閉じても OVR Booter は通知領域で動き続けます。終了すると、別プロセスで起動していないアプリも一緒に停止します。", func() {
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			outlinedButton(c, "OVR Booter を終了").Icon(iconPower).OnClick(func() {
				if a.Quit != nil {
					a.Quit()
				}
			})
		})
	})
}
