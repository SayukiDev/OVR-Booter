package gui

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/harukizmoe/mayu"
	"github.com/harukizmoe/mayu/components"
	"github.com/harukizmoe/mayu/symbols"
	"github.com/harukizmoe/mayu/theme"
)

// The controls of the window. Mayu's draw each state at once; these are the
// same Material controls with the motion between their states: colors fade,
// a pressed control gives, a switch's thumb travels, a field's label floats.

// controlMotion fades a control's colors and shadow between its states.
var controlMotion = ui.ElementTransition{
	Duration: 150 * time.Millisecond,
	Ease:     ui.EaseOut,
	Colors:   true,
	Shadows:  true,
}

// lively gives a control drawn elsewhere its motion: its colors fade from
// state to state, and it gives a little while pressed.
func lively(e ui.Element) {
	e.Transition(controlMotion)
	e.AnimatePose(pressPose(e.Pressed() && !e.IsDisabled()), motionPress)
}

func filledButton(c *ui.Context, label string) *components.ButtonBuilder {
	b := mayu.FilledButton(c, label)
	lively(b.Element)
	return b
}

func tonalButton(c *ui.Context, label string) *components.ButtonBuilder {
	b := mayu.FilledTonalButton(c, label)
	lively(b.Element)
	return b
}

func outlinedButton(c *ui.Context, label string) *components.ButtonBuilder {
	b := mayu.OutlinedButton(c, label)
	lively(b.Element)
	return b
}

func textButton(c *ui.Context, label string) *components.ButtonBuilder {
	b := mayu.TextButton(c, label)
	lively(b.Element)
	return b
}

func outlinedIconButton(c *ui.Context, icon *ui.SVG) *components.IconButtonBuilder {
	b := mayu.OutlinedIconButton(c, icon)
	lively(b.Element)
	return b
}

func unit(v float32) float32 {
	return min(max(v, 0), 1)
}

func flag(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

// toggle is a switch on a bool. It reports whether this frame flipped it.
// The thumb travels and grows as it turns on, and swells under the press.
func toggle(c *ui.Context, t *theme.Theme, on *bool) bool {
	const (
		w, h   = 44, 26
		border = 2
		inner  = h - 2*border // the height the thumb has to itself
	)
	before := *on
	sw := ui.SwitchBase(c, on).Size(w, h).Radius(h / 2).Shrink(0).AlignItems(ui.Center)
	isOn := *on

	track, edge, thumb := t.Scheme.SurfaceContainerHighest, t.Scheme.Outline, t.Scheme.Outline
	if isOn {
		track, edge, thumb = t.Scheme.Primary, t.Scheme.Primary, t.Scheme.OnPrimary
	} else if sw.Hovered() {
		thumb = t.Scheme.OnSurfaceVariant
	}
	if sw.Hovered() || sw.Pressed() {
		layer := t.Scheme.OnSurface
		if isOn {
			layer = t.Scheme.OnPrimary
		}
		track = components.ApplyStateLayer(track, layer, sw.Hovered(), false, sw.Pressed())
		if isOn {
			edge = track
		}
	}
	sw.Background(sw.AnimateColor("track", track, motionColor)).
		Border(border, sw.AnimateColor("edge", edge, motionColor))

	// p is how far the thumb is on its way, with the spring's overshoot, and
	// press how far it has swollen.
	p := sw.AnimateTo("p", flag(isOn), ui.Snappy)
	press := sw.AnimateTo("press", flag(sw.Pressed()), ui.Snappy)
	size := 12 + 6*unit(p) + 2*press
	// The thumb's center goes from the middle of the track's left end to
	// that of its right end.
	x := inner/2 + (w-2*border-inner)*p - size/2
	thumbColor := sw.AnimateColor("thumb", thumb, motionColor)
	sw.Children(func() {
		ui.Box(c).Size(size, size).Radius(size/2).Shrink(0).Background(thumbColor).Translate(x, 0)
	})
	return *on != before
}

// field is an outlined text field.
type field struct {
	box, input ui.Element
}

// Disabled keeps the field from being edited, and shows it so.
func (f *field) Disabled(d bool) *field {
	f.input.Disabled(d)
	if d {
		f.box.Opacity(0.45)
	}
	return f
}

// textField is an outlined text field on value. Its label rests in the place
// of the text while the field is empty, and floats up as the field takes the
// focus or holds something; the outline thickens into the primary color with
// the focus. placeholder shows in an empty field, under a label that then
// always floats.
func textField(c *ui.Context, t *theme.Theme, value *string, label, placeholder string) *field {
	const (
		height = 48
		padX   = 14
	)
	f := &field{}
	f.box = ui.Row(c).FillWidth().MinHeight(height).AlignItems(ui.Center).Radius(theme.CornerExtraSmall)
	f.box.Children(func() {
		ui.Column(c).Grow(1).Justify(ui.Center).Gap(1).Children(func() {
			text := ui.Text(c, label).FontSize(sizeSmall-1).SingleLine().TransformOrigin(0, 0.5)
			f.input = ui.TextInputBase(c, value).FillWidth().FontSize(sizeBody + 1).TextColor(t.Scheme.OnSurface)
			if placeholder != "" {
				f.input.Placeholder(placeholder)
			}

			focused := f.input.Focused()
			color := t.Scheme.OnSurfaceVariant
			if focused {
				color = t.Scheme.Primary
			}
			text.TextColor(text.AnimateColor("fg", color, motionColor))
			// Resting, the label sits where the text goes, at its size.
			pose := ui.Pose{}
			if !focused && *value == "" && placeholder == "" {
				pose = ui.Pose{Y: 9, Scale: float32(sizeBody+1) / float32(sizeSmall-1)}
			}
			text.AnimatePose(pose, ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseInOut})
		})
	})

	focused := f.input.Focused()
	edge, width := t.Scheme.Outline, float32(1)
	switch {
	case focused:
		edge, width = t.Scheme.Primary, 2
	case f.box.Hovered():
		edge = t.Scheme.OnSurface
	}
	bw := f.box.AnimateWith("bw", width, 120*time.Millisecond, ui.EaseOut)
	// The padding gives the outline the room it grows into, so the text
	// stays where it is.
	f.box.Border(bw, f.box.AnimateColor("edge", edge, motionColor)).Padding(0, padX+2-bw)
	return f
}

