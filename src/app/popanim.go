package app

import (
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/m3"
)

// popAnim drives the entrance and the exit of a floating card: the widget
// popouts and the launcher. The card grows into place when its surface
// opens and shrinks back when it closes, on the spatial spring of the
// interface motion setting, so it follows the style and speed the user
// chose under appearance.
type popAnim struct {
	mu sync.Mutex
	// phase tells where the card stands in its entrance and exit.
	phase popPhase
	// primed tells whether the card has been given its starting point in
	// the current entrance.
	primed bool
}

// popPhase is the state of a floating card.
type popPhase int

const (
	// popClosed means the card is away and its surface may hide.
	popClosed popPhase = iota
	// popOpening means the card is coming in.
	popOpening
	// popOpen means the card is in place.
	popOpen
	// popClosing means the card is going out.
	popClosing
)

// popAnimKey is the channel the card's progress runs on.
const popAnimKey = "lintel-pop"

// popScale is how small the card is while it is away. It grows to its full
// size as it comes in.
const popScale = 0.94

// open starts the entrance of the card.
func (p *popAnim) open() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.phase == popOpen || p.phase == popOpening {
		return
	}
	p.phase = popOpening
	p.primed = false
}

// close starts the exit of the card. The surface hides itself once the
// card has come to rest.
func (p *popAnim) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.phase == popClosed || p.phase == popClosing {
		return
	}
	p.phase = popClosing
}

// closing tells whether the card is on its way out.
func (p *popAnim) closing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.phase == popClosing
}

// progress returns how far the card has come into place, from 0 to 1, and
// tells whether the card has finished leaving.
func (p *popAnim) progress(card ui.Element) (float32, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch p.phase {
	case popOpening:
		if !p.primed {
			// The card starts away from its place, so that the spring has
			// something to travel.
			card.Jump(popAnimKey, 0)
			p.primed = true
		}
		v := card.AnimateTo(popAnimKey, 1, m3.Spatial)
		if card.Settled(popAnimKey) {
			p.phase = popOpen
		}
		return v, false
	case popClosing:
		v := card.AnimateTo(popAnimKey, 0, m3.Spatial)
		if card.Settled(popAnimKey) {
			p.phase = popClosed
			p.primed = false
			return v, true
		}
		return v, false
	case popOpen:
		return card.AnimateTo(popAnimKey, 1, m3.Spatial), false
	default:
		return 0, false
	}
}

// popPlace puts the card where the progress says while it leaves: it fades
// out as it shrinks. The entrance does not use it, so the card body and the
// blur behind it stay in place from the first frame.
func popPlace(card ui.Element, progress float32) ui.Element {
	if progress <= 0 {
		return card.Opacity(0)
	}
	scale := popScale + (1-popScale)*progress
	return card.Opacity(progress).Scale(scale, scale)
}

// popContent fades and scales the inside of a card while it enters. The card
// body stays at its final place from the first frame, so the frosted
// background never trails the entrance the way a whole-card fade would.
func popContent(content ui.Element, progress float32) ui.Element {
	if progress <= 0 {
		return content.Opacity(0)
	}
	scale := popScale + (1-popScale)*progress
	return content.Opacity(progress).Scale(scale, scale)
}
