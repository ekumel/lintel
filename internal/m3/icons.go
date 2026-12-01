package m3

import (
	"github.com/egoist/mygo/ui"
)

// IconSource supplies the SVG artwork the controls draw. The design system
// ships no icons of its own: the application passes a set through Config, so
// the controls can use names that make sense to it.
type IconSource interface {
	// Icon returns the artwork registered under name, or nil when the set
	// has no such icon.
	Icon(name string) *ui.SVG
}

// icon draws one icon from the theme's set. A missing set or a missing name
// leaves the icon's box empty, which keeps the layout stable.
func (t *Theme) icon(c *ui.Context, name string, size float32, color ui.Color) ui.Element {
	if t.Icons != nil {
		if svg := t.Icons.Icon(name); svg != nil {
			return ui.Icon(c, svg).FontSize(size).TextColor(color)
		}
	}
	return ui.Box(c).Width(size).Height(size)
}
