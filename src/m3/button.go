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
	return iconButton(c, t, name, tooltip, "", target, iconSize, active, false, onClick)
}

// IconButtonTone is IconButtonSized with an optional destructive tone and a
// hover tooltip. The bar uses it for actions that arm a dangerous operation:
// the error container makes the armed state obvious.
func IconButtonTone(c *ui.Context, t *Theme, name, tooltip string, target, iconSize float32, active, danger bool, onClick func()) ui.Element {
	return iconButton(c, t, name, tooltip, tooltip, target, iconSize, active, danger, onClick)
}

// IconButtonQuiet is IconButtonSized without a hover tooltip. The bar uses
// it for rows whose buttons sit close together, where a tooltip would cover
// the row while the pointer moves from one to the other.
func IconButtonQuiet(c *ui.Context, t *Theme, name, label string, target, iconSize float32, onClick func()) ui.Element {
	return iconButton(c, t, name, label, "", target, iconSize, false, false, onClick)
}

// iconButton is the shared body of the icon button variants. label is the
// accessibility name; tooltip adds the hover tooltip when it is not empty.
func iconButton(c *ui.Context, t *Theme, name, label, tooltip string, target, iconSize float32, active, danger bool, onClick func()) ui.Element {
	if target <= 0 {
		target = MinTarget
	}
	b := ui.ButtonBase(c).
		Width(target).
		Height(target).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(label)
	if tooltip != "" {
		b = b.Tooltip(tooltip)
	}

	bg := ui.Transparent
	fg := t.Scheme.OnSurfaceVariant
	targetRadius := ShapeFull
	switch {
	case danger:
		bg = t.Scheme.ErrorContainer
		fg = t.Scheme.OnErrorContainer
	case active:
		bg = t.Scheme.Primary
		fg = t.Scheme.OnPrimary
		targetRadius = ShapeM
	case b.Hovered():
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StateHover)
	}
	if b.Pressed() && !danger {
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
