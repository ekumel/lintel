package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/m3"
)

// settingSelect is one line with a drop-down on the right. The value of the
// drop-down lives in a stable pointer, so the caller passes the current
// value and gets the chosen one back through apply.
func (a *App) settingSelect(c *ui.Context, th *m3.Theme, key, label string, options []string, current string, apply func(string)) {
	ptr, _ := a.barSelectValue(key, current)
	components.SettingSelect(c, th, label, options, ptr, a.barSelectFlag(key), components.RowControlWidth, func(value string) {
		a.barSelectSavedValue(key, value)
		apply(value)
	}, func() {
		a.invalidate(a.settingsWindow())
	})
}

// settingSlider is a slider setting: the label and the value share one
// line, the track sits below it.
//
// The slider works in the unit of the stored value, so the value that is
// written back never drifts.
func (a *App) settingSlider(c *ui.Context, th *m3.Theme, key, label string, value, lo, hi, step float64, apply func(float64), format func(float64) string) {
	ptr, changed := a.barSliderValue(key, value)
	components.SettingSlider(c, th, label, ptr, lo, hi, step, format)
	if changed {
		a.barSliderSavedValue(key, *ptr)
		apply(*ptr)
	}
}
