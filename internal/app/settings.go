package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
	"github.com/ekumel/lintel/internal/wallpaper"
)

// config returns a copy of the current settings.
func (a *App) config() settings.Settings {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

// settingsWindow returns the settings window, if it has been created.
func (a *App) settingsWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.settingsWin
}

// settingsVisible reports whether the settings window is on screen.
func (a *App) settingsVisible() bool {
	w := a.settingsWindow()
	return w != nil && w.IsVisible()
}

// showSettings opens the settings window, creating it on first use, and
// focuses it. The window is a normal toplevel: niri tiles it like any other
// window, and closing it hides it rather than destroying it.
func (a *App) showSettings() {
	// The launcher and the dashboard are keyboard-exclusive, so opening
	// settings from anywhere must release them first; otherwise the
	// settings window opens behind them.
	a.hideLauncher()
	a.hideDashboard()
	w := a.settingsWindow()
	if w == nil {
		w = a.createSettingsWindow()
	}
	if !w.IsVisible() {
		w.Show()
	}
	w.Focus()
	// A bar on the automatic layer moves above the desktop only while the
	// settings window is open.
	a.syncBars()
	a.invalidateBars()
	a.invalidate(w)
	a.watchGallery()
	// Pick up files that appeared while the window was hidden: the watch
	// only runs while the gallery is on screen.
	if cfg := a.config(); cfg.Wallpaper.Path != "" {
		a.refreshGalleryAfterChange(filepath.Dir(cfg.Wallpaper.Path), nil)
	}
}

// createSettingsWindow builds the ordinary settings window.
func (a *App) createSettingsWindow() *mygo.Window {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     "lintel 设置",
		Width:     shell.SettingsWidth,
		Height:    shell.SettingsHeight,
		MinWidth:  shell.SettingsMinWidth,
		MinHeight: shell.SettingsMinHeight,
		Frameless: true,
		Content: ui.View(func(c *ui.Context) {
			c.Root().Children(func() {
				a.SettingsView(c)
			})
		}),
	})
	w.OnShow(func() {
		w.Invalidate()
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		a.stopGalleryWatch()
		w.Hide()
		a.syncBars()
		a.invalidateBars()
	})

	a.mu.Lock()
	a.settingsWin = w
	a.mu.Unlock()
	return w
}

// updateSettings mutates the configuration under the lock and saves a
// normalized copy outside it. Callers redraw afterwards.
func (a *App) updateSettings(mutate func(*settings.Settings)) {
	a.mu.Lock()
	mutate(&a.cfg)
	a.cfg = a.cfg.Normalize()
	cfg := a.cfg
	started := a.started
	a.mu.Unlock()
	if err := cfg.Save(); err != nil {
		logx.Warnf("lintel: %v", err)
	}
	if started {
		a.reconfigureOSD()
		a.reconfigureNotifications()
		a.reconfigureClipboard()
		a.syncEdgeStrips()
	}
}

// settingsPage is the page shown in the right-hand pane.
type settingsPage int

const (
	pageAppearance settingsPage = iota
	pageBars
	pageLauncher
	pageDashboard
	pageEdge
	pageNotifications
	pageClipboard
	pageOSD
	pageWidgetDetail
	pageAbout
)

// currentPage returns the selected settings page.
func (a *App) currentPage() settingsPage {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.page
}

// openWidgetDetail opens the detail page of one widget instance and keeps
// the bar page's scroll offset for the return trip.
func (a *App) openWidgetDetail(barID, widgetID string) {
	a.mu.Lock()
	a.widgetBar = barID
	a.widgetID = widgetID
	a.settingsReturnY = a.settingsScroll.Y
	a.settingsReturnValid = true
	a.page = pageWidgetDetail
	a.mu.Unlock()
	a.settingsScroll.Y = 0
	a.invalidate(a.settingsWindow())
}

// closeWidgetDetail returns from a widget detail page and restores the bar
// page to where it was when the gear was clicked.
func (a *App) closeWidgetDetail() {
	a.mu.Lock()
	y, restore := a.settingsReturnY, a.settingsReturnValid
	a.settingsReturnValid = false
	a.page = pageBars
	a.mu.Unlock()
	if restore {
		a.settingsScroll.Y = y
	}
	a.invalidate(a.settingsWindow())
}

// setSettingsPage switches the visible page without touching the config.
func (a *App) setSettingsPage(v settingsPage) {
	a.mu.Lock()
	a.page = v
	a.mu.Unlock()
	a.invalidate(a.settingsWindow())
}

// railExpanded reports whether the settings rail shows the labels of its
// entries.
func (a *App) railExpanded() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.railOpen
}

// toggleRail folds the settings rail down to its icons, or unfolds it.
func (a *App) toggleRail() {
	a.mu.Lock()
	a.railOpen = !a.railOpen
	a.mu.Unlock()
	a.invalidate(a.settingsWindow())
}

// setTheme applies the appearance immediately, both to lintel and to the
// native shell so GTK-drawn dialogs match.
func (a *App) setTheme(v settings.Theme) {
	a.updateSettings(func(s *settings.Settings) {
		s.Theme = v
		// Choosing a concrete theme is an explicit override of automatic
		// mode. The auto segment must be selected again to resume it.
		s.ThemeMode = settings.ThemeModeManual
	})
	a.refreshDark()
	a.applyThemeSource()
	a.invalidateAll()
}

func (a *App) setAccent(v settings.Accent) {
	a.updateSettings(func(s *settings.Settings) {
		s.Accent = v
		if !s.DynamicColor {
			s.Wallpaper.Seed = accentSeedHex(v)
		}
	})
	a.refreshTheme()
	a.invalidateAll()
}

