package wallpaper

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
)

// Tone is the light or dark classification of a wallpaper.
type Tone int

const (
	ToneUnknown Tone = iota
	ToneDark
	ToneLight
)

// ToneThreshold is the WCAG relative-luminance crossover between black and
// white text contrast. L <= ToneThreshold is dark, L > ToneThreshold is light.
const ToneThreshold = 0.179129

// maxToneSamples bounds the work for very large wallpapers. The image is
// sampled on a regular grid instead of being resized.
const maxToneSamples = 16384

// Classify returns the average WCAG relative luminance of img classified as
// dark or light. Fully transparent pixels are ignored.
func Classify(img image.Image) Tone {
	if img == nil {
		return ToneUnknown
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ToneUnknown
	}

	step := int(math.Floor(math.Sqrt(float64(w*h) / maxToneSamples)))
	if step < 1 {
		step = 1
	}

	var sum float64
	var count int
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 128 {
				continue
			}
			sum += relativeLuminance(c)
			count++
		}
	}
	if count == 0 {
		return ToneUnknown
	}
	if sum/float64(count) <= ToneThreshold {
		return ToneDark
	}
	return ToneLight
}

func relativeLuminance(c color.NRGBA) float64 {
	return 0.2126*linearize(float64(c.R)/255) +
		0.7152*linearize(float64(c.G)/255) +
		0.0722*linearize(float64(c.B)/255)
}

func linearize(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// Tone classifies the decoded wallpaper once and caches the result.
func (a *Art) Tone() Tone {
	if a == nil {
		return ToneUnknown
	}
	a.toneOnce.Do(func() {
		if len(a.raw) == 0 {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(a.raw))
		if err != nil {
			return
		}
		a.tone = Classify(img)
	})
	return a.tone
}
