package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
	"github.com/ekumel/lintel/src/m3"
	"github.com/ekumel/lintel/src/media"
	"github.com/ekumel/lintel/src/settings"
	"github.com/ekumel/lintel/src/widgets"
)

var themeChoices = []settings.Theme{settings.ThemeDark, settings.ThemeLight}
var themeLabels = []string{"深色", "浅色"}

// schemeColors is the static colour palette shown below the scheme circles.
var schemeColors = []struct {
	name string
	hex  string
}{
	{"默认绿", "#3f9e82"},
	{"粉红", "#d96c8a"},
	{"红色", "#c0392b"},
	{"橙色", "#d97a45"},
	{"琥珀", "#c9922e"},
	{"黄色", "#c9b02e"},
	{"酸橙", "#9cb53a"},
	{"浅绿", "#6fae5b"},
	{"绿色", "#3f8f5f"},
	{"青色", "#2e9e9a"},
	{"蓝绿", "#2e7fa0"},
	{"浅蓝", "#4a90c4"},
	{"蓝色", "#3b6fc4"},
	{"靛蓝", "#4a54b0"},
	{"紫色", "#7a5ac4"},
	{"深紫", "#6b3fa0"},
	{"蓝灰", "#6c7a8c"},
	{"棕色", "#8a5a44"},
	{"灰色", "#7a7a7a"},
}

var themeModeLabels = []string{"手动切换", "适应壁纸"}
var themeModeValues = []settings.ThemeMode{settings.ThemeModeManual, settings.ThemeModeAuto}

var algorithmLabels = []string{"色板", "表达", "保真", "内容", "果味", "单色", "中性", "彩虹"}

type navEntry struct {
	id    string
	icon  string
	label string
	page  settingsPage
}

var settingsNav = []navEntry{
	{"appearance", "palette", "外观", pageAppearance},
	{"bars", "bars", "条栏", pageBars},
	{"launcher", "search", "启动器", pageLauncher},
	{"dashboard", "overview", "仪表盘", pageDashboard},
	{"edge", "target", "边缘触发", pageEdge},
	{"notifications", "bell", "通知", pageNotifications},
	{"osd", "display", "屏上显示", pageOSD},
	{"about", "info", "关于", pageAbout},
}

// navPageFor returns the page an entry of the rail opens.
func navPageFor(id string) settingsPage {
	for _, item := range settingsNav {
		if item.id == id {
			return item.page
		}
	}
	return pageAppearance
}

// navIDFor returns the ID of the rail entry that opens a page.
func navIDFor(page settingsPage) string {
	if page == pageWidgetDetail {
		// A widget detail is a sub-page of the bar page, so the rail keeps
		// the bar entry selected while it is open.
		return "bars"
	}
	for _, item := range settingsNav {
		if item.page == page {
			return item.id
		}
	}
	return settingsNav[0].id
}

// SettingsView is the ordinary, tileable settings window.
func (a *App) SettingsView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	page := a.currentPage()
	root := ui.Box(c).Fill().Background(th.Scheme.Surface)
	root.Children(func() {
		row := ui.Row(c).Fill().Gap(12).Padding(12)
		row.Children(func() {
			a.settingsSidebar(c, th, page)
			a.settingsPane(c, th, page)
		})
	})
	return root
}

// settingsSidebar is the rail that holds the pages of the settings window.
// It folds down to a strip of icons, and the container that marks the
// selected page slides to the page the user chooses.
func (a *App) settingsSidebar(c *ui.Context, th *m3.Theme, page settingsPage) {
	items := make([]m3.RailItem, 0, len(settingsNav))
	for _, item := range settingsNav {
		items = append(items, m3.RailItem{ID: item.id, Icon: item.icon, Label: item.label})
	}

	m3.Rail(c, th, m3.RailSpec{
		Items:    items,
		Selected: navIDFor(page),
		Expanded: a.railExpanded(),
		OnSelect: func(id string) {
			a.setSettingsPage(navPageFor(id))
		},
		OnToggle: a.toggleRail,
	})
}

