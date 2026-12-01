package m3

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSpringTokensMatchMaterial(t *testing.T) {
	cases := []struct {
		scheme MotionScheme
		kind   MotionKind
		speed  MotionSpeed
		ratio  float64
		stiff  float64
	}{
		{MotionSchemeStandard, MotionSpatial, MotionFast, 0.9, 1400},
		{MotionSchemeStandard, MotionSpatial, MotionDefault, 0.9, 700},
		{MotionSchemeStandard, MotionSpatial, MotionSlow, 0.9, 300},
		{MotionSchemeExpressive, MotionSpatial, MotionFast, 0.6, 800},
		{MotionSchemeExpressive, MotionSpatial, MotionDefault, 0.8, 380},
		{MotionSchemeExpressive, MotionSpatial, MotionSlow, 0.8, 200},
		{MotionSchemeStandard, MotionEffects, MotionFast, 1.0, 3800},
		{MotionSchemeExpressive, MotionEffects, MotionSlow, 1.0, 800},
	}
	for _, tc := range cases {
		got := SpringTokenFor(tc.scheme, tc.kind, tc.speed)
		if got.DampingRatio != tc.ratio || got.Stiffness != tc.stiff {
			t.Errorf("token(%v, %v, %v) = %+v, want %v/%v",
				tc.scheme, tc.kind, tc.speed, got, tc.ratio, tc.stiff)
		}
	}
}

func TestSpringOptionsUseDampingCoefficient(t *testing.T) {
	token := SpringToken{DampingRatio: 0.8, Stiffness: 200}
	got := token.Options()
	want := 2 * 0.8 * math.Sqrt(200)
	if math.Abs(got.Damping-want) > 1e-9 || got.Stiffness != 200 {
		t.Errorf("options = %+v, want damping %v", got, want)
	}
}

func TestNewMotionUsesTheSpeedToken(t *testing.T) {
	cases := []struct {
		speed MotionSpeed
		want  float64
	}{
		{MotionFast, 800},
		{MotionDefault, 380},
		{MotionSlow, 200},
	}
	for _, tc := range cases {
		m := NewMotion(MotionConfig{Scheme: MotionSchemeExpressive, Speed: tc.speed})
		if got := m.Spatial.Spring.Stiffness; got != tc.want {
			t.Errorf("spatial stiffness at %v = %v, want %v", tc.speed, got, tc.want)
		}
	}
}

func TestNewMotionOffIsInstant(t *testing.T) {
	th := &Theme{Motion: NewMotion(MotionConfig{Disabled: true})}
	for name, anim := range map[string]ui.Animation{"spatial": th.Motion.Spatial, "effects": th.Motion.Effects} {
		if anim.Duration != instantMotion {
			t.Errorf("%s duration = %v, want %v", name, anim.Duration, instantMotion)
		}
	}
	if got := th.ColorTransition().Duration; got != -1 {
		t.Errorf("color transition duration = %v, want -1", got)
	}
	if got := th.MenuTransition().Duration; got != -1 {
		t.Errorf("menu transition duration = %v, want -1", got)
	}
}

func TestNewMotionKeepsDefaultsForBadValues(t *testing.T) {
	m := NewMotion(MotionConfig{Scheme: MotionScheme(9), Speed: MotionSpeed(9)})
	if m.Config.Scheme != MotionSchemeExpressive || m.Config.Speed != MotionDefault {
		t.Errorf("normalized config = %+v, want expressive/default", m.Config)
	}
	if m.Spatial.Spring.Stiffness != 380 {
		t.Errorf("default spatial stiffness = %v, want 380", m.Spatial.Spring.Stiffness)
	}
	if d := m.Spatial.Duration; d != 0 {
		t.Errorf("spring animation duration = %v, want 0", d)
	}
	if m.Config.Disabled {
		t.Error("motion should be enabled")
	}
	if time.Duration(m.Spatial.Spring.Duration) != 0 {
		t.Errorf("spring duration field = %v, want 0", m.Spatial.Spring.Duration)
	}
}

func TestZeroMotionConfigIsExpressiveDefault(t *testing.T) {
	m := NewMotion(MotionConfig{})
	if m.Config.Disabled || m.Config.Scheme != MotionSchemeExpressive || m.Config.Speed != MotionDefault {
		t.Fatalf("zero config = %+v, want enabled expressive/default", m.Config)
	}
}

func TestPageTransitionScaledKeepsDampingRatio(t *testing.T) {
	th := &Theme{Motion: NewMotion(MotionConfig{})}

	full := th.PageTransitionScaled(1)
	fast := th.PageTransitionScaled(0.5)
	if full.Animation == nil || fast.Animation == nil {
		t.Fatal("page transition has no spring")
	}
	if fast.AfterExits {
		t.Error("scaled page transition should let the pages overlap, not wait for the exit")
	}
	k0, c0 := full.Animation.Spring.Stiffness, full.Animation.Spring.Damping
	k, c := fast.Animation.Spring.Stiffness, fast.Animation.Spring.Damping
	if k != k0*4 {
		t.Errorf("stiffness = %v, want %v (k/scale²)", k, k0*4)
	}
	if c != c0*2 {
		t.Errorf("damping = %v, want %v (c/scale)", c, c0*2)
	}
	ratio0 := c0 / (2 * math.Sqrt(k0))
	ratio := c / (2 * math.Sqrt(k))
	if math.Abs(ratio-ratio0) > 1e-9 {
		t.Errorf("damping ratio = %v, want %v", ratio, ratio0)
	}
}
