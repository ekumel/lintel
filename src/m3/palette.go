// Tonal palettes, following Material Color Utilities (Apache-2.0).

package m3

import "github.com/egoist/mygo/ui"

// TonalPalette is a hue and chroma; tones are solved on demand.
type TonalPalette struct {
	Hue    float64
	Chroma float64
}

func paletteOf(hue, chroma float64) *TonalPalette {
	return &TonalPalette{Hue: sanitizeDegrees(hue), Chroma: chroma}
}

// Tone returns the color at the given tone.
func (p *TonalPalette) Tone(tone float64) ui.Color { return p.HCT(tone).Color() }

// HCT returns the HCT at the given tone.
func (p *TonalPalette) HCT(tone float64) HCT { return hctFrom(p.Hue, p.Chroma, tone) }
