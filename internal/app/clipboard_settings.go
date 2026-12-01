package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/clipboard"
	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
)

// clipboardSettingsPage configures the in-memory clipboard history.
func (a *App) clipboardSettingsPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	count, bytes, available, errText := a.clipboardStats()

	m3.Card(c, th, func() {
		components.SettingSection(c, th, "files", "剪贴板")
		ui.Box(c).Height(12)
		components.SettingSwitch(c, th, "记录剪贴板历史", cfg.Clipboard.Enabled, func(on bool) {
			a.updateSettings(func(s *settings.Settings) { s.Clipboard.Enabled = on })
			a.invalidate(a.settingsWindow())
		})
		ui.Box(c).Height(8)
		status := "历史只在内存，退出 lintel 后清空；带敏感提示的内容不记录。"
		if !cfg.Clipboard.Enabled {
			status = "剪贴板历史已关闭。"
		} else if !available {
			if errText == "" {
				errText = "剪贴板不可用"
			}
			status = errText
		}
		th.Muted(c, status, m3.BodySmall)
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "delete", "历史记录")
		ui.Box(c).Height(12)
		row := ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center)
		row.Children(func() {
			text := fmt.Sprintf("已记录 %d 条 · 占用 %s", count, clipboard.FormatSize(bytes))
			th.TextColor(c, text, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
			ui.Box(c).Grow(1)
			btn := ui.ButtonBase(c).Height(32).Padding(12, 0).Radius(m3.ShapeFull).
				Background(th.Scheme.SecondaryContainer).
				AlignItems(ui.Center).Justify(ui.Center).
				OnClick(func() {
					if !cfg.Clipboard.Enabled || !available {
						return
					}
					a.mu.RLock()
					m := a.clipboardMgr
					a.mu.RUnlock()
					if m != nil {
						m.Clear()
					}
					a.refreshClipboard()
					a.invalidateClipboard()
					a.invalidate(a.settingsWindow())
				})
			btn.Children(func() {
				th.TextColor(c, "清空", m3.LabelMedium, th.Scheme.OnSecondaryContainer)
			})
		})
	})
}
