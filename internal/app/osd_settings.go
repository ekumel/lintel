package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
)

var osdPositionLabels = []string{"右上", "右中", "右下", "左上", "左中", "左下", "顶部居中"}

var osdPositionValues = []string{
	settings.OSDPosRightTop,
	settings.OSDPosRightMiddle,
	settings.OSDPosRightBottom,
	settings.OSDPosLeftTop,
	settings.OSDPosLeftMiddle,
	settings.OSDPosLeftBottom,
	settings.OSDPosTopCenter,
}

// osdPositionLabel is the Chinese label of a stored position.
func osdPositionLabel(value string) string {
	for i, v := range osdPositionValues {
		if v == value {
			return osdPositionLabels[i]
		}
	}
	return osdPositionLabels[1]
}

// osdPositionValue maps a label back to the stored position.
func osdPositionValue(label string) string {
	for i, l := range osdPositionLabels {
		if l == label {
			return osdPositionValues[i]
		}
	}
	return settings.OSDPosRightMiddle
}

// osdSettingsPage configures the on-screen display.
func (a *App) osdSettingsPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "display", "屏上显示")
		ui.Box(c).Height(12)
		components.SettingSwitch(c, th, "启用屏上显示", cfg.OSD.IsEnabled(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.OSD.SetEnabled(on) })
			a.invalidate(a.settingsWindow())
		})
		a.settingSelect(c, th, "osd/position", "位置", osdPositionLabels,
			osdPositionLabel(cfg.OSD.Position), func(label string) {
				a.updateSettings(func(s *settings.Settings) {
					s.OSD.Position = osdPositionValue(label)
				})
				a.placeOSD()
				a.invalidate(a.settingsWindow())
			})
		a.settingSlider(c, th, "osd/duration", "显示时长",
			float64(cfg.OSD.Duration), 1, 5, 1,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.OSD.Duration = int(value) })
				a.invalidate(a.settingsWindow())
			},
			func(value float64) string { return fmt.Sprintf("%.0f 秒", value) })
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "widgets", "显示内容")
		ui.Box(c).Height(12)
		components.SettingSwitch(c, th, "音量", cfg.OSD.IsVolume(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.OSD.SetVolume(on) })
			a.invalidate(a.settingsWindow())
		})
		components.SettingSwitch(c, th, "屏幕亮度", cfg.OSD.IsBrightness(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.OSD.SetBrightness(on) })
			a.invalidate(a.settingsWindow())
		})
		components.SettingSwitch(c, th, "输入法", cfg.OSD.IsInputMethod(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.OSD.SetInputMethod(on) })
			a.invalidate(a.settingsWindow())
		})
		components.SettingSwitch(c, th, "工作区序号", cfg.OSD.IsWorkspace(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.OSD.SetWorkspace(on) })
			a.invalidate(a.settingsWindow())
		})
	})
}
