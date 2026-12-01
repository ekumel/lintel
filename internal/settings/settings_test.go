package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestLoadMissingUsesDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("Load() = %+v, want defaults", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	want := Default()
	want.Theme = ThemeLight
	want.Accent = AccentMint
	want.Clock = Clock{Use24h: false, Seconds: false, Date: true}
	want.Wallpaper = Wallpaper{Preset: "garden", Seed: SeedForPreset("garden")}
	want.DynamicColor = false
	want.StaticColor = "#d96c8a"
	want.Motion = Motion{Included: []Transition{TransitionFade, TransitionIris}}
	want.Algorithm = AlgorithmExpressive
	want.ThemeMode = ThemeModeAuto
	want = want.Normalize()
	if err := want.Save(); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadKeepsDefaultsForOmittedFields(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"clock":{"seconds":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Theme != ThemeDark || got.Accent != AccentRose {
		t.Errorf("missing enums should keep defaults: %+v", got)
	}
	if got.Clock.Use24h != true || got.Clock.Date != true || got.Clock.Seconds != false {
		t.Errorf("clock defaults/override wrong: %+v", got.Clock)
	}
}

func TestLoadCorruptFallsBack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want parse error")
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("Load() = %+v, want defaults", got)
	}
}

func TestLoadOldFileKeepsNewDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"theme":"light","accent":"mint"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != ThemeLight || got.Accent != AccentMint {
		t.Errorf("old enums lost: %+v", got)
	}
	if !got.DynamicColor {
		t.Error("dynamic color should default to true for old files")
	}
	if got.Wallpaper.Preset != "dark" || got.Algorithm != AlgorithmTonalSpot || got.ThemeMode != ThemeModeManual {
		t.Errorf("new fields should default: %+v", got)
	}
	if got.StaticColor != "#3f9e82" {
		t.Errorf("static colour should default: %+v", got)
	}
	if len(got.Motion.Included) != 7 {
		t.Errorf("included transitions = %v", got.Motion.Included)
	}
	if !got.Migrated() {
		t.Error("a file without a version should be marked as migrated")
	}
}

func TestLoadCurrentFileIsNotMigrated(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf(`{"version":%d,"theme":"light"}`, CurrentVersion)), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Migrated() {
		t.Error("a file at the current version should not be marked as migrated")
	}
}

func TestBarGaps(t *testing.T) {
	// Each gap follows the blank space on its own.
	bar := Bar{Gap: 100, GapStart: 10, GapEnd: 20, GapStartFollow: true, GapEndFollow: true}
	if start, end := bar.Gaps(); start != 100 || end != 100 {
		t.Errorf("Gaps() = %d, %d, want 100, 100", start, end)
	}
	bar.GapStartFollow = false
	if start, end := bar.Gaps(); start != 10 || end != 100 {
		t.Errorf("Gaps() = %d, %d, want 10, 100", start, end)
	}
	bar.GapEndFollow = false
	if start, end := bar.Gaps(); start != 10 || end != 20 {
		t.Errorf("Gaps() = %d, %d, want 10, 20", start, end)
	}
}

func TestBarLayoutModeDefaultsToStretch(t *testing.T) {
	if got := (Bar{}).LayoutMode(); got != LayoutStretch {
		t.Errorf("LayoutMode() = %q, want %q", got, LayoutStretch)
	}
	if got := (Bar{Layout: "nope"}).LayoutMode(); got != LayoutStretch {
		t.Errorf("LayoutMode() = %q, want %q", got, LayoutStretch)
	}
	if got := (Bar{Layout: LayoutCompact}).LayoutMode(); got != LayoutCompact {
		t.Errorf("LayoutMode() = %q, want %q", got, LayoutCompact)
	}
}

func TestMigrateGivesTheOldBarsALayout(t *testing.T) {
	got := migrateBarGaps(Bar{ID: "bar-1"})
	if got.Layout != LayoutStretch {
		t.Errorf("layout = %q, want %q", got.Layout, LayoutStretch)
	}
	if got.LegacyGapTotal != legacyBarGapTotal {
		t.Errorf("gap total = %d, want %d", got.LegacyGapTotal, legacyBarGapTotal)
	}
	if !got.GapStartFollow || !got.GapEndFollow {
		t.Errorf("both gaps should follow the total = %+v", got)
	}
}

