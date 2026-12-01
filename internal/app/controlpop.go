package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
	"github.com/ekumel/lintel/internal/system"
)

// controlPopState is the live state of the control-centre popup. The window
// is created once and hidden between uses, so opening it has no delay.
type controlPopState struct {
	win  *mygo.Window
	open bool
	// bar and widget name the control widget the popup follows.
	bar    string
	widget string
	// anchor is the widget's screen rectangle when the popup opened. When
	// anchorSet is false the card falls back to the widget's bar section.
	anchor    shell.Rect
	anchorSet bool
	// anim is the spring of the card.
	anim *popAnim
	// blur is the region currently set on the card surface.
	blur popBlur
	// The sliders bind to these values, so they must outlive one build.
	brightness float64
	volume     float64
}

// The control-centre card is wider than it is tall: the header, two sliders,
// four status cards and a row of quick actions fit in two columns.
const (
	controlPopWidth  = 480
	controlPopHeight = 420
)

// createControlPopWindow builds the hidden control-centre surface once.
func (a *App) createControlPopWindow() {
	a.mu.Lock()
	if a.controlPop.win != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	bounds := a.displayBounds()
	w := a.overlayHidden("lintel-control", bounds, a.controlPopView)

	a.mu.Lock()
	a.controlPop.win = w
	a.mu.Unlock()
}

// controlAnim returns the spring of the control-centre popup.
func (a *App) controlAnim() *popAnim {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.controlPop.anim
}

func (a *App) controlPopWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.controlPop.win
}

// toggleControlPop opens the popup for the widget, or closes it when the
// same widget is already showing it.
func (a *App) toggleControlPop(c *ui.Context, barID, widgetID string) {
	a.mu.RLock()
	open := a.controlPop.open && a.controlPop.bar == barID && a.controlPop.widget == widgetID
	a.mu.RUnlock()
	if open {
		a.hideControlPop()
		return
	}
	a.showControlPop(c, barID, widgetID)
}

func (a *App) showControlPop(c *ui.Context, barID, widgetID string) {
	w := a.controlPopWindow()
	if w == nil {
		return
	}
	anchor, anchorSet := a.widgetAnchor(c, barID, widgetID)
	a.hideClockPop()
	sys := a.systemSnapshot()
	a.mu.Lock()
	a.controlPop.open = true
	a.controlPop.bar = barID
	a.controlPop.widget = widgetID
	a.controlPop.anchor = anchor
	a.controlPop.anchorSet = anchorSet
	a.controlPop.brightness = float64(sys.Brightness.Percent)
	a.controlPop.volume = float64(sys.Audio.Volume)
	a.mu.Unlock()
	a.controlAnim().open()

	a.placeControlPop()
	w.Show()
	// The blur has to go on after Show: only then does the widget have a
	// Wayland surface the compositor can attach the effect to. The region
	// is part of the next commit, so the frosted card is there from the
	// first frame while the entrance animates the content inside it.
	if a.blurEnabled() {
		a.blurControlPop(true)
	}
	a.invalidate(w)
}

func (a *App) hideControlPop() {
	w := a.controlPopWindow()
	a.mu.Lock()
	open := a.controlPop.open
	a.controlPop.open = false
	a.mu.Unlock()
	if w == nil || !open {
		return
	}
	// Take the blur off before the card starts to shrink.
	mygo.RunOnMain(func() { a.controlPop.blur.sync(w, false, 0, 0, 0, 0, 0) })
	a.controlAnim().close()
	a.invalidate(w)
}

// hideControlPopWindow puts the popup surface away once its card has left.
func (a *App) hideControlPopWindow() {
	w := a.controlPopWindow()
	if w == nil {
		return
	}
	w.Update(func() {
		a.controlPop.blur.sync(w, false, 0, 0, 0, 0, 0)
		w.Hide()
	})
}

