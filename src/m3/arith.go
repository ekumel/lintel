// Color arithmetic ported from material-color-utilities (Apache-2.0).
//
// The sRGB, XYZ, L* and ARGB conversions and their constants come from
// material-colors 0.4.2 (the crate matugen 4.2.0 links); only the parts the
// palette generator needs are kept.

package m3

import (
	"math"

	"github.com/egoist/mygo/ui"
)

var srgbToXYZ = [3][3]float64{
	{0.41233895, 0.35762064, 0.18051042},
	{0.2126, 0.7152, 0.0722},
	{0.01932141, 0.11916382, 0.95034478},
}

var xyzToSrgb = [3][3]float64{
	{3.2413774792388685, -1.5376652402851851, -0.49885366846268053},
	{-0.9691452513005321, 1.8758853451067872, 0.04156585616912061},
	{0.05562093689691305, -0.20395524564742123, 1.0571799111220335},
}

var whitePointD65 = [3]float64{95.047, 100.0, 108.883}

const (
	labE     = 216.0 / 24389.0
	labKappa = 24389.0 / 27.0
)

func multiply(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

// linearized converts an 8-bit sRGB channel to linear light on a 0..100
// scale, as material-colors does.
func linearized(channel uint8) float64 {
	n := float64(channel) / 255.0
	if n <= 0.040449936 {
		return n / 12.92 * 100.0
	}
	return math.Pow((n+0.055)/1.055, 2.4) * 100.0
}

// delinearized converts linear light on a 0..100 scale to an 8-bit sRGB
// channel, rounding and clamping the way material-colors does.
func delinearized(v float64) uint8 {
	n := v / 100.0
	var d float64
	if n <= 0.0031308 {
		d = n * 12.92
	} else {
		d = 1.055*math.Pow(n, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(clamp(d*255.0, 0, 255)))
}

func xyzFromARGB(argb uint32) [3]float64 {
	r := linearized(uint8(argb >> 16))
	g := linearized(uint8(argb >> 8))
	b := linearized(uint8(argb))
	return multiply(srgbToXYZ, [3]float64{r, g, b})
}

func argbFromXYZ(xyz [3]float64) uint32 {
	lin := multiply(xyzToSrgb, xyz)
	return argbFromLinearLinear(lin[0], lin[1], lin[2])
}

func argbFromLinearLinear(r, g, b float64) uint32 {
	return 0xFF000000 |
		uint32(delinearized(r))<<16 |
		uint32(delinearized(g))<<8 |
		uint32(delinearized(b))
}

// yFromLstar converts a CIE L* value to relative luminance on a 0..100 scale.
func yFromLstar(lstar float64) float64 {
	return 100.0 * labInvf((lstar+16.0)/116.0)
}

// lstarFromY converts relative luminance on a 0..100 scale to CIE L*.
func lstarFromY(y float64) float64 {
	return labF(y/100.0)*116.0 - 16.0
}

func labF(t float64) float64 {
	if t > labE {
		return math.Cbrt(t)
	}
	return (labKappa*t + 16.0) / 116.0
}

func labInvf(ft float64) float64 {
	ft3 := ft * ft * ft
	if ft3 > labE {
		return ft3
	}
	return (116.0*ft - 16.0) / labKappa
}

// labFromARGB returns CIE L*a*b* (D65) for the temperature cache.
func labFromARGB(argb uint32) [3]float64 {
	xyz := xyzFromARGB(argb)
	fx := labF(xyz[0] / whitePointD65[0])
	fy := labF(xyz[1] / whitePointD65[1])
	fz := labF(xyz[2] / whitePointD65[2])
	return [3]float64{
		116.0*fy - 16.0,
		500.0 * (fx - fy),
		200.0 * (fy - fz),
	}
}

func argbFromUIColor(c ui.Color) uint32 {
	return uint32(c.A)<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

func uiFromARGB(argb uint32) ui.Color {
	return ui.Color{
		R: uint8(argb >> 16),
		G: uint8(argb >> 8),
		B: uint8(argb),
		A: uint8(argb >> 24),
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func signum(v float64) float64 {
	if v < 0 {
		return -1
	}
	if v > 0 {
		return 1
	}
	return 0
}

// sanitizeDegrees normalizes an angle to [0, 360).
func sanitizeDegrees(deg float64) float64 {
	deg = math.Mod(deg, 360.0)
	if deg < 0 {
		deg += 360.0
	}
	return deg
}

// differenceDegrees returns the shortest angular distance between two angles.
func differenceDegrees(a, b float64) float64 {
	return 180.0 - math.Abs(math.Abs(a-b)-180.0)
}