// settingsPane draws the right-hand side of the settings window: one raised,
// extra-large rounded sheet that holds the scrolling page. The rail stays
// flat on the window surface, so the sheet is the only raised surface of the
// window and the tonal cards inside it read as a second layer.
//
// The sheet keeps a small padding of its own on three sides, so the scroll
// area ends above the rounded corners. Its right side stays flush with the
// sheet, so the scrollbar sits on the edge of the card. The page identity
// comes from the selected rail entry, so the page starts with content
// instead of repeating a title.
func (a *App) settingsPane(c *ui.Context, th *m3.Theme, page settingsPage) {
	sheet := ui.Box(c).
		Grow(1).
		FillHeight().
		Radius(m3.ShapeXXXL).
		Background(th.Scheme.SurfaceContainer).
		Padding(8, 0, 8, 8).
		Transition(m3.ColorTransition())
	sheet.Children(func() {
		held := a.settingsScrollbarHeld()
		scroll := themedScroll(c, th, ui.Scroll(c).
			Grow(1).
			FillWidth().
			FillHeight()).
			TrackScroll(&a.settingsScroll).
			ScrollbarInsets(20, 0, 20, 0).
			KeepScrollbars(held)
		barWidth := scroll.Bounds().W
		scroll = scroll.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerMove && barWidth > 24 {
				a.noteScrollbarHover(false, ev.X >= barWidth-24)
			}
			return false
		})
		scroll = scroll.Scrollbars(held || scrollbarNearPointer(scroll))
		scroll.Children(func() {
			body := ui.Column(c).
				FillWidth().
				MaxWidth(960).
				AlignSelf(ui.Center).
				Padding(24, 24, 24, 24).
				Gap(16).
				Key(page).
				Transition(m3.PageTransitionScaled(a.pageTransitionScale()))
			body.Children(func() {
				switch page {
				case pageAppearance:
					a.appearancePage(c, th)
				case pageBars:
					a.barsPage(c, th)
				case pageLauncher:
					a.launcherPage(c, th)
				case pageDashboard:
					a.dashboardSettingsPage(c, th, a.config())
				case pageEdge:
					a.edgeSettingsPage(c, th, a.config())
				case pageNotifications:
					a.notificationSettingsPage(c, th, a.config())
				case pageOSD:
					a.osdSettingsPage(c, th, a.config())
				case pageWidgetDetail:
					a.widgetDetailPage(c, th)
				default:
					a.aboutPage(c, th)
				}
			})
		})
	})
}

// themedScroll gives a scroll area the settings scrollbar. The native bar
// normally appears whenever the pointer rests anywhere over the scroll area;
// callers turn it on only while scrolling or while the pointer is on the bar
// itself, so it hides again as soon as the pointer leaves that edge.
func themedScroll(c *ui.Context, th *m3.Theme, scroll ui.Element) ui.Element {
	base := th.UI.Scrollbar
	return scroll.
		Scrollbars(true).
		ScrollbarStyle(ui.ScrollbarStyle{
			Thumb:  base,
			Hover:  base,
			Active: base,
		})
}

// scrollbarNearPointer reports whether the pointer is over the narrow strip
// where the vertical scrollbar is drawn.
func scrollbarNearPointer(scroll ui.Element) bool {
	x, _, over := scroll.PointerPosition()
	if !over {
		return false
	}
	return x >= scroll.Bounds().W-24
}

// pageTransitionScale makes the expressive scheme's page change a little
// quicker than the standard one, without changing the spring's bounce.
func (a *App) pageTransitionScale() float64 {
	cfg := a.config()
	if cfg.MotionUI.Scheme == settings.MotionUISchemeExpressive && !cfg.MotionUI.Off {
		return 0.8
	}
	return 1
}

func (a *App) appearancePage(c *ui.Context, th *m3.Theme) {
	cfg := a.config()
	a.heroSection(c, th, cfg)
	a.gallerySection(c, th, cfg)
	a.rotationSection(c, th, cfg)
	a.wallpaperSection(c, th, cfg)
	a.colorSection(c, th, cfg)
	a.fontSection(c, th, cfg)
	a.iconSection(c, th, cfg)
	a.screenSection(c, th, cfg)
	a.uiMotionSection(c, th, cfg)
	a.blurSection(c, th, cfg)
}

// fontSection changes the typeface and the type scale of lintel. The list
// comes from fontconfig, but only the shell reads it: no global font
// configuration is written.
func (a *App) fontSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	options := a.fontFamilyOptions()
	m3.Card(c, th, func() {
		settingSection(c, th, "edit", "字体")
		ui.Box(c).Height(12)
		a.settingSelect(c, th, "appearance-font", "字体家族", options,
			cfg.Appearance.FontFamilyOr(), a.setFontFamily)
		a.settingSlider(c, th, "appearance-font-scale", "字号比例",
			float64(cfg.Appearance.FontScale), 85, 115, 5,
			func(value float64) { a.setFontScale(int(value)) },
			func(value float64) string { return fmt.Sprintf("%.0f%%", value) })
	})
}