func TestMigrateBarGapKeepsTheLook(t *testing.T) {
	// The old total was split between the two gaps, so the new blank space
	// is the size one of the gaps had.
	cases := []struct {
		name string
		bar  Bar
		want int
	}{
		{"both follow", Bar{LegacyGapTotal: 64, GapStartFollow: true, GapEndFollow: true}, 32},
		{"only the start follows", Bar{LegacyGapTotal: 64, GapEnd: 20, GapStartFollow: true}, 44},
		{"only the end follows", Bar{LegacyGapTotal: 64, GapStart: 20, GapEndFollow: true}, 44},
		{"neither follows", Bar{LegacyGapTotal: 64, GapStart: 10, GapEnd: 20}, 64},
	}
	for _, tc := range cases {
		got := migrateBarGap(tc.bar)
		if got.Gap != tc.want {
			t.Errorf("%s: gap = %d, want %d", tc.name, got.Gap, tc.want)
		}
		if got.LegacyGapTotal != 0 {
			t.Errorf("%s: the old total should be cleared = %d", tc.name, got.LegacyGapTotal)
		}
	}
}

func TestNormalize(t *testing.T) {
	got := Settings{Theme: "wat", Accent: "nope"}.Normalize()
	if got.Theme != ThemeDark || got.Accent != AccentRose {
		t.Errorf("Normalize() = %+v", got)
	}
	if got.Wallpaper.Preset != "" || got.Wallpaper.Seed != "" {
		t.Errorf("empty wallpaper should stay empty = %+v", got.Wallpaper)
	}
	if len(got.Motion.Included) != 7 {
		t.Errorf("motion defaults = %+v", got.Motion)
	}
}

func TestNormalizeValidatesWallpaperAndMotion(t *testing.T) {
	got := Settings{
		Wallpaper: Wallpaper{Preset: "nope", Seed: "feh"},
		Motion: Motion{
			Included: []Transition{TransitionIris, "unknown", TransitionIris},
		},
	}.Normalize()
	if got.Wallpaper.Preset != "" || got.Wallpaper.Seed != "" {
		t.Errorf("unknown preset should be cleared = %+v", got.Wallpaper)
	}
	if len(got.Motion.Included) != 1 || got.Motion.Included[0] != TransitionIris {
		t.Errorf("included = %v", got.Motion.Included)
	}

	empty := Settings{Motion: Motion{}}.Normalize()
	if len(empty.Motion.Included) != 7 {
		t.Errorf("empty included should become all: %v", empty.Motion.Included)
	}

	path := Settings{Wallpaper: Wallpaper{Path: "/tmp/a.png", Preset: "dark", Seed: "bad"}}.Normalize()
	if path.Wallpaper.Path != "/tmp/a.png" || path.Wallpaper.Preset != "" || path.Wallpaper.Seed != "" {
		t.Errorf("path should win over preset = %+v", path.Wallpaper)
	}
	if (Settings{}).Normalize().ThemeMode != ThemeModeManual {
		t.Errorf("theme mode default")
	}
	if got := (Settings{Theme: "system"}).Normalize().Theme; got != ThemeDark {
		t.Errorf("system theme should migrate to dark, got %q", got)
	}
	if got := (Settings{StaticColor: "nope"}).Normalize().StaticColor; got != "#3f9e82" {
		t.Errorf("invalid static colour = %q", got)
	}
}

func TestSeedForPreset(t *testing.T) {
	if got := SeedForPreset("bloom"); got != "#c2457f" {
		t.Errorf("SeedForPreset(bloom) = %q", got)
	}
	if got := SeedForPreset("unknown"); got != "#6a4eaa" {
		t.Errorf("SeedForPreset(unknown) = %q", got)
	}
}

func TestWallpaperPolishDefaults(t *testing.T) {
	var w Wallpaper
	if got := w.RotationMode(); got != RotateSequential {
		t.Errorf("RotationMode() = %q, want %q", got, RotateSequential)
	}
	if got := w.SortMode(); got != SortNameAsc {
		t.Errorf("SortMode() = %q, want %q", got, SortNameAsc)
	}
	if got := w.TransitionDuration(); got != DefaultTransitionMS*time.Millisecond {
		t.Errorf("TransitionDuration() = %s, want %dms", got, DefaultTransitionMS)
	}
}

