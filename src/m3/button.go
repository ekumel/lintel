package m3

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
)

// MinTarget is the minimum interactive size M3 asks for.
const MinTarget float32 = 48

// IconButton is a 48 DIP icon target. The selected state fills it with the
// primary role and morphs the shape from a circle to a rounded square.
func IconButton(c *ui.Context, t *Theme, name, tooltip string, iconSize float32, active bool, onClick func()) ui.Element {
	return IconButtonSized(c, t, name, tooltip, MinTarget, iconSize, active, onClick)
}

// IconButtonSized is IconButton with its own target size. The control centre
// uses it to stay compact inside a bar widget that can be smaller than 48
// DIP.
func IconButtonSized(c *ui.Context, t *Theme, name, tooltip string, target, iconSize float32, active bool, onClick func()) ui.Element {
	if target <= 0 {
		target = MinTarget
	}
	b := ui.ButtonBase(c).
		Width(target).
		Height(target).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(tooltip)

	bg := ui.Transparent
	fg := t.Scheme.OnSurfaceVariant
	targetRadius := ShapeFull
	if active {
		bg = t.Scheme.Primary
		fg = t.Scheme.OnPrimary
		targetRadius = ShapeM
	} else if b.Hovered() {
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StateHover)
	}
	if b.Pressed() {
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StatePress)
	}

	radius := b.AnimateTo("radius", targetRadius, Spatial)
	b = b.Radius(radius).Background(bg).Transition(ColorTransition())
	if onClick == nil {
		b = b.Disabled(true)
	} else {
		b = b.OnClick(onClick)
	}
	b.Children(func() {
		icons.El(c, name, iconSize, fg)
	})
	return b
}

// ColorCard is one choice in a colour picker: a seed dot, a label and a
// selected container with a check.
func ColorCard(c *ui.Context, t *Theme, label string, dot ui.Color, selected bool, onClick func()) ui.Element {
	bg := t.Scheme.SurfaceContainerHigh
	fg := t.Scheme.OnSurface
	if selected {
		bg = t.Scheme.SecondaryContainer
		fg = t.Scheme.OnSecondaryContainer
	}
	b := ui.ButtonBase(c).
		FillWidth().
		Height(92).
		Radius(ShapeXL).
		Padding(10).
		Background(bg).
		Label("强调色 " + label).
		Tooltip(label).
		Transition(ColorTransition())
	if b.Hovered() && !selected {
		b = b.Background(StateLayer(bg, t.Scheme.OnSurface, StateHover))
	}
	b.OnClick(onClick)
	b.Children(func() {
		col := ui.Column(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.Center)
		col.Children(func() {
			swatch := ui.Box(c).
				Width(36).
				Height(36).
				Radius(18).
				Background(dot).
				AlignItems(ui.Center).
				Justify(ui.Center).
				Transition(ColorTransition())
			if selected {
				swatch.Children(func() {
					icons.El(c, "check", 18, t.Scheme.OnPrimary)
				})
			}
			t.TextColor(c, label, LabelLarge, fg)
		})
	})
	return b
}
