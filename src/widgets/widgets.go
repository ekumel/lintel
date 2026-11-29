// Package widgets holds lintel-specific compositions built from the m3
// tokens: the brand button, workspace items and the small status lines
// shared by the two surfaces.
package widgets

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
	"github.com/ekumel/lintel/src/m3"
)

// BrandMark is the non-interactive brand disc used in the settings sidebar
// and on the about page.
func BrandMark(c *ui.Context, t *m3.Theme, size float32) ui.Element {
	b := ui.Box(c).
		Width(size).
		Height(size).
		Radius(m3.ShapeFull).
		Background(t.Scheme.Primary).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Transition(m3.ColorTransition())
	b.Children(func() {
		icons.El(c, "logo", size*0.48, t.Scheme.OnPrimary)
	})
	return b
}

// WorkspaceItem is one workspace target: a dot for a workspace with windows,
// a dimmer dot for an empty one, and a slim bar along the bar for the focused
// workspace. The size is the widget square; the target keeps a little padding
// around the indicator so it stays easy to hit.
func WorkspaceItem(c *ui.Context, t *m3.Theme, size float32, idx, windows int, active, urgent, vertical bool, onClick func()) ui.Element {
	if size <= 0 {
		size = 32
	}
	dot := max(size*0.26, 7)
	// Every workspace keeps a full widget square, so the capsule around the
	// widget leaves the same margin on all four sides. The focused bar is a
	// little shorter than the square; that gap is what keeps the indicator
	// off the capsule's top and bottom edges. A shorter bar also brings the
	// neighbouring indicators closer together.
	across := size * 0.32
	along := size * 0.62
	// Across the bar the target stays the widget square, so the capsule
	// keeps its size. Along the bar it only needs a little room around the
	// indicator; a smaller pitch is what brings neighbouring indicators
	// closer without shortening them.
	scale := size / m3.MinTarget
	targetW, targetH := size, size
	if vertical {
		targetH = along + 2*scale
	} else {
		targetW = along + 2*scale
	}

	// Occupied workspaces use the outline tone: the on-surface tone is
	// nearly black in the light scheme and reads as a hole in the bar.
	bg := t.Scheme.Outline
	if windows == 0 {
		bg = t.Scheme.OutlineVariant
	}
	if active {
		bg = t.Scheme.Primary
	}
	if urgent {
		bg = t.Scheme.Error
	}

	b := ui.ButtonBase(c).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(fmt.Sprintf("工作区 %d", idx)).
		OnClick(onClick)
	if b.Hovered() {
		bg = m3.StateLayer(bg, t.Scheme.OnSurface, m3.StateHover)
	}
	if b.Pressed() {
		bg = m3.StateLayer(bg, t.Scheme.OnSurface, m3.StatePress)
	}

	w := b.AnimateTo("w", targetW, m3.Spatial)
	h := b.AnimateTo("h", targetH, m3.Spatial)
	shapeW, shapeH := dot, dot
	if active {
		if vertical {
			shapeW = across
			shapeH = along
		} else {
			shapeW = along
			shapeH = across
		}
	}
	animW := b.AnimateTo("shape-w", shapeW, m3.Spatial)
	animH := b.AnimateTo("shape-h", shapeH, m3.Spatial)
	b = b.Width(w).Height(h)
	b.Children(func() {
		ui.Box(c).
			Width(animW).
			Height(animH).
			Radius(m3.ShapeFull).
			Background(bg).
			Transition(m3.ColorTransition())
	})
	return b
}

// StatusLine is a muted single-line status.
func StatusLine(c *ui.Context, t *m3.Theme, text string) ui.Element {
	return t.TextColor(c, text, m3.BodySmall, t.Scheme.OnSurfaceVariant).SingleLine()
}