// hideControlPopFor closes the popup when it shows the given widget. An
// empty widget ID matches any widget of the bar.
func (a *App) hideControlPopFor(barID, widgetID string) {
	a.mu.RLock()
	match := a.controlPop.open && a.controlPop.bar == barID &&
		(widgetID == "" || a.controlPop.widget == widgetID)
	a.mu.RUnlock()
	if match {
		a.hideControlPop()
	}
}

func (a *App) placeControlPop() {
	w := a.controlPopWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	mygo.RunOnMain(func() {
		if err := p.placePopup(w.NativeHandle(), "lintel-control", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, bounds); err != nil {
			logx.Warnf("lintel: 控制中心浮窗层级: %v", err)
		}
	})
}

// controlPopView draws the control centre. Every section is optional except
// the volume slider, so an instance can hide the parts it does not need.
func (a *App) controlPopView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	a.mu.RLock()
	barID, widgetID := a.controlPop.bar, a.controlPop.widget
	anchor, anchorSet := a.controlPop.anchor, a.controlPop.anchorSet
	a.mu.RUnlock()

	cfg := settings.WidgetConfig{}
	section := settings.SectionCenter
	if _, w, ok := a.widgetInstance(barID, widgetID); ok {
		cfg = w.Config
		section = w.Section
	}
	sys := a.systemSnapshot()

	bounds := a.displayBounds()
	r := a.popupRectAt(barID, section, anchor, anchorSet, controlPopWidth, controlPopHeight)
	root := ui.Box(c).Fill()
	root.Children(func() {
		backdrop := ui.Box(c).Fill().Background(ui.Transparent)
		backdrop.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
				a.hideControlPop()
				return true
			}
			return false
		})
	})

	root.Children(func() {
		card := components.PopupCard(c, th, components.PopupSpec{
			Width:       float32(controlPopWidth),
			Height:      float32(controlPopHeight),
			Absolute:    true,
			X:           float32(r.X - bounds.X),
			Y:           float32(r.Y - bounds.Y),
			Radius:      m3.ShapeXL,
			Padding:     16,
			Alpha:       a.blurAlpha(255),
			BorderWidth: 1,
			BorderColor: th.Scheme.OutlineVariant,
			ShadowY:     4,
			ShadowBlur:  18,
			ShadowColor: m3.WithAlpha(th.Scheme.Shadow, 40),
		})

		card.Children(func() {
			col := ui.Column(c).Fill().Gap(10).Key(popAnimKey)
			progress, gone := a.controlAnim().progress(col, th.Motion.Spatial)
			if gone {
				a.hideControlPopWindow()
			}
			if gone || a.controlAnim().closing() {
				popPlace(card, progress)
			} else {
				popContent(col, progress)
			}
			col.Children(func() {
				a.controlHeader(c, th, sys)
				if !cfg.Control.HideBrightness {
					a.controlSlider(c, th, "brightness", "亮度", &a.controlPop.brightness, "%", func(value float64) {
						a.setBrightness(int(value))
					})
				}
				a.controlSlider(c, th, "volume", "音量", &a.controlPop.volume, "%", func(value float64) {
					a.setVolume(int(value))
				})
				a.controlStatusRow(c, th, sys)
				a.controlAudioRow(c, th, sys, cfg.Control.HideInput)
				if !cfg.Control.HideQuick {
					a.controlQuickRow(c, th)
				}
			})
		})
	})
	return root
}

