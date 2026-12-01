package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/niri"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
	"github.com/ekumel/lintel/internal/system"
)

// widgetEnv is the per-instance context a widget receives. It replaces the
// axis/section/surface fields a QML plugin host would inject.
type widgetEnv struct {
	BarID      string
	InstanceID string
	Vertical   bool
	Section    settings.BarSection
	// Thickness is the bar's DIP size across its edge.
	Thickness int
	// Size is the square the widget is laid out in, never larger than the
	// bar thickness.
	Size int
	// Popout moves the content of the widget out of the bar.
	Popout bool
	// Config holds the settings of this instance.
	Config settings.WidgetConfig
}

type widgetBuild func(a *App, c *ui.Context, env widgetEnv, th *m3.Theme, snap niri.Snapshot, sys system.Snapshot, armed bool)

// widgetDef is one entry in lintel's built-in widget registry.
type widgetDef struct {
	Kind  settings.WidgetKind
	Label string
	Icon  string
	Build widgetBuild
}

// allWidgetDefs returns the registry. A function instead of a package
// variable avoids an initialization cycle between the widget views and the
// settings window that edits them.
func allWidgetDefs() []widgetDef {
	return []widgetDef{
		{Kind: settings.WidgetWorkspaces, Label: "工作区", Icon: "desktop", Build: (*App).workspacesWidget},
		{Kind: settings.WidgetClock, Label: "时钟", Icon: "clock", Build: (*App).clockWidget},
		{Kind: settings.WidgetControl, Label: "控制中心", Icon: "settings", Build: (*App).controlWidget},
		{Kind: settings.WidgetLauncher, Label: "启动器", Icon: "search", Build: (*App).launcherWidget},
		{Kind: settings.WidgetDashboard, Label: "仪表盘", Icon: "overview", Build: (*App).dashboardWidget},
		{Kind: settings.WidgetNotifications, Label: "通知", Icon: "bell", Build: (*App).notificationsWidget},
	}
}

func widgetDefFor(kind settings.WidgetKind) (widgetDef, bool) {
	for _, def := range allWidgetDefs() {
		if def.Kind == kind {
			return def, true
		}
	}
	return widgetDef{}, false
}

// barView builds one bar from its ID alone. The widget registry and the
// section layout decide the orientation; the window still owns the surface.
func (a *App) barView(c *ui.Context, bw *barWindow) ui.Element {
	id := bw.id
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	sys := a.systemSnapshot()
	snap := a.niriSnapshot()
	armed := a.armed()
	cfg := a.config()

	var bar settings.Bar
	found := false
	for _, b := range cfg.Bars {
		if b.ID == id {
			bar, found = b, true
			break
		}
	}
	vertical := bar.Position == settings.BarLeft || bar.Position == settings.BarRight
	side := barSide(bar.Position)

	root := ui.Box(c).Fill().Background(ui.Transparent)
	if bar.LayoutMode() != settings.LayoutStretch {
		// The packed layouts draw a surface that wraps the widgets, so it
		// sits in the middle of the bar's length instead of filling it.
		root = root.AlignItems(ui.Center).Justify(ui.Center)
	}
	if bar.ShadowSize > 0 {
		// The room for the shadow sits on the side that faces the desktop.
		// The padding is physical: the bar is a column, so the inline
		// padding would not be the side the shadow falls on.
		room := float32(shadowRoom(bar.ShadowSize))
		switch side {
		case shell.SideTop:
			root = root.Padding(0, 0, room, 0)
		case shell.SideBottom:
			root = root.Padding(room, 0, 0, 0)
		case shell.SideLeft:
			root = root.Padding(0, room, 0, 0)
		default:
			root = root.Padding(0, 0, 0, room)
		}
	}
	// A bar that hides itself waits at the screen edge as a thin handle
	// until the pointer comes near it.
	collapsed := bar.AutoHideMode() == settings.AutoHideOn && !root.Hovered()

	root.Children(func() {
		if !found {
			return
		}
		if collapsed {
			a.barHandle(c, th, bar, vertical)
			return
		}
		surface := a.barSurface(c, th, bw, bar, vertical, snap, sys, armed)
		surface = surface.Bind(&bw.surface)
		a.measureBarBlur(bw, c)
	})
	return root
}

