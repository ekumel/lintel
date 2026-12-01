package shell

// EdgeSide is one edge of the output that can trigger an action.
type EdgeSide string

const (
	EdgeTop    EdgeSide = "top"
	EdgeBottom EdgeSide = "bottom"
	EdgeLeft   EdgeSide = "left"
	EdgeRight  EdgeSide = "right"
)

// EdgeZone is one of the eight trigger regions: four corners and four edges.
type EdgeZone string

const (
	EdgeZoneTopLeft     EdgeZone = "top-left"
	EdgeZoneTop         EdgeZone = "top"
	EdgeZoneTopRight    EdgeZone = "top-right"
	EdgeZoneRight       EdgeZone = "right"
	EdgeZoneBottomRight EdgeZone = "bottom-right"
	EdgeZoneBottom      EdgeZone = "bottom"
	EdgeZoneBottomLeft  EdgeZone = "bottom-left"
	EdgeZoneLeft        EdgeZone = "left"
)

// EdgeZoneAt maps a position along one edge to its corner or middle zone.
// The first and last quarters are the corners, so a corner is reachable
// from both of the edges that meet there.
func EdgeZoneAt(side EdgeSide, pos, length float32) EdgeZone {
	if length <= 0 {
		length = 1
	}
	quarter := length / 4
	first := pos < quarter
	last := pos >= length-quarter
	switch side {
	case EdgeTop:
		switch {
		case first:
			return EdgeZoneTopLeft
		case last:
			return EdgeZoneTopRight
		default:
			return EdgeZoneTop
		}
	case EdgeRight:
		switch {
		case first:
			return EdgeZoneTopRight
		case last:
			return EdgeZoneBottomRight
		default:
			return EdgeZoneRight
		}
	case EdgeBottom:
		switch {
		case first:
			return EdgeZoneBottomLeft
		case last:
			return EdgeZoneBottomRight
		default:
			return EdgeZoneBottom
		}
	default:
		switch {
		case first:
			return EdgeZoneTopLeft
		case last:
			return EdgeZoneBottomLeft
		default:
			return EdgeZoneLeft
		}
	}
}

// EdgeStrip is the thin surface along one edge.
func EdgeStrip(bounds Rect, side EdgeSide, thickness int) Rect {
	if thickness <= 0 {
		thickness = 2
	}
	switch side {
	case EdgeTop:
		return Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: thickness}
	case EdgeBottom:
		return Rect{X: bounds.X, Y: bounds.Y + bounds.H - thickness, W: bounds.W, H: thickness}
	case EdgeLeft:
		return Rect{X: bounds.X, Y: bounds.Y, W: thickness, H: bounds.H}
	default:
		return Rect{X: bounds.X + bounds.W - thickness, Y: bounds.Y, W: thickness, H: bounds.H}
	}
}