// iconSection picks the icon theme the launcher and the notification cards
// look up application icons in. The theme is applied inside this process
// only, so other GTK programs keep their own setting.
func (a *App) iconSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	options, themes := a.iconThemeOptions()
	current := "系统默认"
	for _, theme := range themes {
		if theme.Dir == cfg.Appearance.IconTheme {
			current = theme.Name
			break
		}
	}
	m3.Card(c, th, func() {
		settingSection(c, th, "image", "图标")
		ui.Box(c).Height(12)
		a.settingSelect(c, th, "appearance-icons", "图标主题", options, current, func(label string) {
			dir := ""
			for _, theme := range themes {
				if theme.Name == label {
					dir = theme.Dir
					break
				}
			}
			a.setIconTheme(dir)
		})
	})
}

// screenSection rounds the four corners of every output. The radius is drawn
// by an overlay surface, so it works over any wallpaper or window.
func (a *App) screenSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		settingSection(c, th, "desktop", "屏幕")
		ui.Box(c).Height(12)
		a.settingSlider(c, th, "appearance-screen-radius", "屏幕圆角",
			float64(cfg.Appearance.ScreenRadius),
			float64(settings.MinScreenRadius), float64(settings.MaxScreenRadius), 1,
			func(value float64) { a.setScreenRadius(int(value)) },
			func(value float64) string {
				if value <= 0 {
					return "关闭"
				}
				return fmt.Sprintf("%.0f DIP", value)
			})
	})
}

// blurSection holds the interface blur: the compositor draws it behind the
// bars, the popouts and the launcher. The switch only shows when the
// compositor knows the protocol, so a desktop without it never sees an
// option it cannot honour.
func (a *App) blurSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	if !blurSupported() {
		return
	}
	m3.Card(c, th, func() {
		settingSection(c, th, "blur", "界面模糊")
		ui.Box(c).Height(12)
		settingSwitch(c, th, "启用模糊", cfg.Blur, a.setBlur)
	})
}

// rotationSection turns the wallpaper rotation on and says how long a
// wallpaper shows before the next one. The interval only shows while the
// rotation is on.
func (a *App) rotationSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		settingSection(c, th, "activity", "壁纸轮换")
		ui.Box(c).Height(12)

		settingSwitch(c, th, "定时轮换", cfg.Wallpaper.Rotate, a.setWallpaperRotation)
		if !cfg.Wallpaper.Rotate {
			return
		}
		ui.Box(c).Height(8)
		labels := make([]string, 0, len(settings.RotationIntervals))
		for _, seconds := range settings.RotationIntervals {
			labels = append(labels, settings.RotationIntervalLabel(seconds))
		}
		a.settingSelect(c, th, "wallpaper/rotation", "轮换间隔", labels,
			settings.RotationIntervalLabel(cfg.Wallpaper.RotateInterval),
			func(value string) {
				a.setWallpaperRotationInterval(settings.RotationIntervalSeconds(value))
			})
		ui.Box(c).Height(8)
		mode := 0
		if cfg.Wallpaper.RotationMode() == settings.RotateRandom {
			mode = 1
		}
		if next := settingSegment(c, th, "轮换方式", []string{"顺序", "随机"}, mode, rowWideWidth); next != mode {
			a.setWallpaperRotationMode([]string{settings.RotateSequential, settings.RotateRandom}[next])
		}
	})
}

// wallpaperSection says how a wallpaper is fitted to the screen and how fast
// a video wallpaper plays.
func (a *App) wallpaperSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		settingSection(c, th, "display", "壁纸画面")
		ui.Box(c).Height(12)

		fillLabels := make([]string, 0, len(settings.FillModes()))
		for _, mode := range settings.FillModes() {
			fillLabels = append(fillLabels, settings.FillModeLabel(mode))
		}
		a.settingSelect(c, th, "wallpaper/fill", "填充方式", fillLabels,
			settings.FillModeLabel(cfg.Wallpaper.FillMode()),
			func(value string) {
				a.setWallpaperFillMode(settings.FillModeValue(value))
			})
		ui.Box(c).Height(8)

		rateLabels := make([]string, 0, len(settings.WallpaperFrameRates))
		for _, fps := range settings.WallpaperFrameRates {
			rateLabels = append(rateLabels, settings.WallpaperFrameRateLabel(fps))
		}
		a.settingSelect(c, th, "wallpaper/frame-rate", "最大帧率", rateLabels,
			settings.WallpaperFrameRateLabel(cfg.Wallpaper.FrameRate()),
			func(value string) {
				a.setWallpaperFrameRate(settings.WallpaperFrameRateValue(value))
			})
	})
}