// barSurface draws the bar itself: its background, its shape and the
// widgets it holds.
func (a *App) barSurface(c *ui.Context, th *m3.Theme, bw *barWindow, bar settings.Bar, vertical bool, snap niri.Snapshot, sys system.Snapshot, armed bool) ui.Element {
	side := barSide(bar.Position)
	// Center the widget across the bar: a 64 DIP bar with a 48 DIP widget
	// keeps 8 DIP on each side, and a widget as wide as the bar touches the
	// edges without clipping.
	inset := (bar.BarWidth() - bar.WidgetPixels()) / 2
	if inset < 0 {
		inset = 0
	}
	// The stretch layout spreads the sections over the whole bar, so the
	// surface fills it. The adjust and compact layouts pack the sections
	// together, so the surface only wraps them: its edges follow the first
	// and the last widget.
	hugging := bar.LayoutMode() != settings.LayoutStretch

	surface := ui.Box(c).
		Background(m3.WithAlpha(th.Scheme.SurfaceContainerLow, a.blurAlpha(barAlpha(bar.Opacity)))).
		Radius(barCornerRadii(bar)...)
	if hugging {
		if vertical {
			surface = surface.FillWidth()
		} else {
			surface = surface.FillHeight()
		}
		surface = surface.AlignItems(ui.Center).Justify(ui.Center)
	} else {
		surface = surface.Fill()
	}
	if vertical {
		if hugging {
			surface = surface.Padding(0, float32(inset), 0, float32(inset))
		} else {
			surface = surface.Padding(8, float32(inset), 8, float32(inset))
		}
	} else {
		if hugging {
			surface = surface.Padding(float32(inset), 0, float32(inset), 0)
		} else {
			// The padding is CSS style: top, right, bottom, left. The cross
			// axis of the bar gets the inset, so a widget of the widget size
			// fits exactly between the bar's edges.
			surface = surface.Padding(float32(inset), 8, float32(inset), 8)
		}
	}
	if bar.BorderWidth > 0 {
		surface = surface.Border(bar.BorderWidth, barBorderColor(th, bar.BorderColor))
	}
	if bar.ShadowSize > 0 {
		surface = surface.Shadow(shadowOffset(side, 2), shadowOffset(side, 0), float32(bar.ShadowSize), 0,
			barShadowColor(th, bar.ShadowColor))
	}
	surface.Children(func() {
		// The content is clipped, the surface is not: a clipped element
		// cannot show the shadow that falls outside it.
		content := ui.Box(c).Clip()
		if hugging {
			if vertical {
				content = content.FillWidth()
			} else {
				content = content.FillHeight()
			}
			content = content.AlignItems(ui.Center).Justify(ui.Center)
		} else {
			content = content.Fill()
		}
		content.Children(func() {
			if vertical {
				col := ui.Column(c).AlignItems(ui.Center).Justify(ui.Start)
				if !hugging {
					col = col.Fill()
				}
				col.Children(func() {
					a.barSections(c, th, bw, bar, vertical, snap, sys, armed)
				})
				return
			}
			row := ui.Row(c).AlignItems(ui.Center).Justify(ui.Start)
			if !hugging {
				row = row.Fill()
			}
			row.Children(func() {
				a.barSections(c, th, bw, bar, vertical, snap, sys, armed)
			})
		})
	})
	// A layout change swaps the whole surface; the fade keeps the switch
	// from popping while the widgets move.
	return surface.
		Key("bar-content/" + bar.ID + "/" + bar.LayoutMode()).
		Transition(th.FadeTransition())
}

// barSectionGap is the space between two widget sections in the compact
// layout, where the user does not tune the gaps.
const barSectionGap = 8

