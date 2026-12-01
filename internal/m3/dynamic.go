// Material Dynamic Colors, ported from material-color-utilities (Apache-2.0)
// via material-colors 0.4.2. Only the roles the scheme exposes are implemented,
// and only at contrast level 0.

package m3

import (
	"math"

	"github.com/egoist/mygo/ui"
)

type dynamicScheme struct {
	source   HCT
	variant  Variant
	dark     bool
	palettes schemePalettes
}

type role int

const (
	rolePrimary role = iota
	roleOnPrimary
	rolePrimaryContainer
	roleOnPrimaryContainer
	roleSecondary
	roleOnSecondary
	roleSecondaryContainer
	roleOnSecondaryContainer
	roleTertiary
	roleOnTertiary
	roleTertiaryContainer
	roleOnTertiaryContainer
	roleError
	roleOnError
	roleErrorContainer
	roleOnErrorContainer
	roleBackground
	roleOnBackground
	roleSurface
	roleSurfaceDim
	roleSurfaceBright
	roleSurfaceContainerLowest
	roleSurfaceContainerLow
	roleSurfaceContainer
	roleSurfaceContainerHigh
	roleSurfaceContainerHighest
	roleOnSurface
	roleSurfaceVariant
	roleOnSurfaceVariant
	roleOutline
	roleOutlineVariant
	roleInverseSurface
	roleInverseOnSurface
	roleInversePrimary
	roleSurfaceTint
	roleScrim
	roleShadow
	roleHighestSurface
	roleCount
	roleNone role = -1
)

type tonePolarity int

const (
	polarityNearer tonePolarity = iota
	polarityLighter
	polarityDarker
)

type toneDeltaPair struct {
	subject, basis role
	delta          float64
	polarity       tonePolarity
	stayTogether   bool
}

func (s *dynamicScheme) isMonochrome() bool { return s.variant == VariantMonochrome }

func (s *dynamicScheme) isFidelity() bool {
	return s.variant == VariantFidelity || s.variant == VariantContent
}

func paletteFor(r role, s *dynamicScheme) *TonalPalette {
	switch r {
	case rolePrimary, roleOnPrimary, rolePrimaryContainer, roleOnPrimaryContainer, roleSurfaceTint, roleInversePrimary:
		return s.palettes.primary
	case roleSecondary, roleOnSecondary, roleSecondaryContainer, roleOnSecondaryContainer:
		return s.palettes.secondary
	case roleTertiary, roleOnTertiary, roleTertiaryContainer, roleOnTertiaryContainer:
		return s.palettes.tertiary
	case roleError, roleOnError, roleErrorContainer, roleOnErrorContainer:
		return s.palettes.error
	case roleSurfaceVariant, roleOnSurfaceVariant, roleOutline, roleOutlineVariant:
		return s.palettes.neutralVariant
	}
	return s.palettes.neutral
}

func pairFor(r role, s *dynamicScheme) *toneDeltaPair {
	switch r {
	case rolePrimary, rolePrimaryContainer:
		return &toneDeltaPair{subject: rolePrimaryContainer, basis: rolePrimary, delta: 10, polarity: polarityNearer}
	case roleSecondary, roleSecondaryContainer:
		return &toneDeltaPair{subject: roleSecondaryContainer, basis: roleSecondary, delta: 10, polarity: polarityNearer}
	case roleTertiary, roleTertiaryContainer:
		return &toneDeltaPair{subject: roleTertiaryContainer, basis: roleTertiary, delta: 10, polarity: polarityNearer}
	case roleError, roleErrorContainer:
		return &toneDeltaPair{subject: roleErrorContainer, basis: roleError, delta: 10, polarity: polarityNearer}
	}
	return nil
}

