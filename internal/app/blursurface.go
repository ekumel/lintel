package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// popBlur remembers the blur region currently set on a floating card, so
// the view can follow the spring without asking the compositor for the same
// rectangle on every frame.
type popBlur struct {
	set bool
	x   int
	y   int
	w   int
	h   int
	r   int
}

// sync puts the blur on the card at its current visual rectangle, or takes
// it off. Passing a zero width or height clears the region, which is what
// the last frame of a close and the first frame of an open need.
func (p *popBlur) sync(w *mygo.Window, on bool, x, y, width, height, radius int) {
	if w == nil {
		p.set = false
		return
	}
	if !on || width <= 0 || height <= 0 {
		if p.set {
			blurClear(w.NativeHandle())
			p.set = false
		}
		return
	}
	if p.set && p.x == x && p.y == y && p.w == width && p.h == height && p.r == radius {
		return
	}
	blurSurfaceRounded(w.NativeHandle(), x, y, width, height, radius)
	p.set = true
	p.x, p.y, p.w, p.h, p.r = x, y, width, height, radius
}

// popBlurRect is the visual rectangle of a card at the given spring
// progress. The card is scaled around its centre, so the blur region has to
// grow and shrink around that same point.
func popBlurRect(x, y, width, height, radius int, progress float32) (int, int, int, int, int) {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	scale := popScale + (1-popScale)*progress
	w := int(math.Round(float64(width) * float64(scale)))
	h := int(math.Round(float64(height) * float64(scale)))
	cx := x + width/2
	cy := y + height/2
	r := int(math.Round(float64(radius) * float64(scale)))
	return cx - w/2, cy - h/2, w, h, r
}

