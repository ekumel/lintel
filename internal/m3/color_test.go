package m3

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func seeds() []ui.Color {
	return []ui.Color{
		ui.Hex("#B0486B"),
		ui.Hex("#7A6BD4"),
		ui.Hex("#D97A55"),
		ui.Hex("#3F9E82"),
		ui.Hex("#808080"),
	}
}

func TestToneIsMonotonic(t *testing.T) {
	p := paletteOf(350, 36)
	var last float64
	for tone := 10.0; tone <= 90; tone += 10 {
		l := Luminance(p.Tone(tone))
		if l <= last {
			t.Fatalf("tone %.0f luminance %.4f not above %.4f", tone, l, last)
		}
		last = l
	}
}

func TestToneOpaque(t *testing.T) {
	for _, chroma := range []float64{0, 2, 36} {
		p := paletteOf(20, chroma)
		for _, tone := range []float64{0, 4, 10, 50, 90, 100} {
			c := p.Tone(tone)
			if c.A != 255 {
				t.Errorf("tone %.0f chroma %.2f alpha = %d", tone, chroma, c.A)
			}
		}
	}
}

func TestSchemeContrast(t *testing.T) {
	type pair struct {
		name string
		a, b ui.Color
		min  float64
	}
	for _, dark := range []bool{false, true} {
		for _, seed := range seeds() {
			s := NewScheme(seed, dark)
			pairs := []pair{
				{"primary", s.OnPrimary, s.Primary, 4.5},
				{"primary container", s.OnPrimaryContainer, s.PrimaryContainer, 4.5},
				{"secondary container", s.OnSecondaryContainer, s.SecondaryContainer, 4.5},
				{"tertiary container", s.OnTertiaryContainer, s.TertiaryContainer, 4.5},
				{"surface text", s.OnSurface, s.Surface, 7},
				{"surface variant text", s.OnSurfaceVariant, s.Surface, 4.5},
				{"card text", s.OnSurface, s.SurfaceContainerLow, 7},
				{"inverse", s.InverseOnSurface, s.InverseSurface, 4.5},
			}
			for _, p := range pairs {
				if got := Contrast(p.a, p.b); got < p.min {
					t.Errorf("dark=%v seed=%v %s contrast = %.2f, want >= %.1f",
						dark, seed, p.name, got, p.min)
				}
			}
		}
	}
}

func TestSchemeDeterministic(t *testing.T) {
	a := NewScheme(ui.Hex("#B0486B"), true)
	b := NewScheme(ui.Hex("#B0486B"), true)
	if a != b {
		t.Error("same seed should produce the same scheme")
	}
	if a.Primary == a.PrimaryContainer {
		t.Error("primary and its container should differ")
	}
}

func TestSurfacesDiffer(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s := NewScheme(ui.Hex("#B0486B"), dark)
		roles := []ui.Color{
			s.SurfaceContainerLowest,
			s.SurfaceContainerLow,
			s.SurfaceContainer,
			s.SurfaceContainerHigh,
			s.SurfaceContainerHighest,
		}
		for i := 1; i < len(roles); i++ {
			if roles[i] == roles[i-1] {
				t.Errorf("dark=%v container %d equals the previous one", dark, i)
			}
		}
		if dark {
			if Luminance(s.SurfaceContainerLow) <= Luminance(s.Surface) {
				t.Error("dark SurfaceContainerLow should be lighter than Surface")
			}
		} else {
			if Luminance(s.SurfaceContainerLow) >= Luminance(s.Surface) {
				t.Error("light SurfaceContainerLow should be darker than Surface")
			}
		}
	}
}

func TestStateLayer(t *testing.T) {
	base := ui.RGB(10, 20, 30)
	got := StateLayer(base, ui.RGB(255, 255, 255), 0)
	if got != base {
		t.Errorf("zero opacity changed the base: %+v", got)
	}
	got = StateLayer(ui.Transparent, ui.RGB(255, 255, 255), 0.08)
	if got.A == 0 || got.A >= 255 {
		t.Errorf("state layer over transparent alpha = %d, want translucent", got.A)
	}
}
