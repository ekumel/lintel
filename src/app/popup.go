package app

import (
	"github.com/ekumel/lintel/src/settings"
	"github.com/ekumel/lintel/src/shell"
)

// popupRect places a popup card beside the widget that opened it. Vertical
// bars put the card to their inner side; horizontal bars put it below or
// above. The section picks the card's alignment along the bar, so a clock in
// the middle section opens a card level with the screen centre while a
// control centre at the bottom opens one near the bottom.
func (a *App) popupRect(barID string, section settings.BarSection, w, h int) shell.Rect {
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