// barSections lays the three widget sections out along the bar, in the mode
// the bar asks for: stretch spreads them over the whole length, compact packs
// them together in the middle, and adjust packs them together and leaves the
// distance between them to the user. The packed layouts leave no room at the
// ends, so the surface's edges follow the first and the last widget.
func (a *App) barSections(c *ui.Context, th *m3.Theme, bw *barWindow, bar settings.Bar, vertical bool, snap niri.Snapshot, sys system.Snapshot, armed bool) {
	section := func(s settings.BarSection) {
		a.barSection(c, th, bw, bar, s, vertical, snap, sys, armed)
	}
	switch bar.LayoutMode() {
	case settings.LayoutCompact:
		section(settings.SectionStart)
		barGap(c, vertical, barSectionGap)
		section(settings.SectionCenter)
		barGap(c, vertical, barSectionGap)
		section(settings.SectionEnd)
	case settings.LayoutAdjust:
		start, end := bar.Gaps()
		section(settings.SectionStart)
		barGap(c, vertical, float32(start))
		section(settings.SectionCenter)
		barGap(c, vertical, float32(end))
		section(settings.SectionEnd)
	default:
		section(settings.SectionStart)
		ui.Spacer(c).Grow(1)
		section(settings.SectionCenter)
		ui.Spacer(c).Grow(1)
		section(settings.SectionEnd)
	}
}

// barGap is the empty space between two widget sections.
func barGap(c *ui.Context, vertical bool, size float32) {
	if size < 1 {
		size = 1
	}
	if vertical {
		ui.Box(c).Height(size)
		return
	}
	ui.Box(c).Width(size)
}

// barHandle draws the thin strip a hidden bar leaves at the screen edge.
func (a *App) barHandle(c *ui.Context, th *m3.Theme, bar settings.Bar, vertical bool) {
	handle := ui.Box(c).
		Key("bar-content/" + bar.ID + "/handle").
		Transition(th.FadeTransition()).
		Background(m3.WithAlpha(th.Scheme.SurfaceContainerHighest, 200))
	if vertical {
		handle = handle.Width(4).FillHeight().Radius(2)
	} else {
		handle = handle.Height(4).FillWidth().Radius(2)
	}
	handle.Children(func() {})
}

// barAlpha turns the background opacity of a bar into a colour alpha. Only
// the background is translucent: the widgets, the border and the shadow keep
// their own opacity.
func barAlpha(value float64) uint8 {
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return uint8(value*255 + 0.5)
}

// barBorderColor resolves the colour role of the bar's outline.
func barBorderColor(th *m3.Theme, role string) ui.Color {
	return colorRoleColor(th, role)
}

// barShadowColor resolves the colour role of the bar's shadow. The shadow
// role of the theme is a plain black; the other roles tint the shadow with
// the colour of the palette.
func barShadowColor(th *m3.Theme, role string) ui.Color {
	switch role {
	case settings.ColorNone:
		return ui.Transparent
	case settings.ColorAuto:
		return m3.WithAlpha(th.Scheme.Shadow, 96)
	}
	return m3.WithAlpha(colorRoleColor(th, role), 96)
}

// shadowOffset gives the shadow its direction: it falls to the side that
// faces the desktop.
func shadowOffset(side shell.BarSide, along float32) float32 {
	switch side {
	case shell.SideTop:
		return along
	case shell.SideBottom:
		return -along
	case shell.SideLeft:
		return along
	default:
		return -along
	}
}

func (a *App) barSection(c *ui.Context, th *m3.Theme, bw *barWindow, bar settings.Bar, section settings.BarSection, vertical bool, snap niri.Snapshot, sys system.Snapshot, armed bool) {
	var box ui.Element
	if vertical {
		box = ui.Column(c).Gap(6).AlignItems(ui.Center).Shrink(0)
	} else {
		box = ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0)
	}
	box.Children(func() {
		for _, w := range bar.Widgets {
			if w.Section != section {
				continue
			}
			def, ok := widgetDefFor(w.Kind)
			if !ok {
				continue
			}
			env := widgetEnv{
				BarID:      bar.ID,
				InstanceID: w.ID,
				Vertical:   vertical,
				Section:    section,
				Thickness:  bar.BarWidth(),
				Size:       bar.WidgetPixels(),
				Popout:     w.Popout,
				Config:     w.Config,
			}
			a.widgetShell(c, th, bw, bar, env, def, snap, sys, armed)
		}
	})
}

