package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultBars(t *testing.T) {
	bars := DefaultBars()
	if len(bars) != 1 || bars[0].Position != BarLeft {
		t.Fatalf("DefaultBars() = %+v, want one left bar", bars)
	}
	if got := len(bars[0].Widgets); got != 4 {
		t.Fatalf("default widgets = %d, want 4", got)
	}
	if bars[0].Widgets[0].Kind != WidgetWorkspaces || bars[0].Widgets[1].Section != SectionCenter ||
		bars[0].Widgets[2].Kind != WidgetControl || bars[0].Widgets[3].Kind != WidgetLauncher {
		t.Errorf("unexpected default widget order: %+v", bars[0].Widgets)
	}
}

func TestNormalizeBarsEmptyStaysEmpty(t *testing.T) {
	s := Default()
	s.Bars = []Bar{}
	got := s.Normalize()
	if got.Bars == nil || len(got.Bars) != 0 {
		t.Errorf("Normalize(empty bars) = %#v, want non-nil empty", got.Bars)
	}
}

func TestNormalizeBarsNilUsesDefault(t *testing.T) {
	s := Default()
	s.Bars = nil
	got := s.Normalize()
	if len(got.Bars) != 1 || got.Bars[0].Position != BarLeft {
		t.Errorf("Normalize(nil bars) = %+v, want default bar", got.Bars)
	}
}

func TestNormalizeBarsRepairsValues(t *testing.T) {
	s := Default()
	s.Bars = []Bar{{
		Position: "diagonal",
		Widgets: []Widget{
			{Kind: "unknown"},
			{Kind: WidgetClock, Section: "middle"},
			{ID: "clock-a", Kind: WidgetClock, Section: SectionEnd},
			{ID: "clock-a", Kind: WidgetControl, Section: SectionStart},
		},
	}}
	got := s.Normalize()
	if len(got.Bars) != 1 {
		t.Fatalf("bars = %d, want 1", len(got.Bars))
	}
	b := got.Bars[0]
	if b.Position != BarLeft {
		t.Errorf("position = %q, want left", b.Position)
	}
	if len(b.Widgets) != 3 {
		t.Fatalf("widgets = %d, want 3: %+v", len(b.Widgets), b.Widgets)
	}
	if b.Widgets[0].Section != SectionCenter {
		t.Errorf("unknown section = %q, want center", b.Widgets[0].Section)
	}
	seen := map[string]bool{}
	for _, w := range b.Widgets {
		if w.ID == "" || seen[w.ID] {
			t.Errorf("bad widget ID %q in %+v", w.ID, b.Widgets)
		}
		seen[w.ID] = true
	}
	if b.ID == "" {
		t.Error("bar ID is empty")
	}
}

func TestNormalizeBarSizes(t *testing.T) {
	s := Default()
	s.Bars = []Bar{
		{Position: BarLeft, Width: 10, WidgetSize: 999},
		{Position: BarLeft, Width: 999, WidgetSize: 32},
	}
	got := s.Normalize()
	if got.Bars[0].Width != MinBarWidth || got.Bars[0].WidgetSize != MinBarWidth {
		t.Errorf("small bar = %d/%d, want %d/%d", got.Bars[0].Width, got.Bars[0].WidgetSize, MinBarWidth, MinBarWidth)
	}
	if got.Bars[1].Width != MaxBarWidth || got.Bars[1].WidgetSize != 32 {
		t.Errorf("large bar = %d/%d, want %d/32", got.Bars[1].Width, got.Bars[1].WidgetSize, MaxBarWidth)
	}
	if got.Bars[1].BarWidth() != MaxBarWidth || got.Bars[1].WidgetPixels() != 32 {
		t.Errorf("accessors = %d/%d, want %d/32", got.Bars[1].BarWidth(), got.Bars[1].WidgetPixels(), MaxBarWidth)
	}
}

func TestBarSizeDefaults(t *testing.T) {
	var b Bar
	if b.BarWidth() != DefaultBarWidth || b.WidgetPixels() != DefaultWidgetSize {
		t.Errorf("zero bar = %d/%d, want %d/%d", b.BarWidth(), b.WidgetPixels(), DefaultBarWidth, DefaultWidgetSize)
	}
	small := Bar{Width: 48, WidgetSize: 64}
	if got := small.WidgetPixels(); got != 48 {
		t.Errorf("widget = %d, want clamped to the bar width 48", got)
	}
}

func TestNormalizeBarsCaps(t *testing.T) {
	s := Default()
	s.Bars = make([]Bar, MaxBars+2)
	for i := range s.Bars {
		s.Bars[i].Position = BarTop
		s.Bars[i].Widgets = make([]Widget, MaxWidgetsPerBar+2)
		for j := range s.Bars[i].Widgets {
			s.Bars[i].Widgets[j].Kind = WidgetClock
		}
	}
	got := s.Normalize()
	if len(got.Bars) != MaxBars {
		t.Errorf("bars = %d, want %d", len(got.Bars), MaxBars)
	}
	for _, b := range got.Bars {
		if len(b.Widgets) != MaxWidgetsPerBar {
			t.Errorf("widgets = %d, want %d", len(b.Widgets), MaxWidgetsPerBar)
		}
	}
}

func TestLoadBarsEmptyAndNull(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		body string
		want int
	}{{`{"bars":[]}`, 0}, {`{"bars":null}`, 1}, {`{}`, 1}} {
		if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := Load()
		if err != nil {
			t.Fatalf("Load(%s) error = %v", tc.body, err)
		}
		if len(got.Bars) != tc.want {
			t.Errorf("Load(%s) bars = %d, want %d", tc.body, len(got.Bars), tc.want)
		}
	}
}

