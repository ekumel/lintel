// HCT solver, ported from material-color-utilities (Apache-2.0) via
// material-colors 0.4.2.
//
// The solver inverts the CAM16 forward model to find an sRGB color with a
// requested hue, chroma and L*. When the request is outside the sRGB gamut it
// keeps hue and tone and moves the color to the gamut boundary, matching the
// Rust implementation matugen uses.

package m3

import (
	"math"
)

var scaledDiscountFromLinRGB = [3][3]float64{
	{0.001200833568784504, 0.002389694492170889, 0.0002795742885861124},
	{0.0005891086651375999, 0.0029785502573438758, 0.0003270666104008398},
	{0.00010146692491640572, 0.0005364214359186694, 0.0032979401770712076},
}

var linRGBFromScaledDiscount = [3][3]float64{
	{1373.2198709594231, -1100.4251190754821, -7.278681089101213},
	{-271.815969077903, 559.6580465940733, -32.46047482791194},
	{1.9622899599665666, -57.173814538844006, 308.7233197812385},
}

var yFromLinRGB = [3]float64{0.2126, 0.7152, 0.0722}

// solveHCT returns an ARGB color with the requested hue, chroma and L*.
func solveHCT(hueDegrees, chroma, lstar float64) uint32 {
	if chroma < 0.0001 || lstar <= 0.0001 || lstar >= 99.9999 {
		return argbFromLstar(lstar)
	}

	hue := sanitizeDegrees(hueDegrees)
	hueRadians := hue * pi / 180.0
	y := yFromLstar(lstar)

	if argb, ok := findResultByJ(hueRadians, chroma, y); ok {
		return argb
	}

	lin := bisectToLimit(y, hueRadians)
	return argbFromLinearLinear(lin[0], lin[1], lin[2])
}

// argbFromLstar returns the gray with the given L*.
func argbFromLstar(lstar float64) uint32 {
	y := yFromLstar(lstar)
	component := uint32(delinearized(y))
	return 0xFF000000 | component<<16 | component<<8 | component
}

// findResultByJ runs Newton's method on J for a requested Y at a fixed hue and
// chroma. It reports false when the result is outside the sRGB gamut.
func findResultByJ(hueRadians, chroma, y float64) (uint32, bool) {
	vc := defaultViewingConditions()
	j := math.Sqrt(y) * 11.0

	tInnerCoeff := 1.0 / math.Pow(1.64-math.Pow(0.29, vc.backgroundYToWhitePointY), 0.73)
	eHue := 0.25 * (math.Cos(hueRadians+2.0) + 3.8)
	p1 := eHue * (50000.0 / 13.0) * vc.nc * vc.ncb
	hSin := math.Sin(hueRadians)
	hCos := math.Cos(hueRadians)

	for iterationRound := 0; iterationRound < 5; iterationRound++ {
		jNormalized := j / 100.0
		var alpha float64
		if chroma == 0 || j == 0 {
			alpha = 0
		} else {
			alpha = chroma / math.Sqrt(jNormalized)
		}

		t := math.Pow(alpha*tInnerCoeff, 1.0/0.9)
		ac := vc.aw * math.Pow(jNormalized, 1.0/vc.c/vc.z)
		p2 := ac / vc.nbb

		gamma := 23.0 * (p2 + 0.305) * t / (23.0*p1 + 11.0*t*hCos + 108.0*t*hSin)
		a := gamma * hCos
		b := gamma * hSin

		ra := (460.0*p2 + 451.0*a + 288.0*b) / 1403.0
		ga := (460.0*p2 - 891.0*a - 261.0*b) / 1403.0
		ba := (460.0*p2 - 220.0*a - 6300.0*b) / 1403.0

		rScaled := inverseChromaticAdaptation(ra)
		gScaled := inverseChromaticAdaptation(ga)
		bScaled := inverseChromaticAdaptation(ba)

		lin := matrixRow(linRGBFromScaledDiscount, [3]float64{rScaled, gScaled, bScaled})

		if lin[0] < 0 || lin[1] < 0 || lin[2] < 0 {
			return 0, false
		}

		fnj := yFromLinRGB[0]*lin[0] + yFromLinRGB[1]*lin[1] + yFromLinRGB[2]*lin[2]
		if fnj <= 0 {
			return 0, false
		}

		if iterationRound == 4 || math.Abs(fnj-y) < 0.002 {
			if lin[0] > 100.01 || lin[1] > 100.01 || lin[2] > 100.01 {
				return 0, false
			}
			return argbFromLinearLinear(lin[0], lin[1], lin[2]), true
		}

		j = j - (fnj-y)*j/(2.0*fnj)
	}

	return 0, false
}

func inverseChromaticAdaptation(adapted float64) float64 {
	adaptedAbs := math.Abs(adapted)
	base := math.Max(0, (27.13*adaptedAbs)/(400.0-adaptedAbs))
	return signum(adapted) * math.Pow(base, 1.0/0.42)
}

