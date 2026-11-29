package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
	"github.com/ekumel/lintel/src/m3"
	"github.com/ekumel/lintel/src/settings"
)

var barPositionLabels = []string{"上", "下", "左", "右"}

var barAutoHideLabels = []string{"关闭", "始终", "智能"}
var barAutoHideModes = []string{settings.AutoHideOff, settings.AutoHideOn, settings.AutoHideSmart}

var barLayerLabels = []string{"顶层", "覆盖层", "自动"}
var barLayerModes = []string{settings.LayerTop, settings.LayerOverlay, settings.LayerAuto}

// The colour roles of the bar border, the bar shadow and the widget outline
// come from the shared list in colors.go, so all the dropdowns offer the same
// items.

var barLayoutLabels = []string{"拉伸", "调节", "紧凑"}
var barLayoutModes = []string{settings.LayoutStretch, settings.LayoutAdjust, settings.LayoutCompact}

// barGapStep is how much one step of a gap tile changes the space.
const barGapStep = 4

func barPositionIndex(p settings.BarPosition) int {
	for i, candidate := range settings.BarPositions() {
		if candidate == p {
			return i
		}
	}
	return 2
}

func barLayoutIndex(mode string) int {
	for i, candidate := range barLayoutModes {
		if candidate == mode {
			return i
		}
	}
	return 0
}

// barEdgeLabel names the screen edge the bar hangs on, so the offset setting
// says which distance it changes.
func barEdgeLabel(position settings.BarPosition) string {
	switch position {
	case settings.BarTop:
		return "距上边缘"
	case settings.BarBottom:
		return "距下边缘"
	case settings.BarRight:
		return "距右边缘"
	default:
		return "距左边缘"
	}
}

func sectionLabel(position settings.BarPosition, section settings.BarSection) string {
	vertical := position == settings.BarLeft || position == settings.BarRight
	switch section {
	case settings.SectionStart:
		if vertical {
			return "上部"
		}
		return "左侧"
	case settings.SectionEnd:
		if vertical {
			return "下部"
		}
		return "右侧"
	default:
		return "中间"
	}
}

func widgetsInSection(bar settings.Bar, section settings.BarSection) []settings.Widget {
	out := make([]settings.Widget, 0, len(bar.Widgets))
	for _, w := range bar.Widgets {
		if w.Section == section {
			out = append(out, w)
		}
	}
	return out
}

func widgetLabel(kind settings.WidgetKind) string {
	if def, ok := widgetDefFor(kind); ok {
		return def.Label
	}
	return string(kind)
}

// barsPage edits the bar set, the settings of the selected bar and the
// widgets it carries. The widget board lives on the same page as the bar
// settings, so a bar and its widgets are edited in one place.
func (a *App) barsPage(c *ui.Context, th *m3.Theme) {
	cfg := a.config()
	selected := a.selectedBarID(cfg)
	a.barListCard(c, th, cfg, selected)
	for i, bar := range cfg.Bars {
		if bar.ID == selected {
			a.barConfigCard(c, th, i, bar)
		}
	}
	a.barWidgetsCard(c, th, cfg, selected)
}

// barListCard lists the bars of the bar page. Each row carries its rename
// and delete buttons on the left, so the destructive actions sit next to the
// bar they touch; the add button is at the foot of the list.
func (a *App) barListCard(c *ui.Context, th *m3.Theme, cfg settings.Settings, selected string) {
	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(4)
		col.Children(func() {
			settingSection(c, th, "bars", "条栏列表")
			ui.Box(c).Height(4)
			if len(cfg.Bars) == 0 {
				th.TextColor(c, "还没有条栏", m3.BodySmall, th.Scheme.OnSurfaceVariant).PaddingY(6)
			}
			for i, bar := range cfg.Bars {
				a.barListRow(c, th, i, bar, len(cfg.Bars), bar.ID == selected)
			}
			ui.Box(c).Height(6)
			if len(cfg.Bars) < settings.MaxBars {
				a.addBarButton(c, th)
			} else {
				th.TextColor(c, "已达上限", m3.BodySmall, th.Scheme.OnSurfaceVariant).PaddingY(6)
			}
		})
	})
}

