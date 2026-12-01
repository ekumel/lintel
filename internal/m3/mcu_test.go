package m3

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func argbHex(s string) uint32 { return argbFromUIColor(ui.Hex("#" + s)) }

func uiHex(s string) ui.Color { return ui.Hex("#" + s) }

func TestCAM16Vector(t *testing.T) {
	xyz := xyzFromARGB(argbHex("9B3BEE"))
	cam := cam16FromXYZ(xyz[0], xyz[1], xyz[2])
	if math.Abs(cam.hue-311.42806917590127) > 1e-6 {
		t.Fatalf("hue = %v", cam.hue)
	}
	if math.Abs(cam.j-39.80957637025326) > 1e-6 {
		t.Fatalf("j = %v", cam.j)
	}
}

func TestTonalSpotFixture(t *testing.T) {
	h := hctFromARGB(argbHex("f662a6"))
	p := paletteOf(h.Hue, 36)
	s := paletteOf(h.Hue, 16)
	ter := paletteOf(h.Hue+60, 24)

	if got := p.Tone(80); got != uiHex("ffb0cd") {
		t.Fatalf("primary tone 80 = %v, want #ffb0cd", got)
	}
	if got := s.Tone(80); got != uiHex("e1bdc8") {
		t.Fatalf("secondary tone 80 = %v, want #e1bdc8", got)
	}
	if got := ter.Tone(80); got != uiHex("f0bc96") {
		t.Fatalf("tertiary tone 80 = %v, want #f0bc96", got)
	}
}

func TestTonalSpotDarkFixture(t *testing.T) {
	seed := ui.Hex("#f662a6")
	s := NewScheme(seed, true)
	cases := []struct {
		name string
		got  ui.Color
		want ui.Color
	}{
		{"primary", s.Primary, ui.Hex("#ffb0cd")},
		{"on_primary", s.OnPrimary, ui.Hex("#531d36")},
		{"primary_container", s.PrimaryContainer, ui.Hex("#6e334c")},
		{"secondary", s.Secondary, ui.Hex("#e1bdc8")},
		{"tertiary", s.Tertiary, ui.Hex("#f0bc96")},
		{"surface", s.Surface, ui.Hex("#191114")},
		{"surface_container_lowest", s.SurfaceContainerLowest, ui.Hex("#130c0f")},
		{"surface_container_low", s.SurfaceContainerLow, ui.Hex("#21191c")},
		{"surface_container", s.SurfaceContainer, ui.Hex("#261d20")},
		{"surface_container_high", s.SurfaceContainerHigh, ui.Hex("#30282a")},
		{"surface_container_highest", s.SurfaceContainerHighest, ui.Hex("#3c3235")},
		{"outline", s.Outline, ui.Hex("#9d8c91")},
		{"outline_variant", s.OutlineVariant, ui.Hex("#514347")},
		{"inverse_surface", s.InverseSurface, ui.Hex("#eedfe2")},
		{"inverse_primary", s.InversePrimary, ui.Hex("#8a4a64")},
		{"error", s.Error, ui.Hex("#ffb4ab")},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if got := NewScheme(seed, false).Primary; got != ui.Hex("#8a4a64") {
		t.Errorf("light primary = %v, want #8a4a64", got)
	}
}

func TestVariantFixtures(t *testing.T) {
	seed := ui.Hex("#f662a6")
	type want struct{ primary, secondary, tertiary, surface, outline, onPrimary, primaryContainer string }
	cases := map[Variant]want{
		VariantTonalSpot:  {"#ffb0cd", "#e1bdc8", "#f0bc96", "#191114", "#9d8c91", "#531d36", "#6e334c"},
		VariantExpressive: {"#87cffa", "#f5b9a1", "#c6cc83", "#1b1012", "#a68a8c", "#00344a", "#004c6a"},
		VariantFidelity:   {"#ffb0cd", "#ffb0cd", "#77dd5b", "#1b1014", "#a48a92", "#640039", "#f662a6"},
		VariantContent:    {"#ffb0cd", "#ffb0cd", "#ffb59b", "#1b1014", "#a48a92", "#640039", "#f662a6"},
		VariantFruitSalad: {"#d7baff", "#d6bbfb", "#ffb0cd", "#1c1014", "#a98893", "#3f1b6e", "#573486"},
		VariantMonochrome: {"#ffffff", "#c6c6c6", "#e2e2e2", "#131313", "#919191", "#1b1b1b", "#d4d4d4"},
		VariantNeutral:    {"#dbbfc7", "#d5c2c7", "#e1bdc8", "#151313", "#958f90", "#3d2b32", "#554148"},
		VariantRainbow:    {"#ffb0cd", "#e1bdc8", "#f0bc96", "#131313", "#919191", "#5d1138", "#7a294f"},
	}
	for v, w := range cases {
		s := NewSchemeVariant(seed, true, v)
		check := func(name string, got ui.Color, wantHex string) {
			if got != ui.Hex(wantHex) {
				t.Errorf("%s %s = %v, want %s", v, name, got, wantHex)
			}
		}
		check("primary", s.Primary, w.primary)
		check("secondary", s.Secondary, w.secondary)
		check("tertiary", s.Tertiary, w.tertiary)
		check("surface", s.Surface, w.surface)
		check("outline", s.Outline, w.outline)
		check("on_primary", s.OnPrimary, w.onPrimary)
		check("primary_container", s.PrimaryContainer, w.primaryContainer)
	}
}

func TestVariantLightFixtures(t *testing.T) {
	seed := ui.Hex("#f662a6")
	type want struct{ primary, secondary, tertiary, surface, onPrimary, primaryContainer string }
	cases := map[Variant]want{
		VariantTonalSpot:  {"#8a4a64", "#735760", "#7e5637", "#fff8f8", "#ffffff", "#ffd9e4"},
		VariantExpressive: {"#00658b", "#815340", "#5d6226", "#fff8f7", "#ffffff", "#c5e7ff"},
		VariantMonochrome: {"#000000", "#5e5e5e", "#3b3b3b", "#f9f9f9", "#e2e2e2", "#3b3b3b"},
	}
	for v, w := range cases {
		s := NewSchemeVariant(seed, false, v)
		check := func(name string, got ui.Color, wantHex string) {
			if got != ui.Hex(wantHex) {
				t.Errorf("%s light %s = %v, want %s", v, name, got, wantHex)
			}
		}
		check("primary", s.Primary, w.primary)
		check("secondary", s.Secondary, w.secondary)
		check("tertiary", s.Tertiary, w.tertiary)
		check("surface", s.Surface, w.surface)
		check("on_primary", s.OnPrimary, w.onPrimary)
		check("primary_container", s.PrimaryContainer, w.primaryContainer)
	}
}

func TestTonalPaletteBlue(t *testing.T) {
	blue := hctFromARGB(argbHex("0000ff"))
	p := paletteOf(blue.Hue, blue.Chroma)
	cases := []struct {
		tone float64
		want string
	}{
		{0, "000000"}, {3, "00003c"}, {10, "00006e"}, {20, "0001ac"},
		{30, "0000ef"}, {40, "343dff"}, {50, "5a64ff"}, {60, "7c84ff"},
		{70, "9da3ff"}, {80, "bec2ff"}, {90, "e0e0ff"}, {95, "f1efff"},
		{99, "fffbff"}, {100, "ffffff"},
	}
	for _, c := range cases {
		if got := p.Tone(c.tone); got != ui.Hex("#"+c.want) {
			t.Errorf("tone %.0f = %v, want #%s", c.tone, got, c.want)
		}
	}
}

// TestMatugenFixture compares every role against matugen 4.2.0 output stored in
// testdata, for three source colours, eight algorithms and both modes.
func TestMatugenFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/matugen.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture map[string]map[string]map[string]map[string]string
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for seed, variants := range fixture {
		for name, modes := range variants {
			variant, ok := ParseVariant(name)
			if !ok {
				t.Fatalf("unknown variant %q", name)
			}
			for mode, roles := range modes {
				s := NewSchemeVariant(ui.Hex(seed), mode == "dark", variant)
				for role, want := range roles {
					if got := fixtureRole(s, role); got != ui.Hex(want) {
						t.Errorf("%s %s %s %s = %v, want %s", seed, name, mode, role, got, want)
					}
				}
			}
		}
	}
}

