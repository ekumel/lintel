// Package m3 implements the Material 3 Expressive design tokens and the
// small set of controls lintel draws with them: a seed colour becomes a full
// tonal scheme, and views read colours, type and shape from Theme instead of
// hardcoding them.
package m3

import (
	"github.com/egoist/mygo/ui"
)

// Scheme is the complete set of Material 3 colour roles lintel uses. Every
// field is opaque; state layers apply their own alpha.
type Scheme struct {
	Primary            ui.Color
	OnPrimary          ui.Color
	PrimaryContainer   ui.Color
	OnPrimaryContainer ui.Color

	Secondary            ui.Color
	OnSecondary          ui.Color
	SecondaryContainer   ui.Color
	OnSecondaryContainer ui.Color

	Tertiary            ui.Color
	OnTertiary          ui.Color
	TertiaryContainer   ui.Color
	OnTertiaryContainer ui.Color

	Error            ui.Color
	OnError          ui.Color
	ErrorContainer   ui.Color
	OnErrorContainer ui.Color

	Success ui.Color

	Surface                 ui.Color
	OnSurface               ui.Color
	SurfaceVariant          ui.Color
	OnSurfaceVariant        ui.Color
	SurfaceDim              ui.Color
	SurfaceBright           ui.Color
	SurfaceContainerLowest  ui.Color
	SurfaceContainerLow     ui.Color
	SurfaceContainer        ui.Color
	SurfaceContainerHigh    ui.Color
	SurfaceContainerHighest ui.Color

	Outline        ui.Color
	OutlineVariant ui.Color

	InverseSurface   ui.Color
	InverseOnSurface ui.Color
	InversePrimary   ui.Color

	Scrim  ui.Color
	Shadow ui.Color
}

// Success is a lintel extension role; matugen has no equivalent.
var successPalette = paletteOf(145.0, 48.0)

// NewScheme derives the tonal scheme for the default variant (tonal spot).
func NewScheme(seed ui.Color, dark bool) Scheme {
	return NewSchemeVariant(seed, dark, VariantTonalSpot)
}

// NewSchemeVariant derives the light or dark scheme with the given algorithm.
// The seed supplies the source colour measured in HCT; each variant decides
// its own hue rotations and chromas.
func NewSchemeVariant(seed ui.Color, dark bool, variant Variant) Scheme {
	source := hctFromARGB(argbFromUIColor(seed))
	s := &dynamicScheme{
		source:   source,
		variant:  variant,
		dark:     dark,
		palettes: palettesFor(source, variant),
	}

	return Scheme{
		Primary:            colorOf(rolePrimary, s),
		OnPrimary:          colorOf(roleOnPrimary, s),
		PrimaryContainer:   colorOf(rolePrimaryContainer, s),
		OnPrimaryContainer: colorOf(roleOnPrimaryContainer, s),

		Secondary:            colorOf(roleSecondary, s),
		OnSecondary:          colorOf(roleOnSecondary, s),
		SecondaryContainer:   colorOf(roleSecondaryContainer, s),
		OnSecondaryContainer: colorOf(roleOnSecondaryContainer, s),

		Tertiary:            colorOf(roleTertiary, s),
		OnTertiary:          colorOf(roleOnTertiary, s),
		TertiaryContainer:   colorOf(roleTertiaryContainer, s),
		OnTertiaryContainer: colorOf(roleOnTertiaryContainer, s),

		Error:            colorOf(roleError, s),
		OnError:          colorOf(roleOnError, s),
		ErrorContainer:   colorOf(roleErrorContainer, s),
		OnErrorContainer: colorOf(roleOnErrorContainer, s),

		Success: successColor(dark),

		Surface:                 colorOf(roleSurface, s),
		OnSurface:               colorOf(roleOnSurface, s),
		SurfaceVariant:          colorOf(roleSurfaceVariant, s),
		OnSurfaceVariant:        colorOf(roleOnSurfaceVariant, s),
		SurfaceDim:              colorOf(roleSurfaceDim, s),
		SurfaceBright:           colorOf(roleSurfaceBright, s),
		SurfaceContainerLowest:  colorOf(roleSurfaceContainerLowest, s),
		SurfaceContainerLow:     colorOf(roleSurfaceContainerLow, s),
		SurfaceContainer:        colorOf(roleSurfaceContainer, s),
		SurfaceContainerHigh:    colorOf(roleSurfaceContainerHigh, s),
		SurfaceContainerHighest: colorOf(roleSurfaceContainerHighest, s),

		Outline:        colorOf(roleOutline, s),
		OutlineVariant: colorOf(roleOutlineVariant, s),

		InverseSurface:   colorOf(roleInverseSurface, s),
		InverseOnSurface: colorOf(roleInverseOnSurface, s),
		InversePrimary:   colorOf(roleInversePrimary, s),

		Scrim:  colorOf(roleScrim, s),
		Shadow: colorOf(roleShadow, s),
	}
}

func successColor(dark bool) ui.Color {
	if dark {
		return successPalette.Tone(80)
	}
	return successPalette.Tone(40)
}

// WithAlpha returns c with an alpha byte.
func WithAlpha(c ui.Color, alpha uint8) ui.Color {
	c.A = alpha
	return c
}

// Mix blends a and b in sRGB by t (0 = a, 1 = b), alpha included. It is for
// tints of opaque tokens, not for compositing over an unknown background.
func Mix(a, b ui.Color, t float32) ui.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	mix := func(x, y uint8) uint8 {
		return uint8(float32(x)*(1-t) + float32(y)*t + 0.5)
	}
	return ui.Color{
		R: mix(a.R, b.R),
		G: mix(a.G, b.G),
		B: mix(a.B, b.B),
		A: mix(a.A, b.A),
	}
}

// StateLayer composites a translucent tint over base, returning an opaque
// colour when base is opaque. Use it for hover, focus and pressed states.
func StateLayer(base, tint ui.Color, opacity float32) ui.Color {
	if opacity <= 0 {
		return base
	}
	if opacity > 1 {
		opacity = 1
	}
	sa := float32(base.A) / 255
	ta := float32(tint.A) / 255 * opacity
	outA := ta + sa*(1-ta)
	if outA <= 0 {
		return ui.Transparent
	}
	mix := func(b, t uint8) uint8 {
		v := (float32(t)*ta + float32(b)*sa*(1-ta)) / outA
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint8(v + 0.5)
	}
	return ui.Color{R: mix(base.R, tint.R), G: mix(base.G, tint.G), B: mix(base.B, tint.B), A: uint8(outA*255 + 0.5)}
}

// Luminance is WCAG relative luminance.
func Luminance(c ui.Color) float64 {
	return 0.2126*linearized(c.R)/100 + 0.7152*linearized(c.G)/100 + 0.0722*linearized(c.B)/100
}

// Contrast is the WCAG contrast ratio of two opaque colours.
func Contrast(a, b ui.Color) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