// heroSection is the wallpaper hero: the current image on the left with
// hover actions, and the theme, theme mode and colour scheme on the right.
func (a *App) heroSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		row := ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Stretch)
		row.Children(func() {
			a.wallpaperHero(c, th)
			right := ui.Column(c).Grow(1).Gap(12)
			right.Children(func() {
				currentDark := a.effectiveDark()
				cards := ui.Row(c).FillWidth().Gap(10)
				cards.Children(func() {
					for i, choice := range themeChoices {
						choice, label := choice, themeLabels[i]
						dark := choice != settings.ThemeLight
						a.themeCard(c, th, label, dark, currentDark == dark, func() {
							a.setTheme(choice)
						}).Grow(1)
					}
				})

				mode := ui.Column(c).FillWidth().Gap(2)
				mode.Children(func() {
					selected := themeModeIndex(cfg.ThemeMode)
					settingRow(c, th, "切换方式", func() {
						_, next := m3.Segmented(c, th, selected, themeModeLabels, "切换方式", rowWideWidth)
						if next != selected {
							a.setThemeMode(settings.ThemeMode(themeModeValues[next]))
						}
					})
				})

				settingRow(c, th, "颜色方案", func() {
					a.schemeChoices(c, th, cfg)
				})
			})
		})
	})
}

// wallpaperHero draws the current wallpaper, with pick and clear buttons on
// hover.
func (a *App) wallpaperHero(c *ui.Context, th *m3.Theme) {
	art := a.currentArt()
	background := th.Scheme.SurfaceContainerHighest
	if art != nil {
		// The image is dimmed on hover by lowering its opacity over black,
		// so the controls keep their contrast without a separate scrim.
		background = ui.RGB(0, 0, 0)
	}
	preview := ui.Box(c).
		Width(400).
		Radius(m3.ShapeXL).
		Background(background).
		Clip()
	hovered := preview.Hovered()
	preview.Children(func() {
		if art != nil {
			img := ui.Image(c, art.Thumb).Fit(ui.Cover).Fill()
			if hovered {
				img = img.Opacity(0.55)
			}
		} else {
			empty := ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8)
			empty.Children(func() {
				icons.El(c, "palette", 36, th.Scheme.OnSurfaceVariant)
				th.TextColor(c, "选择一张壁纸", m3.LabelMedium, th.Scheme.OnSurfaceVariant)
			})
		}
		if hovered {
			actions := stretch(ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Gap(8))
			actions.Children(func() {
				a.heroButton(c, "files", "选择壁纸", a.pickWallpaper)
				a.heroButton(c, "close", "清除壁纸", a.clearWallpaper)
			})
		}
	})
}

// heroButton is a circular, dark action button drawn over the hero image.
func (a *App) heroButton(c *ui.Context, icon, label string, onClick func()) {
	b := ui.ButtonBase(c).
		Width(36).
		Height(36).
		Radius(18).
		Background(ui.RGBA(0, 0, 0, 0.55)).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(label).
		OnClick(onClick)
	b.Children(func() {
		icons.El(c, icon, 18, ui.RGB(255, 255, 255))
	})
}

// schemeChoices shows the two colour sources: dynamic matugen colours and a
// static colour that opens the palette popover.
func (a *App) schemeChoices(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	row := ui.Row(c).Gap(18).AlignItems(ui.Start)
	row.Children(func() {
		a.schemeCircle(c, th, "动态取色", cfg.DynamicColor, func() {
			a.colorOpen = false
			a.setDynamicColor(true)
		}, func(inner ui.Element) {
			quadrants := []ui.Color{
				th.Scheme.Primary, th.Scheme.Secondary,
				th.Scheme.Tertiary, th.Scheme.PrimaryContainer,
			}
			for i, col := range quadrants {
				x := float32(0)
				y := float32(0)
				if i%2 == 1 {
					x = 22
				}
				if i >= 2 {
					y = 22
				}
				ui.Box(c).Absolute().Left(x).Top(y).Width(22).Height(22).Background(col)
			}
		})

		static := a.schemeCircle(c, th, "静态取色", !cfg.DynamicColor, func() {
			if cfg.DynamicColor {
				a.setDynamicColor(false)
			}
			a.colorOpen = true
			a.invalidate(a.settingsWindow())
		}, func(inner ui.Element) {
			inner.Background(ui.Hex(cfg.StaticColor))
		})
		ui.Popover(c, static, &a.colorOpen, func() {
			a.staticPalette(c, th, cfg)
		})
	})
}