// controlHeader shows the user, the session uptime and the three session
// actions of the card.
func (a *App) controlHeader(c *ui.Context, th *m3.Theme, sys system.Snapshot) {
	name := os.Getenv("USER")
	if name == "" {
		name = "用户"
	}
	initial := "?"
	if runes := []rune(name); len(runes) > 0 {
		initial = strings.ToUpper(string(runes[0]))
	}

	row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center)
	row.Children(func() {
		avatar := ui.Box(c).
			Width(40).Height(40).
			Radius(m3.ShapeFull).
			Background(th.Scheme.PrimaryContainer).
			AlignItems(ui.Center).
			Justify(ui.Center)
		avatar.Children(func() {
			th.TextColor(c, initial, m3.TitleMedium, th.Scheme.OnPrimaryContainer).FontWeight(600)
		})

		col := ui.Column(c).Gap(1)
		col.Children(func() {
			th.TextColor(c, name, m3.BodyLarge, th.Scheme.OnSurface).FontWeight(600).SingleLine()
			th.TextColor(c, "已运行 "+formatUptime(sys.Uptime), m3.BodySmall, th.Scheme.OnSurfaceVariant).SingleLine()
		})
		ui.Spacer(c).Grow(1)
		a.controlIconButton(c, th, "settings", "设置", false, func() {
			a.hideControlPop()
			a.showSettings()
		})
		a.controlIconButton(c, th, "lock", "锁定", false, func() {
			a.hideControlPop()
			a.lockSession()
		})
		a.controlIconButton(c, th, "power", "关机（再点一次确认）", a.armed(), func() {
			a.power()
		})
	})
}

// controlIconButton is the compact icon target of the popup header.
func (a *App) controlIconButton(c *ui.Context, th *m3.Theme, icon, label string, active bool, onClick func()) ui.Element {
	return m3.IconButtonSized(c, th, icon, label, 34, 18, active, onClick)
}

// controlSlider binds one slider of the popup to a stable value.
func (a *App) controlSlider(c *ui.Context, th *m3.Theme, icon, label string, value *float64, unit string, apply func(float64)) {
	row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center)
	row.Children(func() {
		icons.El(c, icon, 18, th.Scheme.OnSurfaceVariant)
		box := ui.Box(c).Grow(1).Height(40)
		box.Children(func() {
			_, changed := m3.Slider(c, th, value, 0, 100, 1, label)
			if changed {
				apply(*value)
			}
		})
		th.TextColor(c, fmt.Sprintf("%.0f%s", *value, unit), m3.LabelMedium, th.Scheme.OnSurface).
			FontFeatures("tnum").
			Width(36).
			TextAlign(ui.End)
	})
}

// controlStatusRow is the pair of network and Bluetooth cards.
func (a *App) controlStatusRow(c *ui.Context, th *m3.Theme, sys system.Snapshot) {
	row := ui.Row(c).FillWidth().Gap(10)
	row.Children(func() {
		a.controlStatusCard(c, th, wifiIcon(sys), "网络", wifiDetail(sys), sys.Wifi.Enabled, func() {
			a.toggleWifi()
		})
		a.controlStatusCard(c, th, btIcon(sys), "蓝牙", btDetail(sys), sys.Bluetooth.Powered, func() {
			a.toggleBluetooth()
		})
	})
}

func (a *App) controlStatusCard(c *ui.Context, th *m3.Theme, icon, title, detail string, on bool, onClick func()) ui.Element {
	bg := th.Scheme.SurfaceContainer
	if on {
		bg = th.Scheme.SurfaceContainerHighest
	}
	card := ui.Box(c).
		Grow(1).
		Padding(12).
		Radius(m3.ShapeL).
		Background(bg).
		Transition(th.ColorTransition())
	card.Children(func() {
		row := ui.Row(c).Gap(10).AlignItems(ui.Center)
		row.Children(func() {
			icons.El(c, icon, 20, th.Scheme.OnSurfaceVariant)
			col := ui.Column(c).Gap(1)
			col.Children(func() {
				th.TextColor(c, title, m3.LabelLarge, th.Scheme.OnSurface).SingleLine()
				th.TextColor(c, detail, m3.BodySmall, th.Scheme.OnSurfaceVariant).SingleLine()
			})
		})
	})
	if onClick != nil {
		card = card.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
				onClick()
				return true
			}
			return false
		})
	}
	return card
}

