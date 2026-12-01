package components

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/m3"
)

// Widths of the controls that sit at the right end of a settings row.
const (
	RowControlWidth float32 = 168
	RowWideWidth    float32 = 240
	RowLabelWidth   float32 = 96
)

// rowSpace is the room above and below a setting row, which keeps the
// options of a group from crowding each other.
const rowSpace = 6

// SettingRow lays out one setting on a single line: the label on the left
// and the control on the right.
//
// The control is built by the callback, which runs inside the row, so the
// control becomes a child of the row.
func SettingRow(c *ui.Context, th *m3.Theme, label string, control func()) {
	row := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).PaddingY(rowSpace)
	row.Children(func() {
		th.TextColor(c, label, m3.BodyLarge, th.Scheme.OnSurface).SingleLine()
		ui.Spacer(c).Grow(1)
		control()
	})
}

// SettingRowBlock is one line whose control takes the width that is left,
// such as a group of chips that wraps. The label keeps its own width, so it
// never breaks into two lines.
func SettingRowBlock(c *ui.Context, th *m3.Theme, label string, control func()) {
	row := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Start).PaddingY(rowSpace)
	row.Children(func() {
		th.TextColor(c, label, m3.BodyLarge, th.Scheme.OnSurface).SingleLine().Width(RowLabelWidth)
		control()
	})
}

// SettingSection is the title of a group of settings: an icon in a badge
// and the name of the group. The row is returned, so a caller can add a
// value on the right end of it.
func SettingSection(c *ui.Context, th *m3.Theme, icon, title string) ui.Element {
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

// SettingSwitch is one line with a switch on the right.
func SettingSwitch(c *ui.Context, th *m3.Theme, label string, on bool, set func(bool)) {
	SettingRow(c, th, label, func() {
		if _, next := m3.Switch(c, th, on, label); next != on {
			set(next)
		}
	})
}

// SettingSelect is one line with a drop-down on the right. The value of the
// drop-down lives in a stable pointer, so the caller passes the current
// value and gets the chosen one back through onChange.
func SettingSelect(c *ui.Context, th *m3.Theme, label string, options []string, value *string, open *bool, width float32, onChange func(string), onToggle func()) {
	SettingRow(c, th, label, func() {
		m3.Select(c, th, open, value, options, label, width, onChange, onToggle)
	})
}

// SettingSegment is one line with a segmented control on the right. It
// returns the index the user chose, or the index it started with.
func SettingSegment(c *ui.Context, th *m3.Theme, label string, labels []string, selected int, width float32) int {
	next := selected
	SettingRow(c, th, label, func() {
		_, next = m3.Segmented(c, th, selected, labels, label, width)
	})
	return next
}

// SettingSlider is a slider setting: the label and the value share one
// line, the track sits below it.
//
// The slider works in the unit of the stored value, so the value that is
// written back never drifts. format may be nil, in which case the value is
// shown without decimals.
func SettingSlider(c *ui.Context, th *m3.Theme, label string, value *float64, lo, hi, step float64, format func(float64) string) {
	col := ui.Column(c).FillWidth().Gap(2)
	col.Children(func() {
		head := ui.Row(c).FillWidth().AlignItems(ui.Center)
		head.Children(func() {
			th.TextColor(c, label, m3.BodyLarge, th.Scheme.OnSurface).SingleLine()
			ui.Spacer(c).Grow(1)
			text := fmt.Sprintf("%.0f", *value)
			if format != nil {
				text = format(*value)
			}
			th.TextColor(c, text, m3.LabelLarge, th.Scheme.OnSurface).FontFeatures("tnum")
		})
		m3.Slider(c, th, value, lo, hi, step, label)
	})
}
