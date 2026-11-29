package m3

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// MotionScheme picks the personality of the springs: standard settles close
// to critically damped, expressive is softer and overshoots a little.
type MotionScheme int

const (
	MotionSchemeStandard MotionScheme = iota
	MotionSchemeExpressive
)

// MotionKind splits the springs by what they move: spatial springs move or
// resize something on screen, effects springs change colour, opacity or
// elevation and must not overshoot.
type MotionKind int

const (
	MotionSpatial MotionKind = iota
	MotionEffects
)

// MotionSpeed is one of the three speed tokens of the motion system.
type MotionSpeed int

const (
	MotionFast MotionSpeed = iota
	MotionDefault
	MotionSlow
)

// SpringToken is a Material spring as the specification writes it: a
// damping ratio and a stiffness, with a mass of 1. MyGo's SpringOptions take
// the damping coefficient instead; Options converts.
type SpringToken struct {
	DampingRatio float64
	Stiffness    float64
}

// Animation returns the token as a MyGo spring animation.
func (t SpringToken) Animation() ui.Animation {
	return ui.Animation{Spring: t.Options()}
}

// Options returns the token as MyGo spring options. The damping coefficient
// of a spring of mass 1 is c = 2·ζ·√k.
func (t SpringToken) Options() ui.SpringOptions {
	return ui.SpringOptions{
		Stiffness: t.Stiffness,
		Damping:   2 * t.DampingRatio * math.Sqrt(t.Stiffness),
	}
}

// The Material 3 motion token tables, indexed by speed and then by kind.
// The effects springs are the same in both schemes: opacity and colour must
// not bounce.
var (
	standardSprings = [3][2]SpringToken{
		{{0.9, 1400}, {1.0, 3800}},
		{{0.9, 700}, {1.0, 1600}},
		{{0.9, 300}, {1.0, 800}},
	}
	expressiveSprings = [3][2]SpringToken{
		{{0.6, 800}, {1.0, 3800}},
		{{0.8, 380}, {1.0, 1600}},
		{{0.8, 200}, {1.0, 800}},
	}
)

// SpringTokenFor returns the token of one scheme, kind and speed. Values out
// of range fall back to the expressive default token.
func SpringTokenFor(scheme MotionScheme, kind MotionKind, speed MotionSpeed) SpringToken {
	table := expressiveSprings
	if scheme == MotionSchemeStandard {
		table = standardSprings
	}
	if speed < MotionFast || speed > MotionSlow {
		speed = MotionDefault
	}
	if kind < MotionSpatial || kind > MotionEffects {
		kind = MotionSpatial
	}
	return table[speed][kind]
}

// MotionConfig is the interface motion preference: whether motion is on, the
// scheme, and the speed applied to every token.
type MotionConfig struct {
	Enabled bool
	Scheme  MotionScheme
	Speed   MotionSpeed
}

// DefaultMotionConfig is expressive motion at the default speed, which is
// what a fresh install and an old configuration get.
func DefaultMotionConfig() MotionConfig {
	return MotionConfig{Enabled: true, Scheme: MotionSchemeExpressive, Speed: MotionDefault}
}

// Normalized clamps the enums into range.
func (c MotionConfig) Normalized() MotionConfig {
	if c.Scheme != MotionSchemeStandard && c.Scheme != MotionSchemeExpressive {
		c.Scheme = MotionSchemeExpressive
	}
	if c.Speed < MotionFast || c.Speed > MotionSlow {
		c.Speed = MotionDefault
	}
	return c
}

var activeMotion = DefaultMotionConfig()

// ConfigureMotion makes the package-level animations follow cfg. Views call
// the Spatial and Effects values when they build; changing the configuration
// takes effect on the next build.
//
// With motion off, the values collapse to a one-millisecond curve, and the
// transitions return their end state at once. The desktop's reduced-motion
// preference is still handled by MyGo.
func ConfigureMotion(cfg MotionConfig) {
	cfg = cfg.Normalized()
	activeMotion = cfg
	if !cfg.Enabled {
		instant := ui.Animation{Duration: instantMotion}
		Spatial, Effects = instant, instant
		return
	}
	Spatial = SpringTokenFor(cfg.Scheme, MotionSpatial, cfg.Speed).Animation()
	Effects = SpringTokenFor(cfg.Scheme, MotionEffects, cfg.Speed).Animation()
}

// CurrentMotion returns the configured motion preference.
func CurrentMotion() MotionConfig {
	return activeMotion
}
