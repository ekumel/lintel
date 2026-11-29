package m3

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Slider metrics of the Material 3 Expressive slider.
const (
	sliderTrackHeight  = 16
	sliderTrackRadius  = 8
	sliderHandleWidth  = 6
	sliderHandleHeight = 34
	sliderHandleRadius = sliderHandleWidth / 2
	sliderGap          = 4
	sliderStopRadius   = 4
	sliderHeight       = 40
)

// Slider is a Material 3 Expressive slider: a thick rounded track with a
// vertical bar handle that sits in a gap of the track. The pointer is bound
// to the caller's value, so the caller reads it after the view is built and
// writes it back to its own state.
//
// The value must live in a stable pointer: MyGo binds it to the slider node
// on every build, so a fresh local each frame would lose the drag.
//
// The slider draws the track only. The label and the value belong to the
// caller, which usually puts them on one line above the track.
//
// It returns the element and whether the value changed in this build pass.
//
// step is the granularity of the value. Zero keeps the default of MyGo,
// which is one hundredth of the range.
func Slider(c *ui.Context, t *Theme, value *float64, lo, hi, step float64, label string) (ui.Element, bool) {
	s := ui.SliderBase(c, value, lo, hi).
		FillWidth().
		Height(sliderHeight).
		PaddingX(sliderHandleWidth / 2).
		Label(label)
	if step > 0 {
		s = s.Step(step)
	}
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		drawSlider(p, r, t, *value, lo, hi)
	})
	return s, s.Changed()
}

// drawSlider paints the Expressive slider: the track is interrupted around
// the handle, and the handle is a vertical bar of the active colour.
func drawSlider(p *ui.Painter, r ui.Rect, t *Theme, value, lo, hi float64) {
	frac := 0.0
	if hi > lo {
		frac = (value - lo) / (hi - lo)
	}
	frac = math.Max(0, math.Min(1, frac))

	left := r.X + sliderHandleWidth/2
	width := r.W - sliderHandleWidth
	if width < 0 {
		width = 0
	}
	center := left + float32(frac)*width
	top := r.Y + (r.H-sliderTrackHeight)/2

	handleR := float32(sliderHandleWidth) / 2
	gap := float32(sliderGap)

	// The inactive track runs from the handle to the end of the row.
	inactive := ui.Rect{
		X: center + handleR + gap,
		Y: top,
		W: left + width - (center + handleR + gap),
		H: sliderTrackHeight,
	}
	if inactive.W > 0 {
		p.Fill(inactive, t.Scheme.SurfaceContainerHighest, sliderTrackRadius)
	}

	// The stop indicator marks the end of the track, unless the handle
	// already rests there.
	if frac < 0.98 {
		stop := ui.Rect{
			X: left + width - sliderStopRadius,
			Y: top + sliderTrackHeight/2 - sliderStopRadius,
			W: sliderStopRadius * 2,
			H: sliderStopRadius * 2,
		}
		p.Fill(stop, t.Scheme.OnSurfaceVariant, sliderStopRadius)
	}

	// The active track runs from the start of the row to the handle.
	active := ui.Rect{
		X: left,
		Y: top,
		W: center - handleR - gap - left,
		H: sliderTrackHeight,
	}
	if active.W > 0 {
		p.Fill(active, t.Scheme.Primary, sliderTrackRadius)
	}

	handle := ui.Rect{
		X: center - handleR,
		Y: r.Y + (r.H-sliderHandleHeight)/2,
		W: sliderHandleWidth,
		H: sliderHandleHeight,
	}
	p.Fill(handle, t.Scheme.Primary, sliderHandleRadius)
}
