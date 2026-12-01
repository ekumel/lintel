package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// widgetHandle returns the handle of one widget in a bar, creating it on the
// first build.
func (a *App) widgetHandle(bw *barWindow, widgetID string) *ui.Handle {
	a.mu.Lock()
	defer a.mu.Unlock()
	if bw.widgetHandles == nil {
		bw.widgetHandles = make(map[string]*ui.Handle)
	}
	handle := bw.widgetHandles[widgetID]
	if handle == nil {
		handle = &ui.Handle{}
		bw.widgetHandles[widgetID] = handle
	}
	return handle
}

// widgetAnchor returns the widget's committed box in screen coordinates.
// The second result is false before the widget has been laid out.
func (a *App) widgetAnchor(c *ui.Context, barID, widgetID string) (shell.Rect, bool) {
	a.mu.RLock()
	bw := a.bars[barID]
	var handle *ui.Handle
	var origin shell.Rect
	if bw != nil {
		handle = bw.widgetHandles[widgetID]
		origin = bw.rect
	}
	a.mu.RUnlock()
	if handle == nil {
		return shell.Rect{}, false
	}
	box := handle.Bounds(c)
	if box.W <= 0 || box.H <= 0 {
		return shell.Rect{}, false
	}
	return shell.Rect{
		X: origin.X + int(box.X),
		Y: origin.Y + int(box.Y),
		W: int(box.W),
		H: int(box.H),
	}, true
}

// popupRect places a popup card beside the bar, aligned with the section of
// the widget that opened it. It is the fallback when the widget's actual box
// is not known yet.
func (a *App) popupRect(barID string, section settings.BarSection, w, h int) shell.Rect {
	return a.popupRectAt(barID, section, shell.Rect{}, false, w, h)
}

// popupRectAt places a popup card beside the bar. When anchor is set, the
// card centers on the widget itself along the bar, so a compact bar's popup
// stays next to the widget even when the packed surface is far from the
// screen edge. Without an anchor it falls back to the widget's section.
func (a *App) popupRectAt(barID string, section settings.BarSection, anchor shell.Rect, anchorSet bool, w, h int) shell.Rect {
	bounds := a.displayBounds()
	a.mu.RLock()
	bw := a.bars[barID]
	side := shell.SideLeft
	var bar shell.Rect
	if bw != nil {
		side = bw.side
		bar = bw.bar
	}
	a.mu.RUnlock()

	r := shell.Rect{W: w, H: h}
	if bw == nil {
		r.X = bounds.X + (bounds.W-w)/2
		r.Y = bounds.Y + (bounds.H-h)/2
		return r
	}

	const gap, margin = 8, 12
	switch side {
	case shell.SideLeft:
		r.X = bar.Right() + gap
		r.Y = popupAlong(bounds.Y, bounds.H, bar.Y, bar.Bottom(), section, h, margin)
	case shell.SideRight:
		r.X = bar.X - w - gap
		r.Y = popupAlong(bounds.Y, bounds.H, bar.Y, bar.Bottom(), section, h, margin)
	case shell.SideTop:
		r.Y = bar.Bottom() + gap
		r.X = popupAlong(bounds.X, bounds.W, bar.X, bar.Right(), section, w, margin)
	case shell.SideBottom:
		r.Y = bar.Y - h - gap
		r.X = popupAlong(bounds.X, bounds.W, bar.X, bar.Right(), section, w, margin)
	}
	if anchorSet {
		switch side {
		case shell.SideLeft, shell.SideRight:
			r.Y = anchor.Y + (anchor.H-h)/2
		default:
			r.X = anchor.X + (anchor.W-w)/2
		}
	}

	// Keep the whole card on screen even when a bar sits close to a corner.
	if r.X < bounds.X+gap {
		r.X = bounds.X + gap
	}
	if r.Y < bounds.Y+gap {
		r.Y = bounds.Y + gap
	}
	if r.X+w > bounds.Right()-gap {
		r.X = bounds.Right() - gap - w
	}
	if r.Y+h > bounds.Bottom()-gap {
		r.Y = bounds.Bottom() - gap - h
	}
	return r
}

// popupAlong aligns the card with one of the three sections of a bar.
func popupAlong(start, size, barStart, barEnd int, section settings.BarSection, extent, margin int) int {
	switch section {
	case settings.SectionStart:
		return barStart + margin
	case settings.SectionEnd:
		return barEnd - extent - margin
	default:
		return start + (size-extent)/2
	}
}