// toggleIncluded enables or disables one transition for the random pool. The
// last enabled transition cannot be removed, so random always has a choice.
func (a *App) toggleIncluded(v settings.Transition) {
	a.updateSettings(func(s *settings.Settings) {
		cur := s.Motion.Included
		if len(cur) == 1 && cur[0] == v {
			return
		}
		next := make([]settings.Transition, 0, len(cur)+1)
		found := false
		for _, t := range cur {
			if t == v {
				found = true
				continue
			}
			next = append(next, t)
		}
		if !found {
			next = append(next, v)
		}
		s.Motion.Included = next
	})
	a.invalidate(a.settingsWindow())
}

// motionConfig maps the interface motion setting to m3's motion tokens.
func motionConfig(ui settings.MotionUI) m3.MotionConfig {
	scheme := m3.MotionSchemeExpressive
	if ui.Scheme == settings.MotionUISchemeStandard {
		scheme = m3.MotionSchemeStandard
	}
	speed := m3.MotionDefault
	switch ui.Speed {
	case settings.MotionUISpeedFast:
		speed = m3.MotionFast
	case settings.MotionUISpeedSlow:
		speed = m3.MotionSlow
	}
	return m3.MotionConfig{Disabled: ui.Off, Scheme: scheme, Speed: speed}
}

// configureMotion makes the theme follow the interface motion setting. The
// theme is replaced instead of mutated, so a view that is already building
// keeps its snapshot.
func (a *App) configureMotion() {
	cfg := motionConfig(a.config().MotionUI)
	a.mu.Lock()
	if a.theme != nil {
		a.theme = a.theme.WithMotion(cfg)
	}
	a.mu.Unlock()
}

// setMotionOff turns interface animation on or off.
func (a *App) setMotionOff(off bool) {
	a.updateSettings(func(s *settings.Settings) { s.MotionUI.Off = off })
	a.configureMotion()
	a.invalidateAll()
}

// setMotionScheme picks the standard or expressive spring scheme.
func (a *App) setMotionScheme(v string) {
	a.updateSettings(func(s *settings.Settings) { s.MotionUI.Scheme = v })
	a.configureMotion()
	a.invalidateAll()
}

// setMotionSpeed scales every spring with the chosen speed.
func (a *App) setMotionSpeed(v string) {
	a.updateSettings(func(s *settings.Settings) { s.MotionUI.Speed = v })
	a.configureMotion()
	a.invalidateAll()
}

// currentSeed is the colour the interface is generated from right now.
func (a *App) currentSeed() ui.Color {
	cfg := a.config()
	if cfg.DynamicColor && cfg.Wallpaper.Seed != "" {
		return ui.Hex(cfg.Wallpaper.Seed)
	}
	if cfg.StaticColor != "" {
		return ui.Hex(cfg.StaticColor)
	}
	return accentSeed(cfg.Accent)
}

// currentVariant maps the configured algorithm to the palette variant used by
// every generated scheme.
func (a *App) currentVariant() m3.Variant {
	v, ok := m3.ParseVariant(string(a.config().Algorithm))
	if !ok {
		return m3.VariantTonalSpot
	}
	return v
}

// applyThemeSource tells MyGo which appearance to use for native chrome and
// asks the desktop to adopt the matching system colour scheme. The latter is
// best effort: niri sessions rarely ship the GNOME settings schema.
func (a *App) applyThemeSource() {
	a.mu.RLock()
	light := !a.dark
	a.mu.RUnlock()
	if light {
		mygo.Theme.SetSource(mygo.ThemeLight)
	} else {
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	go syncSystemColorScheme(light)
}

// syncSystemColorScheme sets the freedesktop-facing colour scheme when the
// desktop provides the GNOME settings schema. Missing tools or schemas are
// normal and stay silent.
func syncSystemColorScheme(light bool) {
	scheme := "prefer-dark"
	if light {
		scheme = "prefer-light"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gsettings", "set", "org.gnome.desktop.interface", "color-scheme", scheme)
	cmd.WaitDelay = 500 * time.Millisecond
	_ = cmd.Run()
}

// refreshDark recomputes the cached palette mode. Following the system reads
// MyGo's current appearance; explicit modes are authoritative.
func (a *App) refreshDark() {
	dark := a.effectiveDark()
	a.mu.Lock()
	a.dark = dark
	a.mu.Unlock()
	a.refreshTheme()
}

// effectiveDark resolves manual mode directly and automatic mode from the
// current wallpaper. An unknown or missing wallpaper falls back to the saved
// theme instead of guessing.
func (a *App) effectiveDark() bool {
	a.mu.RLock()
	cfg := a.cfg
	art := a.wpCurrent
	a.mu.RUnlock()
	if cfg.ThemeMode == settings.ThemeModeAuto {
		if tone := art.Tone(); tone != wallpaper.ToneUnknown {
			return tone == wallpaper.ToneDark
		}
	}
	return cfg.Theme != settings.ThemeLight
}

// clockOptionsFor turns the clock preferences of one widget instance into the
// options the clock formatter expects.
func clockOptionsFor(c settings.Clock) shell.ClockOptions {
	return shell.ClockOptions{
		Use24h:      c.Use24h,
		ShowSeconds: c.Seconds,
		ShowDate:    c.Date,
	}
}

// settingsPath is the configuration path shown in the settings window, with the home
// directory shortened to ~.
func settingsPath() string {
	p, err := settings.Path()
	if err != nil {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(p, home+string(os.PathSeparator)); ok {
			return "~" + string(os.PathSeparator) + rest
		}
	}
	return p
}
