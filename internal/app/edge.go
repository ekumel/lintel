package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// edgeThickness is the height of the trigger surface, in DIP. A thin strip
// keeps the rest of the screen edge free for window resizing.
const edgeThickness = 2

// edgeStrip is one live trigger surface along an edge.
type edgeStrip struct {
	win  *mygo.Window
	side shell.EdgeSide
	// rearmAt is when the strip accepts another trigger after opening a
	// card, so sliding along the edge does not fire twice.
	rearmAt time.Time
}

// edgeState keeps the trigger surfaces and the hover state of a card that
// was opened from an edge.
type edgeState struct {
	strips map[shell.EdgeSide]*edgeStrip
	// key is the configuration the surfaces were laid out for.
	key string
	// lastAt throttles triggers across all eight zones.
	lastAt time.Time
	// dismiss marks a card that should close when the pointer leaves it.
	dismiss bool
	// modal is the card that was opened from an edge.
	modal string
	// armed turns on once the pointer has entered the card; only then may
	// leaving it close the card.
	armed bool
	// timer is the pending close after the pointer left the card.
	timer *time.Timer
}

const (
	edgeModalLauncher  = "launcher"
	edgeModalDashboard = "dashboard"

	edgeRearm    = 500 * time.Millisecond
	edgeThrottle = 800 * time.Millisecond
	edgeLeave    = 350 * time.Millisecond
)

// syncEdgeStrips reconciles the trigger surfaces with the configured
// actions. A side is only given a surface when one of its three zones has an
// action, and the surfaces are removed when the module is off.
func (a *App) syncEdgeStrips() {
	cfg := a.config()
	bounds := a.displayBounds()
	key := edgeKey(cfg.Edge, bounds)

	a.mu.Lock()
	if a.edge.key == key {
		a.mu.Unlock()
		return
	}
	old := a.edge.strips
	a.mu.Unlock()

	needed := map[shell.EdgeSide]bool{}
	if cfg.Edge.IsEnabled() {
		for _, side := range []shell.EdgeSide{shell.EdgeTop, shell.EdgeRight, shell.EdgeBottom, shell.EdgeLeft} {
			if edgeSideNeeded(cfg.Edge, side) {
				needed[side] = true
			}
		}
	}

	if !cfg.Edge.IsEnabled() {
		a.mu.Lock()
		a.edge.strips = map[shell.EdgeSide]*edgeStrip{}
		a.edge.key = key
		a.mu.Unlock()
		for _, st := range old {
			if st.win != nil {
				st.win.Close()
			}
		}
		a.clearEdgeDismiss()
		return
	}

	p, err := wallpaperPromoter()
	if err != nil {
		// Keep the old strips and retry on the next reflow.
		return
	}

	strips := make(map[shell.EdgeSide]*edgeStrip, len(needed))
	for _, side := range []shell.EdgeSide{shell.EdgeTop, shell.EdgeRight, shell.EdgeBottom, shell.EdgeLeft} {
		if !needed[side] {
			continue
		}
		st := old[side]
		if st == nil || st.win == nil {
			st = &edgeStrip{
				win:  a.overlayHidden("lintel-edge-"+string(side), shell.EdgeStrip(bounds, side, edgeThickness), a.edgeStripView(side)),
				side: side,
			}
		}
		strips[side] = st

		rect := shell.EdgeStrip(bounds, side, edgeThickness)
		w := st.win
		mygo.RunOnMain(func() {
			if err := p.placeZone(w.NativeHandle(), "lintel-edge-"+string(side), mygo.Rectangle{
				X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
			}, rect); err != nil {
				logx.Warnf("lintel: 边缘触发层级: %v", err)
			}
		})
		w.Show()
	}

	a.mu.Lock()
	a.edge.strips = strips
	a.edge.key = key
	a.mu.Unlock()

	for side, st := range old {
		if !needed[side] && st.win != nil {
			st.win.Close()
		}
	}
}

// edgeKey identifies the surfaces a configuration needs, so a settings
// change that leaves the triggers alone does not recreate windows.
func edgeKey(e settings.Edge, bounds shell.Rect) string {
	return fmt.Sprintf("%v|%s|%s|%s|%s|%s|%s|%s|%s|%d,%d,%d,%d",
		e.IsEnabled(), e.TopLeft, e.Top, e.TopRight, e.Right, e.BottomRight, e.Bottom, e.BottomLeft, e.Left,
		bounds.X, bounds.Y, bounds.W, bounds.H)
}

// edgeSideNeeded reports whether any zone on one side has an action.
func edgeSideNeeded(e settings.Edge, side shell.EdgeSide) bool {
	for _, zone := range edgeSideZones(side) {
		if e.Action(string(zone)) != settings.EdgeActionNone {
			return true
		}
	}
	return false
}