// widgetShell optionally wraps a widget in the configured capsule and
// hairline border. Padding stays at zero so a 48 DIP widget still fits the
// 48 DIP content height of a 64 DIP bar.
func (a *App) widgetShell(c *ui.Context, th *m3.Theme, bw *barWindow, bar settings.Bar, env widgetEnv, def widgetDef, snap niri.Snapshot, sys system.Snapshot, armed bool) {
	build := func() {
		if !bar.WidgetCapsule && bar.WidgetBorderWidth <= 0 {
			def.Build(a, c, env, th, snap, sys, armed)
			return
		}
		shell := ui.Box(c).Radius(m3.ShapeXL).AlignItems(ui.Center).Justify(ui.Center)
		if bar.WidgetCapsule {
			opacity := bar.WidgetCapsuleOpacity
			if opacity < settings.MinWidgetCapsuleOpacity {
				opacity = settings.MinWidgetCapsuleOpacity
			}
			if opacity > 1 {
				opacity = 1
			}
			alpha := uint8(math.Round(opacity * 255))
			shell = shell.Background(m3.WithAlpha(th.Scheme.SurfaceContainerHigh, alpha))
		}
		if bar.WidgetBorderWidth > 0 {
			shell = shell.Border(bar.WidgetBorderWidth, colorRoleColor(th, bar.WidgetBorderColor))
		}
		shell.Children(func() {
			def.Build(a, c, env, th, snap, sys, armed)
		})
	}

	// Widgets that own a popup carry a handle on a hugging wrapper. The
	// wrapper sits outside the capsule so the anchor covers the whole
	// widget, border included.
	if def.Kind == settings.WidgetControl || def.Kind == settings.WidgetClock {
		var wrap ui.Element
		if env.Vertical {
			wrap = ui.Column(c)
		} else {
			wrap = ui.Row(c)
		}
		wrap = wrap.AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
			Bind(a.widgetHandle(bw, env.InstanceID))
		wrap.Children(build)
		return
	}
	build()
}

// barCornerRadii turns the saved corners into MyGo's clockwise order. A
// corner that does not override the global radius follows it.
func barCornerRadii(b settings.Bar) []float32 {
	tl := float32(b.CornerRadius(0))
	tr := float32(b.CornerRadius(1))
	br := float32(b.CornerRadius(2))
	bl := float32(b.CornerRadius(3))
	return []float32{tl, tr, br, bl}
}

// workspacesWidget is a column in a vertical bar and a row in a horizontal
// one. Scrolling on it moves to the workspace above or below; a right click
// opens niri's overview.
func (a *App) workspacesWidget(c *ui.Context, env widgetEnv, th *m3.Theme, snap niri.Snapshot, _ system.Snapshot, _ bool) {
	visible := snap.VisibleWorkspaces(5)
	if len(visible) == 0 {
		th.TextColor(c, "…", m3.TitleSmall, th.Scheme.OnSurfaceVariant)
		return
	}
	size := float32(env.Size)
	if size <= 0 {
		size = m3.MinTarget
	}
	scale := size / m3.MinTarget
	// The gap between neighbouring targets is small; the padding at the two
	// ends of the column (or row) is what keeps the first and last indicator
	// off the capsule's edge.
	gap := 1 * scale
	end := 14 * scale
	var box ui.Element
	if env.Vertical {
		box = ui.Column(c).Gap(gap).PaddingY(end).AlignItems(ui.Center)
	} else {
		box = ui.Row(c).Gap(gap).PaddingX(end).AlignItems(ui.Center)
	}
	box = box.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputScroll:
			if ev.DY == 0 || ev.Momentum {
				return false
			}
			if ev.DY < 0 {
				a.stepWorkspace(-1)
			} else {
				a.stepWorkspace(1)
			}
			return true
		case ui.InputPointerDown:
			if ev.Button == 1 {
				a.overview()
				return true
			}
		}
		return false
	})
	box.Children(func() {
		for _, ws := range visible {
			w := ws
			components.WorkspaceItem(
				c, th, size, w.Idx, snap.WindowCount(w.ID), w.IsFocused, w.IsUrgent, env.Vertical,
				func() { a.focusWorkspace(w.Idx) },
			)
		}
	})
}