func TestNormalizeTransitionMS(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, DefaultTransitionMS},
		{-20, DefaultTransitionMS},
		{40, MinTransitionMS},
		{123, 100},
		{150, 150},
		{3025, MaxTransitionMS},
	}
	for _, c := range cases {
		if got := normalizeTransitionMS(c.in); got != c.want {
			t.Errorf("normalizeTransitionMS(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestNormalizeWallpaperPolish(t *testing.T) {
	s := Default()
	s.Wallpaper.RotateMode = "sideways"
	s.Wallpaper.Sort = "size"
	s.Wallpaper.TransitionMS = 5000
	s = s.Normalize()
	if s.Wallpaper.RotateMode != RotateSequential {
		t.Errorf("RotateMode = %q, want sequential", s.Wallpaper.RotateMode)
	}
	if s.Wallpaper.Sort != SortNameAsc {
		t.Errorf("Sort = %q, want name-asc", s.Wallpaper.Sort)
	}
	if s.Wallpaper.TransitionMS != MaxTransitionMS {
		t.Errorf("TransitionMS = %d, want %d", s.Wallpaper.TransitionMS, MaxTransitionMS)
	}
}

func TestNormalizeLauncher(t *testing.T) {
	cases := []struct {
		name string
		in   Launcher
		want Launcher
	}{
		{
			"zero uses defaults",
			Launcher{},
			Launcher{Position: LauncherCenter, Mode: LauncherGrid, Search: LauncherTop,
				Width: DefaultLauncherWidth, Height: DefaultLauncherHeight, Columns: DefaultLauncherColumns,
				Opacity: DefaultLauncherOpacity, SearchOpacity: DefaultLauncherSearchOpacity},
		},
		{
			"known values survive",
			Launcher{Position: LauncherTopRight, Mode: LauncherList, Search: LauncherBottom,
				Width: 900, Height: 400, Columns: 4, BorderWidth: 2,
				BorderColor: ColorPrimary, ShadowSize: 40, Opacity: 0.5, SearchOpacity: 0.4},
			Launcher{Position: LauncherTopRight, Mode: LauncherList, Search: LauncherBottom,
				Width: 900, Height: 400, Columns: 4, BorderWidth: 2,
				BorderColor: ColorPrimary, ShadowSize: 40, Opacity: 0.5, SearchOpacity: 0.4},
		},
		{
			"legacy positions move to an edge",
			Launcher{Position: LauncherBottom},
			Launcher{Position: LauncherBottomCenter, Mode: LauncherGrid, Search: LauncherTop,
				Width: DefaultLauncherWidth, Height: DefaultLauncherHeight, Columns: DefaultLauncherColumns,
				Opacity: DefaultLauncherOpacity, SearchOpacity: DefaultLauncherSearchOpacity},
		},
		{
			"unknown values fall back",
			Launcher{Position: "middle", Mode: "table", Search: "left",
				Width: 100, Height: 2000, Columns: 20, BorderWidth: 99,
				BorderColor: "red", ShadowSize: 999, Opacity: 4},
			Launcher{Position: LauncherCenter, Mode: LauncherGrid, Search: LauncherTop,
				Width: MinLauncherWidth, Height: MaxLauncherHeight, Columns: MaxLauncherColumns,
				BorderWidth: MaxLauncherBorderWidth, ShadowSize: MaxLauncherShadowSize,
				Opacity: MaxLauncherOpacity, SearchOpacity: MaxLauncherSearchOpacity},
		},
		{
			"size snaps to the step",
			Launcher{Width: 763, Height: 337, Columns: 2, ShadowSize: 39},
			Launcher{Position: LauncherCenter, Mode: LauncherGrid, Search: LauncherTop,
				Width: 760, Height: 340, Columns: MinLauncherColumns, ShadowSize: 39,
				Opacity: DefaultLauncherOpacity, SearchOpacity: DefaultLauncherSearchOpacity},
		},
	}
	for _, c := range cases {
		if got := normalizeLauncher(c.in); got != c.want {
			t.Errorf("%s: normalizeLauncher(%+v) = %+v, want %+v", c.name, c.in, got, c.want)
		}
	}
}

func TestNormalizeDashboardForeground(t *testing.T) {
	got := normalizeDashboard(Dashboard{})
	if got.ForegroundOpacity != DefaultDashboardForegroundOpacity {
		t.Errorf("zero = %v, want default", got.ForegroundOpacity)
	}
	got = normalizeDashboard(Dashboard{ForegroundOpacity: 0.4})
	if got.ForegroundOpacity != 0.4 {
		t.Errorf("0.4 = %v", got.ForegroundOpacity)
	}
	got = normalizeDashboard(Dashboard{ForegroundOpacity: 9})
	if got.ForegroundOpacity != MaxDashboardForegroundOpacity {
		t.Errorf("9 = %v, want max", got.ForegroundOpacity)
	}
}

func TestMigrateWidgetInstances(t *testing.T) {
	s := Settings{
		Version: 6,
		Clock:   Clock{Use24h: true, Seconds: false, Date: true},
		Bars: []Bar{{ID: "bar-1", Widgets: []Widget{
			{ID: "widget-1", Kind: WidgetClock},
			{ID: "widget-2", Kind: WidgetWorkspaces},
		}}},
	}
	s.migrateWidgetInstances()

	clock := s.Bars[0].Widgets[0]
	if !clock.Settings {
		t.Errorf("the clock widget should be configurable = %+v", clock)
	}
	if clock.Config.Clock != s.Clock {
		t.Errorf("the clock widget should start from the global clock = %+v", clock.Config.Clock)
	}
	workspaces := s.Bars[0].Widgets[1]
	if workspaces.Settings {
		t.Errorf("the workspaces widget has no settings = %+v", workspaces)
	}
}

func TestConfigurable(t *testing.T) {
	for _, kind := range []WidgetKind{WidgetClock, WidgetControl} {
		if !Configurable(kind) {
			t.Errorf("%s should be configurable", kind)
		}
	}
	for _, kind := range []WidgetKind{WidgetWorkspaces, WidgetLauncher} {
		if Configurable(kind) {
			t.Errorf("%s should not be configurable", kind)
		}
	}
}

func TestWidgetConfigJSON(t *testing.T) {
	plain, err := json.Marshal(Widget{ID: "w", Kind: WidgetWorkspaces})
	if err != nil {
		t.Fatalf("marshal workspaces: %v", err)
	}
	if bytes.Contains(plain, []byte(`"config"`)) {
		t.Errorf("a widget without options should not write a config: %s", plain)
	}

	clock, err := json.Marshal(Widget{
		ID: "c", Kind: WidgetClock, Settings: true,
		Config: WidgetConfig{Clock: Clock{Use24h: true}},
	})
	if err != nil {
		t.Fatalf("marshal clock: %v", err)
	}
	if !bytes.Contains(clock, []byte(`"use24h":true`)) {
		t.Errorf("a clock widget should keep its options: %s", clock)
	}
}

func TestNormalizeWidgetSettings(t *testing.T) {
	s := Settings{Bars: []Bar{{
		ID: "bar-1",
		Widgets: []Widget{
			{ID: "w1", Kind: WidgetControl, Section: SectionCenter},
			{ID: "w2", Kind: WidgetWorkspaces, Section: SectionStart, Settings: true},
		},
	}}}
	got := s.Normalize()
	if !got.Bars[0].Widgets[0].Settings {
		t.Errorf("the control widget should always be configurable: %+v", got.Bars[0].Widgets[0])
	}
	if got.Bars[0].Widgets[1].Settings {
		t.Errorf("the workspaces widget should not keep a stale settings flag: %+v", got.Bars[0].Widgets[1])
	}
}

func TestControlConfigJSON(t *testing.T) {
	plain, err := json.Marshal(WidgetConfig{})
	if err != nil {
		t.Fatalf("marshal empty config: %v", err)
	}
	if bytes.Contains(plain, []byte(`"control"`)) || bytes.Contains(plain, []byte(`"clock"`)) {
		t.Errorf("an empty config should stay empty: %s", plain)
	}
	control, err := json.Marshal(WidgetConfig{Control: Control{HideInput: true}})
	if err != nil {
		t.Fatalf("marshal control config: %v", err)
	}
	if !bytes.Contains(control, []byte(`"hideInput":true`)) {
		t.Errorf("control options should be saved: %s", control)
	}
}

func TestValidColorRole(t *testing.T) {
	roles := []string{
		ColorAuto, ColorNone, ColorOutline, ColorOutlineVariant, ColorShadow,
		ColorPrimary, ColorSecondary, ColorTertiary, ColorError,
	}
	for _, role := range roles {
		if !validColorRole(role) {
			t.Errorf("validColorRole(%q) = false, want true", role)
		}
	}
	for _, role := range []string{"red", "Outline", "outlinevariant", "auto"} {
		if validColorRole(role) {
			t.Errorf("validColorRole(%q) = true, want false", role)
		}
	}
}

func TestMigrateWidgetBorderWidth(t *testing.T) {
	s := Settings{
		Version: 8,
		Bars: []Bar{
			{ID: "bar-1", WidgetBorder: false, WidgetBorderWidth: 1},
			{ID: "bar-2", WidgetBorder: true, WidgetBorderWidth: 3},
			{ID: "bar-3", WidgetBorder: true},
		},
	}
	s.migrate()

	if got := s.Bars[0].WidgetBorderWidth; got != 0 {
		t.Errorf("border off should migrate to width 0, got %v", got)
	}
	if got := s.Bars[1].WidgetBorderWidth; got != 3 {
		t.Errorf("border on should keep width 3, got %v", got)
	}
	if got := s.Bars[2].WidgetBorderWidth; got != DefaultWidgetBorderWidth {
		t.Errorf("border on without a width should get the default, got %v", got)
	}
	for _, b := range s.Bars {
		if b.WidgetBorder {
			t.Errorf("%s kept the removed border switch", b.ID)
		}
	}
}

func TestNormalizeBarColorRoles(t *testing.T) {
	bar := normalizeBarStyle(Bar{
		BorderColor:       ColorPrimary,
		ShadowColor:       ColorNone,
		WidgetBorderWidth: 3,
		WidgetBorderColor: ColorError,
	})
	if bar.BorderColor != ColorPrimary {
		t.Errorf("BorderColor = %q, want %q", bar.BorderColor, ColorPrimary)
	}
	if bar.ShadowColor != ColorNone {
		t.Errorf("ShadowColor = %q, want %q", bar.ShadowColor, ColorNone)
	}
	if bar.WidgetBorderWidth != 3 {
		t.Errorf("WidgetBorderWidth = %v, want 3", bar.WidgetBorderWidth)
	}
	if bar.WidgetBorderColor != ColorError {
		t.Errorf("WidgetBorderColor = %q, want %q", bar.WidgetBorderColor, ColorError)
	}

	bar = normalizeBarStyle(Bar{
		BorderColor:       "red",
		ShadowColor:       "blue",
		WidgetBorderWidth: 99,
		WidgetBorderColor: "green",
	})
	if bar.BorderColor != DefaultBarBorderCol {
		t.Errorf("BorderColor = %q, want %q", bar.BorderColor, DefaultBarBorderCol)
	}
	if bar.ShadowColor != DefaultBarShadowCol {
		t.Errorf("ShadowColor = %q, want %q", bar.ShadowColor, DefaultBarShadowCol)
	}
	if bar.WidgetBorderWidth != MaxWidgetBorderWidth {
		t.Errorf("WidgetBorderWidth = %v, want %v", bar.WidgetBorderWidth, MaxWidgetBorderWidth)
	}
	if bar.WidgetBorderColor != DefaultWidgetBorderCol {
		t.Errorf("WidgetBorderColor = %q, want %q", bar.WidgetBorderColor, DefaultWidgetBorderCol)
	}

	bar = normalizeBarStyle(Bar{WidgetBorderWidth: 0})
	if bar.WidgetBorderWidth != MinWidgetBorderWidth {
		t.Errorf("WidgetBorderWidth = %v, want %v", bar.WidgetBorderWidth, MinWidgetBorderWidth)
	}
	if MinWidgetBorderWidth != 0 {
		t.Errorf("MinWidgetBorderWidth = %v, want 0 so a width of 0 turns the border off", MinWidgetBorderWidth)
	}
}

func TestNormalizeWidgetCapsuleOpacity(t *testing.T) {
	bar := normalizeBarStyle(Bar{})
	if bar.WidgetCapsuleOpacity != DefaultWidgetCapsuleOpacity {
		t.Errorf("WidgetCapsuleOpacity = %v, want %v", bar.WidgetCapsuleOpacity, DefaultWidgetCapsuleOpacity)
	}
	bar = normalizeBarStyle(Bar{WidgetCapsuleOpacity: 0.4})
	if bar.WidgetCapsuleOpacity != 0.4 {
		t.Errorf("WidgetCapsuleOpacity = %v, want 0.4", bar.WidgetCapsuleOpacity)
	}
	bar = normalizeBarStyle(Bar{WidgetCapsuleOpacity: 0.01})
	if bar.WidgetCapsuleOpacity != MinWidgetCapsuleOpacity {
		t.Errorf("WidgetCapsuleOpacity = %v, want %v", bar.WidgetCapsuleOpacity, MinWidgetCapsuleOpacity)
	}
}

func TestNormalizeLauncherShadowColor(t *testing.T) {
	l := normalizeLauncher(Launcher{ShadowColor: ColorTertiary})
	if l.ShadowColor != ColorTertiary {
		t.Errorf("ShadowColor = %q, want %q", l.ShadowColor, ColorTertiary)
	}
	l = normalizeLauncher(Launcher{ShadowColor: "red"})
	if l.ShadowColor != ColorAuto {
		t.Errorf("ShadowColor = %q, want %q", l.ShadowColor, ColorAuto)
	}
}

func TestSchema11Defaults(t *testing.T) {
	got := Default().Normalize()
	if !got.Edge.IsEnabled() {
		t.Error("edge should default to on")
	}
	for _, zone := range []string{"top-left", "top", "top-right", "right", "bottom-right", "bottom", "bottom-left", "left"} {
		if got.Edge.Action(zone) != EdgeActionNone {
			t.Errorf("zone %s should default to none, got %q", zone, got.Edge.Action(zone))
		}
	}
	if !got.Notifications.IsEnabled() || !got.Notifications.IsShowToasts() {
		t.Error("notifications should default to on")
	}
	if got.Notifications.Timeout != 5 || got.Notifications.MaxVisible != 3 {
		t.Errorf("notification defaults = %+v", got.Notifications)
	}
	if !got.OSD.IsEnabled() || !got.OSD.IsVolume() || !got.OSD.IsBrightness() ||
		!got.OSD.IsInputMethod() || !got.OSD.IsWorkspace() {
		t.Error("OSD and its four items should default to on")
	}
	if got.OSD.Position != OSDPosRightMiddle || got.OSD.Duration != 2 {
		t.Errorf("OSD defaults = %+v", got.OSD)
	}
	if got.Appearance.FontScale != 100 || got.Appearance.FontFamily != "" || got.Appearance.IconTheme != "" {
		t.Errorf("appearance defaults = %+v", got.Appearance)
	}
	if got.Appearance.FontFamilyOr() != DefaultFontFamily {
		t.Errorf("empty font family should fall back")
	}
}

func TestNormalizeSchema11(t *testing.T) {
	in := Settings{
		Version: CurrentVersion,
		Edge: Edge{
			Enabled:     boolPtr(false),
			TopLeft:     "bogus",
			Top:         EdgeActionLauncher,
			TopRight:    EdgeActionDashboard,
			Right:       EdgeActionOverview,
			BottomRight: "bogus",
			Bottom:      EdgeActionNone,
			BottomLeft:  EdgeActionLauncher,
			Left:        EdgeActionOverview,
		},
		Notifications: Notifications{Timeout: 99, MaxVisible: 9},
		OSD:           OSD{Position: "middle", Duration: 99, Volume: boolPtr(false)},
		Appearance:    Appearance{FontFamily: "  Some Font  ", FontScale: 113, IconTheme: "  Papirus  ", ScreenRadius: 99},
	}
	got := in.Normalize()
	if got.Edge.IsEnabled() {
		t.Error("explicit false must survive normalization")
	}
	if got.Edge.TopLeft != EdgeActionNone || got.Edge.BottomRight != EdgeActionNone {
		t.Errorf("invalid actions should fall back to none: %+v", got.Edge)
	}
	if got.Edge.Top != EdgeActionLauncher || got.Edge.Right != EdgeActionOverview {
		t.Errorf("valid actions should survive: %+v", got.Edge)
	}
	if got.Notifications.Timeout != 15 || got.Notifications.MaxVisible != 9 {
		t.Errorf("notifications should clamp: %+v", got.Notifications)
	}
	if got.OSD.Position != OSDPosRightMiddle || got.OSD.Duration != 5 {
		t.Errorf("OSD should clamp: %+v", got.OSD)
	}
	if got.OSD.IsVolume() {
		t.Error("explicit false OSD item must survive")
	}
	if got.Appearance.FontFamily != "Some Font" || got.Appearance.IconTheme != "Papirus" {
		t.Errorf("appearance strings should be trimmed: %+v", got.Appearance)
	}
	if got.Appearance.FontScale != 115 {
		t.Errorf("font scale = %d, want 115", got.Appearance.FontScale)
	}
	if got.Appearance.ScreenRadius != MaxScreenRadius {
		t.Errorf("screen radius = %d, want %d", got.Appearance.ScreenRadius, MaxScreenRadius)
	}
}

func TestNormalizeScreenRadius(t *testing.T) {
	for in, want := range map[int]int{-5: 0, 0: 0, 12: 12, 48: 48, 99: 48} {
		got := normalizeAppearance(Appearance{ScreenRadius: in}).ScreenRadius
		if got != want {
			t.Errorf("normalizeAppearance(ScreenRadius: %d) = %d, want %d", in, got, want)
		}
	}
}

func TestNormalizeFontScaleSteps(t *testing.T) {
	for in, want := range map[int]int{0: 100, 20: 85, 86: 85, 87: 85, 88: 90, 100: 100, 113: 115, 200: 115} {
		got := normalizeAppearance(Appearance{FontScale: in}).FontScale
		if got != want {
			t.Errorf("normalizeAppearance(%d).FontScale = %d, want %d", in, got, want)
		}
	}
}

func TestLoadVersion10GetsSchema11Defaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "lintel", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"version":10,"theme":"light","edge":{"top":"dashboard"}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Migrated() {
		t.Error("a version 10 file should be migrated")
	}
	if got.Edge.Top != EdgeActionDashboard {
		t.Errorf("edge action lost: %+v", got.Edge)
	}
	if got.Notifications.Timeout != 5 || got.OSD.Position != OSDPosRightMiddle || got.Appearance.FontScale != 100 {
		t.Errorf("new groups should default: %+v", got)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestWallpaperFrameRate(t *testing.T) {
	// An old file has no maxFps at all: it means the default, not "no limit".
	if got := (Wallpaper{}).FrameRate(); got != DefaultWallpaperFrameRate {
		t.Errorf("an unset frame rate = %d, want %d", got, DefaultWallpaperFrameRate)
	}
	if got := (Wallpaper{MaxFPS: -1}).FrameRate(); got != -1 {
		t.Errorf("an unlimited frame rate = %d, want -1", got)
	}
	for _, fps := range WallpaperFrameRates {
		if got := (Wallpaper{MaxFPS: fps}).FrameRate(); got != fps {
			t.Errorf("a frame rate of %d became %d", fps, got)
		}
	}
	// A value that is not on the list falls back to the default.
	if got := (Wallpaper{MaxFPS: 25}).FrameRate(); got != DefaultWallpaperFrameRate {
		t.Errorf("a frame rate of 25 = %d, want %d", got, DefaultWallpaperFrameRate)
	}
}

func TestWallpaperFrameRateLabel(t *testing.T) {
	if got := WallpaperFrameRateLabel(-1); got != "不限" {
		t.Errorf("the label of -1 = %q", got)
	}
	if got := WallpaperFrameRateLabel(0); got != WallpaperFrameRateLabel(DefaultWallpaperFrameRate) {
		t.Errorf("the label of 0 = %q", got)
	}
	if got := WallpaperFrameRateLabel(30); got != "30 fps" {
		t.Errorf("the label of 30 = %q", got)
	}
	if got := WallpaperFrameRateValue("30 fps"); got != 30 {
		t.Errorf("the value of \"30 fps\" = %d", got)
	}
	if got := WallpaperFrameRateValue("不限"); got != -1 {
		t.Errorf("the value of \"不限\" = %d", got)
	}
}

func TestWallpaperFillMode(t *testing.T) {
	if got := (Wallpaper{}).FillMode(); got != FillCover {
		t.Errorf("an unset fill mode = %q, want %q", got, FillCover)
	}
	for _, mode := range FillModes() {
		if got := (Wallpaper{Fill: mode}).FillMode(); got != mode {
			t.Errorf("a fill mode of %q became %q", mode, got)
		}
	}
	if got := (Wallpaper{Fill: "squish"}).FillMode(); got != FillCover {
		t.Errorf("an unknown fill mode = %q, want %q", got, FillCover)
	}
	if got := FillModeValue(FillModeLabel(FillStretch)); got != FillStretch {
		t.Errorf("the value of the stretch label = %q", got)
	}
	if got := FillModeValue("nonsense"); got != FillCover {
		t.Errorf("the value of an unknown label = %q, want %q", got, FillCover)
	}
}
