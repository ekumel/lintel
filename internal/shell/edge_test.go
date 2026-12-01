package shell

import "testing"

func TestEdgeZoneAt(t *testing.T) {
	cases := []struct {
		side   EdgeSide
		pos    float32
		length float32
		want   EdgeZone
	}{
		{EdgeTop, 0, 100, EdgeZoneTopLeft},
		{EdgeTop, 24, 100, EdgeZoneTopLeft},
		{EdgeTop, 25, 100, EdgeZoneTop},
		{EdgeTop, 50, 100, EdgeZoneTop},
		{EdgeTop, 75, 100, EdgeZoneTopRight},
		{EdgeTop, 99, 100, EdgeZoneTopRight},
		{EdgeRight, 10, 100, EdgeZoneTopRight},
		{EdgeRight, 50, 100, EdgeZoneRight},
		{EdgeRight, 90, 100, EdgeZoneBottomRight},
		{EdgeBottom, 10, 100, EdgeZoneBottomLeft},
		{EdgeBottom, 50, 100, EdgeZoneBottom},
		{EdgeBottom, 90, 100, EdgeZoneBottomRight},
		{EdgeLeft, 10, 100, EdgeZoneTopLeft},
		{EdgeLeft, 50, 100, EdgeZoneLeft},
		{EdgeLeft, 90, 100, EdgeZoneBottomLeft},
		{EdgeTop, 0, 0, EdgeZoneTopLeft},
	}
	for _, c := range cases {
		if got := EdgeZoneAt(c.side, c.pos, c.length); got != c.want {
			t.Errorf("EdgeZoneAt(%q, %v, %v) = %q, want %q", c.side, c.pos, c.length, got, c.want)
		}
	}
}

func TestEdgeStrip(t *testing.T) {
	bounds := Rect{X: 0, Y: 0, W: 1000, H: 800}
	cases := []struct {
		side EdgeSide
		want Rect
	}{
		{EdgeTop, Rect{X: 0, Y: 0, W: 1000, H: 2}},
		{EdgeBottom, Rect{X: 0, Y: 798, W: 1000, H: 2}},
		{EdgeLeft, Rect{X: 0, Y: 0, W: 2, H: 800}},
		{EdgeRight, Rect{X: 998, Y: 0, W: 2, H: 800}},
	}
	for _, c := range cases {
		if got := EdgeStrip(bounds, c.side, 2); got != c.want {
			t.Errorf("EdgeStrip(%q) = %+v, want %+v", c.side, got, c.want)
		}
	}
}