// edgeSideZones lists the three zones a strip can report.
func edgeSideZones(side shell.EdgeSide) [3]shell.EdgeZone {
	switch side {
	case shell.EdgeTop:
		return [3]shell.EdgeZone{shell.EdgeZoneTopLeft, shell.EdgeZoneTop, shell.EdgeZoneTopRight}
	case shell.EdgeRight:
		return [3]shell.EdgeZone{shell.EdgeZoneTopRight, shell.EdgeZoneRight, shell.EdgeZoneBottomRight}
	case shell.EdgeBottom:
		return [3]shell.EdgeZone{shell.EdgeZoneBottomLeft, shell.EdgeZoneBottom, shell.EdgeZoneBottomRight}
	default:
		return [3]shell.EdgeZone{shell.EdgeZoneTopLeft, shell.EdgeZoneLeft, shell.EdgeZoneBottomLeft}
	}
}

// edgeStripView is the empty surface that reports pointer moves along one
// edge. It draws nothing, so only its input matters.
func (a *App) edgeStripView(side shell.EdgeSide) func(*ui.Context) ui.Element {
	return func(c *ui.Context) ui.Element {
		th := a.m3Theme()
		c.SetTheme(&th.UI)
		root := ui.Box(c).Fill()
		return root.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputPointerMove {
				return false
			}
			a.edgePointer(side, ev.X, ev.Y)
			return false
		})
	}
}

// edgePointer resolves the zone under the pointer and triggers it.
func (a *App) edgePointer(side shell.EdgeSide, x, y float32) {
	bounds := a.displayBounds()
	length := float32(bounds.W)
	pos := x
	if side == shell.EdgeLeft || side == shell.EdgeRight {
		length = float32(bounds.H)
		pos = y
	}
	a.triggerEdge(side, shell.EdgeZoneAt(side, pos, length))
}

// triggerEdge runs the action of one zone, respecting the re-arm and
// throttle windows.
func (a *App) triggerEdge(side shell.EdgeSide, zone shell.EdgeZone) {
	cfg := a.config()
	if !cfg.Edge.IsEnabled() {
		return
	}
	action := cfg.Edge.Action(string(zone))
	if action == settings.EdgeActionNone {
		return
	}

	now := time.Now()
	a.mu.Lock()
	st := a.edge.strips[side]
	if st != nil && now.Before(st.rearmAt) {
		a.mu.Unlock()
		return
	}
	if now.Before(a.edge.lastAt.Add(edgeThrottle)) {
		a.mu.Unlock()
		return
	}
	a.edge.lastAt = now
	if st != nil {
		st.rearmAt = now.Add(edgeRearm)
	}
	a.mu.Unlock()

	switch action {
	case settings.EdgeActionLauncher:
		a.showLauncher()
		a.markEdgeOpened(edgeModalLauncher)
	case settings.EdgeActionDashboard:
		a.showDashboard()
		a.markEdgeOpened(edgeModalDashboard)
	case settings.EdgeActionOverview:
		a.mu.RLock()
		nc := a.niri
		a.mu.RUnlock()
		if nc != nil {
			go func() {
				if err := nc.ToggleOverview(); err != nil {
					logx.Warnf("lintel: 工作区概览: %v", err)
				}
			}()
		}
	}
}

// markEdgeOpened starts watching the card that an edge just opened.
func (a *App) markEdgeOpened(modal string) {
	a.mu.Lock()
	a.edge.dismiss = true
	a.edge.modal = modal
	a.edge.armed = false
	if a.edge.timer != nil {
		a.edge.timer.Stop()
		a.edge.timer = nil
	}
	a.mu.Unlock()
}

// clearEdgeDismiss stops the auto-hide of an edge-opened card.
func (a *App) clearEdgeDismiss() {
	a.mu.Lock()
	a.edge.dismiss = false
	a.edge.armed = false
	a.edge.modal = ""
	timer := a.edge.timer
	a.edge.timer = nil
	a.mu.Unlock()
	if timer != nil {
		timer.Stop()
	}
}

// noteEdgeHover records whether the pointer is on the edge-opened card. The
// card is only armed after the pointer has entered it, so a card that the
// pointer never reached stays open until Esc or a click closes it.
func (a *App) noteEdgeHover(inside bool) {
	a.mu.Lock()
	if !a.edge.dismiss {
		a.mu.Unlock()
		return
	}
	if inside {
		a.edge.armed = true
		if a.edge.timer != nil {
			a.edge.timer.Stop()
			a.edge.timer = nil
		}
		a.mu.Unlock()
		return
	}
	if !a.edge.armed || a.edge.timer != nil {
		a.mu.Unlock()
		return
	}
	modal := a.edge.modal
	a.edge.timer = time.AfterFunc(edgeLeave, func() {
		mygo.RunOnMain(func() { a.hideEdgeModal(modal) })
	})
	a.mu.Unlock()
}

// hideEdgeModal closes the card after the pointer has left it.
func (a *App) hideEdgeModal(modal string) {
	a.mu.Lock()
	if !a.edge.dismiss || a.edge.modal != modal {
		a.mu.Unlock()
		return
	}
	a.edge.dismiss = false
	a.edge.armed = false
	a.edge.timer = nil
	a.mu.Unlock()
	if modal == edgeModalDashboard {
		a.hideDashboard()
	} else {
		a.hideLauncher()
	}
}
