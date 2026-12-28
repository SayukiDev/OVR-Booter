// Package overlay is the SteamVR side of the booter: a tab of the dashboard
// that lists the registered apps, drawn off screen with the same UI toolkit
// as the desktop window and worked with the dashboard's own pointer.
package overlay

import (
	"slices"
	"time"

	"OVR-Booter/internal/state"
	"OVR-Booter/options"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu/components"
	"github.com/harukizmoe/mayu/theme"
)

const (
	// Width and Height are the panel's size in the view's units, and Scale
	// how many pixels each is drawn with: enough to read in a headset.
	Width  = 960
	Height = 600
	Scale  = 1.5

	columns    = 3
	tileHeight = 108
	tileGap    = 14
)

// Launcher is what the panel needs of the launcher.
type Launcher interface {
	Apps() []options.App
	Start(id string) error
	Stop(id string)
}

// Panel is the dashboard tab's view: a tile for each app, which starts it,
// or stops it while it runs.
type Panel struct {
	L  Launcher
	St *state.Store
}

var (
	tileColor = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	tilePress = ui.Snappy
)

func (p *Panel) View(c *ui.Context) {
	t := useTheme(c)
	// The event apps are not worked by hand: they have no tile.
	apps := slices.DeleteFunc(slices.Clone(p.L.Apps()), func(a options.App) bool { return a.Event })
	snap := p.St.Get()

	running := 0
	for _, a := range apps {
		if snap.Apps[a.ID].Running {
			running++
		}
	}

	ui.Column(c).Fill().Background(t.Scheme.Surface).Padding(24, 28).Gap(18).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Shrink(0).Children(func() {
			ui.Text(c, "OVR Booter").FontSize(30).FontWeight(600).TextColor(t.Scheme.OnSurface).SingleLine()
			ui.Spacer(c)
			if len(apps) > 0 {
				ui.Text(c, countText(running, len(apps))).FontSize(20).TextColor(t.Scheme.OnSurfaceVariant).SingleLine()
			}
		})

		if len(apps) == 0 {
			ui.Column(c).FillWidth().Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, "アプリが登録されていません").FontSize(26).FontWeight(600).TextColor(t.Scheme.OnSurface)
				ui.Text(c, "デスクトップの OVR Booter で登録してください").FontSize(20).TextColor(t.Scheme.OnSurfaceVariant)
			})
			return
		}

		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(tileGap).Children(func() {
				for i := 0; i < len(apps); i += columns {
					ui.Row(c.Key(i)).FillWidth().Gap(tileGap).Shrink(0).Children(func() {
						for j := i; j < i+columns; j++ {
							if j < len(apps) {
								p.tile(c, t, apps[j], snap.Apps[apps[j].ID])
							} else {
								// Keeps the tiles of a short row as wide as
								// the others: an empty place takes the room
								// a tile does, its padding and border too.
								ui.Box(c.Key(j)).Grow(1).Basis(0).MinWidth(0).Padding(0, 20).Border(3, ui.Transparent)
							}
						}
					})
				}
			})
		})
	})
}

func countText(running, all int) string {
	return itoa(running) + " / " + itoa(all) + " 実行中"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

// statusText is the line under an app's name.
func statusText(a options.App, s state.AppStatus) string {
	switch {
	case s.Running && s.External:
		return "起動済み ・ 押すと停止"
	case s.Running:
		return "実行中 ・ 押すと停止"
	case s.Waiting():
		return "起動待ち ・ 押すと今すぐ起動"
	case s.Note != "":
		return s.Note
	case a.AutoStart:
		return "停止中 ・ 自動起動"
	}
	return "停止中"
}

func (p *Panel) tile(c *ui.Context, t *theme.Theme, a options.App, s state.AppStatus) {
	label := a.Name
	if label == "" {
		label = "(名前なし)"
	}
	b := ui.ButtonBase(c.Key(a.ID)).Grow(1).Basis(0).MinWidth(0).Height(tileHeight).Radius(22).
		Padding(0, 20).Gap(14).AlignItems(ui.Center).Justify(ui.Start).Clip().Label(label)

	bg, fg, sub, dot := t.Scheme.SurfaceContainerHigh, t.Scheme.OnSurface, t.Scheme.OnSurfaceVariant, t.Scheme.Outline
	switch {
	case s.Running:
		bg, fg, sub, dot = t.Scheme.PrimaryContainer, t.Scheme.OnPrimaryContainer, t.Scheme.OnPrimaryContainer, t.Scheme.Primary
	case s.Failed:
		sub, dot = t.Scheme.Error, t.Scheme.Error
	}
	// Under the laser's point a tile must stand out from its neighbors by
	// more than a shade: it takes an outline in the primary color.
	edge := ui.Transparent
	if b.Hovered() || b.Pressed() {
		edge = t.Scheme.Primary
	}
	bg = components.ApplyStateLayer(bg, fg, b.Hovered(), false, b.Pressed())
	b.Background(b.AnimateColor("bg", bg, tileColor)).Border(3, b.AnimateColor("edge", edge, tileColor))
	pose := ui.Pose{}
	if b.Pressed() {
		pose = ui.Pose{Scale: 0.95}
	}
	b.AnimatePose(pose, tilePress)

	b.Children(func() {
		ui.Box(c).Size(14, 14).Radius(7).Shrink(0).Background(b.AnimateColor("dot", dot, tileColor))
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(24).FontWeight(600).TextColor(fg).SingleLine()
			// Why an app failed may take a second line.
			ui.Text(c, statusText(a, s)).FontSize(17).TextColor(sub)
		})
	})

	if b.Clicked() {
		if s.Running {
			p.L.Stop(a.ID)
		} else {
			// Why it could not start shows on the tile, from the state.
			_ = p.L.Start(a.ID)
		}
	}
}