func backgroundFor(r role) role {
	switch r {
	case roleOnPrimary:
		return rolePrimary
	case roleOnPrimaryContainer:
		return rolePrimaryContainer
	case roleOnSecondary:
		return roleSecondary
	case roleOnSecondaryContainer:
		return roleSecondaryContainer
	case roleOnTertiary:
		return roleTertiary
	case roleOnTertiaryContainer:
		return roleTertiaryContainer
	case roleOnError:
		return roleError
	case roleOnErrorContainer:
		return roleErrorContainer
	case roleOnBackground:
		return roleBackground
	case roleOnSurface, roleSurfaceVariant, roleOnSurfaceVariant, roleOutline, roleOutlineVariant:
		return roleHighestSurface
	case roleInverseOnSurface, roleInversePrimary:
		return roleInverseSurface
	}
	return roleNone
}

func contrastFor(r role) float64 {
	switch r {
	case roleOnBackground:
		return 3.0
	case roleOnSurface, roleOnPrimary, roleOnPrimaryContainer, roleOnSecondary, roleOnSecondaryContainer,
		roleOnTertiary, roleOnTertiaryContainer, roleOnError, roleOnErrorContainer, roleInverseOnSurface:
		return 7.0
	case roleOnSurfaceVariant, roleInversePrimary, rolePrimary, roleSecondary, roleTertiary, roleError:
		return 4.5
	case rolePrimaryContainer, roleSecondaryContainer, roleTertiaryContainer, roleErrorContainer:
		return 1.0
	case roleOutline:
		return 3.0
	case roleOutlineVariant:
		return 1.0
	}
	return 0
}

// initialTone is the role's tone before contrast adjustments.
func initialTone(r role, s *dynamicScheme) float64 {
	d := s.dark
	switch r {
	case rolePrimary:
		if s.isMonochrome() {
			if d {
				return 100
			}
			return 0
		}
		if d {
			return 80
		}
		return 40
	case roleOnPrimary:
		if s.isMonochrome() {
			if d {
				return 10
			}
			return 90
		}
		if d {
			return 20
		}
		return 100
	case rolePrimaryContainer:
		switch {
		case s.isFidelity():
			return s.source.Tone
		case s.isMonochrome():
			if d {
				return 85
			}
			return 25
		case d:
			return 30
		default:
			return 90
		}
	case roleOnPrimaryContainer:
		switch {
		case s.isMonochrome():
			if d {
				return 0
			}
			return 100
		case s.isFidelity():
			return foregroundTone(getTone(rolePrimaryContainer, s), 4.5)
		case d:
			return 90
		default:
			return 10
		}
	case roleSecondary:
		if d {
			return 80
		}
		return 40
	case roleOnSecondary:
		if s.isMonochrome() {
			if d {
				return 10
			}
			return 100
		}
		if d {
			return 20
		}
		return 100
	case roleSecondaryContainer:
		if s.isMonochrome() {
			if d {
				return 30
			}
			return 90
		}
		if s.isFidelity() {
			initial := 30.0
			if !d {
				initial = 90
			}
			return findDesiredChromaByTone(s.palettes.secondary.Hue, s.palettes.secondary.Chroma, initial, !d)
		}
		if d {
			return 30
		}
		return 90
	case roleOnSecondaryContainer:
		if s.isFidelity() {
			return foregroundTone(initialTone(roleSecondaryContainer, s), 4.5)
		}
		if d {
			return 90
		}
		return 10
	case roleTertiary:
		if s.isMonochrome() {
			if d {
				return 90
			}
			return 25
		}
		if d {
			return 80
		}
		return 40
	case roleOnTertiary:
		if s.isMonochrome() {
			if d {
				return 10
			}
			return 90
		}
		if d {
			return 20
		}
		return 100
	case roleTertiaryContainer:
		switch {
		case s.isMonochrome():
			if d {
				return 60
			}
			return 49
		case s.isFidelity():
			h := fixIfDisliked(s.palettes.tertiary.HCT(s.source.Tone))
			return h.Tone
		case d:
			return 30
		default:
			return 90
		}
	case roleOnTertiaryContainer:
		switch {
		case s.isMonochrome():
			if d {
				return 0
			}
			return 100
		case s.isFidelity():
			return foregroundTone(getTone(roleTertiaryContainer, s), 4.5)
		case d:
			return 90
		default:
			return 10
		}
	case roleError:
		if d {
			return 80
		}
		return 40
	case roleOnError:
		if d {
			return 20
		}
		return 100
	case roleErrorContainer:
		if d {
			return 30
		}
		return 90
	case roleOnErrorContainer:
		if d {
			return 90
		}
		return 10
	case roleBackground, roleSurface:
		if d {
			return 6
		}
		return 98
	case roleOnBackground:
		if d {
			return 90
		}
		return 10
	case roleSurfaceDim:
		if d {
			return 6
		}
		return 87
	case roleSurfaceBright:
		if d {
			return 24
		}
		return 98
	case roleSurfaceContainerLowest:
		if d {
			return 4
		}
		return 100
	case roleSurfaceContainerLow:
		if d {
			return 10
		}
		return 96
	case roleSurfaceContainer:
		if d {
			return 12
		}
		return 94
	case roleSurfaceContainerHigh:
		if d {
			return 17
		}
		return 92
	case roleSurfaceContainerHighest:
		if d {
			return 22
		}
		return 90
	case roleOnSurface:
		if d {
			return 90
		}
		return 10
	case roleSurfaceVariant:
		if d {
			return 30
		}
		return 90
	case roleOnSurfaceVariant:
		if d {
			return 80
		}
		return 30
	case roleOutline:
		if d {
			return 60
		}
		return 50
	case roleOutlineVariant:
		if d {
			return 30
		}
		return 80
	case roleInverseSurface:
		if d {
			return 90
		}
		return 20
	case roleInverseOnSurface:
		if d {
			return 20
		}
		return 95
	case roleInversePrimary:
		if d {
			return 40
		}
		return 80
	case roleSurfaceTint:
		if d {
			return 80
		}
		return 40
	case roleScrim, roleShadow:
		return 0
	case roleHighestSurface:
		if d {
			return 24
		}
		return 87
	}
	return 0
}