// schemeCircle is one round colour source button with a label underneath.
func (a *App) schemeCircle(c *ui.Context, th *m3.Theme, label string, selected bool, onClick func(), fill func(inner ui.Element)) ui.Element {
	btn := ui.ButtonBase(c).
		Width(72).
		Padding(4).
		Radius(m3.ShapeL).
		Label(label).
		OnClick(onClick)
	if btn.Hovered() {
		btn = btn.Background(m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover))
	}
	btn.Children(func() {
		col := ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(6)
		col.Children(func() {
			ring := ui.Box(c).
				Width(48).Height(48).Radius(24).
				Padding(4).
				AlignItems(ui.Center).Justify(ui.Center)
			if selected {
				ring = ring.Border(2, th.Scheme.Primary)
			}
			ring.Children(func() {
				inner := ui.Box(c).Width(40).Height(40).Radius(20).Clip()
				inner.Children(func() {
					fill(inner)
				})
				if selected {
					badge := ui.Box(c).
						Absolute().Right(0).Bottom(0).
						Width(16).Height(16).Radius(8).
						Background(th.Scheme.Primary).
						AlignItems(ui.Center).Justify(ui.Center)
					badge.Children(func() {
						icons.El(c, "check", 10, th.Scheme.OnPrimary)
					})
				}
			})
			color := th.Scheme.OnSurfaceVariant
			if selected {
				color = th.Scheme.Primary
			}
			th.TextColor(c, label, m3.BodySmall, color).SingleLine()
		})
	})
	return btn
}

// staticPalette is the colour grid inside the static colour popover.
func (a *App) staticPalette(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	panel := ui.Column(c).Padding(10).Gap(8)
	panel.Children(func() {
		th.TextColor(c, "选择静态颜色", m3.LabelMedium, th.Scheme.OnSurface)
		grid := ui.Grid(c).Columns(9).Gap(6)
		grid.Children(func() {
			for _, choice := range schemeColors {
				choice := choice
				b := ui.ButtonBase(c).
					Width(28).Height(28).Radius(14).
					Background(ui.Hex(choice.hex)).
					Label(choice.name).
					OnClick(func() {
						a.colorOpen = false
						a.setStaticColor(choice.hex)
					})
				if choice.hex == cfg.StaticColor {
					b = b.Border(2, th.Scheme.OnSurface)
				}
			}
		})
	})
}

// themeCard is one compact appearance preview with a miniature shell.
func (a *App) themeCard(c *ui.Context, th *m3.Theme, label string, dark, selected bool, onClick func()) ui.Element {
	scheme := m3.NewSchemeVariant(a.currentSeed(), dark, a.currentVariant())
	b := ui.ButtonBase(c).
		FillWidth().
		Radius(m3.ShapeXL).
		Padding(6).
		Background(th.Scheme.SurfaceContainerHigh).
		Label("主题 " + label).
		Transition(m3.ColorTransition())
	if selected {
		b = b.Border(2, th.Scheme.Primary)
	} else if b.Hovered() {
		b = b.Background(m3.StateLayer(th.Scheme.SurfaceContainerHigh, th.Scheme.OnSurface, m3.StateHover))
	}
	b = b.OnClick(onClick)
	b.Children(func() {
		col := ui.Column(c).FillWidth().Gap(4)
		col.Children(func() {
			preview := ui.Box(c).
				FillWidth().
				Height(80).
				Radius(m3.ShapeL).
				Background(scheme.Surface).
				Clip()
			preview.Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(8).Background(scheme.Primary)
				ui.Box(c).Absolute().Left(18).Top(16).Width(42).Height(12).Radius(6).Background(scheme.PrimaryContainer)
				ui.Box(c).Absolute().Left(18).Top(34).Width(72).Height(28).Radius(8).Background(scheme.SecondaryContainer)
				ui.Box(c).Absolute().Left(18).Top(68).Width(34).Height(5).Radius(3).Background(scheme.TertiaryContainer)
			})
			foot := ui.Row(c).FillWidth().Padding(4).AlignItems(ui.Center)
			foot.Children(func() {
				th.TextColor(c, label, m3.LabelMedium, th.Scheme.OnSurface)
				ui.Spacer(c).Grow(1)
				if selected {
					icons.El(c, "check", 14, th.Scheme.Primary)
				}
			})
		})
	})
	return b
}