// secondsField is a short outlined field on a number of seconds from 0 to
// most, named label for those who cannot see it. It reports whether this
// frame changed the number. Only digits stay in it, and none is 0.
func secondsField(c *ui.Context, t *theme.Theme, value *int, most int, label string) bool {
	format := func(v int) string {
		if v == 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	box := ui.Row(c).Width(104).Height(40).Shrink(0).Gap(6).AlignItems(ui.Center).Radius(theme.CornerExtraSmall)
	// What is being typed: the number itself would lose a field emptied on
	// the way to another number.
	draft := ui.Local(box, "draft", func() string { return format(*value) })
	var input ui.Element
	box.Children(func() {
		input = ui.TextInputBase(c, draft).Grow(1).MinWidth(0).FontSize(sizeBody + 1).
			TextColor(t.Scheme.OnSurface).Placeholder("0").Label(label)
		ui.Text(c, "秒").FontSize(sizeBody).TextColor(t.Scheme.OnSurfaceVariant).SingleLine().Shrink(0)
	})

	changed := false
	if input.Changed() {
		digits := strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, *draft)
		n, _ := strconv.Atoi(digits)
		if n > most {
			n, digits = most, strconv.Itoa(most)
		}
		*draft = digits
		if n != *value {
			*value, changed = n, true
		}
	} else if !input.Focused() {
		// What the app set shows once the field is left alone.
		*draft = format(*value)
	}

	focused := input.Focused()
	edge, width := t.Scheme.Outline, float32(1)
	switch {
	case focused:
		edge, width = t.Scheme.Primary, 2
	case box.Hovered():
		edge = t.Scheme.OnSurface
	}
	bw := box.AnimateWith("bw", width, 120*time.Millisecond, ui.EaseOut)
	box.Border(bw, box.AnimateColor("edge", edge, motionColor)).Padding(0, 12+2-bw)
	return changed
}

