package m3

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
)

// Select is a Material 3 Expressive drop-down: a filled field with round
// corners that shows the current value and opens a menu of the options.
// The menu rises into view and fades away again.
//
// The open flag and the value belong to the caller: the menu writes the
// value through the pointer and closes the popover, so both must outlive
// the build that created them. onChange reports the chosen value, onToggle
// reports that the field was opened or closed, so the caller can redraw.
//
// width fixes the width of the field, which keeps it compact enough to sit
// at the right end of a settings row. Zero fills the available width.
//
// It returns the popover element, so the caller can place the field in a
// row or a column.
func Select(c *ui.Context, t *Theme, open *bool, value *string, options []string, label string, width float32, onChange func(string), onToggle func()) ui.Element {
	trigger := ui.ButtonBase(c).
		Height(48).
		Radius(ShapeXXL).
		PaddingX(16).
		AlignItems(ui.Center).
		Background(t.Scheme.SurfaceContainerHigh).
		Label(label).
		Transition(ColorTransition())
	if width > 0 {
		trigger = trigger.Width(width)
	} else {
		trigger = trigger.FillWidth()
	}
	if trigger.Hovered() {
		trigger = trigger.Background(StateLayer(t.Scheme.SurfaceContainerHigh, t.Scheme.OnSurface, StateHover))
	}
	trigger.OnClick(func() {
		*open = !*open
		if onToggle != nil {
			onToggle()
		}
	})

	// The arrow turns as the menu opens.
	angle := float32(0)
	if *open {
		angle = 180
	}
	turn := trigger.AnimateTo("arrow", angle, Spatial)
	trigger.Children(func() {
		t.TextColor(c, *value, BodyLarge, t.Scheme.OnSurface).SingleLine()
		ui.Spacer(c).Grow(1)
		icons.El(c, "chevron-down", 20, t.Scheme.OnSurfaceVariant).Rotate(turn)
	})

	return ui.PopoverBase(c, trigger, open, func(panel ui.Element) {
		panel = panel.
			Transition(MenuTransition()).
			Radius(ShapeXXL).
			Background(t.Scheme.SurfaceContainerHigh).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.24)).
			Padding(4).
			Gap(2)
		panel.Children(func() {
			menu := ui.Column(c)
			if width > 0 {
				// The menu is exactly as wide as the field, so the
				// options line up with the field they belong to and
				// the menu never runs past the edge of the window.
				menu = menu.Width(width - 8)
			} else {
				menu = menu.FillWidth().MinWidth(200)
			}
			menu.Children(func() {
				for _, option := range options {
					option := option
					chosen := option == *value
					item := ui.ButtonBase(c).
						FillWidth().
						Height(44).
						Radius(ShapeM).
						PaddingX(12).
						Justify(ui.Start).
						AlignItems(ui.Center).
						Label(option).
						OnClick(func() {
							*value = option
							*open = false
							if onChange != nil {
								onChange(option)
							}
							if onToggle != nil {
								onToggle()
							}
						})
					fg := t.Scheme.OnSurface
					if chosen {
						fg = t.Scheme.Primary
					}
					if item.Hovered() {
						item = item.Background(StateLayer(ui.Transparent, t.Scheme.OnSurface, StateHover))
					}
					item.Children(func() {
						t.TextColor(c, option, BodyMedium, fg).SingleLine()
						if chosen {
							ui.Spacer(c).Grow(1)
							icons.El(c, "check", 18, t.Scheme.Primary)
						}
					})
				}
			})
		})
	})
}