// barListRow is one selectable bar in the expressive list: a tonal pill with
// a leading icon and two lines of text, plus rename and delete icon buttons on
// the far right. The delete uses the same two-click confirmation as before,
// and the hint sits under the row while the confirmation is armed.
func (a *App) barListRow(c *ui.Context, th *m3.Theme, index int, bar settings.Bar, count int, selected bool) {
	armed := a.barDeleteArmed(bar.ID)
	col := ui.Column(c).FillWidth().Gap(2)
	col.Children(func() {
		pill := ui.Box(c).FillWidth().Radius(m3.ShapeFull).Padding(4)
		if selected {
			pill = pill.Background(th.Scheme.SecondaryContainer)
		}
		pill.Children(func() {
			row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4)
			row.Children(func() {
				fg := th.Scheme.OnSurface
				muted := th.Scheme.OnSurfaceVariant
				if selected {
					fg = th.Scheme.OnSecondaryContainer
					muted = th.Scheme.OnSecondaryContainer
				}
				sel := ui.ButtonBase(c).
					Grow(1).
					Height(56).
					Radius(m3.ShapeFull).
					PaddingX(10).
					AlignItems(ui.Center).
					Label(barRowLabel(index, bar)).
					OnClick(func() { a.selectBar(bar.ID) })
				if !selected && sel.Hovered() {
					sel = sel.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover))
				}
				sel.Children(func() {
					mark := ui.Box(c).Width(36).Height(36).Radius(m3.ShapeFull).AlignItems(ui.Center).Justify(ui.Center)
					markBg := th.Scheme.SurfaceContainerHighest
					markFg := th.Scheme.OnSurfaceVariant
					if selected {
						markBg = th.Scheme.Primary
						markFg = th.Scheme.OnPrimary
					}
					mark = mark.Background(markBg)
					mark.Children(func() {
						icons.El(c, "bars", 20, markFg)
					})
					ui.Box(c).Width(10)
					text := ui.Column(c).Grow(1).Gap(0)
					text.Children(func() {
						th.TextColor(c, barDisplayName(index, bar), m3.BodyLarge, fg).SingleLine()
						detail := fmt.Sprintf("%s · %d 个挂件", barPositionLabel(bar.Position), len(bar.Widgets))
						if !bar.IsEnabled() {
							detail += " · 已停用"
						}
						th.TextColor(c, detail, m3.BodySmall, muted).SingleLine()
					})
				})
				a.barRenameButton(c, th, bar)
				tooltip := "删除条栏"
				if armed {
					tooltip = "再次点击确认删除"
				}
				a.barIconButton(c, th, "delete", tooltip, armed, func() { a.removeBar(bar.ID) })
			})
		})

		if armed {
			hint := "再次点击「确认删除」移除这条栏。"
			if count == 1 {
				hint = "这是最后一条栏；删除后界面将没有条栏，可在终端运行 lintel --settings 重新打开设置。"
			}
			th.TextColor(c, hint, m3.BodySmall, th.Scheme.Error)
		}
	})
}

// barRowLabel is the name of a bar in the list, falling back to its place.
func barRowLabel(index int, bar settings.Bar) string {
	return fmt.Sprintf("%s · %s", barDisplayName(index, bar), barPositionLabel(bar.Position))
}

// barDisplayName is the label of a bar wherever the settings mention it.
func barDisplayName(index int, bar settings.Bar) string {
	if bar.Name != "" {
		return bar.Name
	}
	return fmt.Sprintf("第 %d 条", index+1)
}

// barRenameButton opens the rename popover of one bar. The draft lives on
// the app, so the input keeps the text the user typed across redraws.
func (a *App) barRenameButton(c *ui.Context, th *m3.Theme, bar settings.Bar) ui.Element {
	open, draft := a.barRenameState(bar.ID)
	btn := a.barIconButton(c, th, "edit", "重命名条栏", false, func() {
		a.beginBarRename(bar.ID, bar.Name)
	})
	ui.PopoverBase(c, btn, open, func(panel ui.Element) {
		panel = panel.
			Transition(m3.MenuTransition()).
			Radius(m3.ShapeXXL).
			Background(th.Scheme.SurfaceContainerHigh).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.24)).
			Padding(12).
			Gap(8)
		panel.Children(func() {
			col := ui.Column(c).FillWidth().MinWidth(240).Gap(8)
			col.Children(func() {
				th.TextColor(c, "重命名条栏", m3.LabelLarge, th.Scheme.OnSurface)
				ui.TextInput(c, draft).
					FillWidth().
					Radius(m3.ShapeM).
					Background(th.Scheme.SurfaceContainerHighest).
					Border(1, th.Scheme.OutlineVariant).
					Placeholder("条栏名称").
					Label("条栏名称").
					OnSubmit(func() { a.commitBarRename(bar.ID) })
				actions := ui.Row(c).FillWidth().Gap(8).Justify(ui.End)
				actions.Children(func() {
					a.barTextButton(c, th, "取消", false, func() { a.closeBarRename(bar.ID) })
					a.barTextButton(c, th, "确定", false, func() { a.commitBarRename(bar.ID) })
				})
			})
		})
	})
	return btn
}

