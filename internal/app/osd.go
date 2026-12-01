package app

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/osd"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// The size and edge gap of the on-screen display, in DIP.
const (
	osdWidth   = 320
	osdHeight  = 88
	osdEdgeGap = 16
)

// osdState is the live state of the on-screen display. The window is created
// with the other overlays and hidden between events.
type osdState struct {
	win *mygo.Window
	// open tells whether the card is on screen.
	open bool
	// event is the value the card shows.
	event osd.Event
	// gen invalidates the hide timer of an older event.
	gen int
	// timer hides the card after the configured duration.
	timer *time.Timer
	// workspace is the last focused workspace index. It is kept here so a
	// switch can be told apart from the first snapshot, which never shows.
	workspace int
}

// createOSDWindow builds the hidden display surface.
func (a *App) createOSDWindow() {
	a.mu.Lock()
	if a.osd.win != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	w := a.overlayHidden("lintel-osd", a.displayBounds(), a.osdView)

	a.mu.Lock()
	a.osd.win = w
	a.mu.Unlock()
}

func (a *App) osdWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.osd.win
}

// reconfigureOSD starts the watchers the current settings ask for and stops
// the ones that are no longer needed. It is called at start and after every
// settings change; the key makes repeated calls free.
func (a *App) reconfigureOSD() {
	cfg := a.config().OSD
	key := fmt.Sprintf("%v|%v|%v|%v|%v", cfg.IsEnabled(), cfg.IsVolume(), cfg.IsBrightness(), cfg.IsInputMethod(), cfg.IsWorkspace())

	a.mu.Lock()
	if key == a.osdWatchKey {
		a.mu.Unlock()
		return
	}
	a.osdWatchKey = key
	old := a.osdWatcherCancel
	a.osdWatcherCancel = nil
	a.mu.Unlock()

	if old != nil {
		old()
	}
	if !cfg.IsEnabled() {
		a.hideOSD(a.osd.gen)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.osdWatcherCancel = cancel
	a.mu.Unlock()

	if cfg.IsVolume() {
		go osd.WatchVolume(ctx, 300*time.Millisecond, a.osdEvent)
	}
	if cfg.IsBrightness() {
		go osd.WatchBrightness(ctx, 500*time.Millisecond, a.osdEvent)
	}
	if cfg.IsInputMethod() {
		go osd.WatchInputMethod(ctx, 500*time.Millisecond, a.osdEvent)
	}
	if cfg.IsWorkspace() {
		// Seed the current workspace so enabling the OSD does not pop up
		// for a change that happened before it was enabled.
		if ws, ok := a.niriSnapshot().FocusedWorkspace(); ok {
			a.mu.Lock()
			a.osd.workspace = ws.Idx
			a.mu.Unlock()
		}
	}
}

// osdEvent receives a watcher event off the UI thread and shows it on the
// main thread.
func (a *App) osdEvent(ev osd.Event) {
	cfg := a.config().OSD
	if !cfg.IsEnabled() {
		return
	}
	switch ev.Kind {
	case osd.KindVolume:
		if !cfg.IsVolume() {
			return
		}
	case osd.KindBrightness:
		if !cfg.IsBrightness() {
			return
		}
	case osd.KindInputMethod:
		if !cfg.IsInputMethod() {
			return
		}
	}
	mygo.RunOnMain(func() { a.showOSD(ev) })
}

// osdWorkspaceChanged compares the focused workspace with the last one and
// shows the display when it changed. It runs on the UI thread.
func (a *App) osdWorkspaceChanged() {
	cfg := a.config().OSD
	if !cfg.IsEnabled() || !cfg.IsWorkspace() {
		return
	}
	snap := a.niriSnapshot()
	ws, ok := snap.FocusedWorkspace()
	if !ok {
		return
	}
	a.mu.Lock()
	last := a.osd.workspace
	a.osd.workspace = ws.Idx
	a.mu.Unlock()
	if last == 0 || last == ws.Idx {
		return
	}
	a.showOSD(osd.Event{Kind: osd.KindWorkspace, Value: ws.Idx})
}

// showOSD puts one value on screen and restarts the hide timer.
func (a *App) showOSD(ev osd.Event) {
	cfg := a.config().OSD
	if !cfg.IsEnabled() {
		return
	}
	w := a.osdWindow()
	if w == nil {
		a.createOSDWindow()
		w = a.osdWindow()
		if w == nil {
			return
		}
	}
	duration := time.Duration(cfg.Duration) * time.Second
	a.mu.Lock()
	a.osd.gen++
	gen := a.osd.gen
	a.osd.event = ev
	a.osd.open = true
	if a.osd.timer != nil {
		a.osd.timer.Stop()
	}
	a.osd.timer = time.AfterFunc(duration, func() {
		mygo.RunOnMain(func() { a.hideOSD(gen) })
	})
	a.mu.Unlock()

	a.placeOSD()
	w.Show()
	a.invalidate(w)
}

// hideOSD hides the card unless a newer event has taken over.
func (a *App) hideOSD(gen int) {
	a.mu.Lock()
	if gen != a.osd.gen || !a.osd.open {
		a.mu.Unlock()
		return
	}
	a.osd.open = false
	w := a.osd.win
	a.mu.Unlock()
	if w != nil {
		w.Hide()
	}
}

// placeOSD anchors the display at its configured corner.
func (a *App) placeOSD() {
	w := a.osdWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	rect := a.osdRect(bounds, a.config().OSD.Position)
	mygo.RunOnMain(func() {
		if err := p.placeZone(w.NativeHandle(), "lintel-osd", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, rect); err != nil {
			logx.Warnf("lintel: 屏上显示层级: %v", err)
		}
	})
}

// osdRect places the card while keeping clear of the bars on that edge.
func (a *App) osdRect(bounds shell.Rect, position string) shell.Rect {
	left := a.barExtent(shell.SideLeft)
	right := a.barExtent(shell.SideRight)
	top := a.barExtent(shell.SideTop)
	bottom := a.barExtent(shell.SideBottom)

	x := bounds.W - osdWidth - osdEdgeGap - right
	y := (bounds.H - osdHeight) / 2
	switch position {
	case settings.OSDPosRightTop:
		y = osdEdgeGap + top
	case settings.OSDPosRightBottom:
		y = bounds.H - osdHeight - osdEdgeGap - bottom
	case settings.OSDPosLeftTop:
		x = osdEdgeGap + left
		y = osdEdgeGap + top
	case settings.OSDPosLeftMiddle:
		x = osdEdgeGap + left
	case settings.OSDPosLeftBottom:
		x = osdEdgeGap + left
		y = bounds.H - osdHeight - osdEdgeGap - bottom
	case settings.OSDPosTopCenter:
		x = (bounds.W - osdWidth) / 2
		y = osdEdgeGap + top
	default:
		x = bounds.W - osdWidth - osdEdgeGap - right
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x+osdWidth > bounds.W {
		x = bounds.W - osdWidth
	}
	if y+osdHeight > bounds.H {
		y = bounds.H - osdHeight
	}
	return shell.Rect{X: bounds.X + x, Y: bounds.Y + y, W: osdWidth, H: osdHeight}
}

// barExtent is the space the enabled bars take on one edge, including their
// offsets.
func (a *App) barExtent(side shell.BarSide) int {
	bars := a.config().Bars
	total := 0
	for _, b := range bars {
		if !b.IsEnabled() || string(b.Position) != string(side) {
			continue
		}
		total += b.BarWidth() + b.Offset
	}
	return total
}

// osdView draws the card: an icon, the name of the value and the value
// itself, with a progress bar for the two percentages.
func (a *App) osdView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	a.mu.RLock()
	ev := a.osd.event
	a.mu.RUnlock()

	title, value, icon := osdText(ev)
	card := components.PopupCard(c, th, components.PopupSpec{
		Radius:      m3.ShapeXL,
		Padding:     16,
		Alpha:       255,
		BorderWidth: 1,
		BorderColor: th.Scheme.OutlineVariant,
		ShadowY:     4,
		ShadowBlur:  18,
		ShadowColor: m3.WithAlpha(th.Scheme.Shadow, 40),
	})
	card.Children(func() {
		col := ui.Column(c).Fill().Gap(10)
		col.Children(func() {
			row := ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center)
			row.Children(func() {
				icons.El(c, icon, 26, th.Scheme.Primary)
				ui.Column(c).Gap(2).Children(func() {
					th.Muted(c, title, m3.LabelMedium).SingleLine()
					th.Text(c, value, m3.TitleLarge).SingleLine()
				})
			})
			if ev.Kind == osd.KindVolume || ev.Kind == osd.KindBrightness {
				a.osdProgressBar(c, th, float32(ev.Value)/100)
			}
		})
	})
	return card
}