// controlAudioRow shows the default output and source. The wheel and a click
// work on each card, so the input volume is reachable without opening a
// mixer.
func (a *App) controlAudioRow(c *ui.Context, th *m3.Theme, sys system.Snapshot, hideInput bool) {
	row := ui.Row(c).FillWidth().Gap(10)
	row.Children(func() {
		a.controlAudioCard(c, th, "volume", audioName(sys.Audio.SinkName, "默认输出"), sys.Audio.Volume, sys.Audio.Muted, func() {
			a.toggleMute()
		}, func(delta int) {
			a.adjustVolume(delta)
		})
		if hideInput {
			return
		}
		name := audioName(sys.Audio.SourceName, "默认输入")
		if !sys.Audio.SourceKnown {
			name = "无输入设备"
		}
		a.controlAudioCard(c, th, "mic", name, sys.Audio.SourceVolume, sys.Audio.SourceMuted, func() {
			a.toggleSourceMute()
		}, func(delta int) {
			a.adjustSourceVolume(delta)
		})
	})
}

func (a *App) controlAudioCard(c *ui.Context, th *m3.Theme, icon, name string, volume int, muted bool, toggle func(), scroll func(int)) ui.Element {
	if muted {
		icon = "volume-mute"
	}
	detail := fmt.Sprintf("%d%%", volume)
	if muted {
		detail += " · 已静音"
	}
	card := ui.Box(c).
		Grow(1).
		Padding(12).
		Radius(m3.ShapeL).
		Background(th.Scheme.SurfaceContainer).
		Transition(th.ColorTransition())
	card.Children(func() {
		row := ui.Row(c).Gap(10).AlignItems(ui.Center)
		row.Children(func() {
			icons.El(c, icon, 20, th.Scheme.OnSurfaceVariant)
			col := ui.Column(c).Gap(1)
			col.Children(func() {
				th.TextColor(c, name, m3.LabelLarge, th.Scheme.OnSurface).SingleLine()
				th.TextColor(c, detail, m3.BodySmall, th.Scheme.OnSurfaceVariant).SingleLine()
			})
		})
	})
	card = card.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				toggle()
				return true
			}
		case ui.InputScroll:
			if ev.DY != 0 && !ev.Momentum {
				if ev.DY < 0 {
					scroll(5)
				} else {
					scroll(-5)
				}
				return true
			}
		}
		return false
	})
	return card
}

// controlQuickRow is the four actions at the foot of the card.
func (a *App) controlQuickRow(c *ui.Context, th *m3.Theme) {
	row := ui.Row(c).FillWidth().Gap(8)
	row.Children(func() {
		a.controlQuickButton(c, th, "moon", "深色模式", a.effectiveDark(), func() {
			a.toggleDarkTheme()
		}, false)
		a.controlQuickButton(c, th, "coffee", "咖啡因", a.caffeineActive(), func() {
			a.toggleCaffeine()
		}, !a.caffeineOK)
		a.controlQuickButton(c, th, "lock", "锁屏", false, func() {
			a.hideControlPop()
			a.lockSession()
		}, false)
		a.controlQuickButton(c, th, "screenshot", "截图", false, func() {
			a.screenshot()
		}, false)
	})
}

func (a *App) controlQuickButton(c *ui.Context, th *m3.Theme, icon, label string, active bool, onClick func(), disabled bool) {
	bg := th.Scheme.SurfaceContainer
	fg := th.Scheme.OnSurface
	if active {
		bg = th.Scheme.PrimaryContainer
		fg = th.Scheme.OnPrimaryContainer
	}
	if disabled {
		fg = th.Scheme.OnSurfaceVariant
	}
	b := ui.ButtonBase(c).
		Grow(1).
		Height(48).
		Radius(m3.ShapeL).
		Background(bg).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(label).
		Transition(th.ColorTransition())
	if disabled {
		b = b.Disabled(true)
	} else {
		b = b.OnClick(onClick)
	}
	b.Children(func() {
		icons.El(c, icon, 20, fg)
	})
}

func wifiDetail(sys system.Snapshot) string {
	if !sys.Wifi.Known {
		return "不可用"
	}
	if !sys.Wifi.Enabled {
		return "已关闭"
	}
	if sys.Wifi.SSID != "" {
		return sys.Wifi.SSID
	}
	return "已连接"
}