// blurEnabled tells whether the interface should blur behind the bars, the
// popouts and the launcher. A compositor that does not know the protocol
// never blurs.
func (a *App) blurEnabled() bool {
	if !blurSupported() {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Blur
}

// setBlur turns the interface blur on or off and puts it on the surfaces
// right away.
func (a *App) setBlur(on bool) {
	a.updateSettings(func(s *settings.Settings) { s.Blur = on })
	a.applyBlur()
}

// applyBlur puts the blur on every surface that shows it, or takes it off.
func (a *App) applyBlur() {
	on := a.blurEnabled()
	a.mu.RLock()
	bars := make([]*barWindow, 0, len(a.bars))
	for _, bw := range a.bars {
		bars = append(bars, bw)
	}
	a.mu.RUnlock()

	for _, bw := range bars {
		if on {
			a.blurBar(bw)
		} else {
			x, y, w, h := barBlurRegion(bw)
			a.blurWindowCorners(bw.win, false, x, y, w, h, 0, 0, 0, 0)
		}
	}
	a.blurClockPop(on)
	a.blurControlPop(on)
	a.blurLauncher(on)
	a.blurDashboard(on)

	// The opacity of a surface changes with the blur, so every surface has
	// to be drawn again for the new setting to show.
	a.invalidateBars()
	a.invalidate(a.clockPopWindow())
	a.invalidate(a.controlPopWindow())
	a.invalidate(a.launcherWindow())
	a.invalidate(a.dashboardWindow())
	a.invalidate(a.settingsWindow())
}

// blurMaxAlpha is how opaque a surface may stay while the blur is on. The
// compositor draws the blur behind the surface, so the surface has to keep a
// little transparency for the blur to show through it.
const blurMaxAlpha = 216

// blurAlpha caps the opacity of a surface so that the compositor's blur can
// show through it. A surface the user made translucent keeps its own
// transparency.
func (a *App) blurAlpha(alpha uint8) uint8 {
	if !a.blurEnabled() || alpha <= blurMaxAlpha {
		return alpha
	}
	return blurMaxAlpha
}

// barBlurRegion is the part of a bar surface the bar itself covers. The room
// around it belongs to its shadow and stays sharp.
func barBlurRegion(bw *barWindow) (int, int, int, int) {
	if bw == nil {
		return 0, 0, 0, 0
	}
	return bw.bar.X - bw.rect.X, bw.bar.Y - bw.rect.Y, bw.bar.W, bw.bar.H
}

// barBlurRadii turns the bar's four corner radii into the order the blur
// region wants.
func (a *App) barBlurRadii(bw *barWindow) (int, int, int, int) {
	if bw == nil {
		return 0, 0, 0, 0
	}
	bar, ok := a.barConfig(bw.id)
	if !ok {
		return 0, 0, 0, 0
	}
	radii := barCornerRadii(bar)
	return int(math.Round(float64(radii[0]))), int(math.Round(float64(radii[1]))),
		int(math.Round(float64(radii[2]))), int(math.Round(float64(radii[3])))
}

// blurBar puts the blur behind one bar. The four corners follow the bar's
// own rounded shape instead of covering it with a rectangle.
func (a *App) blurBar(bw *barWindow) {
	if bw == nil {
		return
	}
	x, y, w, h := barBlurRegion(bw)
	if bw.hidden {
		a.blurWindowCorners(bw.win, false, x, y, w, h, 0, 0, 0, 0)
		return
	}
	// The compact surface wraps the widgets instead of filling the band,
	// so the measured rectangle is the part the bar actually covers.
	if bw.blurSet {
		x, y, w, h = bw.blurRect.X, bw.blurRect.Y, bw.blurRect.W, bw.blurRect.H
	}
	tl, tr, br, bl := a.barBlurRadii(bw)
	a.blurWindowCorners(bw.win, a.blurEnabled(), x, y, w, h, tl, tr, br, bl)
}

// measureBarBlur follows the committed bar surface. The packed layouts
// center a surface that is shorter than the bar's band, so blurring the whole
// band would leave a tinted rectangle above and below the widgets. The first
// frame has no committed rectangle yet; it keeps the band and asks for one
// more frame, which is enough for the handle to report the layout.
func (a *App) measureBarBlur(bw *barWindow, c *ui.Context) {
	if bw == nil || bw.hidden {
		return
	}
	r := bw.surface.Bounds(c)
	if r.W <= 0 || r.H <= 0 {
		if !bw.blurTried {
			bw.blurTried = true
			time.AfterFunc(32*time.Millisecond, func() {
				mygo.RunOnMain(a.invalidateBars)
			})
		}
		return
	}
	bw.blurTried = false
	rect := shell.Rect{X: int(r.X), Y: int(r.Y), W: int(r.W), H: int(r.H)}
	if bw.blurSet && bw.blurRect == rect {
		return
	}
	bw.blurSet = true
	bw.blurRect = rect
	tl, tr, br, bl := a.barBlurRadii(bw)
	a.blurWindowCorners(bw.win, a.blurEnabled(), rect.X, rect.Y, rect.W, rect.H, tl, tr, br, bl)
	// The measured rectangle comes from the committed frame, so a change in
	// the bar's content is one frame behind. One more frame lets the blur
	// settle on the layout the user is looking at.
	if !bw.blurTried {
		bw.blurTried = true
		time.AfterFunc(24*time.Millisecond, func() {
			mygo.RunOnMain(a.invalidateBars)
		})
	}
}

// blurClockPop puts the blur behind the clock popup's card. The popup
// surface covers the screen, so the card's offset inside it matters.
func (a *App) blurClockPop(on bool) {
	w := a.clockPopWindow()
	if w == nil {
		return
	}
	a.mu.RLock()
	open := a.clockPop.open
	barID, widgetID := a.clockPop.bar, a.clockPop.widget
	anchor, anchorSet := a.clockPop.anchor, a.clockPop.anchorSet
	a.mu.RUnlock()
	if !on || !open {
		a.clockPop.blur.sync(w, false, 0, 0, 0, 0, 0)
		return
	}
	bounds := a.displayBounds()
	r := a.popupCardRect(barID, widgetID, anchor, anchorSet, clockPopWidth, clockPopHeight)
	a.clockPop.blur.sync(w, true, r.X-bounds.X, r.Y-bounds.Y, clockPopWidth, clockPopHeight, 24)
}

// blurControlPop puts the blur behind the control-centre popup's card.
func (a *App) blurControlPop(on bool) {
	w := a.controlPopWindow()
	if w == nil {
		return
	}
	a.mu.RLock()
	open := a.controlPop.open
	barID, widgetID := a.controlPop.bar, a.controlPop.widget
	anchor, anchorSet := a.controlPop.anchor, a.controlPop.anchorSet
	a.mu.RUnlock()
	if !on || !open {
		a.controlPop.blur.sync(w, false, 0, 0, 0, 0, 0)
		return
	}
	bounds := a.displayBounds()
	r := a.popupCardRect(barID, widgetID, anchor, anchorSet, controlPopWidth, controlPopHeight)
	a.controlPop.blur.sync(w, true, r.X-bounds.X, r.Y-bounds.Y, controlPopWidth, controlPopHeight, 20)
}

// popupCardRect is where a widget's popup card sits on the screen.
func (a *App) popupCardRect(barID, widgetID string, anchor shell.Rect, anchorSet bool, width, height int) shell.Rect {
	section := settings.SectionCenter
	if _, w, ok := a.widgetInstance(barID, widgetID); ok {
		section = w.Section
	}
	return a.popupRectAt(barID, section, anchor, anchorSet, width, height)
}

// blurLauncher puts the blur behind the launcher card. The launcher surface
// covers the whole screen, so only the card itself is blurred.
func (a *App) blurLauncher(on bool) {
	w := a.launcherWindow()
	if w == nil {
		return
	}
	a.mu.RLock()
	open := a.launcher.open
	x, y, cw, ch := a.launcher.cardX, a.launcher.cardY, a.launcher.cardW, a.launcher.cardH
	a.mu.RUnlock()
	if !on || !open {
		a.launcher.blur.sync(w, false, 0, 0, 0, 0, 0)
		return
	}
	vx, vy, vw, vh, vr := popBlurRect(int(math.Round(float64(x))), int(math.Round(float64(y))),
		int(math.Round(float64(cw))), int(math.Round(float64(ch))), 28, 1)
	a.launcher.blur.sync(w, true, vx, vy, vw, vh, vr)
}

// blurDashboard puts the blur behind the dashboard card. The dashboard
// surface covers the whole screen, so only the card itself is blurred.
func (a *App) blurDashboard(on bool) {
	w := a.dashboardWindow()
	if w == nil {
		return
	}
	a.mu.RLock()
	open := a.dashboard.open
	x, y, cw, ch := a.dashboard.cardX, a.dashboard.cardY, a.dashboard.cardW, a.dashboard.cardH
	a.mu.RUnlock()
	if !on || !open {
		a.dashboard.blur.sync(w, false, 0, 0, 0, 0, 0)
		return
	}
	vx, vy, vw, vh, vr := popBlurRect(int(math.Round(float64(x))), int(math.Round(float64(y))),
		int(math.Round(float64(cw))), int(math.Round(float64(ch))), 28, 1)
	a.dashboard.blur.sync(w, true, vx, vy, vw, vh, vr)
}

// blurWindowCorners puts the blur on a window with a radius per corner. The
// radii are clockwise from the top left.
func (a *App) blurWindowCorners(w *mygo.Window, on bool, x, y, width, height, topLeft, topRight, bottomRight, bottomLeft int) {
	if w == nil || !blurSupported() {
		return
	}
	mygo.RunOnMain(func() {
		handle := w.NativeHandle()
		if handle == 0 {
			return
		}
		if !on || width <= 0 || height <= 0 {
			blurClear(handle)
			return
		}
		blurSurfaceCorners(handle, x, y, width, height, topLeft, topRight, bottomRight, bottomLeft)
	})
}