// clockWidget keeps its capsule card. The vertical form puts the date over a
// hairline and the time below it; the horizontal form spreads the same fields
// in one row. Every clock widget keeps its own preferences, so two clocks on
// the same bar can show different formats.
func (a *App) clockWidget(c *ui.Context, env widgetEnv, th *m3.Theme, _ niri.Snapshot, _ system.Snapshot, _ bool) {
	size := float32(env.Size)
	if size <= 0 {
		size = 32
	}
	scale := size / 40
	if scale < 0.5 {
		scale = 0.5
	}
	titleSize := m3.TitleSmall
	labelSize := m3.LabelSmall
	titlePx := th.Type(titleSize).Size * scale
	labelPx := th.Type(labelSize).Size * scale
	clock := shell.FormatClockWith(a.clockNow(), clockOptionsFor(env.Config.Clock))
	text := func(value string, color ui.Color, font float32, weight int) {
		th.TextColor(c, value, titleSize, color).
			FontSize(font).
			FontWeight(weight).
			FontFeatures("tnum").
			SingleLine()
	}
	// A clock that pops out opens its own window when it is clicked.
	popout := func(box ui.Element) ui.Element {
		if !env.Popout {
			return box
		}
		return box.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
				a.showClockPop(c, env.BarID, env.InstanceID)
				return true
			}
			return false
		})
	}

	if !env.Vertical {
		row := popout(ui.Box(c).
			Height(size).
			PaddingX(8 * scale))
		row.Children(func() {
			inner := ui.Row(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(4 * scale)
			inner.Children(func() {
				if clock.MonthDay != "" {
					text(clock.MonthDay, th.Scheme.OnSurface, titlePx, 600)
				}
				if clock.Weekday != "" {
					th.TextColor(c, clock.Weekday, labelSize, th.Scheme.OnSurfaceVariant).
						FontSize(labelPx).
						SingleLine()
				}
				if clock.HourMinute != "" {
					ui.Box(c).Width(1).Height(size * 0.5).Background(th.Scheme.OutlineVariant)
					text(clock.HourMinute, th.Scheme.OnSurface, titlePx, 600)
				}
				if clock.Seconds != "" {
					th.TextColor(c, clock.Seconds, labelSize, th.Scheme.Primary).
						FontSize(labelPx).
						FontWeight(600).
						FontFeatures("tnum").
						SingleLine()
				}
				if clock.Period != "" {
					th.TextColor(c, clock.Period, labelSize, th.Scheme.OnSurfaceVariant).
						FontSize(labelPx).
						SingleLine()
				}
			})
		})
		return
	}

	card := popout(ui.Box(c).
		Width(size - 4*scale).
		PaddingX(2 * scale).
		PaddingY(8 * scale))
	card.Children(func() {
		col := ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Start).Gap(0)
		col.Children(func() {
			if clock.Month != "" {
				text(clock.Month, th.Scheme.OnSurface, titlePx, 600)
				text(clock.Day, th.Scheme.OnSurface, titlePx, 600)
			}
			ui.Box(c).Height(4 * scale)
			ui.Box(c).Width(size * 0.62).Height(1).Background(th.Scheme.OutlineVariant)
			ui.Box(c).Height(4 * scale)
			if clock.Hour != "" {
				text(clock.Hour, th.Scheme.OnSurface, titlePx, 600)
				text(clock.Minute, th.Scheme.OnSurface, titlePx, 600)
			}
			if clock.Seconds != "" {
				th.TextColor(c, clock.Seconds, labelSize, th.Scheme.Primary).
					FontSize(labelPx).
					FontWeight(600).
					FontFeatures("tnum").
					SingleLine()
			}
			if clock.Period != "" {
				th.TextColor(c, clock.Period, labelSize, th.Scheme.OnSurfaceVariant).
					FontSize(labelPx).
					SingleLine()
			}
		})
	})
}