func getTone(r role, s *dynamicScheme) float64 {
	if pair := pairFor(r, s); pair != nil {
		bgTone := getTone(roleHighestSurface, s)
		aIsNearer := pair.polarity == polarityNearer ||
			(pair.polarity == polarityLighter && !s.dark) ||
			(pair.polarity == polarityDarker && s.dark)
		nearer, farther := pair.subject, pair.basis
		if !aIsNearer {
			nearer, farther = farther, nearer
		}
		amNearer := r == nearer
		expansionDir := -1.0
		if s.dark {
			expansionDir = 1.0
		}

		nContrast := contrastFor(nearer)
		fContrast := contrastFor(farther)

		n := initialTone(nearer, s)
		if ratioOfTones(bgTone, n) < nContrast {
			n = foregroundTone(bgTone, nContrast)
		}
		f := initialTone(farther, s)
		if ratioOfTones(bgTone, f) < fContrast {
			f = foregroundTone(bgTone, fContrast)
		}

		if (f-n)*expansionDir < pair.delta {
			f = clamp(pair.delta*expansionDir+n, 0, 100)
			if (f-n)*expansionDir < pair.delta {
				n = clamp(f-pair.delta*expansionDir, 0, 100)
			}
		}

		if n >= 50 && n < 60 {
			if expansionDir > 0 {
				n = 60
				f = math.Max(f, pair.delta*expansionDir+n)
			} else {
				n = 49
				f = math.Min(f, pair.delta*expansionDir+n)
			}
		} else if f >= 50 && f < 60 {
			if pair.stayTogether {
				if expansionDir > 0 {
					n = 60
					f = math.Max(f, pair.delta*expansionDir+n)
				} else {
					n = 49
					f = math.Min(f, pair.delta*expansionDir+n)
				}
			} else if expansionDir > 0 {
				f = 60
			} else {
				f = 49
			}
		}

		if amNearer {
			return n
		}
		return f
	}

	answer := initialTone(r, s)
	if bg := backgroundFor(r); bg != roleNone {
		bgTone := getTone(bg, s)
		desired := contrastFor(r)
		if ratioOfTones(bgTone, answer) < desired {
			answer = foregroundTone(bgTone, desired)
		}
	}
	return answer
}

