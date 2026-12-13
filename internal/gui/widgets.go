package gui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu/components"
	"github.com/harukizmoe/mayu/theme"
)

// The window's type scale, a step under Material's defaults: a settings
// window is read up close and holds a lot.
const (
	sizePageTitle = 24
	sizeTitle     = 15
	sizeBody      = 13
	sizeSmall     = 12
)

// The sidebar: its widths folded and unfolded, and what centers an item's
// icon in the folded one.
const (
	sidebarWide   = 200
	sidebarNarrow = 60
	sidebarPad    = 10
	navIcon       = 18
	navIconPad    = (sidebarNarrow - 2*sidebarPad - navIcon) / 2
)

// How the window moves, after Material's motion: colors change quickly,
// what appears comes up into its place, and what is pressed gives a little.
var (
	motionColor = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	motionPress = ui.Snappy

	// blockMotion is for the banner and the cards of a page: they change
	// colors smoothly, make room for one another, and one that appears
	// while its page shows opens up from nothing.
	blockMotion = ui.ElementTransition{
		Duration: 220 * time.Millisecond,
		Ease:     ui.EaseInOut,
		Position: true,
		Colors:   true,
		Enter:    &ui.Motion{Collapse: true},
		Exit:     &ui.Motion{Collapse: true},
	}
	// pageMotion brings a page in as it is chosen.
	pageMotion = ui.ElementTransition{
		Duration:     260 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: -1,
		Enter:        &ui.Motion{Y: 14},
	}
)

// pressPose is how far a pressed control gives.
func pressPose(pressed bool) ui.Pose {
	if pressed {
		return ui.Pose{Scale: 0.97}
	}
	return ui.Pose{}
}

type bannerKind int

const (
	bannerInfo bannerKind = iota
	bannerSuccess
	bannerWarning
	bannerError
)

// banner is the notice at the top of a page: what state the app is in and
// what to do about it.
func banner(c *ui.Context, t *theme.Theme, kind bannerKind, title, body string) {
	bg, fg, icon, accent := t.Scheme.SecondaryContainer, t.Scheme.OnSecondaryContainer, iconInfo, t.Scheme.Primary
	switch kind {
	case bannerSuccess:
		icon = iconCheck
	case bannerWarning:
		bg, fg, icon, accent = t.Scheme.TertiaryContainer, t.Scheme.OnTertiaryContainer, iconWarning, t.Scheme.Tertiary
	case bannerError:
		bg, fg, icon, accent = t.Scheme.ErrorContainer, t.Scheme.OnErrorContainer, iconWarning, t.Scheme.Error
	}

	ui.Row(c).FillWidth().Padding(12, 16).Gap(12).AlignItems(ui.Start).
		Radius(theme.CornerMedium).Background(bg).Border(1, t.Scheme.OutlineVariant).
		Transition(blockMotion).Children(func() {
		ui.Icon(c, icon).Size(20, 20).Shrink(0).TextColor(accent).ContentTransition(ui.ContentTransition{})
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, title).FontSize(sizeTitle).FontWeight(600).TextColor(fg)
			if body != "" {
				ui.Text(c, body).FontSize(sizeBody).TextColor(fg)
			}
		})
	})
}

// card is a section of a page: an icon, a title and a description over
// whatever body builds.
func card(c *ui.Context, t *theme.Theme, icon *ui.SVG, title, desc string, body func()) {
	ui.Row(c).FillWidth().Padding(16, 18).Gap(14).AlignItems(ui.Start).
		Radius(theme.CornerMedium).Background(t.Scheme.SurfaceContainerLow).
		Transition(blockMotion).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(20, 20).Shrink(0).TextColor(t.Scheme.OnSurfaceVariant)
		}
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, title).FontSize(sizeTitle).FontWeight(600).TextColor(t.Scheme.OnSurface)
			if desc != "" {
				ui.Text(c, desc).FontSize(sizeBody).TextColor(t.Scheme.OnSurface)
			}
			if body != nil {
				body()
			}
		})
	})
}

// meta is the small print of a card.
func meta(c *ui.Context, t *theme.Theme, text string) {
	ui.Text(c, text).FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant)
}

// settingRow is one setting: what it is and what it does on the left, its
// control on the right.
func settingRow(c *ui.Context, t *theme.Theme, title, desc string, control func()) {
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Padding(2, 0).Children(func() {
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(sizeBody).TextColor(t.Scheme.OnSurface)
			if desc != "" {
				ui.Text(c, desc).FontSize(sizeSmall).TextColor(t.Scheme.OnSurfaceVariant)
			}
		})
		ui.Box(c).Shrink(0).Children(control)
	})
}

// navItem is one destination of the sidebar: a pill when it is the page
// shown. open is how far the sidebar is unfolded, from 0, where the item
// shows its icon alone, to 1: the icon stays where it is on the way, and the
// label fades in beside it.
func navItem(c *ui.Context, t *theme.Theme, icon *ui.SVG, label string, selected bool, open float32) bool {
	bg, fg := ui.Transparent, t.Scheme.OnSurfaceVariant
	if selected {
		bg, fg = t.Scheme.SecondaryContainer, t.Scheme.OnSecondaryContainer
	}
	// The padding centers the icon in the folded sidebar.
	b := ui.ButtonBase(c).FillWidth().Height(40).Shrink(0).Radius(20).Gap(12).
		AlignItems(ui.Center).Justify(ui.Start).Padding(0, navIconPad).Clip().Label(label)
	bg = components.ApplyStateLayer(bg, fg, b.Hovered(), b.Focused(), b.Pressed())
	b.Background(b.AnimateColor("bg", bg, motionColor)).TextColor(b.AnimateColor("fg", fg, motionColor))
	b.AnimatePose(pressPose(b.Pressed()), motionPress)
	b.Children(func() {
		ui.Icon(c, icon).Size(navIcon, navIcon).Shrink(0)
		if open > 0.02 {
			weight := 400
			if selected {
				weight = 600
			}
			ui.Text(c, label).FontSize(sizeBody).FontWeight(weight).SingleLine().Shrink(0).Opacity(open)
		}
	})
	return b.Clicked()
}
