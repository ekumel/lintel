// CAM16 color appearance model, ported from material-color-utilities
// (Apache-2.0), via material-colors 0.4.2.
//
// Only the forward and inverse transforms used by HCT and the Gamut solver are
// kept: hue, chroma and lightness J.

package m3

import (
	"math"
	"sync"
)

const pi = math.Pi

// viewingConditions caches the CAM16 constants that depend only on the
// environment. The sRGB default is the only one implemented here.
type viewingConditions struct {
	backgroundYToWhitePointY float64
	aw                       float64
	nbb                      float64
	ncb                      float64
	c                        float64
	nc                       float64
	rgbD                     [3]float64
	fl                       float64
	flRoot                   float64
	z                        float64
}

var (
	standardVC     *viewingConditions
	standardVCOnce sync.Once
)

func defaultViewingConditions() *viewingConditions {
	standardVCOnce.Do(func() {
		standardVC = makeViewingConditions()
	})
	return standardVC
}

func makeViewingConditions() *viewingConditions {
	adaptingLuminance := 200.0 / pi * yFromLstar(50.0) / 100.0
	backgroundLstar := math.Max(0.1, 50.0)
	surround := 2.0

	xyz := whitePointD65
	rw := 0.401288*xyz[0] + 0.650173*xyz[1] - 0.051461*xyz[2]
	gw := -0.250268*xyz[0] + 1.204414*xyz[1] + 0.045854*xyz[2]
	bw := -0.002079*xyz[0] + 0.048952*xyz[1] + 0.953127*xyz[2]

	f := 0.8 + surround/10.0
	var c float64
	if f >= 0.9 {
		c = lerp(0.59, 0.69, (f-0.9)*10.0)
	} else {
		c = lerp(0.525, 0.59, (f-0.8)*10.0)
	}
	d := f * (1.0 - (1.0/3.6)*math.Exp((-adaptingLuminance-42.0)/92.0))
	d = clamp(d, 0.0, 1.0)
	nc := f

	rgbD := [3]float64{
		d*(100.0/rw) + 1.0 - d,
		d*(100.0/gw) + 1.0 - d,
		d*(100.0/bw) + 1.0 - d,
	}

	k := 1.0 / (5.0*adaptingLuminance + 1.0)
	k4 := k * k * k * k
	k4f := 1.0 - k4
	fl := k4*adaptingLuminance + 0.1*k4f*k4f*math.Cbrt(5.0*adaptingLuminance)
	n := yFromLstar(backgroundLstar) / whitePointD65[1]
	z := 1.48 + math.Sqrt(n)
	nbb := 0.725 / math.Pow(n, 0.2)
	ncb := nbb

	raf := [3]float64{
		math.Pow(fl*rgbD[0]*rw/100.0, 0.42),
		math.Pow(fl*rgbD[1]*gw/100.0, 0.42),
		math.Pow(fl*rgbD[2]*bw/100.0, 0.42),
	}
	ra := [3]float64{
		400.0 * raf[0] / (raf[0] + 27.13),
		400.0 * raf[1] / (raf[1] + 27.13),
		400.0 * raf[2] / (raf[2] + 27.13),
	}
	aw := (40.0*ra[0] + 20.0*ra[1] + ra[2]) / 20.0 * nbb

	return &viewingConditions{
		backgroundYToWhitePointY: n,
		aw:                       aw,
		nbb:                      nbb,
		ncb:                      ncb,
		c:                        c,
		nc:                       nc,
		rgbD:                     rgbD,
		fl:                       fl,
		flRoot:                   math.Pow(fl, 0.25),
		z:                        z,
	}
}

// cam16 holds the components HCT needs.
type cam16 struct {
	hue    float64
	chroma float64
	j      float64
}

func cam16FromXYZ(x, y, z float64) cam16 {
	return cam16FromXYZInVC(x, y, z, defaultViewingConditions())
}

