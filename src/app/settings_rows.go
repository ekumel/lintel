package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
	"github.com/ekumel/lintel/src/m3"
)

// Widths of the controls that sit at the right end of a settings row.
const (
	rowControlWidth = 168
	rowWideWidth    = 240
	rowLabelWidth   = 96
)

// rowSpace is the room above and below a setting row, which keeps the
// options of a group from crowding each other.
const rowSpace = 6

// settingRow lays out one setting on a single line: the label on the left
// and the control on the right.
//
// The control is built by the callback, which runs inside the row, so the
// control becomes a child of the row.
func settingRow(c *ui.Context, th *m3.Theme, label string, control func()) {
	row := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).PaddingY(rowSpace)
	row.Children(func() {
		th.TextColor(c, label, m3.BodyLarge, th.Scheme.OnSurface).SingleLine()
		ui.Spacer(c).Grow(1)
		control()
	})
}

// settingRowBlock is one line whose control takes the width that is left,
// such as a group of chips that wraps. The label keeps its own width, so it
// never breaks into two lines.
func settingRowBlock(c *ui.Context, th *m3.Theme, label string, control func()) {
	row := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Start).PaddingY(rowSpace)
	row.Children(func() {
		th.TextColor(c, label, m3.BodyLarge, th.Scheme.OnSurface).SingleLine().Width(rowLabelWidth)
		control()
	})
}

// settingSection is the title of a group of settings: an icon in a badge
// and the name of the group. The row is returned, so a caller can add a
// value on the right end of it.
func settingSection(c *ui.Context, th *m3.Theme, icon, title string) ui.Element {
	row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center)
	row.Children(func() {
		badge := ui.Box(c).
			Width(28).Height(28).Radius(m3.ShapeS).
			Background(th.Scheme.SurfaceContainerHigh).
			AlignItems(ui.Center).
			Justify(ui.Center)
		badge.Children(func() {
			icons.El(c, icon, 16, th.Scheme.OnSurfaceVariant)
		})
		th.TextColor(c, title, m3.TitleSmall, th.Scheme.OnSurface).FontWeight(600)
	})
	return row
}

// settingSwitch is one line with a switch on the right.
func settingSwitch(c *ui.Context, th *m3.Theme, label string, on bool, set func(bool)) {
	settingRow(c, th, label, func() {
		if _, next := m3.Switch(c, th, on, label); next != on {
			set(next)
		}
	})
}

// settingSelect is one line with a drop-down on the right. The value of the
// drop-down lives in a stable pointer, so the caller passes the current
// value and gets the chosen one back through apply.
func (a *App) settingSelect(c *ui.Context, th *m3.Theme, key, label string, options []string, current string, apply func(string)) {
	settingRow(c, th, label, func() {
		ptr, _ := a.barSelectValue(key, current)
		m3.Select(c, th, a.barSelectFlag(key), ptr, options, label, rowControlWidth, func(value string) {
			a.barSelectSavedValue(key, value)
			apply(value)
		}, func() {
			a.invalidate(a.settingsWindow())
		})
	})
}

// settingSegment is one line with a segmented control on the right. It
// returns the index the user chose, or the index it started with.
func settingSegment(c *ui.Context, th *m3.Theme, label string, labels []string, selected int, width float32) int {
	next := selected
	settingRow(c, th, label, func() {
		_, next = m3.Segmented(c, th, selected, labels, label, width)
	})
	return next
}

// settingSlider is a slider setting: the label and the value share one
// line, the track sits below it.
//
// The slider works in the unit of the stored value, so the value that is
// written back never drifts.
func (a *App) settingSlider(c *ui.Context, th *m3.Theme, key, label string, value, lo, hi, step float64, apply func(float64), format func(float64) string) {
	ptr, changed := a.barSliderValue(key, value)
	col := ui.Column(c).FillWidth().Gap(2)
	col.Children(func() {
		head := ui.Row(c).FillWidth().AlignItems(ui.Center)
		head.Children(func() {
			th.TextColor(c, label, m3.BodyLarge, th.Scheme.OnSurface).SingleLine()
			ui.Spacer(c).Grow(1)
			text := fmt.Sprintf("%.0f", *ptr)
			if format != nil {
				text = format(*ptr)
			}
			th.TextColor(c, text, m3.LabelLarge, th.Scheme.OnSurface).FontFeatures("tnum")
		})
		m3.Slider(c, th, ptr, lo, hi, step, label)
		if changed {
			a.barSliderSavedValue(key, *ptr)
			apply(*ptr)
		}
	})
}