// gallerySection lists every image next to the current wallpaper and lets
// the user pick the effect a wallpaper switch plays. Both describe the same
// choice, so they share one card.
func (a *App) gallerySection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		settingSection(c, th, "files", "壁纸")
		ui.Box(c).Height(12)

		paths := a.gallery()
		if len(paths) == 0 {
			empty := "还没有可选的壁纸。"
			if cfg.Wallpaper.Path == "" && cfg.Wallpaper.Preset != "" {
				empty = "当前使用内置默认壁纸。"
			}
			th.TextColor(c, empty, m3.BodySmall, th.Scheme.OnSurfaceVariant)
		} else {
			rows := (len(paths) + 4) / 5
			if rows > 3 {
				rows = 3
			}
			height := float32(rows*103 + (rows-1)*10)
			held := a.galleryScrollbarHeld()
			scroll := themedScroll(c, th, ui.Scroll(c).FillWidth().Height(height)).
				TrackScroll(&a.galleryScroll).
				KeepScrollbars(held)
			barWidth := scroll.Bounds().W
			scroll = scroll.HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind == ui.InputPointerMove && barWidth > 24 {
					a.noteScrollbarHover(true, ev.X >= barWidth-24)
				}
				return false
			})
			scroll = scroll.Scrollbars(held || scrollbarNearPointer(scroll))
			scroll.Children(func() {
				grid := ui.Grid(c).FillWidth().Columns(5).Gap(10)
				grid.Children(func() {
					for _, path := range paths {
						path := path
						selected := a.wallpaperSelected(path)
						a.galleryCard(c, th, path, selected, func() {
							a.choosePath(path)
						})
					}
				})
			})
		}

		if len(paths) > 0 {
			ui.Box(c).Height(4)
			sortIndex := 0
			if cfg.Wallpaper.SortMode() == settings.SortNameDesc {
				sortIndex = 1
			}
			if next := settingSegment(c, th, "排序", []string{"名称升序", "名称降序"}, sortIndex, rowWideWidth); next != sortIndex {
				a.setWallpaperSort([]string{settings.SortNameAsc, settings.SortNameDesc}[next])
			}
		}

		ui.Box(c).Height(12)
		settingRowBlock(c, th, "切换动效", func() {
			a.motionChipRow(c, th, cfg)
		})
		ui.Box(c).Height(8)
		a.settingSlider(c, th, "wallpaper/transition", "动效时长",
			float64(cfg.Wallpaper.TransitionMS), settings.MinTransitionMS, settings.MaxTransitionMS, settings.TransitionMSStep,
			func(value float64) { a.setWallpaperTransitionMS(int(value)) },
			func(value float64) string { return fmt.Sprintf("%.0f ms", value) })
	})
}

// galleryCard is one thumbnail in the directory gallery.
func (a *App) galleryCard(c *ui.Context, th *m3.Theme, path string, selected bool, onClick func()) ui.Element {
	b := ui.ButtonBase(c).
		FillWidth().
		Radius(m3.ShapeL).
		Padding(4).
		Background(th.Scheme.SurfaceContainerHigh).
		Label(galleryCardLabel(path)).
		Transition(m3.ColorTransition())
	// Keep the border and shadow geometry in every state: adding them only
	// on hover changes the card's measured size and makes the next row jump.
	edge := ui.Transparent
	halo := ui.Transparent
	if selected || b.Hovered() {
		edge = th.Scheme.Primary
	}
	if b.Hovered() {
		// A bright edge plus a coloured halo reads as a lit rim even when the
		// thumbnail underneath is dark or busy.
		halo = m3.WithAlpha(th.Scheme.Primary, 0x66)
	}
	b = b.Border(2, edge).Shadow(0, 0, 20, 2, halo)
	b = b.OnClick(onClick)
	b.Children(func() {
		thumb := ui.Box(c).
			FillWidth().
			AspectRatio(16.0 / 9.0).
			Radius(m3.ShapeM).
			Background(th.Scheme.SurfaceContainerHighest).
			Clip()
		thumb.Children(func() {
			if bmp := a.galleryThumb(path); bmp != nil {
				ui.Image(c, bmp).Fit(ui.Cover).Fill()
			} else {
				icons.El(c, "files", 24, th.Scheme.OnSurfaceVariant).Center()
			}
			if icon, label := galleryKind(path); icon != "" {
				tag := ui.Box(c).
					Absolute().Left(6).Top(6).
					Size(22, 22).
					Radius(m3.ShapeS).
					Background(ui.RGBA(0, 0, 0, 0.55)).
					AlignItems(ui.Center).
					Justify(ui.Center).
					Tooltip(label)
				tag.Children(func() {
					icons.El(c, icon, 13, ui.RGB(255, 255, 255))
				})
			}
			if selected {
				badge := ui.Box(c).
					Absolute().Right(6).Bottom(6).
					Width(24).Height(24).Radius(12).
					Background(th.Scheme.Primary).
					AlignItems(ui.Center).Justify(ui.Center)
				badge.Children(func() {
					icons.El(c, "check", 14, th.Scheme.OnPrimary)
				})
			}
		})
	})
	return b
}

