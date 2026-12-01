package app

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo"

	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

func TestLauncherRect(t *testing.T) {
	bounds := shell.Rect{X: 0, Y: 0, W: 1920, H: 1080}
	l := settings.Default().Launcher
	g := settings.DefaultLauncherEdgeGap

	cases := []struct {
		name     string
		position string
		want     shell.Rect
	}{
		{"top-left", settings.LauncherTopLeft, shell.Rect{X: g, Y: g, W: 760, H: 560}},
		{"top-center", settings.LauncherTopCenter, shell.Rect{X: 580, Y: g, W: 760, H: 560}},
		{"top-right", settings.LauncherTopRight, shell.Rect{X: 1159, Y: g, W: 760, H: 560}},
		{"left-center", settings.LauncherLeftCenter, shell.Rect{X: g, Y: 260, W: 760, H: 560}},
		{"center", settings.LauncherCenter, shell.Rect{X: 580, Y: 260, W: 760, H: 560}},
		{"right-center", settings.LauncherRightCenter, shell.Rect{X: 1159, Y: 260, W: 760, H: 560}},
		{"bottom-left", settings.LauncherBottomLeft, shell.Rect{X: g, Y: 519, W: 760, H: 560}},
		{"bottom-center", settings.LauncherBottomCenter, shell.Rect{X: 580, Y: 519, W: 760, H: 560}},
		{"bottom-right", settings.LauncherBottomRight, shell.Rect{X: 1159, Y: 519, W: 760, H: 560}},
	}
	for _, c := range cases {
		l.Position = c.position
		win, card := launcherRect(bounds, l)
		if card != c.want {
			t.Errorf("%s card = %+v, want %+v", c.name, card, c.want)
		}
		if win != bounds {
			t.Errorf("%s window = %+v, want the full bounds", c.name, win)
		}
	}
}

func TestLauncherRectClampsToSmallScreen(t *testing.T) {
	bounds := shell.Rect{X: 0, Y: 0, W: 800, H: 500}
	l := settings.Default().Launcher
	l.Width = settings.MaxLauncherWidth
	l.Height = settings.MaxLauncherHeight

	win, card := launcherRect(bounds, l)
	g := settings.DefaultLauncherEdgeGap
	if card.W != 800-2*g || card.H != 500-2*g {
		t.Errorf("card = %+v, want %vx%v", card, 800-2*g, 500-2*g)
	}
	if win != bounds {
		t.Errorf("window = %+v, want the full bounds", win)
	}
	if card.X < 0 || card.Y < 0 || card.Right() > bounds.Right() || card.Bottom() > bounds.Bottom() {
		t.Errorf("card %+v falls outside bounds %+v", card, bounds)
	}
}

func TestLauncherRectOffsetsBounds(t *testing.T) {
	bounds := shell.Rect{X: 100, Y: 50, W: 1920, H: 1080}
	win, card := launcherRect(bounds, settings.Default().Launcher)
	if card.X != 680 || card.Y != 310 {
		t.Errorf("card = %+v, want x=680 y=310", card)
	}
	if win != bounds {
		t.Errorf("window = %+v, want the shifted full bounds", win)
	}
}

func TestRankLauncherApps(t *testing.T) {
	apps := []mygo.InstalledApp{
		{Name: "Encore", ID: "encore"},
		{Name: "Visual Studio Code", ID: "code"},
		{Name: "Code", ID: "code"},
		{Name: "Calendar", ID: "calendar"},
		{Name: "Zed", ID: "zed"},
	}

	got := rankLauncherApps(apps, "co")
	want := []string{"Code", "Visual Studio Code", "Encore"}
	if gotNames := appNames(got); !reflect.DeepEqual(gotNames, want) {
		t.Errorf("rank co = %v, want %v", gotNames, want)
	}

	got = rankLauncherApps(apps, "ca")
	want = []string{"Calendar"}
	if gotNames := appNames(got); !reflect.DeepEqual(gotNames, want) {
		t.Errorf("rank ca = %v, want %v", gotNames, want)
	}

	got = rankLauncherApps(apps, "vsc")
	want = []string{"Visual Studio Code"}
	if gotNames := appNames(got); !reflect.DeepEqual(gotNames, want) {
		t.Errorf("rank vsc = %v, want %v", gotNames, want)
	}

	got = rankLauncherApps(apps, "zz")
	if len(got) != 0 {
		t.Errorf("rank zz = %v, want none", appNames(got))
	}
}

func TestRankLauncherAppsEmptyKeepsOrder(t *testing.T) {
	apps := []mygo.InstalledApp{{Name: "b"}, {Name: "a"}}
	got := rankLauncherApps(apps, "  ")
	if !reflect.DeepEqual(got, apps) {
		t.Errorf("empty query = %v, want %v", appNames(got), appNames(apps))
	}
}

func appNames(apps []mygo.InstalledApp) []string {
	names := make([]string, len(apps))
	for i, app := range apps {
		names[i] = app.Name
	}
	return names
}