func fixtureRole(s Scheme, role string) ui.Color {
	switch role {
	case "primary":
		return s.Primary
	case "on_primary":
		return s.OnPrimary
	case "primary_container":
		return s.PrimaryContainer
	case "on_primary_container":
		return s.OnPrimaryContainer
	case "secondary":
		return s.Secondary
	case "on_secondary":
		return s.OnSecondary
	case "secondary_container":
		return s.SecondaryContainer
	case "on_secondary_container":
		return s.OnSecondaryContainer
	case "tertiary":
		return s.Tertiary
	case "on_tertiary":
		return s.OnTertiary
	case "tertiary_container":
		return s.TertiaryContainer
	case "on_tertiary_container":
		return s.OnTertiaryContainer
	case "error":
		return s.Error
	case "on_error":
		return s.OnError
	case "error_container":
		return s.ErrorContainer
	case "on_error_container":
		return s.OnErrorContainer
	case "surface":
		return s.Surface
	case "on_surface":
		return s.OnSurface
	case "surface_variant":
		return s.SurfaceVariant
	case "on_surface_variant":
		return s.OnSurfaceVariant
	case "surface_dim":
		return s.SurfaceDim
	case "surface_bright":
		return s.SurfaceBright
	case "surface_container_lowest":
		return s.SurfaceContainerLowest
	case "surface_container_low":
		return s.SurfaceContainerLow
	case "surface_container":
		return s.SurfaceContainer
	case "surface_container_high":
		return s.SurfaceContainerHigh
	case "surface_container_highest":
		return s.SurfaceContainerHighest
	case "outline":
		return s.Outline
	case "outline_variant":
		return s.OutlineVariant
	case "inverse_surface":
		return s.InverseSurface
	case "inverse_on_surface":
		return s.InverseOnSurface
	case "inverse_primary":
		return s.InversePrimary
	case "scrim":
		return s.Scrim
	case "shadow":
		return s.Shadow
	}
	return ui.Transparent
}
