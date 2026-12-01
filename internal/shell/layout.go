package shell

import "fmt"

// Rect is an absolute rectangle in logical pixels.
type Rect struct {
	X, Y, W, H int
}

// Right and Bottom return the far edges of the rectangle.
func (r Rect) Right() int  { return r.X + r.W }
func (r Rect) Bottom() int { return r.Y + r.H }

// BarSide is the edge a bar is attached to.
type BarSide string

const (
	SideTop    BarSide = "top"
	SideBottom BarSide = "bottom"
	SideLeft   BarSide = "left"
	SideRight  BarSide = "right"
)

// BarSpec is the part of a configured bar that affects its geometry.
type BarSpec struct {
	ID   string
	Side BarSide
	// Thickness is the bar's DIP size across its edge: the height of a top
	// or bottom bar and the width of a left or right one. Zero means the
	// classic 64 DIP.
	Thickness int
	// Offset is the distance in DIP between the bar and the screen edge it
	// is attached to. A bar that shares its edge with another one keeps
	// the distance from the bar in front of it.
	Offset int
	// Stretch marks a bar that spreads its sections over the whole length.
	// Such a bar keeps a pixel from the screen edges it does not touch, so
	// its rounded corners are not cut off by the edge.
	Stretch bool
}

// thickness resolves the spec's thickness, keeping every surface non-empty.
func (s BarSpec) thickness() int {
	if s.Thickness <= 0 {
		return BarThickness
	}
	return s.Thickness
}

// offset resolves the spec's distance from the screen edge.
func (s BarSpec) offset() int {
	if s.Offset < 0 {
		return 0
	}
	return s.Offset
}

// inset is the gap the bar keeps from the screen edges it does not touch.
func (s BarSpec) inset() int {
	if s.Stretch {
		return 1
	}
	return 0
}

// BarLayout is a resolved bar window: an absolute rectangle plus the
// orientation its widgets must use.
type BarLayout struct {
	ID       string
	Rect     Rect
	Vertical bool
	Side     BarSide
	// EdgeInset is the gap the bar keeps from the screen edges it does not
	// touch. The surface uses it as its margin on those edges.
	EdgeInset int
}

// BarThickness is the width of a vertical bar and the height of a horizontal
// one.
const BarThickness = 40

// Settings window metrics. The settings window is an ordinary toplevel
// window: these are its initial and minimum sizes, not a fixed position.
const (
	SettingsWidth     = 760
	SettingsHeight    = 620
	SettingsMinWidth  = 560
	SettingsMinHeight = 420
)

// BarsFor resolves configured bars against the primary display work area.
//
// Top and bottom bars span the full width and own the corners. Left and right
// bars use the height left between them. Bars sharing an edge stack inward.
// A bar that cannot fit is skipped instead of becoming a zero-sized surface.
//
// Every bar may keep a distance from the screen edge it is attached to. A
// bar that spreads its sections also keeps a pixel from the screen edges it
// does not touch, so its rounded corners stay visible.
func BarsFor(work Rect, specs []BarSpec) []BarLayout {
	if work.W <= 0 || work.H <= 0 {
		return nil
	}

	// The top and bottom bands are measured first: each bar takes its own
	// thickness and the distance it keeps from the edge, and the ones that
	// no longer fit are skipped. The left and right bars then share the
	// height that is left between the bands.
	topHeight, bottomHeight := 0, 0
	topCount, bottomCount := 0, 0
	for _, spec := range specs {
		h := spec.thickness()
		offset := spec.offset()
		switch spec.Side {
		case SideTop:
			if topHeight+h+offset <= work.H {
				topHeight += h + offset
				topCount++
			}
		case SideBottom:
			if topHeight+bottomHeight+h+offset <= work.H {
				bottomHeight += h + offset
				bottomCount++
			}
		}
	}
	verticalHeight := work.H - topHeight - bottomHeight
	if verticalHeight < 0 {
		verticalHeight = 0
	}

	out := make([]BarLayout, 0, len(specs))
	topY := work.Y
	bottomY := work.Bottom()
	leftX := work.X + 1
	rightX := work.Right()
	topIndex, bottomIndex := 0, 0
	for _, spec := range specs {
		h := spec.thickness()
		offset := spec.offset()
		switch spec.Side {
		case SideTop:
			index := topIndex
			topIndex++
			if index >= topCount {
				continue
			}
			y := topY + offset
			topY = y + h
			out = append(out, BarLayout{
				ID:        spec.ID,
				Rect:      horizontalRect(work, y, h, spec.inset()),
				Side:      SideTop,
				EdgeInset: spec.inset(),
			})
		case SideBottom:
			index := bottomIndex
			bottomIndex++
			if index >= bottomCount {
				continue
			}
			y := bottomY - h - offset
			bottomY = y
			out = append(out, BarLayout{
				ID:        spec.ID,
				Rect:      horizontalRect(work, y, h, spec.inset()),
				Side:      SideBottom,
				EdgeInset: spec.inset(),
			})
		case SideLeft, SideRight:
			// A vertical bar spans the band between the top and the bottom
			// bars. It only keeps a pixel from the screen edges when
			// nothing else already does.
			insetTop, insetBottom := 0, 0
			if spec.Stretch {
				if topHeight == 0 {
					insetTop = 1
				}
				if bottomHeight == 0 {
					insetBottom = 1
				}
			}
			height := verticalHeight - insetTop - insetBottom
			if height <= 0 {
				continue
			}
			var x int
			if spec.Side == SideLeft {
				x = leftX + offset
				leftX = x + h
				if x+h > work.Right() {
					continue
				}
			} else {
				x = rightX - h - offset
				rightX = x
				if x < work.X {
					continue
				}
			}
			out = append(out, BarLayout{
				ID: spec.ID,
				Rect: Rect{
					X: x,
					Y: work.Y + topHeight + insetTop,
					W: h,
					H: height,
				},
				Vertical: true,
				Side:     spec.Side,
			})
		}
	}
	return out
}

func horizontalRect(work Rect, y, thickness, inset int) Rect {
	return Rect{
		// X must not be zero together with Y: MyGo treats (0,0) as
		// "center this layer surface". The bar itself is anchored to both
		// horizontal edges, so the surface spans the whole width whatever
		// this rectangle says.
		X: work.X + 1,
		Y: y,
		W: work.W - 2*inset,
		H: thickness,
	}
}

// Truncate shortens s to at most n runes, adding an ellipsis when cut.
func Truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

// WindowSummary describes a workspace's window count in Chinese.
func WindowSummary(n int) string {
	if n <= 0 {
		return "空工作区"
	}
	return fmt.Sprintf("%d 个窗口", n)
}