// segmented is a row of choices of which one is chosen. It reports nothing:
// selected says which. The chosen segment fills in, and its check mark opens
// up beside its label.
func segmented(c *ui.Context, t *theme.Theme, selected *int, labels ...string) {
	const height = 34
	checkMotion := ui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     ui.EaseInOut,
		Enter:    &ui.Motion{Collapse: true, Scale: 0.6},
		Exit:     &ui.Motion{Collapse: true, Scale: 0.6},
	}
	parts := ui.SegmentedBase(c, selected, len(labels))
	parts.Track.FillWidth().Height(height).Radius(height/2).Border(1, t.Scheme.Outline).
		Clip().AlignItems(ui.Stretch)
	parts.Track.Children(func() {
		for i, label := range labels {
			chosen := *selected == i
			seg := parts.Segment(i).Grow(1).Basis(0).Height(height).Padding(0, 8).Gap(6).Center().Focusable()
			bg, fg := ui.Transparent, t.Scheme.OnSurface
			if chosen {
				bg, fg = t.Scheme.SecondaryContainer, t.Scheme.OnSecondaryContainer
			}
			bg = components.ApplyStateLayer(bg, fg, seg.Hovered(), seg.Focused(), seg.Pressed())
			seg.Background(seg.AnimateColor("bg", bg, motionColor)).TextColor(seg.AnimateColor("fg", fg, motionColor))
			if i > 0 {
				seg.BorderWidth(0, 0, 0, 1).BorderColor(t.Scheme.Outline)
			}
			seg.Children(func() {
				if chosen {
					ui.Icon(c.Key("check"), symbols.Check).Size(16, 16).Shrink(0).Transition(checkMotion)
				}
				weight := 500
				ui.Text(c.Key("label"), label).FontSize(sizeBody).FontWeight(weight).SingleLine().
					Transition(ui.ElementTransition{Duration: 180 * time.Millisecond, Ease: ui.EaseInOut, Position: true})
			})
		}
	})
}

// selectField is a select whose outline answers the pointer.
func selectField[T comparable](c *ui.Context, t *theme.Theme, selected *T, label string, options []mayu.SelectOption[T]) {
	parts := ui.SelectBase(c, selected)
	tr := parts.Trigger
	tr.MinHeight(56).Padding(0, 16).Gap(12).AlignItems(ui.Center).FillWidth().Radius(theme.CornerSmall)

	shown := ""
	for _, opt := range options {
		if opt.Value == *selected {
			shown = opt.Label
		}
	}
	tr.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Justify(ui.Center).Children(func() {
			if label != "" {
				ui.Text(c, label).FontSize(theme.BodySmall.Size).TextColor(t.Scheme.Primary).SingleLine()
			}
			ui.Text(c, shown).FontSize(theme.BodyLarge.Size).TextColor(t.Scheme.OnSurface).SingleLine()
		})
		ui.Icon(c, symbols.ExpandMore).Size(20, 20).TextColor(t.Scheme.OnSurfaceVariant).Shrink(0)
	})

	parts.Popup(func(panel ui.Element) {
		panel.MinWidth(180).MaxWidth(360).Radius(theme.CornerSmall).
			Padding(8).Background(t.Scheme.SurfaceContainerHigh).
			Shadow(0, 3, 9, 3, t.Scheme.Shadow.Alpha(0.22))

		// A long list scrolls inside the panel instead of running out of it.
		height := float32(len(options)) * selectItem
		if height > selectMax {
			height = selectMax
		}
		ui.Scroll(c).FillWidth().Height(height).Children(func() {
			for _, opt := range options {
				item := parts.Item(opt.Value).FillWidth().Height(selectItem).Shrink(0).Padding(0, 12).Gap(12).
					AlignItems(ui.Center).Radius(theme.CornerExtraSmall).Focusable()
				chosen := *selected == opt.Value
				if item.Highlighted() {
					item.Background(t.Scheme.SecondaryContainer)
				} else {
					item.Background(components.ApplyStateLayer(ui.Transparent, t.Scheme.OnSurface,
						item.Hovered(), item.Focused(), item.Pressed()))
				}
				fg := t.Scheme.OnSurface
				if chosen || item.Highlighted() {
					fg = t.Scheme.OnSecondaryContainer
				}
				item.TextColor(fg)
				item.Children(func() {
					if chosen {
						ui.Icon(c, symbols.Check).Size(18, 18).TextColor(fg).Shrink(0)
					} else {
						ui.Box(c).Width(18).Shrink(0)
					}
					ui.Text(c, opt.Label).FontSize(theme.BodyLarge.Size).SingleLine()
				})
			}
		})
	})

	edge := t.Scheme.Outline
	switch {
	case tr.Focused():
		edge = t.Scheme.Primary
	case tr.Hovered():
		edge = t.Scheme.OnSurface
	}
	tr.Border(1, tr.AnimateColor("edge", edge, motionColor))
	tr.Background(tr.AnimateColor("bg",
		components.ApplyStateLayer(ui.Transparent, t.Scheme.OnSurface, tr.Hovered(), false, tr.Pressed()), motionColor))
}

const (
	// selectItem is the height of an option of a select, and selectMax the
	// most its list takes: past it, the list scrolls.
	selectItem = 40
	selectMax  = 6.5 * selectItem
)
