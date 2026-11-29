package shell

import "testing"

func TestBarsForDefaultLeft(t *testing.T) {
	got := BarsFor(Rect{X: 0, Y: 0, W: 2560, H: 1440}, []BarSpec{{ID: "bar-1", Side: SideLeft}})
	if len(got) != 1 {
		t.Fatalf("BarsFor returned %d bars, want 1", len(got))
	}
	want := Rect{X: 1, Y: 0, W: BarThickness, H: 1440}
	if got[0].Rect != want || !got[0].Vertical {
		t.Errorf("bar = %+v vertical=%v, want %+v vertical=true", got[0].Rect, got[0].Vertical, want)
	}
}

func TestBarsForHorizontalAndVertical(t *testing.T) {
	work := Rect{X: 0, Y: 0, W: 2560, H: 1440}
	specs := []BarSpec{
		{ID: "top-1", Side: SideTop},
		{ID: "top-2", Side: SideTop},
		{ID: "left", Side: SideLeft},
	}
	got := BarsFor(work, specs)
	if len(got) != 3 {
		t.Fatalf("BarsFor returned %d bars, want 3: %+v", len(got), got)
	}
	want := []BarLayout{
		{ID: "top-1", Rect: Rect{X: 1, Y: 0, W: 2560, H: BarThickness}, Side: SideTop},
		{ID: "top-2", Rect: Rect{X: 1, Y: BarThickness, W: 2560, H: BarThickness}, Side: SideTop},
		{ID: "left", Rect: Rect{X: 1, Y: 2 * BarThickness, W: BarThickness, H: 1440 - 2*BarThickness}, Vertical: true, Side: SideLeft},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBarsForBottomAndRight(t *testing.T) {
	work := Rect{X: 0, Y: 0, W: 2560, H: 1440}
	got := BarsFor(work, []BarSpec{{ID: "bottom", Side: SideBottom}, {ID: "right", Side: SideRight}})
	want := []BarLayout{
		{ID: "bottom", Rect: Rect{X: 1, Y: 1440 - BarThickness, W: 2560, H: BarThickness}, Side: SideBottom},
		{ID: "right", Rect: Rect{X: 2560 - BarThickness, Y: 0, W: BarThickness, H: 1440 - BarThickness}, Vertical: true, Side: SideRight},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBarsForStackingAndScreenOffset(t *testing.T) {
	work := Rect{X: 100, Y: 50, W: 800, H: 600}
	got := BarsFor(work, []BarSpec{
		{ID: "left-1", Side: SideLeft},
		{ID: "left-2", Side: SideLeft},
	})
	want := []BarLayout{
		{ID: "left-1", Rect: Rect{X: 101, Y: 50, W: BarThickness, H: 600}, Vertical: true, Side: SideLeft},
		{ID: "left-2", Rect: Rect{X: 101 + BarThickness, Y: 50, W: BarThickness, H: 600}, Vertical: true, Side: SideLeft},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBarsForMixedThickness(t *testing.T) {
	work := Rect{X: 0, Y: 0, W: 800, H: 600}
	got := BarsFor(work, []BarSpec{
		{ID: "top", Side: SideTop, Thickness: 48},
		{ID: "bottom", Side: SideBottom, Thickness: 96},
		{ID: "left-1", Side: SideLeft, Thickness: 48},
		{ID: "left-2", Side: SideLeft, Thickness: 64},
		{ID: "right", Side: SideRight, Thickness: 96},
	})
	want := []BarLayout{
		{ID: "top", Rect: Rect{X: 1, Y: 0, W: 800, H: 48}, Side: SideTop},
		{ID: "bottom", Rect: Rect{X: 1, Y: 504, W: 800, H: 96}, Side: SideBottom},
		{ID: "left-1", Rect: Rect{X: 1, Y: 48, W: 48, H: 456}, Vertical: true, Side: SideLeft},
		{ID: "left-2", Rect: Rect{X: 49, Y: 48, W: 64, H: 456}, Vertical: true, Side: SideLeft},
		{ID: "right", Rect: Rect{X: 704, Y: 48, W: 96, H: 456}, Vertical: true, Side: SideRight},
	}
	if len(got) != len(want) {
		t.Fatalf("bars = %+v, want %d", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBarsForSkipsImpossible(t *testing.T) {
	if got := BarsFor(Rect{W: 0, H: 900}, []BarSpec{{ID: "left", Side: SideLeft}}); got != nil {
		t.Errorf("BarsFor(zero width) = %+v, want nil", got)
	}
	got := BarsFor(Rect{W: 2560, H: 60}, []BarSpec{
		{ID: "top", Side: SideTop},
		{ID: "bottom", Side: SideBottom},
		{ID: "left", Side: SideLeft},
	})
	if len(got) != 2 {
		t.Fatalf("BarsFor returned %+v, want top and left", got)
	}
	if got[0].ID != "top" || got[1].ID != "left" {
		t.Errorf("bars = %+v, want top then left", got)
	}
}

func TestBarsForEdgeOffset(t *testing.T) {
	work := Rect{X: 0, Y: 0, W: 2560, H: 1440}
	got := BarsFor(work, []BarSpec{
		{ID: "top", Side: SideTop, Offset: 8},
		{ID: "left", Side: SideLeft, Offset: 12},
	})
	want := []BarLayout{
		{ID: "top", Rect: Rect{X: 1, Y: 8, W: 2560, H: BarThickness}, Side: SideTop},
		{ID: "left", Rect: Rect{X: 13, Y: 48, W: BarThickness, H: 1440 - 48}, Vertical: true, Side: SideLeft},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBarsForStretchKeepsAwayFromTheOtherEdges(t *testing.T) {
	work := Rect{X: 0, Y: 0, W: 2560, H: 1440}
	got := BarsFor(work, []BarSpec{
		{ID: "top", Side: SideTop, Stretch: true},
		{ID: "left", Side: SideLeft, Stretch: true},
	})
	want := []BarLayout{
		{ID: "top", Rect: Rect{X: 1, Y: 0, W: 2560 - 2, H: BarThickness}, Side: SideTop, EdgeInset: 1},
		{ID: "left", Rect: Rect{X: 1, Y: BarThickness, W: BarThickness, H: 1440 - BarThickness - 1}, Vertical: true, Side: SideLeft},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bar %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"hello", 5, "hello"},
		{"hello!", 5, "hell…"},
		{"中文测试", 3, "中文…"},
		{"中文测试", 1, "…"},
		{"中文测试", 0, ""},
		{"", 3, ""},
	}
	for _, c := range cases {
		if got := Truncate(c.in, c.n); got != c.want {
			t.Errorf("Truncate(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestWindowSummary(t *testing.T) {
	cases := map[int]string{0: "空工作区", 1: "1 个窗口", 2: "2 个窗口", 12: "12 个窗口"}
	for n, want := range cases {
		if got := WindowSummary(n); got != want {
			t.Errorf("WindowSummary(%d) = %q, want %q", n, got, want)
		}
	}
}