func btDetail(sys system.Snapshot) string {
	if !sys.Bluetooth.Known {
		return "无适配器"
	}
	if !sys.Bluetooth.Powered {
		return "已关闭"
	}
	if sys.Bluetooth.Name != "" {
		return sys.Bluetooth.Name
	}
	return "已连接"
}

func audioName(name, fallback string) string {
	if name != "" {
		return name
	}
	return fallback
}

// formatUptime turns the kernel uptime into a compact session label.
func formatUptime(d time.Duration) string {
	if d < time.Minute {
		return "刚刚"
	}
	d = d.Round(time.Minute)
	days := d / (24 * time.Hour)
	d -= days * 24 * time.Hour
	hours := d / time.Hour
	d -= hours * time.Hour
	mins := d / time.Minute
	switch {
	case days > 0:
		return fmt.Sprintf("%d 天 %d 小时", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d 小时 %d 分钟", hours, mins)
	default:
		return fmt.Sprintf("%d 分钟", mins)
	}
}

// setBrightness applies the brightness slider without letting quick drags
// pile up commands.
func (a *App) setBrightness(percent int) {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys == nil {
		return
	}
	go func() {
		a.brightnessMu.Lock()
		defer a.brightnessMu.Unlock()
		sys.SetBrightness(percent)
	}()
}

// adjustSourceVolume moves the default source volume by delta percent.
func (a *App) adjustSourceVolume(delta int) {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys == nil {
		return
	}
	go func() {
		a.volumeMu.Lock()
		defer a.volumeMu.Unlock()
		sys.SetSourceVolume(sys.Snapshot().Audio.SourceVolume + delta)
	}()
}

func (a *App) toggleSourceMute() {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys == nil || !sys.Snapshot().Audio.SourceKnown {
		return
	}
	go sys.ToggleSourceMute()
}

// setVolume applies an absolute sink volume, so a dragged slider cannot
// overshoot by queueing relative steps.
func (a *App) setVolume(percent int) {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys == nil {
		return
	}
	go func() {
		a.volumeMu.Lock()
		defer a.volumeMu.Unlock()
		sys.SetVolume(percent)
	}()
}

// toggleDarkTheme flips between the light and the dark scheme. It becomes an
// explicit override, the same as choosing a theme in the settings window.
func (a *App) toggleDarkTheme() {
	if a.effectiveDark() {
		a.setTheme(settings.ThemeLight)
	} else {
		a.setTheme(settings.ThemeDark)
	}
}

// caffeineActive reports whether the caffeine inhibitor is running.
func (a *App) caffeineActive() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.caffeine
}

// toggleCaffeine keeps the session awake with a systemd inhibitor, or stops
// the inhibitor that is already running. The inhibitor owns a sleeping child;
// canceling the context ends both.
func (a *App) toggleCaffeine() {
	a.mu.Lock()
	if !a.caffeineOK {
		a.mu.Unlock()
		return
	}
	if a.caffeine {
		cancel := a.caffeineCancel
		a.caffeine = false
		a.caffeineCancel = nil
		a.caffeineProc = nil
		a.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		a.invalidate(a.controlPopWindow())
		return
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	child, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(child, "systemd-inhibit",
		"--what=idle:sleep", "--who=lintel", "--why=保持唤醒", "--mode=block",
		"sleep", "86400")
	if err := cmd.Start(); err != nil {
		cancel()
		a.mu.Unlock()
		logx.Warnf("lintel: caffeine: %v", err)
		return
	}
	a.caffeine = true
	a.caffeineCancel = cancel
	a.caffeineProc = cmd
	a.mu.Unlock()
	a.invalidate(a.controlPopWindow())

	go func() {
		_ = cmd.Wait()
		a.mu.Lock()
		if a.caffeineProc == cmd {
			a.caffeine = false
			a.caffeineProc = nil
			a.caffeineCancel = nil
		}
		a.mu.Unlock()
		a.invalidate(a.controlPopWindow())
	}()
}
