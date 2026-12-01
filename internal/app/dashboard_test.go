package app

import (
	"testing"

	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

func TestDashboardRectCenteredOnTop(t *testing.T) {
	bounds := shell.Rect{X: 0, Y: 0, W: 2560, H: 1440}
	win, card := dashboardRect(bounds, settings.Default().Dashboard)
	if win != bounds {
		t.Fatalf("surface = %+v, want the whole output %+v", win, bounds)
	}
	if card.W != settings.DefaultDashboardWidth || card.H != settings.DefaultDashboardHeight {
		t.Errorf("card size = %dx%d, want %dx%d", card.W, card.H,
			settings.DefaultDashboardWidth, settings.DefaultDashboardHeight)
	}
	wantX := (2560 - settings.DefaultDashboardWidth) / 2
	if card.X != wantX {
		t.Errorf("card X = %d, want centered %d", card.X, wantX)
	}
	if card.Y != settings.DefaultDashboardEdgeGap {
		t.Errorf("card Y = %d, want the top edge gap %d", card.Y, settings.DefaultDashboardEdgeGap)
	}
}

func TestDashboardRectFitsSmallOutput(t *testing.T) {
	bounds := shell.Rect{X: 0, Y: 0, W: 600, H: 500}
	_, card := dashboardRect(bounds, settings.Default().Dashboard)
	gap := settings.DefaultDashboardEdgeGap
	if card.W != bounds.W-2*gap || card.H != bounds.H-2*gap {
		t.Errorf("card = %dx%d, want %dx%d", card.W, card.H, bounds.W-2*gap, bounds.H-2*gap)
	}
	if card.X < bounds.X || card.Y < bounds.Y || card.X+card.W > bounds.Right() || card.Y+card.H > bounds.Bottom() {
		t.Errorf("card %+v leaves the output %+v", card, bounds)
	}
}

func TestWallpaperCaption(t *testing.T) {
	cases := []struct {
		path  string
		index int
		total int
		want  string
	}{
		{"/home/user/pictures/dawn.jpg", 2, 12, "3/12 · dawn.jpg"},
		{"/home/user/pictures/dawn.jpg", -1, 0, "1/0 · dawn.jpg"},
		{"", 0, 0, "没有选择壁纸"},
	}
	for _, tc := range cases {
		if got := wallpaperCaption(tc.path, tc.index, tc.total); got != tc.want {
			t.Errorf("wallpaperCaption(%q, %d, %d) = %q, want %q", tc.path, tc.index, tc.total, got, tc.want)
		}
	}
}

func TestDashboardAlpha(t *testing.T) {
	cases := []struct {
		in   float64
		want uint8
	}{
		{0, 235},
		{0.5, 128},
		{1, 255},
		{1.5, 255},
	}
	for _, tc := range cases {
		if got := dashboardAlpha(tc.in); got != tc.want {
			t.Errorf("dashboardAlpha(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestDashboardForegroundAlpha(t *testing.T) {
	cases := []struct {
		in   float64
		want uint8
	}{
		{0, 255},
		{0.5, 128},
		{1, 255},
		{1.5, 255},
	}
	for _, tc := range cases {
		if got := dashboardForegroundAlpha(tc.in); got != tc.want {
			t.Errorf("dashboardForegroundAlpha(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestDashboardInitial(t *testing.T) {
	cases := map[string]string{
		"xumel": "X",
		"阿尔":    "阿",
		"":      "?",
	}
	for name, want := range cases {
		if got := dashboardInitial(name); got != want {
			t.Errorf("dashboardInitial(%q) = %q, want %q", name, got, want)
		}
	}
}
