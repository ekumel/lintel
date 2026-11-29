package m3

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Spatial moves or resizes something on screen and Effects changes a colour
// or an opacity. Both follow the interface motion setting; ConfigureMotion
// selects one of the six official spring tokens for each.
var (
	Spatial = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	Effects = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
)

// instantMotion is the length of an animation when the interface asks for no
// motion: short enough to look immediate, long enough to keep MyGo's
// animation path.
const instantMotion = time.Millisecond

func init() {
	ConfigureMotion(DefaultMotionConfig())
}

// ColorTransition animates only colors, leaving layout untouched.
func ColorTransition() ui.ElementTransition {
	if !activeMotion.Enabled {
		return ui.ElementTransition{Duration: -1, Colors: true}
	}
	a := Effects
	return ui.ElementTransition{Colors: true, Animation: &a}
}

// FadeTransition animates only colors and opacity.
func FadeTransition() ui.ElementTransition {
	if !activeMotion.Enabled {
		return ui.ElementTransition{Duration: -1, Colors: true,
			Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}}
	}
	a := Effects
	return ui.ElementTransition{Colors: true, Animation: &a, Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0}}
}

// MenuTransition is the motion of a menu that opens under its button and
// closes again: it comes a little short of its place and fades in, and goes
// back the way it came. It runs on the spatial spring, so it keeps its
// speed when a menu is reopened on the way.
func MenuTransition() ui.ElementTransition {
	enter := &ui.Motion{Opacity: 0, Scale: 0.92, Y: -8}
	if !activeMotion.Enabled {
		return ui.ElementTransition{Duration: -1, Colors: true, Enter: enter, Exit: enter}
	}
	a := Spatial
	return ui.ElementTransition{
		Animation: &a,
		Colors:    true,
		Enter:     enter,
		Exit:      enter,
	}
}

// ExpandTransition is the motion of a block that appears or disappears in a
// list: it grows out of nothing while it fades in, and collapses back into
// nothing while it fades out. The block collapses along its parent's
// direction, so a row of settings closes its gap as it goes.
func ExpandTransition() ui.ElementTransition {
	enter := &ui.Motion{Collapse: true, Opacity: 0}
	if !activeMotion.Enabled {
		return ui.ElementTransition{Duration: -1, Colors: true, Enter: enter, Exit: enter}
	}
	a := Spatial
	return ui.ElementTransition{
		Animation: &a,
		Colors:    true,
		Enter:     enter,
		Exit:      enter,
	}
}

// PageEnter and PageExit are the small rise used when a settings page
// changes: 8 DIP of travel and a fade.
func PageEnter() *ui.Motion { return &ui.Motion{Y: 8, Opacity: 0} }
func PageExit() *ui.Motion  { return &ui.Motion{Y: -8, Opacity: 0} }

// PageTransition is the enter/exit motion of a settings page: the new page
// rises in while the old one leaves. Key the page content by page so MyGo
// sees them as two elements.
func PageTransition() ui.ElementTransition {
	return PageTransitionScaled(1)
}

// PageTransitionScaled is PageTransition with the spatial spring sped up by
// scale. Values below 1 make the page change quicker without changing the
// spring's bounce: a stiffness spring gets k/scale² and c/scale, which keeps
// its damping ratio and shortens its settling time by scale. A timed spring
// simply gets its duration multiplied.
//
// The transition leaves AfterExits off: the copy of the old page does not
// occupy the layout, so the two pages can cross-fade instead of waiting for
// the exit to finish before the enter starts.
func PageTransitionScaled(scale float64) ui.ElementTransition {
	if !activeMotion.Enabled {
		return ui.ElementTransition{Duration: -1, Colors: true,
			Enter: PageEnter(), Exit: PageExit()}
	}
	a := Spatial
	if scale > 0 && scale != 1 {
		if a.Spring.Stiffness > 0 {
			a.Spring.Stiffness /= scale * scale
			a.Spring.Damping /= scale
		} else if a.Spring.Duration > 0 {
			a.Spring.Duration = time.Duration(float64(a.Spring.Duration) * scale)
		} else {
			a.Duration = time.Duration(float64(a.Duration) * scale)
		}
	}
	return ui.ElementTransition{
		Animation: &a,
		Colors:    true,
		Enter:     PageEnter(),
		Exit:      PageExit(),
	}
}
