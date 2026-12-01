package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/notify"
	"github.com/ekumel/lintel/internal/settings"
)

// notificationSettingsPage configures the notification daemon.
func (a *App) notificationSettingsPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	a.mu.RLock()
	status := a.notifications.status
	count := len(a.notifications.history)
	a.mu.RUnlock()

	m3.Card(c, th, func() {
		components.SettingSection(c, th, "bell", "通知")
		ui.Box(c).Height(12)
		components.SettingSwitch(c, th, "启用通知服务", cfg.Notifications.IsEnabled(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.Notifications.SetEnabled(on) })
			a.reconfigureNotifications()
			a.invalidate(a.settingsWindow())
		})
		ui.Box(c).Height(8)
		th.Muted(c, notificationStatusText(status, cfg.Notifications.IsEnabled()), m3.BodySmall)
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "overview", "弹窗")
		ui.Box(c).Height(12)
		components.SettingSwitch(c, th, "显示通知卡片", cfg.Notifications.IsShowToasts(), func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.Notifications.SetShowToasts(on) })
			a.syncToasts()
			a.invalidate(a.settingsWindow())
		})
		components.SettingSwitch(c, th, "勿扰模式", cfg.Notifications.DoNotDisturb, func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.Notifications.DoNotDisturb = on })
			a.syncToasts()
			a.invalidate(a.settingsWindow())
		})
		a.settingSlider(c, th, "notifications-timeout", "显示时长",
			float64(cfg.Notifications.Timeout), 3, 15, 1,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Notifications.Timeout = int(value) })
			},
			func(value float64) string { return fmt.Sprintf("%.0f 秒", value) })
		a.settingSlider(c, th, "notifications-visible", "同时显示",
			float64(cfg.Notifications.MaxVisible), 1, settings.MaxNotificationsVisible, 1,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Notifications.MaxVisible = int(value) })
				a.syncToasts()
			},
			func(value float64) string { return fmt.Sprintf("%.0f 条", value) })
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "delete", "历史记录")
		ui.Box(c).Height(12)
		row := ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center)
		row.Children(func() {
			th.TextColor(c, fmt.Sprintf("已保存 %d 条（上限 %d 条）", count, notifyHistoryMax),
				m3.BodyMedium, th.Scheme.OnSurfaceVariant)
			ui.Box(c).Grow(1)
			btn := ui.ButtonBase(c).Height(32).Padding(12, 0).Radius(m3.ShapeFull).
				Background(th.Scheme.SecondaryContainer).
				AlignItems(ui.Center).Justify(ui.Center).
				OnClick(func() {
					a.clearNotifications()
					a.invalidate(a.settingsWindow())
				})
			btn.Children(func() {
				th.TextColor(c, "清空", m3.LabelMedium, th.Scheme.OnSecondaryContainer)
			})
		})
	})
}

// notificationStatusText describes the daemon state in one line.
func notificationStatusText(status notify.Status, enabled bool) string {
	if !enabled {
		return "通知服务已关闭；其他程序的通知不会显示。"
	}
	switch {
	case status.Owned:
		return "通知服务正在运行。"
	case status.Owner != "":
		return "通知总线名被 " + status.Owner + " 占用，每 15 秒重试。"
	case status.Err != "":
		return "通知服务不可用：" + status.Err
	default:
		return "正在连接会话总线…"
	}
}
