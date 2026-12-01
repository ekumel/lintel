package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// screenCornerMask is a square whose filled part is the sliver between the
// square's corner and a quarter circle of the same size. Hiding the sliver
// in each corner of the output rounds the screen; the icon is rotated for
// the other three corners.
var screenCornerMask = ui.MustParseSVG([]byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M0 0 L24 0 A24 24 0 0 0 0 24 Z"/></svg>`))

// screenCornerNamespace is the layer-shell namespace of the corner masks.
const screenCornerNamespace = "lintel-corners"

// cornerWindow is one output's rounded-corner mask. It covers the whole
// output on the overlay layer and ignores the mouse, so it never takes a
// click away from a bar, a popup or the launcher.
type cornerWindow struct {
	win    *mygo.Window
	bounds shell.Rect
}

// setScreenRadius applies the rounded-screen size to every output.
func (a *App) setScreenRadius(radius int) {
	a.updateSettings(func(s *settings.Settings) {
		s.Appearance.ScreenRadius = radius
	})
	a.syncScreenCorners()
	a.invalidate(a.settingsWindow())
}

// screenRadius returns the rounded-screen size from the appearance settings.
func (a *App) screenRadius() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Appearance.ScreenRadius
}

// syncScreenCorners creates, moves or removes the corner masks so every
// output shows the radius from the appearance settings. A radius of zero
// removes the masks instead of drawing transparent ones.
func (a *App) syncScreenCorners() {
	radius := a.screenRadius()
	p := a.wallpaperPromoter()
	if radius <= 0 || p == nil {
		a.closeScreenCorners(nil)
		return
	}
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return
	}

	seen := make(map[int64]bool, len(displays))
	for _, d := range displays {
		b := d.Bounds
		if b.Width <= 0 || b.Height <= 0 {
			continue
		}
		seen[d.ID] = true

		a.mu.RLock()
		cw := a.corners[d.ID]
		a.mu.RUnlock()
		if cw == nil {
			cw = &cornerWindow{bounds: shell.Rect{X: b.X, Y: b.Y, W: b.Width, H: b.Height}}
			w := mygo.NewWindow(mygo.WindowOptions{
				Title:             screenCornerNamespace,
				Hidden:            true,
				Frameless:         true,
				Transparent:       true,
				AlwaysOnTop:       true,
				SkipTaskbar:       true,
				IgnoreMouseEvents: true,
				DisableResize:     true,
				DisableMove:       true,
				DisableMinimize:   true,
				DisableMaximize:   true,
				DisableClose:      true,
				DisableShadow:     true,
				X:                 b.X,
				Y:                 b.Y,
				Width:             b.Width,
				Height:            b.Height,
				Content: ui.View(func(c *ui.Context) {
					c.Root().Children(func() {
						a.cornerMasks(c)
					})
					c.Root().Background(ui.Transparent)
				}),
			})
			cw.win = w
			a.mu.Lock()
			if a.corners == nil {
				a.corners = make(map[int64]*cornerWindow)
			}
			a.corners[d.ID] = cw
			a.mu.Unlock()

			bounds := b
			mygo.RunOnMain(func() {
				if err := p.placeOverlay(w.NativeHandle(), screenCornerNamespace, bounds,
					shell.Rect{W: bounds.Width, H: bounds.Height}, layerKeyboardNone); err != nil {
					logx.Warnf("lintel: 屏幕圆角: %v", err)
				}
			})
			w.ShowInactive()
			continue
		}

		if cw.bounds != (shell.Rect{X: b.X, Y: b.Y, W: b.Width, H: b.Height}) {
			cw.bounds = shell.Rect{X: b.X, Y: b.Y, W: b.Width, H: b.Height}
			bounds := b
			w := cw.win
			mygo.RunOnMain(func() {
				if err := p.placeOverlay(w.NativeHandle(), screenCornerNamespace, bounds,
					shell.Rect{W: bounds.Width, H: bounds.Height}, layerKeyboardNone); err != nil {
					logx.Warnf("lintel: 屏幕圆角: %v", err)
				}
			})
		}
		cw.win.Invalidate()
	}

	a.closeScreenCorners(seen)
}

// closeScreenCorners destroys the masks of the displays not in keep, or all
// of them when keep is nil.
func (a *App) closeScreenCorners(keep map[int64]bool) {
	a.mu.Lock()
	var gone []*mygo.Window
	for id, cw := range a.corners {
		if keep != nil && keep[id] {
			continue
		}
		gone = append(gone, cw.win)
		delete(a.corners, id)
	}
	a.mu.Unlock()
	for _, w := range gone {
		w.Close()
	}
}

// cornerMasks draws the four masks of one output. Each mask turns a quarter
// turn further, so the middle of its square points at the corner it hides.
func (a *App) cornerMasks(c *ui.Context) {
	radius := a.screenRadius()
	if radius <= 0 {
		return
	}
	size := float32(radius)
	mask := func(rotation float32) ui.Element {
		box := ui.Box(c).Size(size, size)
		box.Children(func() {
			icon := ui.Icon(c, screenCornerMask).FontSize(size).TextColor(ui.RGB(0, 0, 0))
			if rotation != 0 {
				icon = icon.Rotate(rotation)
			}
		})
		return box
	}
	mask(0).Absolute().Left(0).Top(0)
	mask(90).Absolute().Right(0).Top(0)
	mask(180).Absolute().Right(0).Bottom(0)
	mask(270).Absolute().Left(0).Bottom(0)
}