// barIconButton is the round icon button used by the bar list. It stays
// transparent until hovered; an armed delete switches to the error container
// so the second click is obvious. The widget rows use the smaller variant.
func (a *App) barIconButton(c *ui.Context, th *m3.Theme, icon, tooltip string, danger bool, onClick func()) ui.Element {
	return a.barIconButtonSized(c, th, icon, tooltip, 48, 20, danger, onClick)
}

// barIconButtonSized is barIconButton at a custom target size.
func (a *App) barIconButtonSized(c *ui.Context, th *m3.Theme, icon, tooltip string, size, iconSize float32, danger bool, onClick func()) ui.Element {
	bg := ui.Transparent
	fg := th.Scheme.OnSurfaceVariant
	if danger {
		bg = th.Scheme.ErrorContainer
		fg = th.Scheme.OnErrorContainer
	}
	b := ui.ButtonBase(c).
		Width(size).
		Height(size).
		Radius(m3.ShapeFull).
		Background(bg).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(tooltip).
		Tooltip(tooltip).
		OnClick(onClick).
		Transition(m3.ColorTransition())
	if b.Hovered() && !danger {
		b = b.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover))
	}
	if b.Pressed() && !danger {
		b = b.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StatePress))
	}
	b.Children(func() {
		icons.El(c, icon, iconSize, fg)
	})
	return b
}

// barIconButtonQuiet is a bar icon button without the hover tooltip. The
// widget row uses it for its two small actions: the buttons are close
// together, and a tooltip would cover the row while the pointer moves from
// one to the other.
func (a *App) barIconButtonQuiet(c *ui.Context, th *m3.Theme, icon, label string, size, iconSize float32, onClick func()) ui.Element {
	b := ui.ButtonBase(c).
		Width(size).
		Height(size).
		Radius(m3.ShapeFull).
		Background(ui.Transparent).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(label).
		OnClick(onClick).
		Transition(m3.ColorTransition())
	if b.Hovered() {
		b = b.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover))
	}
	if b.Pressed() {
		b = b.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StatePress))
	}
	b.Children(func() {
		icons.El(c, icon, iconSize, th.Scheme.OnSurfaceVariant)
	})
	return b
}

// addBarButton is the full-width button at the foot of the bar list.
func (a *App) addBarButton(c *ui.Context, th *m3.Theme) {
	b := ui.ButtonBase(c).
		FillWidth().
		Height(40).
		Radius(m3.ShapeFull).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Background(th.Scheme.SurfaceContainerHighest).
		Label("添加条栏").
		Transition(m3.ColorTransition())
	if b.Hovered() {
		b = b.Background(m3.StateLayer(th.Scheme.SurfaceContainerHighest, th.Scheme.OnSurface, m3.StateHover))
	}
	b.OnClick(a.addBar)
	b.Children(func() {
		icons.El(c, "plus", 16, th.Scheme.OnSurfaceVariant)
		ui.Box(c).Width(6)
		th.TextColor(c, "添加条栏", m3.LabelMedium, th.Scheme.OnSurface)
	})
}

// barConfigCard holds the settings of one bar. Its row in the shared list
// owns the rename and delete actions, so the card only edits the bar.
func (a *App) barConfigCard(c *ui.Context, th *m3.Theme, _ int, bar settings.Bar) {
	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(16)
		col.Children(func() {
			a.barGeneralSection(c, th, bar)
			a.barShapeSection(c, th, bar)
			a.barAppearanceSection(c, th, bar)
		})
	})
}

