// Palette rules for each Material DynamicScheme variant, following
// material-color-utilities (Apache-2.0) via material-colors 0.4.2.

package m3

import "math"

// Variant is a Material color scheme algorithm.
type Variant int

const (
	VariantTonalSpot Variant = iota
	VariantExpressive
	VariantFidelity
	VariantContent
	VariantFruitSalad
	VariantMonochrome
	VariantNeutral
	VariantRainbow
	// VariantVibrant is implemented for parity tests but not exposed in the
	// settings UI.
	VariantVibrant
)

// ParseVariant maps a matugen scheme name to a Variant.
func ParseVariant(name string) (Variant, bool) {
	switch name {
	case "tonal-spot":
		return VariantTonalSpot, true
	case "expressive":
		return VariantExpressive, true
	case "fidelity":
		return VariantFidelity, true
	case "content":
		return VariantContent, true
	case "fruit-salad":
		return VariantFruitSalad, true
	case "monochrome":
		return VariantMonochrome, true
	case "neutral":
		return VariantNeutral, true
	case "rainbow":
		return VariantRainbow, true
	case "vibrant":
		return VariantVibrant, true
	}
	return VariantTonalSpot, false
}

// String returns the matugen scheme name.
func (v Variant) String() string {
	switch v {
	case VariantExpressive:
		return "expressive"
	case VariantFidelity:
		return "fidelity"
	case VariantContent:
		return "content"
	case VariantFruitSalad:
		return "fruit-salad"
	case VariantMonochrome:
		return "monochrome"
	case VariantNeutral:
		return "neutral"
	case VariantRainbow:
		return "rainbow"
	case VariantVibrant:
		return "vibrant"
	}
	return "tonal-spot"
}

var rotationHues = []float64{0.0, 21.0, 51.0, 121.0, 151.0, 191.0, 271.0, 321.0, 360.0}

var vibrantRotationHues = []float64{0.0, 41.0, 61.0, 101.0, 131.0, 181.0, 251.0, 301.0, 360.0}

func getRotatedHue(sourceHue float64, hues, rotations []float64) float64 {
	if len(rotations) == 1 {
		return sanitizeDegrees(sourceHue + rotations[0])
	}
	for i := 0; i+1 < len(hues); i++ {
		if hues[i] < sourceHue && sourceHue < hues[i+1] {
			return sanitizeDegrees(sourceHue + rotations[i])
		}
	}
	return sourceHue
}

type schemePalettes struct {
	primary, secondary, tertiary, neutral, neutralVariant, error *TonalPalette
}

func palettesFor(source HCT, v Variant) schemePalettes {
	h := source.Hue
	c := source.Chroma
	p := schemePalettes{error: paletteOf(25.0, 84.0)}

	switch v {
	case VariantExpressive:
		p.primary = paletteOf(sanitizeDegrees(h+240.0), 40.0)
		p.secondary = paletteOf(
			getRotatedHue(h, rotationHues, []float64{45, 95, 45, 20, 45, 90, 45, 45, 45}),
			24.0,
		)
		p.tertiary = paletteOf(
			getRotatedHue(h, rotationHues, []float64{120, 120, 20, 45, 20, 15, 20, 120, 120}),
			32.0,
		)
		p.neutral = paletteOf(sanitizeDegrees(h+15.0), 8.0)
		p.neutralVariant = paletteOf(sanitizeDegrees(h+15.0), 12.0)
	case VariantFidelity:
		p.primary = paletteOf(h, c)
		p.secondary = paletteOf(h, math.Max(c-32.0, c*0.5))
		t := fixIfDisliked(newTemperatureCache(source).complement())
		p.tertiary = paletteOf(t.Hue, t.Chroma)
		p.neutral = paletteOf(h, c/8.0)
		p.neutralVariant = paletteOf(h, c/8.0+4.0)
	case VariantContent:
		p.primary = paletteOf(h, c)
		p.secondary = paletteOf(h, math.Max(c-32.0, c*0.5))
		answers := newTemperatureCache(source).analogous(3, 6)
		t := fixIfDisliked(answers[len(answers)-1])
		p.tertiary = paletteOf(t.Hue, t.Chroma)
		p.neutral = paletteOf(h, c/8.0)
		p.neutralVariant = paletteOf(h, c/8.0+4.0)
	case VariantFruitSalad:
		p.primary = paletteOf(sanitizeDegrees(h-50.0), 48.0)
		p.secondary = paletteOf(sanitizeDegrees(h-50.0), 36.0)
		p.tertiary = paletteOf(h, 36.0)
		p.neutral = paletteOf(h, 10.0)
		p.neutralVariant = paletteOf(h, 16.0)
	case VariantMonochrome:
		p.primary = paletteOf(h, 0.0)
		p.secondary = paletteOf(h, 0.0)
		p.tertiary = paletteOf(h, 0.0)
		p.neutral = paletteOf(h, 0.0)
		p.neutralVariant = paletteOf(h, 0.0)
	case VariantNeutral:
		p.primary = paletteOf(h, 12.0)
		p.secondary = paletteOf(h, 8.0)
		p.tertiary = paletteOf(h, 16.0)
		p.neutral = paletteOf(h, 2.0)
		p.neutralVariant = paletteOf(h, 2.0)
	case VariantRainbow:
		p.primary = paletteOf(h, 48.0)
		p.secondary = paletteOf(h, 16.0)
		p.tertiary = paletteOf(sanitizeDegrees(h+60.0), 24.0)
		p.neutral = paletteOf(h, 0.0)
		p.neutralVariant = paletteOf(h, 0.0)
	case VariantVibrant:
		p.primary = paletteOf(h, 200.0)
		p.secondary = paletteOf(
			getRotatedHue(h, vibrantRotationHues, []float64{18, 15, 10, 12, 15, 18, 15, 12, 12}),
			24.0,
		)
		p.tertiary = paletteOf(
			getRotatedHue(h, vibrantRotationHues, []float64{35, 30, 20, 25, 30, 35, 30, 25, 25}),
			32.0,
		)
		p.neutral = paletteOf(h, 10.0)
		p.neutralVariant = paletteOf(h, 10.0)
	default: // tonal spot
		p.primary = paletteOf(h, 36.0)
		p.secondary = paletteOf(h, 16.0)
		p.tertiary = paletteOf(sanitizeDegrees(h+60.0), 24.0)
		p.neutral = paletteOf(h, 6.0)
		p.neutralVariant = paletteOf(h, 8.0)
	}

	return p
}
