// HCT: hue, chroma, tone, following Material Color Utilities (Apache-2.0).

package m3

import "github.com/egoist/mygo/ui"

// HCT is a color in the hue/chroma/tone space; ARGB is the quantized sRGB
// color that produced it.
type HCT struct {
	Hue    float64
	Chroma float64
	Tone   float64
	ARGB   uint32
}

// hctFromARGB measures an sRGB color in HCT.
func hctFromARGB(argb uint32) HCT {
	xyz := xyzFromARGB(argb)
	cam := cam16FromXYZ(xyz[0], xyz[1], xyz[2])
	return HCT{
		Hue:    cam.hue,
		Chroma: cam.chroma,
		Tone:   lstarFromY(xyz[1]),
		ARGB:   argb,
	}
}

// hctFrom solves for the sRGB color with the requested hue, chroma and tone,
// then measures the result the way material-colors does; the returned hue and
// chroma can differ from the request when it is outside the sRGB gamut.
func hctFrom(hue, chroma, tone float64) HCT {
	return hctFromARGB(solveHCT(hue, chroma, tone))
}

// Color returns the quantized color.
func (h HCT) Color() ui.Color { return uiFromARGB(h.ARGB) }