// matrixRow multiplies a row vector by a matrix, the convention used by
// material-colors' matrix_multiply.
func matrixRow(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func sanitizeRadians(angle float64) float64 {
	return math.Mod(angle+8.0*pi, 2.0*pi)
}

func trueDelinearized(component float64) float64 {
	normalized := component / 100.0
	var d float64
	if normalized <= 0.0031308 {
		d = normalized * 12.92
	} else {
		d = 1.055*math.Pow(normalized, 1.0/2.4) - 0.055
	}
	return d * 255.0
}

func chromaticAdaptation(component float64) float64 {
	af := math.Pow(math.Abs(component), 0.42)
	return signum(component) * 400.0 * af / (af + 27.13)
}

func hueOf(linRGB [3]float64) float64 {
	scaled := matrixRow(scaledDiscountFromLinRGB, linRGB)
	ra := chromaticAdaptation(scaled[0])
	ga := chromaticAdaptation(scaled[1])
	ba := chromaticAdaptation(scaled[2])
	a := (11.0*ra - 12.0*ga + ba) / 11.0
	b := (ra + ga - 2.0*ba) / 9.0
	return math.Atan2(b, a)
}

func areInCyclicOrder(a, b, c float64) bool {
	deltaAB := sanitizeRadians(b - a)
	deltaAC := sanitizeRadians(c - a)
	return deltaAB < deltaAC
}

func intercept(source, mid, target float64) float64 {
	return (mid - source) / (target - source)
}

func lerpPoint(source [3]float64, t float64, target [3]float64) [3]float64 {
	return [3]float64{
		source[0] + (target[0]-source[0])*t,
		source[1] + (target[1]-source[1])*t,
		source[2] + (target[2]-source[2])*t,
	}
}

func setCoordinate(source [3]float64, coordinate float64, target [3]float64, axis int) [3]float64 {
	t := intercept(source[axis], coordinate, target[axis])
	return lerpPoint(source, t, target)
}

func isBounded(x float64) bool { return x >= 0 && x <= 100 }

// nthVertex returns the nth vertex of the polygon where the plane Y = y cuts
// the linear RGB cube, or a sentinel when the vertex is outside the cube.
func nthVertex(y float64, n int) [3]float64 {
	kR := yFromLinRGB[0]
	kG := yFromLinRGB[1]
	kB := yFromLinRGB[2]

	coordA := 0.0
	if n%4 > 1 {
		coordA = 100.0
	}
	coordB := 0.0
	if n%2 != 0 {
		coordB = 100.0
	}

	if n < 4 {
		g, b := coordA, coordB
		r := (y - g*kG - b*kB) / kR
		if isBounded(r) {
			return [3]float64{r, g, b}
		}
		return [3]float64{-1, -1, -1}
	}
	if n < 8 {
		b, r := coordA, coordB
		g := (y - r*kR - b*kB) / kG
		if isBounded(g) {
			return [3]float64{r, g, b}
		}
		return [3]float64{-1, -1, -1}
	}
	r, g := coordA, coordB
	b := (y - r*kR - g*kG) / kB
	if isBounded(b) {
		return [3]float64{r, g, b}
	}
	return [3]float64{-1, -1, -1}
}

func bisectToSegment(y, targetHue float64) [2][3]float64 {
	left := [3]float64{-1, -1, -1}
	right := left
	leftHue, rightHue := 0.0, 0.0
	initialized := false
	uncut := true

	for n := 0; n < 12; n++ {
		mid := nthVertex(y, n)
		if mid[0] < 0 {
			continue
		}
		midHue := hueOf(mid)
		if !initialized {
			left, right = mid, mid
			leftHue, rightHue = midHue, midHue
			initialized = true
			continue
		}
		if uncut || areInCyclicOrder(leftHue, midHue, rightHue) {
			uncut = false
			if areInCyclicOrder(leftHue, targetHue, midHue) {
				right, rightHue = mid, midHue
			} else {
				left, leftHue = mid, midHue
			}
		}
	}

	return [2][3]float64{left, right}
}

func criticalPlaneBelow(x float64) int {
	return int(math.Floor(x - 0.5))
}

func criticalPlaneAbove(x float64) int {
	return int(math.Ceil(x - 0.5))
}

// bisectToLimit finds the color with the given Y and hue on the gamut
// boundary.
func bisectToLimit(y, targetHue float64) [3]float64 {
	segment := bisectToSegment(y, targetHue)
	left := segment[0]
	leftHue := hueOf(left)
	right := segment[1]

	for axis := 0; axis < 3; axis++ {
		if math.Abs(left[axis]-right[axis]) > 1e-15 {
			var lPlane, rPlane int
			if left[axis] < right[axis] {
				lPlane = criticalPlaneBelow(trueDelinearized(left[axis]))
				rPlane = criticalPlaneAbove(trueDelinearized(right[axis]))
			} else {
				lPlane = criticalPlaneAbove(trueDelinearized(left[axis]))
				rPlane = criticalPlaneBelow(trueDelinearized(right[axis]))
			}

			for i := 0; i < 8; i++ {
				if absInt(rPlane-lPlane) <= 1 {
					break
				}
				mPlane := int(math.Floor(float64(lPlane+rPlane) / 2.0))
				mPlane = clampInt(mPlane, 0, len(criticalPlanes)-1)
				midPlaneCoordinate := criticalPlanes[mPlane]
				mid := setCoordinate(left, midPlaneCoordinate, right, axis)
				midHue := hueOf(mid)

				if areInCyclicOrder(leftHue, targetHue, midHue) {
					right = mid
					rPlane = mPlane
				} else {
					left = mid
					leftHue = midHue
					lPlane = mPlane
				}
			}
		}
	}

	return [3]float64{
		(left[0] + right[0]) / 2.0,
		(left[1] + right[1]) / 2.0,
		(left[2] + right[2]) / 2.0,
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
