package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
)

var edgeActionLabels = []string{"无", "启动器", "仪表盘", "工作区概览"}

var edgeActionValues = []settings.EdgeAction{
	settings.EdgeActionNone,
	settings.EdgeActionLauncher,
	settings.EdgeActionDashboard,
	settings.EdgeActionOverview,
}

// edgeActionLabel is the Chinese name of a stored action.
func edgeActionLabel(action settings.EdgeAction) string {
	for i, v := range edgeActionValues {
		if v == action {
			return edgeActionLabels[i]
		}
	}
	return edgeActionLabels[0]
}

// edgeActionValue maps a label back to a stored action.
func edgeActionValue(label string) settings.EdgeAction {
	for i, l := range edgeActionLabels {
		if l == label {
			return edgeActionValues[i]
		}
	}
	return settings.EdgeActionNone
}

// edgeSettingsPage configures the eight edge zones.
func (a *App) edgeSettingsPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "target", "边缘触发")
		ui.Box(c).Height(12)
		components.SettingSwitch(c, th, "启用边缘触发", cfg.Edge.IsEnabled(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.Edge.SetEnabled(on) })
			a.invalidate(a.settingsWindow())
		})
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "overview", "四角")
		ui.Box(c).Height(12)
		for _, zone := range []struct{ key, label string }{
			{"top-left", "左上角"},
			{"top-right", "右上角"},
			{"bottom-right", "右下角"},
			{"bottom-left", "左下角"},
		} {
			a.edgeZoneSelect(c, th, cfg, zone.key, zone.label)
		}
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "target", "四边")
		ui.Box(c).Height(12)
		for _, zone := range []struct{ key, label string }{
			{"top", "上边"},
			{"right", "右边"},
			{"bottom", "下边"},
			{"left", "左边"},
		} {
			a.edgeZoneSelect(c, th, cfg, zone.key, zone.label)
		}
	})
}

// edgeZoneSelect is one drop-down of the edge page.
func (a *App) edgeZoneSelect(c *ui.Context, th *m3.Theme, cfg settings.Settings, zone, label string) {
	current := edgeActionLabel(cfg.Edge.Action(zone))
	a.settingSelect(c, th, "edge/"+zone, label, edgeActionLabels, current, func(value string) {
		a.updateSettings(func(s *settings.Settings) {
			switch zone {
			case "top-left":
				s.Edge.TopLeft = edgeActionValue(value)
			case "top":
				s.Edge.Top = edgeActionValue(value)
			case "top-right":
				s.Edge.TopRight = edgeActionValue(value)
			case "right":
				s.Edge.Right = edgeActionValue(value)
			case "bottom-right":
				s.Edge.BottomRight = edgeActionValue(value)
			case "bottom":
				s.Edge.Bottom = edgeActionValue(value)
			case "bottom-left":
				s.Edge.BottomLeft = edgeActionValue(value)
			case "left":
				s.Edge.Left = edgeActionValue(value)
			}
		})
		a.invalidate(a.settingsWindow())
	})
}
