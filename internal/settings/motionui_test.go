package settings

import "testing"

func TestMotionUINormalized(t *testing.T) {
	if got := (MotionUI{}).Normalized(); got.Scheme != MotionUISchemeExpressive || got.Speed != MotionUISpeedDefault {
		t.Errorf("empty = %+v, want expressive/default", got)
	}
	if got := (MotionUI{Scheme: "wobbly", Speed: "warp"}).Normalized(); got.Scheme != MotionUISchemeExpressive || got.Speed != MotionUISpeedDefault {
		t.Errorf("unknown = %+v, want expressive/default", got)
	}
	if got := (MotionUI{Off: true, Scheme: MotionUISchemeStandard, Speed: MotionUISpeedSlow}).Normalized(); !got.Off ||
		got.Scheme != MotionUISchemeStandard || got.Speed != MotionUISpeedSlow {
		t.Errorf("explicit = %+v, want unchanged", got)
	}
}

func TestNormalizeBarBorderWidthRounds(t *testing.T) {
	s := Default()
	s.Bars = []Bar{{BorderWidth: 2.4}, {BorderWidth: 3.6}, {BorderWidth: -1}}
	got := s.Normalize().Bars
	if got[0].BorderWidth != 2 || got[1].BorderWidth != 4 || got[2].BorderWidth != 0 {
		t.Errorf("border widths = %v, want 2, 4, 0", []float32{got[0].BorderWidth, got[1].BorderWidth, got[2].BorderWidth})
	}
}
