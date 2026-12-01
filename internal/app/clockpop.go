package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// clockPopState is the live state of the popup that a clock widget opens
// when it pops out of the bar. The window is created once and hidden between
// uses, so the popup opens without a delay.
type clockPopState struct {
	win *mygo.Window
	// open tells whether the popup is on screen.
	open bool
	// bar and widget name the clock widget the popup shows.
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
}

// The size of the popup card in DIP.
const (
	clockPopWidth  = 320
	clockPopHeight = 168
)

// createClockPopWindow builds the hidden popup surface. It is called once
// from Start, so a clock widget that pops out opens its window right away.
func (a *App) createClockPopWindow() {
	a.mu.Lock()
	if a.clockPop.win != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	w := a.overlayHidden("lintel-clock", a.displayBounds(), a.clockPopView)

	a.mu.Lock()
	a.clockPop.win = w
	a.mu.Unlock()
}

// clockAnim returns the spring of the clock popup.
func (a *App) clockAnim() *popAnim {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.clockPop.anim
}

// clockPopWindow returns the popup window, if it has been created.
func (a *App) clockPopWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.clockPop.win
}

// showClockPop opens the popup of one clock widget. The clock in the popup
// follows the preferences of that widget.
func (a *App) showClockPop(c *ui.Context, barID, widgetID string) {
	w := a.clockPopWindow()
	if w == nil {
		return
	}
	anchor, anchorSet := a.widgetAnchor(c, barID, widgetID)
	a.hideControlPop()
	a.mu.Lock()
	a.clockPop.open = true
	a.clockPop.bar = barID
	a.clockPop.widget = widgetID
	a.clockPop.anchor = anchor
	a.clockPop.anchorSet = anchorSet
	a.mu.Unlock()
	a.clockAnim().open()

	a.placeClockPop()
	w.Show()
	// The blur has to go on after Show: only then does the widget have a
	// Wayland surface the compositor can attach the effect to. The region
	// is part of the next commit, so the frosted card is there from the
	// first frame while the entrance animates the content inside it.
	if a.blurEnabled() {
		a.blurClockPop(true)
	}
	a.invalidate(w)
}

// hideClockPop closes the popup. The card leaves on its spring first, and
// the surface hides itself once it has come to rest. It is safe to call
// when the popup is already closed.
func (a *App) hideClockPop() {
	w := a.clockPopWindow()
	a.mu.Lock()
	open := a.clockPop.open
	a.clockPop.open = false
	a.mu.Unlock()
	if w == nil || !open {
		return
	}
	// Take the blur off before the card starts to shrink, so the background
	// behind it is sharp for the whole exit.
	mygo.RunOnMain(func() { a.clockPop.blur.sync(w, false, 0, 0, 0, 0, 0) })
	a.clockAnim().close()
	a.invalidate(w)
}

// hideClockPopWindow puts the popup surface away once its card has left.
func (a *App) hideClockPopWindow() {
	w := a.clockPopWindow()
	if w == nil {
		return
	}
	w.Update(func() {
		a.clockPop.blur.sync(w, false, 0, 0, 0, 0, 0)
		w.Hide()
	})
}

// placeClockPop moves the popup to the overlay layer and puts the card next
// to its clock widget.
func (a *App) placeClockPop() {
	w := a.clockPopWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	mygo.RunOnMain(func() {
		if err := p.placePopup(w.NativeHandle(), "lintel-clock", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, bounds); err != nil {
			logx.Warnf("lintel: 时钟浮窗层级: %v", err)
		}
	})
}

// clockPopView draws the popup: the time of the widget in a large font, its
// date below it. A click on the card closes the popup again.
func (a *App) clockPopView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	a.mu.RLock()
	barID, widgetID := a.clockPop.bar, a.clockPop.widget
	anchor, anchorSet := a.clockPop.anchor, a.clockPop.anchorSet
	a.mu.RUnlock()

	cfg := settings.WidgetConfig{}
	section := settings.SectionCenter
	if _, w, ok := a.widgetInstance(barID, widgetID); ok {
		cfg = w.Config
		section = w.Section
	}
	clock := shell.FormatClockWith(a.clockNow(), clockOptionsFor(cfg.Clock))

	bounds := a.displayBounds()
	r := a.popupRectAt(barID, section, anchor, anchorSet, clockPopWidth, clockPopHeight)
	root := ui.Box(c).Fill()
	root.Children(func() {
		backdrop := ui.Box(c).Fill().Background(ui.Transparent)
		backdrop.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
				a.hideClockPop()
				return true
			}
			return false
		})
	})

	root.Children(func() {
		card := components.PopupCard(c, th, components.PopupSpec{
			Width:    float32(clockPopWidth),
			Height:   float32(clockPopHeight),
			Absolute: true,
			X:        float32(r.X - bounds.X),
			Y:        float32(r.Y - bounds.Y),
			Radius:   m3.ShapeXXL,
			Padding:  24,
			Alpha:    a.blurAlpha(255),
			Center:   true,
		})
		card.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
				a.hideClockPop()
				return true
			}
			return false
		})
		card.Children(func() {
			col := ui.Column(c).Gap(4).AlignItems(ui.Center).Key(popAnimKey)
			progress, gone := a.clockAnim().progress(col, th.Motion.Spatial)
			if gone {
				a.hideClockPopWindow()
			}
			if gone || a.clockAnim().closing() {
				// The card leaves on its spring; the content stays solid
				// while it shrinks with the card.
				popPlace(card, progress)
			} else {
				popContent(col, progress)
			}
			col.Children(func() {
				row := ui.Row(c).Gap(8).AlignItems(ui.Baseline)
				row.Children(func() {
					th.Emphasized(c, clock.HourMinute, m3.DisplayLarge, th.Scheme.OnSurface).
						FontFeatures("tnum")
					if clock.Period != "" {
						th.TextColor(c, clock.Period, m3.TitleMedium, th.Scheme.OnSurfaceVariant)
					}
					if clock.Seconds != "" {
						th.TextColor(c, clock.Seconds, m3.TitleLarge, th.Scheme.Primary).
							FontWeight(600).
							FontFeatures("tnum")
					}
				})
				date := clock.MonthDay
				if clock.Weekday != "" {
					if date != "" {
						date += " · "
					}
					date += clock.Weekday
				}
				if date != "" {
					th.TextColor(c, date, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
				}
			})
		})
	})
	return root
}
