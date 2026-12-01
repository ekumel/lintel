package m3

import (
	"github.com/egoist/mygo/ui"
)

// Surface is a tonal panel: no outline and no shadow, just a surface
// container role and a shape.
func Surface(c *ui.Context, t *Theme, color ui.Color, radius, padding float32) ui.Element {
	return ui.Box(c).
		FillWidth().
		Radius(radius).
		Background(color).
		Padding(padding).
		Transition(t.ColorTransition())
}

// Card is a content surface: SurfaceContainerLow, extra-large corners and
// 20 DIP of padding.
func Card(c *ui.Context, t *Theme, children func()) ui.Element {
	card := ui.Box(c).
		FillWidth().
		Radius(ShapeXXL).
		Background(t.Scheme.SurfaceContainerLow).
		Padding(20).
		Transition(t.ColorTransition())
	card.Children(children)
	return card
}

// Divider is a tonal separator. Expressive layouts prefer spacing, so use
// it only inside lists.
func Divider(c *ui.Context, t *Theme) ui.Element {
	return ui.Box(c).FillWidth().Height(1).Background(t.Scheme.OutlineVariant)
}
