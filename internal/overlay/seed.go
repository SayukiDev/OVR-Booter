package overlay

import (
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu/theme"
)

// DefaultSeed is the color the themes grow from when the desktop gives no
// accent color, or dynamic color is off.
var DefaultSeed = ui.Hex("#8AB4F8")

var seed atomic.Pointer[ui.Color]

// SetSeed sets the color the panel's theme grows from, and the window's:
// the window reads it with Seed, so the two match. The host sets it as it
// starts and as the settings change, never the window as it draws: with no
// window open the panel would keep the default color.
func SetSeed(c ui.Color) {
	if c == Seed() {
		return
	}
	seed.Store(&c)
}

// Seed returns the color the keyboard's theme grows from.
func Seed() ui.Color {
	if p := seed.Load(); p != nil {
		return *p
	}
	return DefaultSeed
}

// light says the panel shows in the light appearance: it is dark until it
// is told otherwise.
var light atomic.Bool

// SetDark sets whether the panel shows in the dark appearance. The host
// sets it beside the seed, to what the window shows in.
func SetDark(dark bool) { light.Store(!dark) }

// Dark reports whether the panel shows in the dark appearance.
func Dark() bool { return !light.Load() }

var (
	themeMu   sync.Mutex
	themeSeed ui.Color
	themeDark bool
	themeM3   *theme.Theme
	themeUI   *ui.Theme
)

// useTheme gives the view the theme grown from Seed, dark or light by Dark,
// as mayu.Use does, but makes it once for the two: growing a scheme takes tens of milliseconds,
// far more than a frame of the keyboard. The overlay's views draw with the
// theme's colors themselves and use none of Mayu's components, which is all
// that mayu.Use would add.
func useTheme(c *ui.Context) *theme.Theme {
	seed, dark := Seed(), Dark()
	themeMu.Lock()
	if themeM3 == nil || themeSeed != seed || themeDark != dark {
		scheme := theme.SchemeFromSeed(seed, dark)
		var density theme.Density
		themeSeed, themeDark = seed, dark
		themeM3 = theme.NewTheme(scheme, density)
		themeUI = &ui.Theme{
			Dark:           dark,
			Background:     scheme.Background,
			Surface:        scheme.SurfaceContainer,
			SurfaceHover:   scheme.SurfaceContainerHigh,
			SurfacePressed: scheme.SurfaceContainerHighest,
			Border:         scheme.OutlineVariant,
			Text:           scheme.OnSurface,
			TextMuted:      scheme.OnSurfaceVariant,
			Accent:         scheme.Primary,
			AccentHover:    scheme.PrimaryContainer,
			AccentPressed:  scheme.PrimaryContainer,
			AccentText:     scheme.OnPrimary,
			Danger:         scheme.Error,
			Warning:        ui.Hex("#FF9800"),
			Success:        ui.Hex("#4CAF50"),
			Selection:      scheme.PrimaryContainer,
			Focus:          scheme.Primary,
			Inverse:        scheme.InverseSurface,
			InverseText:    scheme.InverseOnSurface,
			Radius:         density.ControlHeight() / 2,
			Spacing:        density.SpacingUnit(),
			FontSize:       density.BaseFontSize(),
		}
	}
	t, u := themeM3, themeUI
	themeMu.Unlock()
	c.SetTheme(u)
	return t
}