// galleryKind maps a gallery entry to the icon shown on its tile and the
// readable name the tile keeps for assistive technology.
func galleryKind(path string) (icon, label string) {
	switch media.KindOf(path) {
	case media.KindAnimated:
		return "animation", "动图"
	case media.KindVideo:
		return "video", "视频"
	case media.KindConvert:
		return "convert", "转换"
	}
	return "", ""
}

// galleryCardLabel is the accessible name of one gallery card.
func galleryCardLabel(path string) string {
	_, kind := galleryKind(path)
	if kind == "" {
		return "壁纸 " + filepath.Base(path)
	}
	return "壁纸 " + filepath.Base(path) + "，" + kind
}

// colorSection shows the seed colour, the matugen algorithm and the
// containers it produces.
func (a *App) colorSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		settingSection(c, th, "palette", "颜色")
		if status := a.wallpaperStatus(); status != "" {
			ui.Box(c).Height(6)
			th.TextColor(c, status, m3.BodySmall, th.Scheme.Primary)
		}
		ui.Box(c).Height(12)

		settingRowBlock(c, th, "生成算法", func() {
			algoRow := ui.Row(c).Grow(1).Gap(8).Wrap()
			algoRow.Children(func() {
				for i, algo := range settings.Algorithms() {
					algo, label := algo, algorithmLabels[i]
					chip(c, th, label, cfg.Algorithm == algo, func() {
						a.setAlgorithm(algo)
					})
				}
			})
		})
		ui.Box(c).Height(8)

		seed := a.currentSeed()
		settingRow(c, th, "种子", func() {
			row := ui.Row(c).Gap(10).AlignItems(ui.Center)
			row.Children(func() {
				ui.Box(c).Width(20).Height(20).Radius(10).Background(seed)
				hex := cfg.StaticColor
				source := "静态"
				if cfg.DynamicColor {
					hex = cfg.Wallpaper.Seed
					source = "动态"
				}
				th.TextColor(c, hex, m3.BodyLarge, th.Scheme.OnSurfaceVariant)
				th.TextColor(c, source, m3.LabelSmall, th.Scheme.Primary)
			})
		})
		ui.Box(c).Height(12)
		swatches := ui.Row(c).FillWidth().Gap(8)
		swatches.Children(func() {
			palette := []struct {
				label string
				bg    ui.Color
				fg    ui.Color
			}{
				{"主色", th.Scheme.PrimaryContainer, th.Scheme.OnPrimaryContainer},
				{"次色", th.Scheme.SecondaryContainer, th.Scheme.OnSecondaryContainer},
				{"第三色", th.Scheme.TertiaryContainer, th.Scheme.OnTertiaryContainer},
			}
			for _, sw := range palette {
				sw := sw
				box := ui.Box(c).
					Grow(1).
					Height(56).
					Radius(m3.ShapeL).
					Background(sw.bg).
					Padding(10).
					AlignItems(ui.Center).
					Justify(ui.Center).
					Transition(m3.ColorTransition())
				box.Children(func() {
					th.TextColor(c, sw.label, m3.LabelMedium, sw.fg).SingleLine()
				})
			}
		})
	})
}

// motionSchemeLabels and motionSpeedLabels map the stored values to the
// segment control's options.
var motionSchemeLabels = []string{"标准", "表达性"}
var motionSchemeValues = []string{settings.MotionUISchemeStandard, settings.MotionUISchemeExpressive}
var motionSpeedLabels = []string{"慢", "标准", "快"}
var motionSpeedValues = []string{settings.MotionUISpeedSlow, settings.MotionUISpeedDefault, settings.MotionUISpeedFast}

func motionSchemeIndex(value string) int {
	for i, candidate := range motionSchemeValues {
		if candidate == value {
			return i
		}
	}
	return len(motionSchemeValues) - 1
}

func motionSpeedIndex(value string) int {
	for i, candidate := range motionSpeedValues {
		if candidate == value {
			return i
		}
	}
	return 1
}

// uiMotionSection holds the interface motion: the switch that turns it off,
// the spring scheme and the overall speed. It is separate from the wallpaper
// transition chips above it, which pick visual effects rather than springs.
func (a *App) uiMotionSection(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		settingSection(c, th, "spring", "界面动效")
		ui.Box(c).Height(12)
		settingSwitch(c, th, "动效", !cfg.MotionUI.Off, func(on bool) {
			a.setMotionOff(!on)
		})
		selectedScheme := motionSchemeIndex(cfg.MotionUI.Scheme)
		if next := settingSegment(c, th, "风格", motionSchemeLabels, selectedScheme, rowWideWidth); next != selectedScheme {
			a.setMotionScheme(motionSchemeValues[next])
		}
		selectedSpeed := motionSpeedIndex(cfg.MotionUI.Speed)
		if next := settingSegment(c, th, "速度", motionSpeedLabels, selectedSpeed, rowWideWidth); next != selectedSpeed {
			a.setMotionSpeed(motionSpeedValues[next])
		}
	})
}