func TestDefaultBarStyle(t *testing.T) {
	bars := DefaultBars()
	if len(bars) != 1 {
		t.Fatalf("DefaultBars() = %+v, want one bar", bars)
	}
	if bars[0].Opacity != 1 {
		t.Errorf("default opacity = %v, want 1", bars[0].Opacity)
	}
	if bars[0].WidgetBorder || bars[0].WidgetCapsule {
		t.Errorf("default style should be plain: %+v", bars[0])
	}
	if bars[0].Corners != (BarCorners{
		BarCornerInherit, BarCornerInherit, BarCornerInherit, BarCornerInherit,
	}) {
		t.Errorf("default corners = %+v, want inherit", bars[0].Corners)
	}
	if bars[0].Radius != 12 {
		t.Errorf("default radius = %d, want 12", bars[0].Radius)
	}
	if !bars[0].IsEnabled() || !bars[0].ReservesSpace() {
		t.Errorf("default bar should be enabled and reserve space: %+v", bars[0])
	}
}

func TestNormalizeBarStyle(t *testing.T) {
	s := Default()
	s.Bars = []Bar{{
		Position:      BarLeft,
		Opacity:       0,
		WidgetBorder:  true,
		WidgetCapsule: true,
		Radius:        999,
		AutoHide:      "sometimes",
		Layer:         "middle",
		BorderWidth:   99,
		BorderColor:   "rainbow",
		Corners: BarCorners{
			TopLeft:     -8,
			TopRight:    999,
			BottomRight: 12,
			BottomLeft:  MaxBarCorner + 4,
		},
	}}
	got := s.Normalize()
	b := got.Bars[0]
	if b.Opacity != 1 {
		t.Errorf("opacity = %v, want 1", b.Opacity)
	}
	if b.Corners.TopLeft != BarCornerInherit || b.Corners.TopRight != MaxBarCorner ||
		b.Corners.BottomRight != 12 || b.Corners.BottomLeft != MaxBarCorner {
		t.Errorf("corners = %+v, want clamped", b.Corners)
	}
	if b.Radius != MaxBarCorner {
		t.Errorf("radius = %d, want %d", b.Radius, MaxBarCorner)
	}
	if b.AutoHide != AutoHideOff || b.Layer != LayerTop {
		t.Errorf("auto hide / layer = %q / %q, want defaults", b.AutoHide, b.Layer)
	}
	if b.BorderWidth != MaxBarBorderWidth || b.BorderColor != DefaultBarBorderCol {
		t.Errorf("border = %v / %q, want clamped", b.BorderWidth, b.BorderColor)
	}
	if !b.WidgetBorder || !b.WidgetCapsule {
		t.Errorf("flags lost: %+v", b)
	}
}

func TestBarCornerRadius(t *testing.T) {
	b := Bar{
		Radius: 12,
		Corners: BarCorners{
			BarCornerInherit, 20, BarCornerInherit, BarCornerInherit,
		},
	}
	if got := b.CornerRadius(0); got != 12 {
		t.Errorf("top left = %d, want 12", got)
	}
	if got := b.CornerRadius(1); got != 20 {
		t.Errorf("top right = %d, want 20", got)
	}
	if got := b.CornerRadius(3); got != 12 {
		t.Errorf("bottom left = %d, want 12", got)
	}
}

func TestMigrateBarCorners(t *testing.T) {
	even := Bar{Corners: BarCorners{8, 8, 8, 8}}
	got := migrateBarCorners(even)
	if got.Radius != 8 {
		t.Errorf("radius = %d, want 8", got.Radius)
	}
	if got.Corners.TopLeft != BarCornerInherit {
		t.Errorf("corners = %+v, want inherit", got.Corners)
	}
	mixed := Bar{Corners: BarCorners{10, 4, 10, 4}}
	got = migrateBarCorners(mixed)
	if got.Radius != 10 || got.Corners.TopRight != 4 {
		t.Errorf("migrated = %+v, want radius 10 and top right 4", got)
	}
	current := Bar{Radius: 12, Corners: BarCorners{BarCornerInherit, BarCornerInherit, BarCornerInherit, BarCornerInherit}}
	got = migrateBarCorners(current)
	if got.Radius != 12 {
		t.Errorf("radius = %d, want the current 12 to survive the migration", got.Radius)
	}
}

func TestLoadLegacyFileKeepsDefaultBarShape(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"theme":"light"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Bars) != 1 {
		t.Fatalf("bars = %d, want 1", len(got.Bars))
	}
	bar := got.Bars[0]
	if bar.Radius != 12 {
		t.Errorf("radius = %d, want the default 12", bar.Radius)
	}
	if bar.CornerRadius(0) != 12 {
		t.Errorf("top left = %d, want the global 12", bar.CornerRadius(0))
	}
}

func TestNormalizeBarStyleKeepsOpacity(t *testing.T) {
	s := Default()
	s.Bars = []Bar{{Position: BarLeft, Opacity: 0.7}}
	got := s.Normalize()
	if got.Bars[0].Opacity != 0.7 {
		t.Errorf("opacity = %v, want 0.7", got.Bars[0].Opacity)
	}
}

func TestMigrateAddsLauncherWidget(t *testing.T) {
	s := Default()
	s.Version = 4
	s.Bars[0].Widgets = []Widget{
		{ID: "workspaces", Kind: WidgetWorkspaces, Section: SectionStart},
		{ID: "control", Kind: WidgetControl, Section: SectionEnd},
	}
	s.migrate()
	got := s
	if len(got.Bars[0].Widgets) != 3 || got.Bars[0].Widgets[2].Kind != WidgetLauncher {
		t.Errorf("migrated widgets = %+v, want launcher after control", got.Bars[0].Widgets)
	}
	if got.Version != CurrentVersion {
		t.Errorf("version = %d, want %d", got.Version, CurrentVersion)
	}
}