// osdProgressBar fills the bar to frac.
func (a *App) osdProgressBar(c *ui.Context, th *m3.Theme, frac float32) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	bar := ui.Row(c).FillWidth().Height(6).Radius(m3.ShapeFull).
		Background(th.Scheme.SurfaceContainerHighest).Clip()
	bar.Children(func() {
		if frac <= 0 {
			return
		}
		ui.Box(c).Height(6).Grow(frac).Background(th.Scheme.Primary)
		if frac < 1 {
			ui.Box(c).Height(6).Grow(1 - frac)
		}
	})
}

// osdText is the title, value and icon of an event.
func osdText(ev osd.Event) (title, value, icon string) {
	switch ev.Kind {
	case osd.KindVolume:
		icon = "volume"
		if ev.Muted {
			icon = "volume-mute"
			return "音量", fmt.Sprintf("%d%% · 已静音", ev.Value), icon
		}
		return "音量", fmt.Sprintf("%d%%", ev.Value), icon
	case osd.KindBrightness:
		return "亮度", fmt.Sprintf("%d%%", ev.Value), "brightness"
	case osd.KindInputMethod:
		return "输入法", ev.Label, "keyboard"
	default:
		return "工作区", fmt.Sprintf("%d", ev.Value), "overview"
	}
}