func cam16FromXYZInVC(x, y, z float64, vc *viewingConditions) cam16 {
	rc := 0.401288*x + 0.650173*y - 0.051461*z
	gc := -0.250268*x + 1.204414*y + 0.045854*z
	bc := -0.002079*x + 0.048952*y + 0.953127*z

	rd := vc.rgbD[0] * rc
	gd := vc.rgbD[1] * gc
	bd := vc.rgbD[2] * bc

	raf := math.Pow(vc.fl*math.Abs(rd)/100.0, 0.42)
	gaf := math.Pow(vc.fl*math.Abs(gd)/100.0, 0.42)
	baf := math.Pow(vc.fl*math.Abs(bd)/100.0, 0.42)

	ra := signum(rd) * 400.0 * raf / (raf + 27.13)
	ga := signum(gd) * 400.0 * gaf / (gaf + 27.13)
	ba := signum(bd) * 400.0 * baf / (baf + 27.13)

	a := (11.0*ra + -12.0*ga + ba) / 11.0
	b := (ra + ga - 2.0*ba) / 9.0
	u := (20.0*ra + 20.0*ga + 21.0*ba) / 20.0
	p2 := (40.0*ra + 20.0*ga + ba) / 20.0

	atanDegrees := math.Atan2(b, a) * 180.0 / pi
	hue := math.Mod(atanDegrees+360.0, 360.0)

	ac := p2 * vc.nbb
	j := 100.0 * math.Pow(ac/vc.aw, vc.c*vc.z)

	huePrime := hue
	if hue < 20.14 {
		huePrime += 360.0
	}
	eHue := 0.25 * (math.Cos(huePrime*pi/180.0+2.0) + 3.8)
	p1 := 50000.0 / 13.0 * eHue * vc.nc * vc.ncb
	t := p1 * math.Hypot(a, b) / (u + 0.305)
	alpha := math.Pow(t, 0.9) * math.Pow(1.64-math.Pow(0.29, vc.backgroundYToWhitePointY), 0.73)
	c := alpha * math.Sqrt(j/100.0)

	return cam16{hue: hue, chroma: c, j: j}
}

func cam16FromJCH(j, c, h float64) cam16 {
	return cam16{hue: h, chroma: c, j: j}
}

func (c cam16) xyz() (x, y, z float64) {
	return c.xyzInVC(defaultViewingConditions())
}

func (c cam16) xyzInVC(vc *viewingConditions) (x, y, z float64) {
	var alpha float64
	if c.chroma == 0.0 || c.j == 0.0 {
		alpha = 0.0
	} else {
		alpha = c.chroma / math.Sqrt(c.j/100.0)
	}

	base := 1.64 - math.Pow(0.29, vc.backgroundYToWhitePointY)
	t := math.Pow(alpha/math.Pow(base, 0.73), 1.0/0.9)
	hRad := c.hue * pi / 180.0

	eHue := 0.25 * (math.Cos(hRad+2.0) + 3.8)
	ac := vc.aw * math.Pow(c.j/100.0, 1.0/vc.c/vc.z)
	p1 := eHue * (50000.0 / 13.0) * vc.nc * vc.ncb
	p2 := ac / vc.nbb

	gamma := 23.0 * (p2 + 0.305) * t / (23.0*p1 + 11.0*t*math.Cos(hRad) + 108.0*t*math.Sin(hRad))
	a := gamma * math.Cos(hRad)
	b := gamma * math.Sin(hRad)

	ra := (460.0*p2 + 451.0*a + 288.0*b) / 1403.0
	ga := (460.0*p2 - 891.0*a - 261.0*b) / 1403.0
	ba := (460.0*p2 - 220.0*a - 6300.0*b) / 1403.0

	rcBase := math.Max(0, (27.13*math.Abs(ra))/(400.0-math.Abs(ra)))
	gcBase := math.Max(0, (27.13*math.Abs(ga))/(400.0-math.Abs(ga)))
	bcBase := math.Max(0, (27.13*math.Abs(ba))/(400.0-math.Abs(ba)))

	rc := signum(ra) * (100.0 / vc.fl) * math.Pow(rcBase, 1.0/0.42)
	gc := signum(ga) * (100.0 / vc.fl) * math.Pow(gcBase, 1.0/0.42)
	bc := signum(ba) * (100.0 / vc.fl) * math.Pow(bcBase, 1.0/0.42)

	rf := rc / vc.rgbD[0]
	gf := gc / vc.rgbD[1]
	bf := bc / vc.rgbD[2]

	x = 1.86206786*rf - 1.01125463*gf + 0.14918677*bf
	y = 0.38752654*rf + 0.62144744*gf - 0.00897398*bf
	z = -0.01584150*rf - 0.03412294*gf + 1.04996444*bf
	return x, y, z
}

func argbFromCam16(c cam16) uint32 {
	x, y, z := c.xyz()
	return argbFromXYZ([3]float64{x, y, z})
}