func colorOf(r role, s *dynamicScheme) ui.Color {
	return paletteFor(r, s).Tone(getTone(r, s))
}

func foregroundTone(bgTone, ratio float64) float64 {
	lighterTone := lighterUnsafe(bgTone, ratio)
	darkerTone := darkerUnsafe(bgTone, ratio)
	lighterRatio := ratioOfTones(lighterTone, bgTone)
	darkerRatio := ratioOfTones(darkerTone, bgTone)
	preferLighter := tonePrefersLightForeground(bgTone)

	if preferLighter {
		negligible := math.Abs(lighterRatio-darkerRatio) < 0.1 && lighterRatio < ratio && darkerRatio < ratio
		if lighterRatio >= ratio || lighterRatio >= darkerRatio || negligible {
			return lighterTone
		}
		return darkerTone
	}
	if darkerRatio >= ratio || darkerRatio >= lighterRatio {
		return darkerTone
	}
	return lighterTone
}

func lighterUnsafe(tone, ratio float64) float64 {
	l := lighter(tone, ratio)
	if l < 0 {
		return 100
	}
	return l
}

func darkerUnsafe(tone, ratio float64) float64 {
	d := darker(tone, ratio)
	if d < 0 {
		return 0
	}
	return d
}

func lighter(tone, ratio float64) float64 {
	if tone < 0 || tone > 100 {
		return -1
	}
	darkY := yFromLstar(tone)
	lightY := ratio*(darkY+5.0) - 5.0
	realRatio := ratioOfYs(lightY, darkY)
	delta := math.Abs(realRatio - ratio)
	if realRatio < ratio && delta > 0.04 {
		return -1
	}
	l := lstarFromY(lightY) + 0.4
	if l < 0 || l > 100 {
		return -1
	}
	return l
}

func darker(tone, ratio float64) float64 {
	if tone < 0 || tone > 100 {
		return -1
	}
	lightY := yFromLstar(tone)
	darkY := (lightY+5.0)/ratio - 5.0
	realRatio := ratioOfYs(darkY, lightY)
	delta := math.Abs(realRatio - ratio)
	if realRatio < ratio && delta > 0.04 {
		return -1
	}
	d := lstarFromY(darkY) - 0.4
	if d < 0 || d > 100 {
		return -1
	}
	return d
}

func ratioOfTones(t1, t2 float64) float64 {
	t1 = clamp(t1, 0, 100)
	t2 = clamp(t2, 0, 100)
	return ratioOfYs(yFromLstar(t1), yFromLstar(t2))
}

func ratioOfYs(y1, y2 float64) float64 {
	lighterY, darkerY := y1, y2
	if darkerY > lighterY {
		lighterY, darkerY = darkerY, lighterY
	}
	return (lighterY + 5.0) / (darkerY + 5.0)
}

func tonePrefersLightForeground(tone float64) bool {
	return math.Round(tone) < 60
}

func findDesiredChromaByTone(hue, chroma, tone float64, byDecreasing bool) float64 {
	answer := tone
	closest := hctFrom(hue, chroma, tone)
	if closest.Chroma < chroma {
		peak := closest.Chroma
		for {
			if byDecreasing {
				answer--
			} else {
				answer++
			}
			if answer < 0 || answer > 100 {
				break
			}
			potential := hctFrom(hue, chroma, answer)
			if peak > potential.Chroma {
				break
			}
			if math.Abs(potential.Chroma-chroma) < 0.4 {
				break
			}
			if math.Abs(potential.Chroma-chroma) < math.Abs(closest.Chroma-chroma) {
				closest = potential
			}
			if potential.Chroma > peak {
				peak = potential.Chroma
			}
		}
	}
	return answer
}