// motionChipRow is the set of wallpaper switch effects shown inside the
// wallpaper card.
// motionChipRow lets the user enable any subset of the wallpaper transition
// effects; the interface springs live in uiMotionSection instead.
func (a *App) motionChipRow(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	row := ui.Row(c).Grow(1).Gap(8).Wrap()
	row.Children(func() {
		for _, t := range settings.Transitions() {
			t := t
			chip(c, th, transitionLabel(t), included(cfg.Motion.Included, t), func() {
				a.toggleIncluded(t)
			})
		}
	})
}

func chip(c *ui.Context, th *m3.Theme, label string, selected bool, onClick func()) ui.Element {
	bg := th.Scheme.SurfaceContainerHigh
	fg := th.Scheme.OnSurfaceVariant
	if selected {
		bg = th.Scheme.SecondaryContainer
		fg = th.Scheme.OnSecondaryContainer
	}
	b := ui.ButtonBase(c).
		Height(36).
		Radius(m3.ShapeFull).
		PaddingX(16).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Background(bg).
		Label(label).
		Transition(m3.ColorTransition())
	if !selected && b.Hovered() {
		b = b.Background(m3.StateLayer(bg, th.Scheme.OnSurface, m3.StateHover))
	}
	b = b.OnClick(onClick)
	b.Children(func() {
		th.TextColor(c, label, m3.LabelMedium, fg)
	})
	return b
}

func included(list []settings.Transition, t settings.Transition) bool {
	for _, item := range list {
		if item == t {
			return true
		}
	}
	return false
}

func transitionLabel(t settings.Transition) string {
	switch t {
	case settings.TransitionFade:
		return "淡入"
	case settings.TransitionWipe:
		return "擦除"
	case settings.TransitionDisc:
		return "圆盘"
	case settings.TransitionStripes:
		return "条纹"
	case settings.TransitionIris:
		return "虹膜"
	case settings.TransitionPixel:
		return "像素"
	case settings.TransitionPortal:
		return "传送"
	default:
		return "随机"
	}
}

func (a *App) aboutPage(c *ui.Context, th *m3.Theme) {
	snap := a.niriSnapshot()

	m3.Card(c, th, func() {
		row := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center)
		row.Children(func() {
			widgets.BrandMark(c, th, 64)
			col := ui.Column(c).Grow(1).Gap(2)
			col.Children(func() {
				th.Emphasized(c, "lintel", m3.TitleLarge, th.Scheme.OnSurface)
				th.TextColor(c, "面向 niri 的 MD3 Expressive 桌面外壳", m3.BodyMedium, th.Scheme.OnSurfaceVariant)
				th.TextColor(c, "v"+a.version, m3.LabelMedium, th.Scheme.Primary).FontWeight(600)
			})
		})
	})

	m3.Card(c, th, func() {
		settingSection(c, th, "info", "运行环境")
		ui.Box(c).Height(8)
		state := "未连接"
		if snap.Connected {
			state = "已连接"
		}
		a.aboutRow(c, th, "niri IPC", state)
		m3.Divider(c, th)
		a.aboutRow(c, th, "设置文件", shortenPath(settingsPath(), 42))
		m3.Divider(c, th)
		a.aboutRow(c, th, "版本", "v"+a.version)
	})
}

func (a *App) aboutRow(c *ui.Context, th *m3.Theme, label, value string) {
	row := ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).PaddingY(8)
	row.Children(func() {
		th.TextColor(c, label, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
		ui.Spacer(c).Grow(1)
		th.TextColor(c, value, m3.BodyMedium, th.Scheme.OnSurface).FontWeight(600).SingleLine()
	})
}

func shortenPath(p string, max int) string {
	runes := []rune(p)
	if len(runes) <= max {
		return p
	}
	return "…" + string(runes[len(runes)-max+1:])
}

func themeIndex(v settings.Theme) int {
	for i, choice := range themeChoices {
		if choice == v {
			return i
		}
	}
	return 0
}

func themeModeIndex(v settings.ThemeMode) int {
	for i, mode := range themeModeValues {
		if mode == v {
			return i
		}
	}
	return 0
}