// controlWidget is the compact status capsule in the bar: it only reports
// the network, Bluetooth and volume, and a click opens the control-centre
// popup. The switches themselves live in the popup, so a stray click on the
// bar no longer disconnects the network.
func (a *App) controlWidget(c *ui.Context, env widgetEnv, th *m3.Theme, _ niri.Snapshot, sys system.Snapshot, _ bool) {
	size := float32(env.Size)
	if size <= 0 {
		size = 32
	}
	scale := size / 32
	target := size - 6*scale
	icon := target * 0.55

	wifi := wifiIcon(sys)
	bt := btIcon(sys)
	volume := "volume"
	if sys.Audio.Muted {
		volume = "volume-mute"
	}

	paint := func(name string, color ui.Color) {
		box := ui.Box(c).
			Width(target).
			Height(target).
			AlignItems(ui.Center).
			Justify(ui.Center)
		box.Children(func() {
			icons.El(c, name, icon, color)
		})
	}

	var box ui.Element
	if env.Vertical {
		box = ui.Column(c).Gap(1 * scale).AlignItems(ui.Center)
	} else {
		box = ui.Row(c).Gap(1 * scale).AlignItems(ui.Center)
	}
	box = box.Padding(2 * scale)
	box.Children(func() {
		paint(wifi, th.Scheme.OnSurface)
		paint(bt, th.Scheme.OnSurface)
		if env.Vertical {
			col := ui.Column(c).AlignItems(ui.Center).Gap(0)
			col.Children(func() {
				paint(volume, th.Scheme.OnSurface)
				th.TextColor(c, fmt.Sprintf("%d%%", sys.Audio.Volume), m3.LabelSmall, th.Scheme.OnSurfaceVariant).
					FontSize(9 * scale).
					FontFeatures("tnum").
					SingleLine()
			})
		} else {
			row := ui.Row(c).AlignItems(ui.Center).Gap(2 * scale)
			row.Children(func() {
				paint(volume, th.Scheme.OnSurface)
				th.TextColor(c, fmt.Sprintf("%d%%", sys.Audio.Volume), m3.LabelSmall, th.Scheme.OnSurfaceVariant).
					FontSize(9 * scale).
					FontFeatures("tnum").
					SingleLine()
			})
		}
	})
	box = box.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				a.toggleControlPop(c, env.BarID, env.InstanceID)
				return true
			}
		case ui.InputScroll:
			if ev.DY != 0 && !ev.Momentum {
				if ev.DY < 0 {
					a.adjustVolume(5)
				} else {
					a.adjustVolume(-5)
				}
				return true
			}
		}
		return false
	})
	if box.Pressed() {
		box = box.Background(m3.StateLayer(th.Scheme.SurfaceContainerHigh, th.Scheme.OnSurface, m3.StatePress))
	}
}

// launcherWidget is the standalone launcher target that replaced the
// launcher and settings buttons of the control widget.
func (a *App) launcherWidget(c *ui.Context, env widgetEnv, th *m3.Theme, _ niri.Snapshot, _ system.Snapshot, _ bool) {
	size := float32(env.Size)
	if size <= 0 {
		size = 32
	}
	scale := size / 32
	target := size - 6*scale
	m3.IconButtonSized(c, th, "search", "启动器", target, target*0.55, false, a.showLauncher)
}

func wifiIcon(sys system.Snapshot) string {
	if sys.Wifi.Enabled {
		return "wifi"
	}
	return "wifi-off"
}

func btIcon(sys system.Snapshot) string {
	if sys.Bluetooth.Powered {
		return "bluetooth"
	}
	return "bluetooth-off"
}

func wifiState(sys system.Snapshot) string {
	if !sys.Wifi.Known {
		return "不可用"
	}
	if !sys.Wifi.Enabled {
		return "已关闭"
	}
	if sys.Wifi.Connected && sys.Wifi.SSID != "" {
		return sys.Wifi.SSID
	}
	return "未连接"
}

func btState(sys system.Snapshot) string {
	if !sys.Bluetooth.Known {
		return "不可用"
	}
	if sys.Bluetooth.Powered {
		return "已开启"
	}
	return "已关闭"
}
