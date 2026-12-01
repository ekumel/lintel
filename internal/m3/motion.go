package m3

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Motion is the set of springs a theme animates with. Spatial moves or
// resizes something on screen; Effects changes a colour or an opacity. Both
// follow the interface motion setting, which selects one of the six official
// spring tokens for each.
type Motion struct {
	Config  MotionConfig
	Spatial ui.Animation
	Effects ui.Animation
}

// instantMotion is the length of an animation when the interface asks for no
// motion: short enough to look immediate, long enough to keep MyGo's
// animation path.
const instantMotion = time.Millisecond

// NewMotion derives the springs of cfg. With motion off the values collapse
// to a one-millisecond curve, and the transitions return their end state at
// once. The desktop's reduced-motion preference is still handled by MyGo.
func NewMotion(cfg MotionConfig) Motion {
	cfg = cfg.Normalized()
	if cfg.Disabled {
		instant := ui.Animation{Duration: instantMotion}
		return Motion{Config: cfg, Spatial: instant, Effects: instant}
	}
	return Motion{
		Config:  cfg,
		Spatial: SpringTokenFor(cfg.Scheme, MotionSpatial, cfg.Speed).Animation(),
		Effects: SpringTokenFor(cfg.Scheme, MotionEffects, cfg.Speed).Animation(),
	}
}

// WithMotion returns a copy of the theme with a different motion setting. The
// receiver is left untouched, so a view that already holds it keeps a
// consistent snapshot.
func (t *Theme) WithMotion(cfg MotionConfig) *Theme {
	next := *t
	next.Motion = NewMotion(cfg)
	return &next
}

// ColorTransition animates only colors, leaving layout untouched.
func (t *Theme) ColorTransition() ui.ElementTransition {
	if t.Motion.Config.Disabled {
		return ui.ElementTransition{Duration: -1, Colors: true}
	}
	a := t.Motion.Effects
	return ui.ElementTransition{Colors: true, Animation: &a}
}

// FadeTransition animates only colors and opacity.
func (t *Theme) FadeTransition() ui.ElementTransition {
	enter := &ui.Motion{Opacity: 0}
	if t.Motion.Config.Disabled {
		return ui.ElementTransition{Duration: -1, Colors: true, Enter: enter, Exit: enter}
	}
	a := t.Motion.Effects
	return ui.ElementTransition{Colors: true, Animation: &a, Enter: enter, Exit: enter}
}

// MenuTransition is the motion of a menu that opens under its button and
// closes again: it comes a little short of its place and fades in, and goes
// back the way it came. It runs on the spatial spring, so it keeps its
// speed when a menu is reopened on the way.
func (t *Theme) MenuTransition() ui.ElementTransition {
	enter := &ui.Motion{Opacity: 0, Scale: 0.92, Y: -8}
	if t.Motion.Config.Disabled {
		return ui.ElementTransition{Duration: -1, Colors: true, Enter: enter, Exit: enter}
	}
	a := t.Motion.Spatial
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
func (t *Theme) ExpandTransition() ui.ElementTransition {
	enter := &ui.Motion{Collapse: true, Opacity: 0}
	if t.Motion.Config.Disabled {
		return ui.ElementTransition{Duration: -1, Colors: true, Enter: enter, Exit: enter}
	}
	a := t.Motion.Spatial
	return ui.ElementTransition{
		Animation: &a,
		Colors:    true,
		Enter:     enter,
		Exit:      enter,
	}
}

// pageEnter and pageExit are the small rise used when a settings page
// changes: 8 DIP of travel and a fade.
func pageEnter() *ui.Motion { return &ui.Motion{Y: 8, Opacity: 0} }
func pageExit() *ui.Motion  { return &ui.Motion{Y: -8, Opacity: 0} }

// PageTransition is the enter/exit motion of a settings page: the new page
// rises in while the old one leaves. Key the page content by page so MyGo
// sees them as two elements.
func (t *Theme) PageTransition() ui.ElementTransition {
	return t.PageTransitionScaled(1)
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
func (t *Theme) PageTransitionScaled(scale float64) ui.ElementTransition {
	if t.Motion.Config.Disabled {
		return ui.ElementTransition{Duration: -1, Colors: true,
			Enter: pageEnter(), Exit: pageExit()}
	}
	a := t.Motion.Spatial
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
		Enter:     pageEnter(),
		Exit:      pageExit(),
	}
}