// barGeneralSection holds the switches and buttons that decide where the bar
// sits and how it behaves.
func (a *App) barGeneralSection(c *ui.Context, th *m3.Theme, bar settings.Bar) {
	col := ui.Column(c).FillWidth().Gap(12)
	col.Children(func() {
		settingSection(c, th, "bars", "通用")

		settingSwitch(c, th, "启用", bar.IsEnabled(), func(on bool) {
			a.setBarEnabled(bar.ID, on)
		})

		selected := barPositionIndex(bar.Position)
		next := settingSegment(c, th, "位置", barPositionLabels, selected, rowWideWidth)
		if next != selected {
			a.setBarPosition(bar.ID, settings.BarPositions()[next])
		}

		a.settingSlider(c, th, bar.ID+"/width", "条栏宽度",
			float64(bar.BarWidth()), settings.MinBarWidth, settings.MaxBarWidth, 1, func(value float64) {
				a.setBarWidth(bar.ID, int(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		a.settingSlider(c, th, bar.ID+"/offset", barEdgeLabel(bar.Position),
			float64(bar.Offset), 0, settings.MaxBarOffset, 1, func(value float64) {
				a.setBarOffset(bar.ID, int(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		selected = barLayoutIndex(bar.LayoutMode())
		next = settingSegment(c, th, "条栏布局", barLayoutLabels, selected, rowWideWidth)
		if next != selected {
			a.setBarLayout(bar.ID, barLayoutModes[next])
		}
		if bar.LayoutMode() == settings.LayoutAdjust {
			// The key keeps the block the same element in both frames, so
			// the spacing settings can grow into and out of the section.
			ui.Box(c).
				Key("bar-layout-gap/" + bar.ID).
				Transition(m3.ExpandTransition()).
				Children(func() {
					a.barLayoutSection(c, th, bar)
				})
		}

		selected = barAutoHideIndex(bar.AutoHideMode())
		next = settingSegment(c, th, "自动隐藏", barAutoHideLabels, selected, rowWideWidth)
		if next != selected {
			a.setBarAutoHide(bar.ID, barAutoHideModes[next])
		}

		settingSwitch(c, th, "窗口边界", bar.ReservesSpace(), func(on bool) {
			a.setBarReserveSpace(bar.ID, on)
		})

		selected = barLayerIndex(bar.LayerMode())
		next = settingSegment(c, th, "Wayland 层级", barLayerLabels, selected, rowWideWidth)
		if next != selected {
			a.setBarLayer(bar.ID, barLayerModes[next])
		}
	})
}

// barLayoutSection holds the spacing of the adjust layout: the blank space
// the gaps follow and the two gaps themselves. Every gap follows the blank
// space on its own, so the two can differ.
func (a *App) barLayoutSection(c *ui.Context, th *m3.Theme, bar settings.Bar) {
	start, end := bar.Gaps()
	col := ui.Column(c).FillWidth().Gap(12)
	col.Children(func() {
		settingSection(c, th, "widgets", "布局间距")

		a.settingSlider(c, th, bar.ID+"/gap", "空白间距",
			float64(bar.Gap), 0, settings.MaxBarGap, 1, func(value float64) {
				a.setBarGap(bar.ID, int(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		grid := ui.Grid(c).FillWidth().Columns(2).Gap(12)
		grid.Children(func() {
			a.barGapTile(c, th, bar, sectionLabel(bar.Position, settings.SectionStart)+" ↔ 中间",
				bar.GapStart, start, bar.GapStartFollow,
				func(gap int) { a.setBarGapStart(bar.ID, gap) },
				func(on bool) { a.setBarGapStartFollow(bar.ID, on) })

			a.barGapTile(c, th, bar, "中间 ↔ "+sectionLabel(bar.Position, settings.SectionEnd),
				bar.GapEnd, end, bar.GapEndFollow,
				func(gap int) { a.setBarGapEnd(bar.ID, gap) },
				func(on bool) { a.setBarGapEndFollow(bar.ID, on) })
		})
	})
}

// barGapTile is one gap of the adjust layout: a tile with the gap's name, a
// follow switch and its own stepper. A gap that follows the blank space has
// nothing of its own to change, so its stepper is greyed out.
func (a *App) barGapTile(c *ui.Context, th *m3.Theme, bar settings.Bar, label string, own, effective int, follow bool, setGap func(int), setFollow func(bool)) {
	value := own
	if follow {
		value = effective
	}
	tile := ui.Box(c).
		FillWidth().
		Radius(m3.ShapeL).
		Background(th.Scheme.SurfaceContainerHigh).
		Padding(12).
		Transition(m3.ColorTransition())
	tile.Children(func() {
		head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
		head.Children(func() {
			th.TextColor(c, label, m3.LabelLarge, th.Scheme.OnSurface).Grow(1)
			th.TextColor(c, "跟随", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
			_, on := m3.Switch(c, th, follow, label+"跟随")
			if on != follow {
				setFollow(on)
			}
		})

		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(10, 0, 0, 0)
		row.Children(func() {
			th.TextColor(c, "间距", m3.BodySmall, th.Scheme.OnSurfaceVariant)
			ui.Spacer(c).Grow(1)
			minus := a.barStep(c, th, "−", "减小"+label+"间距", func() { setGap(own - barGapStep) })
			if follow {
				minus = minus.Disabled(true).Opacity(0.38)
			}
			th.TextColor(c, fmt.Sprintf("%d", value), m3.TitleMedium, th.Scheme.OnSurface).Width(34).Center()
			th.TextColor(c, "DIP", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
			plus := a.barStep(c, th, "+", "增大"+label+"间距", func() { setGap(own + barGapStep) })
			if follow {
				plus = plus.Disabled(true).Opacity(0.38)
			}
		})
	})
}

// barShapeSection holds the corner radius, the outline and the shadow.
func (a *App) barShapeSection(c *ui.Context, th *m3.Theme, bar settings.Bar) {
	col := ui.Column(c).FillWidth().Gap(12)
	col.Children(func() {
		settingSection(c, th, "overview", "形状")

		a.settingSlider(c, th, bar.ID+"/radius", "圆角",
			float64(bar.Radius), 0, settings.MaxBarCorner, 1, func(value float64) {
				a.setBarRadius(bar.ID, int(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		grid := ui.Grid(c).FillWidth().Columns(2).Gap(12)
		grid.Children(func() {
			a.barCornerTile(c, th, bar, "左上", 0)
			a.barCornerTile(c, th, bar, "右上", 1)
			a.barCornerTile(c, th, bar, "左下", 3)
			a.barCornerTile(c, th, bar, "右下", 2)
		})

		a.settingSlider(c, th, bar.ID+"/borderWidth", "边框粗细",
			float64(bar.BorderWidth), 0, settings.MaxBarBorderWidth, 1, func(value float64) {
				a.setBarBorderWidth(bar.ID, float32(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		a.settingSelect(c, th, bar.ID+"/borderColor", "边框颜色",
			colorRoleLabels, colorRoleLabel(bar.BorderColor), func(value string) {
				a.setBarBorderColor(bar.ID, colorRoleValue(value))
			})

		a.settingSlider(c, th, bar.ID+"/shadowSize", "阴影大小",
			float64(bar.ShadowSize), 0, settings.MaxBarShadowSize, 1, func(value float64) {
				a.setBarShadowSize(bar.ID, int(value))
			}, func(value float64) string {
				if value == 0 {
					return "无"
				}
				return fmt.Sprintf("%.0f DIP", value)
			})

		a.settingSelect(c, th, bar.ID+"/shadowColor", "阴影颜色",
			colorRoleLabels, colorRoleLabel(bar.ShadowColor), func(value string) {
				a.setBarShadowColor(bar.ID, colorRoleValue(value))
			})
	})
}

// barAppearanceSection holds the looks of the bar and of its widgets.
func (a *App) barAppearanceSection(c *ui.Context, th *m3.Theme, bar settings.Bar) {
	col := ui.Column(c).FillWidth().Gap(12)
	col.Children(func() {
		settingSection(c, th, "palette", "外观")

		widgetMax := settings.MaxWidgetSize
		if widgetMax > bar.BarWidth() {
			widgetMax = bar.BarWidth()
		}
		a.settingSlider(c, th, bar.ID+"/widgetSize", "挂件大小",
			float64(bar.WidgetPixels()), settings.MinWidgetSize, float64(widgetMax), 1, func(value float64) {
				a.setBarWidgetSize(bar.ID, int(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		a.settingSlider(c, th, bar.ID+"/opacity", "背景不透明度",
			bar.Opacity, 0.1, 1, 0.01, func(value float64) {
				a.setBarOpacity(bar.ID, value)
			}, func(value float64) string { return fmt.Sprintf("%.0f%%", value*100) })

		a.settingSlider(c, th, bar.ID+"/widgetBorderWidth", "挂件边框粗细",
			float64(bar.WidgetBorderWidth), settings.MinWidgetBorderWidth,
			settings.MaxWidgetBorderWidth, 1, func(value float64) {
				a.setBarWidgetBorderWidth(bar.ID, float32(value))
			}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

		a.settingSelect(c, th, bar.ID+"/widgetBorderColor", "挂件边框颜色",
			colorRoleLabels, colorRoleLabel(bar.WidgetBorderColor), func(value string) {
				a.setBarWidgetBorderColor(bar.ID, colorRoleValue(value))
			})

		settingSwitch(c, th, "挂件胶囊", bar.WidgetCapsule, func(on bool) {
			a.setBarWidgetCapsule(bar.ID, on)
		})
		if bar.WidgetCapsule {
			a.settingSlider(c, th, bar.ID+"/widgetCapsuleOpacity", "胶囊不透明度",
				bar.WidgetCapsuleOpacity, settings.MinWidgetCapsuleOpacity, 1, 0.01, func(value float64) {
					a.setBarWidgetCapsuleOpacity(bar.ID, value)
				}, func(value float64) string { return fmt.Sprintf("%.0f%%", value*100) })
		}
	})
}

// barCornerTile is one corner of the expressive corner board: a tile with a
// corner glyph, a follow switch and its own stepper. Following the global
// radius is the default and greys the stepper out, because the tile then has
// nothing of its own to change.
func (a *App) barCornerTile(c *ui.Context, th *m3.Theme, bar settings.Bar, label string, corner int) {
	follow := barCornerValue(bar, corner) == settings.BarCornerInherit
	glyph := th.Scheme.OutlineVariant
	if follow {
		glyph = th.Scheme.Primary
	}
	tile := ui.Box(c).
		FillWidth().
		Radius(m3.ShapeL).
		Background(th.Scheme.SurfaceContainerHigh).
		Padding(12).
		Transition(m3.ColorTransition())
	tile.Children(func() {
		head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
		head.Children(func() {
			radii := [4]float32{2, 2, 2, 2}
			radii[corner] = 9
			ui.Box(c).
				Width(22).Height(22).
				Border(1.5, glyph).
				Radius(radii[:]...).
				Transition(m3.ColorTransition())
			th.TextColor(c, label, m3.LabelLarge, th.Scheme.OnSurface).Grow(1)
			th.TextColor(c, "跟随", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
			_, on := m3.Switch(c, th, follow, label+"跟随")
			if on != follow {
				a.setBarCornerFollow(bar.ID, corner)
			}
		})

		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(10, 0, 0, 0)
		row.Children(func() {
			th.TextColor(c, "圆角", m3.BodySmall, th.Scheme.OnSurfaceVariant)
			ui.Spacer(c).Grow(1)
			minus := a.barStep(c, th, "−", "减小"+label+"圆角", func() { a.setBarCorner(bar.ID, corner, -1) })
			if follow {
				minus = minus.Disabled(true).Opacity(0.38)
			}
			th.TextColor(c, fmt.Sprintf("%d", bar.CornerRadius(corner)), m3.TitleMedium, th.Scheme.OnSurface).Width(34).Center()
			th.TextColor(c, "DIP", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
			plus := a.barStep(c, th, "+", "增大"+label+"圆角", func() { a.setBarCorner(bar.ID, corner, 1) })
			if follow {
				plus = plus.Disabled(true).Opacity(0.38)
			}
		})
	})
}

func barPositionLabel(pos settings.BarPosition) string {
	switch pos {
	case settings.BarTop:
		return "顶部"
	case settings.BarBottom:
		return "底部"
	case settings.BarRight:
		return "右侧"
	default:
		return "左侧"
	}
}

func barAutoHideIndex(mode string) int {
	for i, candidate := range barAutoHideModes {
		if candidate == mode {
			return i
		}
	}
	return 0
}

func barLayerIndex(mode string) int {
	for i, candidate := range barLayerModes {
		if candidate == mode {
			return i
		}
	}
	return 0
}

// barCornerValue returns the stored override of one corner.
func barCornerValue(bar settings.Bar, corner int) int {
	switch corner {
	case 0:
		return bar.Corners.TopLeft
	case 1:
		return bar.Corners.TopRight
	case 2:
		return bar.Corners.BottomRight
	default:
		return bar.Corners.BottomLeft
	}
}

// barWidgetsCard owns add/move/remove for the widgets of the selected bar.
// The three sections of the bar stand side by side, as the widget board of the
// Material 3 Expressive layouts. The columns start at the same height, so a
// column grows downwards when it gets another widget.
func (a *App) barWidgetsCard(c *ui.Context, th *m3.Theme, cfg settings.Settings, selected string) {
	for _, bar := range cfg.Bars {
		if bar.ID != selected {
			continue
		}
		m3.Card(c, th, func() {
			settingSection(c, th, "widgets", "条栏挂件")
			ui.Box(c).Height(12)
			// The columns start at the same height, so the one with more
			// widgets reaches further down instead of reaching over the
			// others at the top.
			board := ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start)
			board.Children(func() {
				for _, section := range settings.BarSections() {
					a.barSectionColumn(c, th, bar, section)
				}
			})
		})
	}
}

// barIndex returns the place of a bar in the list.
func barIndex(cfg settings.Settings, id string) int {
	for i, bar := range cfg.Bars {
		if bar.ID == id {
			return i
		}
	}
	return 0
}

// barSectionColumn is one column of the widget board: the widgets of one
// section of the bar, with a button that adds another.
func (a *App) barSectionColumn(c *ui.Context, th *m3.Theme, bar settings.Bar, section settings.BarSection) {
	panel := ui.Box(c).
		Grow(1).
		Radius(m3.ShapeL).
		Background(th.Scheme.SurfaceContainerHigh).
		Padding(12)
	panel.Children(func() {
		col := ui.Column(c).FillWidth().Gap(6)
		col.Children(func() {
			th.TextColor(c, sectionLabel(bar.Position, section), m3.LabelLarge, th.Scheme.OnSurface).FontWeight(600)
			widgets := widgetsInSection(bar, section)
			if len(widgets) == 0 {
				th.TextColor(c, "还没有挂件", m3.BodySmall, th.Scheme.OnSurfaceVariant)
			}
			for _, w := range widgets {
				a.widgetRow(c, th, bar, w)
			}
			ui.Box(c).Height(2)
			a.addWidgetButton(c, th, bar, section)
		})
	})
}

// addWidgetButton is the wide button at the foot of a column, which opens
// the list of the widgets that can be added there.
func (a *App) addWidgetButton(c *ui.Context, th *m3.Theme, bar settings.Bar, section settings.BarSection) {
	key := bar.ID + "/" + string(section)
	open := a.barAddPopover(key)
	btn := ui.ButtonBase(c).
		FillWidth().
		Height(36).
		Radius(m3.ShapeFull).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Background(th.Scheme.SurfaceContainerHighest).
		Label("添加挂件").
		Transition(m3.ColorTransition())
	if btn.Hovered() {
		btn = btn.Background(m3.StateLayer(th.Scheme.SurfaceContainerHighest, th.Scheme.OnSurface, m3.StateHover))
	}
	btn.OnClick(func() {
		*open = !*open
		a.invalidate(a.settingsWindow())
	})
	btn.Children(func() {
		icons.El(c, "plus", 16, th.Scheme.OnSurfaceVariant)
		ui.Box(c).Width(6)
		th.TextColor(c, "添加挂件", m3.LabelMedium, th.Scheme.OnSurface)
	})
	ui.PopoverBase(c, btn, open, func(panel ui.Element) {
		panel = panel.
			Transition(m3.MenuTransition()).
			Radius(m3.ShapeXXL).
			Background(th.Scheme.SurfaceContainerHigh).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.24)).
			Padding(4).
			Gap(2)
		panel.Children(func() {
			menu := ui.Column(c).FillWidth().MinWidth(140)
			menu.Children(func() {
				for _, def := range allWidgetDefs() {
					def := def
					item := ui.ButtonBase(c).
						FillWidth().
						Height(44).
						Radius(m3.ShapeM).
						PaddingX(12).
						Justify(ui.Start).
						AlignItems(ui.Center).
						Label(def.Label).
						OnClick(func() {
							*open = false
							a.addWidget(bar.ID, section, def.Kind)
						})
					if item.Hovered() {
						item = item.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover))
					}
					item.Children(func() {
						icons.El(c, def.Icon, 18, th.Scheme.OnSurfaceVariant)
						ui.Box(c).Width(10)
						th.TextColor(c, def.Label, m3.LabelMedium, th.Scheme.OnSurface)
					})
				}
			})
		})
	})
}

// widgetDrag is the value carried while reordering widgets. Only a drop on a
// widget of the same bar and section is accepted.
type widgetDrag struct {
	BarID    string
	WidgetID string
	Section  settings.BarSection
}

func (a *App) widgetRow(c *ui.Context, th *m3.Theme, bar settings.Bar, w settings.Widget) {
	def, _ := widgetDefFor(w.Kind)
	row := ui.Box(c).
		Key(w.ID).
		FillWidth().
		Height(48).
		Radius(m3.ShapeM).
		Background(th.Scheme.SurfaceContainer).
		PaddingX(8)
	over, ok := ui.DragOver[widgetDrag](row)
	target := ok && over.BarID == bar.ID && over.Section == w.Section && over.WidgetID != w.ID
	if target {
		row = row.Border(2, th.Scheme.Primary)
	} else {
		row = row.Border(2, ui.Transparent)
	}
	if from, ok := ui.Drop[widgetDrag](row); ok &&
		from.BarID == bar.ID && from.Section == w.Section && from.WidgetID != w.ID {
		a.swapWidgets(bar.ID, from.WidgetID, w.ID)
	}
	row.Children(func() {
		content := ui.Row(c).FillWidth().Height(48).AlignItems(ui.Center).Gap(4)
		content.Children(func() {
			a.widgetDragHandle(c, th, bar, w)
			icons.El(c, def.Icon, 18, th.Scheme.OnSurfaceVariant)
			th.TextColor(c, def.Label, m3.LabelMedium, th.Scheme.OnSurface)
			ui.Spacer(c).Grow(1)
			if w.Settings {
				a.barIconButtonQuiet(c, th, "settings", "配置挂件", 32, 16, func() {
					a.openWidgetDetail(bar.ID, w.ID)
				})
			}
			a.barIconButtonQuiet(c, th, "close", "移除挂件", 32, 16, func() { a.removeWidget(bar.ID, w.ID) })
		})
	})
}

// widgetDragHandle is the grip at the left of a widget row. It is the only
// part of the row that drags the widget, so the buttons on the right stay
// easy to hit.
func (a *App) widgetDragHandle(c *ui.Context, th *m3.Theme, bar settings.Bar, w settings.Widget) {
	drag := widgetDrag{BarID: bar.ID, WidgetID: w.ID, Section: w.Section}
	handle := ui.Box(c).
		Width(32).
		Height(40).
		Radius(m3.ShapeFull).
		Background(ui.Transparent).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label("拖动挂件").
		Tooltip("拖动挂件").
		Transition(m3.ColorTransition()).
		Cursor(ui.CursorGrab).
		Drag(drag)
	if handle.Hovered() {
		handle = handle.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover))
	}
	if handle.Pressed() {
		handle = handle.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StatePress))
	}
	handle.Children(func() {
		icons.El(c, "drag", 18, th.Scheme.OnSurfaceVariant)
	})
}

func (a *App) barTextButton(c *ui.Context, th *m3.Theme, label string, danger bool, onClick func()) {
	a.barTextButtonElement(c, th, label, danger, onClick)
}

func (a *App) barTextButtonElement(c *ui.Context, th *m3.Theme, label string, danger bool, onClick func()) ui.Element {
	bg := th.Scheme.SecondaryContainer
	fg := th.Scheme.OnSecondaryContainer
	if danger {
		bg = th.Scheme.ErrorContainer
		fg = th.Scheme.OnErrorContainer
	}
	b := ui.ButtonBase(c).
		Height(32).
		Radius(m3.ShapeFull).
		PaddingX(12).
		AlignItems(ui.Center).
		AlignSelf(ui.Center).
		Justify(ui.Center).
		Background(bg).
		Label(label).
		Transition(m3.ColorTransition())
	if onClick == nil {
		b = b.Disabled(true)
	} else {
		b = b.OnClick(onClick)
	}
	b.Children(func() {
		th.TextColor(c, label, m3.LabelMedium, fg)
	})
	return b
}

// barStep is the round, tonal stepper of a corner or gap tile.
func (a *App) barStep(c *ui.Context, th *m3.Theme, label, tooltip string, onClick func()) ui.Element {
	bg := th.Scheme.SurfaceContainerHighest
	b := ui.ButtonBase(c).
		Width(36).
		Height(36).
		Radius(m3.ShapeFull).
		Background(bg).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(tooltip).
		Tooltip(tooltip).
		OnClick(onClick).
		Transition(m3.ColorTransition())
	if b.Hovered() {
		b = b.Background(m3.StateLayer(bg, th.Scheme.OnSurface, m3.StateHover))
	}
	b.Children(func() {
		th.TextColor(c, label, m3.LabelLarge, th.Scheme.OnSurface).Center()
	})
	return b
}
