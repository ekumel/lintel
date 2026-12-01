package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
)

// widgetDetailPage shows the settings of one widget instance. It is reached
// from the gear on the widget's row and is not part of the settings rail, so
// the page opens with a back button and the name of the instance.
func (a *App) widgetDetailPage(c *ui.Context, th *m3.Theme) {
	bar, w, ok := a.selectedWidget()
	def, found := widgetDefFor(w.Kind)
	if !ok || !found {
		head := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center)
		head.Children(func() {
			a.widgetBackButton(c, th)
			th.TextColor(c, "挂件设置", m3.TitleLarge, th.Scheme.OnSurface)
		})
		m3.Card(c, th, func() {
			th.TextColor(c, "这个挂件已不存在，返回条栏页重新选择。", m3.BodyMedium, th.Scheme.OnSurfaceVariant)
		})
		return
	}

	head := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center)
	head.Children(func() {
		a.widgetBackButton(c, th)
		col := ui.Column(c).Gap(1)
		col.Children(func() {
			th.TextColor(c, def.Label+"挂件", m3.TitleLarge, th.Scheme.OnSurface)
			th.TextColor(c, bar.Name, m3.BodySmall, th.Scheme.OnSurfaceVariant)
		})
	})

	if w.Kind == settings.WidgetClock {
		a.clockWidgetSettings(c, th, bar, w)
		return
	}
	if w.Kind == settings.WidgetControl {
		a.controlWidgetSettings(c, th, bar, w)
	}
}

// widgetBackButton returns from a widget detail page to the bar page.
func (a *App) widgetBackButton(c *ui.Context, th *m3.Theme) {
	m3.IconButtonSized(c, th, "arrow-left", "返回条栏", 40, 20, false, func() {
		a.closeWidgetDetail()
	})
}

// clockWidgetSettings holds the per-instance clock preferences and its
// popout switch.
func (a *App) clockWidgetSettings(c *ui.Context, th *m3.Theme, bar settings.Bar, w settings.Widget) {
	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "clock", "显示")
			components.SettingSwitch(c, th, "24 小时制", w.Config.Clock.Use24h, func(on bool) {
				a.setWidgetClockUse24h(bar.ID, w.ID, on)
			})
			components.SettingSwitch(c, th, "显示秒", w.Config.Clock.Seconds, func(on bool) {
				a.setWidgetClockSeconds(bar.ID, w.ID, on)
			})
			components.SettingSwitch(c, th, "显示日期", w.Config.Clock.Date, func(on bool) {
				a.setWidgetClockDate(bar.ID, w.ID, on)
			})
		})
	})

	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "widgets", "浮窗")
			components.SettingSwitch(c, th, "点击弹出浮窗", w.Popout, func(on bool) {
				a.setWidgetPopout(bar.ID, w.ID, on)
			})
		})
	})
}

// controlWidgetSettings chooses which sections the control-centre popout
// shows.
func (a *App) controlWidgetSettings(c *ui.Context, th *m3.Theme, bar settings.Bar, w settings.Widget) {
	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "settings", "浮窗")
			components.SettingSwitch(c, th, "显示亮度", !w.Config.Control.HideBrightness, func(on bool) {
				a.updateWidget(bar.ID, w.ID, func(w *settings.Widget) {
					w.Config.Control.HideBrightness = !on
				})
			})
			components.SettingSwitch(c, th, "显示音频输入", !w.Config.Control.HideInput, func(on bool) {
				a.updateWidget(bar.ID, w.ID, func(w *settings.Widget) {
					w.Config.Control.HideInput = !on
				})
			})
			components.SettingSwitch(c, th, "显示快捷按钮", !w.Config.Control.HideQuick, func(on bool) {
				a.updateWidget(bar.ID, w.ID, func(w *settings.Widget) {
					w.Config.Control.HideQuick = !on
				})
			})
		})
	})
}
