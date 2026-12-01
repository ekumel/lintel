// Package settings loads and saves lintel's small user configuration. It
// owns defaults and validation only; the app applies the values to windows.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Theme selects the palette source.
type Theme string

const (
	ThemeDark  Theme = "dark"
	ThemeLight Theme = "light"
)

// ThemeMode chooses between an explicit theme and one derived from the
// current wallpaper's brightness.
type ThemeMode string

const (
	ThemeModeManual ThemeMode = "manual"
	ThemeModeAuto   ThemeMode = "auto"
)

// BarPosition is the edge a bar is attached to.
type BarPosition string

const (
	BarTop    BarPosition = "top"
	BarBottom BarPosition = "bottom"
	BarLeft   BarPosition = "left"
	BarRight  BarPosition = "right"
)

// BarPositions lists the supported edges in display order.
func BarPositions() []BarPosition {
	return []BarPosition{BarTop, BarBottom, BarLeft, BarRight}
}

// BarSection is one of the three positions inside a bar.
type BarSection string

const (
	SectionStart  BarSection = "start"
	SectionCenter BarSection = "center"
	SectionEnd    BarSection = "end"
)

// BarSections lists the three sections in display order.
func BarSections() []BarSection {
	return []BarSection{SectionStart, SectionCenter, SectionEnd}
}

// WidgetKind is one of the built-in widgets a bar can host.
type WidgetKind string

const (
	WidgetWorkspaces    WidgetKind = "workspaces"
	WidgetClock         WidgetKind = "clock"
	WidgetControl       WidgetKind = "control"
	WidgetLauncher      WidgetKind = "launcher"
	WidgetDashboard     WidgetKind = "dashboard"
	WidgetNotifications WidgetKind = "notifications"
)

// WidgetKinds lists the built-in widgets in display order.
func WidgetKinds() []WidgetKind {
	return []WidgetKind{WidgetWorkspaces, WidgetClock, WidgetControl, WidgetLauncher, WidgetDashboard, WidgetNotifications}
}

// Widget is one widget instance inside a bar section.
type Widget struct {
	ID      string     `json:"id"`
	Kind    WidgetKind `json:"kind"`
	Section BarSection `json:"section"`
	// Popout moves the content of the widget out of the bar and into a
	// window of its own.
	Popout bool `json:"popout,omitempty"`
	// Settings marks the widget as configurable. A widget without it has no
	// settings panel and no configure button in the bar page.
	Settings bool `json:"settings,omitempty"`
	// Config holds the settings of this instance. Every widget keeps its
	// own copy, so two clocks on the same bar can differ.
	Config WidgetConfig `json:"config,omitzero"`
}

// WidgetConfig holds the per-instance settings of a widget.
type WidgetConfig struct {
	Clock   Clock   `json:"clock,omitzero"`
	Control Control `json:"control,omitzero"`
}

// Control hides sections of the control-centre popout. The zero value shows
// every section, so configurations written before this struct existed keep
// their original layout.
type Control struct {
	HideBrightness bool `json:"hideBrightness,omitempty"`
	HideInput      bool `json:"hideInput,omitempty"`
	HideQuick      bool `json:"hideQuick,omitempty"`
}

// Configurable reports whether a widget kind offers a settings panel.
func Configurable(kind WidgetKind) bool {
	return kind == WidgetClock || kind == WidgetControl
}

// BarCorners holds the four bar corner radii in DIP, clockwise from the
// top-left. BarCornerInherit means the corner follows the bar's global
// radius instead of overriding it.
type BarCorners struct {
	TopLeft     int `json:"topLeft"`
	TopRight    int `json:"topRight"`
	BottomRight int `json:"bottomRight"`
	BottomLeft  int `json:"bottomLeft"`
}

// MaxBarCorner is the largest adjustable corner radius in DIP.
const MaxBarCorner = 32

// BarCornerInherit marks a corner that follows the global radius.
const BarCornerInherit = -1

// Auto-hide modes of a bar.
const (
	AutoHideOff   = "off"
	AutoHideOn    = "on"
	AutoHideSmart = "smart"
)

// Layer modes of a bar: which Wayland layer the surface lives on.
const (
	LayerTop     = "top"
	LayerOverlay = "overlay"
	LayerAuto    = "auto"
)

// Colour roles shared by the bar border, the bar shadow, the widget border
// and the launcher border and shadow. Every colour dropdown offers the same
// list of roles, so a colour learned in one place works in the others.
const (
	// ColorAuto lets the colour follow the theme.
	ColorAuto = ""
	// ColorNone draws nothing at all.
	ColorNone = "none"
	// ColorOutline is the outline colour of the theme.
	ColorOutline = "outline"
	// ColorOutlineVariant is the outline variant colour of the theme.
	ColorOutlineVariant = "outlineVariant"
	// ColorShadow is the shadow colour of the theme.
	ColorShadow = "shadow"
	// ColorPrimary is the primary colour of the theme.
	ColorPrimary = "primary"
	// ColorSecondary is the secondary colour of the theme.
	ColorSecondary = "secondary"
	// ColorTertiary is the tertiary colour of the theme.
	ColorTertiary = "tertiary"
	// ColorError is the error colour of the theme.
	ColorError = "error"
)

// Bar outline and shadow limits, in DIP.
const (
	// MaxBarBorderWidth is the thickest bar outline, in DIP.
	MaxBarBorderWidth = 32
	// DefaultBarBorderCol is the colour role of a bar border.
	DefaultBarBorderCol = ColorOutlineVariant
	// MaxBarShadowSize is the largest blur radius of a bar shadow, in DIP.
	MaxBarShadowSize = 32
	// DefaultBarShadowSize is the blur radius a migrated bar keeps.
	DefaultBarShadowSize = 8
	// DefaultBarShadowCol is the colour role of a bar shadow.
	DefaultBarShadowCol = ColorShadow
)

// Widget outline limits, in DIP.
const (
	// MinWidgetBorderWidth is the thinnest widget outline. Zero draws no
	// outline, which is how the border is turned off now that the separate
	// switch is gone.
	MinWidgetBorderWidth = 0
	// MaxWidgetBorderWidth is the thickest widget outline.
	MaxWidgetBorderWidth = 8
	// DefaultWidgetBorderWidth is the width a bar keeps without a file
	// value.
	DefaultWidgetBorderWidth = 1
	// DefaultWidgetBorderCol is the colour role of a widget outline.
	DefaultWidgetBorderCol = ColorOutlineVariant
	// DefaultWidgetCapsuleOpacity is the opacity of a widget capsule.
	DefaultWidgetCapsuleOpacity = 1.0
	// MinWidgetCapsuleOpacity keeps the capsule visible while it is on.
	MinWidgetCapsuleOpacity = 0.1
)

// MaxBarNameRunes is the longest name the settings list shows for a bar.
const MaxBarNameRunes = 24

// Bar thickness and widget size limits, in DIP. The bar thickness is the
// width of a vertical bar and the height of a horizontal one; the widget size
// is the square a widget is laid out in.
const (
	DefaultBarWidth   = 40
	MinBarWidth       = 24
	MaxBarWidth       = 100
	DefaultWidgetSize = 32
	MinWidgetSize     = 16
	MaxWidgetSize     = 64
)

// Bar layout modes: how the three widget sections are spread along a bar.
const (
	// LayoutStretch spreads the sections over the whole length of the bar.
	LayoutStretch = "stretch"
	// LayoutAdjust keeps the sections together and lets the user tune the
	// gaps between them.
	LayoutAdjust = "adjust"
	// LayoutCompact packs the sections together in the middle of the bar.
	LayoutCompact = "compact"
)

// Bar placement limits, in DIP. The offset is the extra distance between a
// bar and the screen edge it is attached to; the gaps are the distances
// between the three widget sections.
const (
	MaxBarOffset = 200
	// DefaultBarGap is the blank space between two sections. Each of the
	// two gaps follows it on its own.
	DefaultBarGap = 32
	MaxBarGap     = 240
	// legacyBarGapTotal is the total of the two gaps of an older file,
	// which split that total between them.
	legacyBarGapTotal = 64
)

// Bar is one independent taskbar surface.
type Bar struct {
	ID         string      `json:"id"`
	Name       string      `json:"name,omitempty"`
	Position   BarPosition `json:"position"`
	Widgets    []Widget    `json:"widgets"`
	Opacity    float64     `json:"opacity"`
	Width      int         `json:"width,omitempty"`
	WidgetSize int         `json:"widgetSize,omitempty"`
	// WidgetBorder is the on/off switch of schema 8. Schema 9 removed the
	// switch; the migration reads it and turns it into a width.
	WidgetBorder  bool `json:"widgetBorder"`
	WidgetCapsule bool `json:"widgetCapsule"`
	// WidgetCapsuleOpacity is the opacity of the capsule around a widget.
	WidgetCapsuleOpacity float64    `json:"widgetCapsuleOpacity,omitempty"`
	Corners              BarCorners `json:"corners"`

	// WidgetBorderWidth is the thickness of the outline around a widget, in
	// DIP. Zero draws no outline.
	WidgetBorderWidth float32 `json:"widgetBorderWidth,omitempty"`
	// WidgetBorderColor is the colour role of the widget outline.
	WidgetBorderColor string `json:"widgetBorderColor,omitempty"`

	// Radius is the bar's global corner radius; a corner that does not
	// override it follows this value.
	Radius int `json:"radius"`

	// Enabled is a pointer so a file without the key keeps the bar on
	// screen, the way a missing key used to mean.
	Enabled      *bool  `json:"enabled,omitempty"`
	ReserveSpace *bool  `json:"reserveSpace,omitempty"`
	AutoHide     string `json:"autoHide,omitempty"`
	Layer        string `json:"layer,omitempty"`

	BorderWidth float32 `json:"borderWidth,omitempty"`
	BorderColor string  `json:"borderColor,omitempty"`

	// ShadowSize is the blur radius of the bar shadow, in DIP. A size of
	// zero draws no shadow.
	ShadowSize int `json:"shadowSize,omitempty"`
	// ShadowColor is the colour role of the bar shadow.
	ShadowColor string `json:"shadowColor,omitempty"`

	// LegacyShadow is the on/off switch of the shadow of schema 5. The
	// migration reads it and turns it into a shadow size.
	LegacyShadow bool `json:"shadow,omitempty"`

	// Offset is the extra distance in DIP between the bar and the screen
	// edge it is attached to. A file without the key keeps the bar at
	// the edge.
	Offset int `json:"offset,omitempty"`

	// Layout is how the three widget sections are spread along the bar.
	Layout string `json:"layout,omitempty"`

	// Gap is the blank space between two sections, in DIP. A gap that
	// follows takes this value; a gap of its own keeps GapStart or
	// GapEnd.
	Gap int `json:"gap,omitempty"`

	// GapStart and GapEnd are the distances between the start and center
	// sections and between the center and end sections, for a gap that
	// does not follow.
	GapStart int `json:"gapStart,omitempty"`
	GapEnd   int `json:"gapEnd,omitempty"`

	// GapStartFollow and GapEndFollow make one gap follow Gap.
	GapStartFollow bool `json:"gapStartFollow,omitempty"`
	GapEndFollow   bool `json:"gapEndFollow,omitempty"`

	// LegacyGapTotal is the space the two gaps took together in the
	// files of schema 3. The migration reads it and drops it.
	LegacyGapTotal int `json:"gapTotal,omitempty"`
}

// BarWidth is the bar's thickness in DIP: the width of a vertical bar and
// the height of a horizontal one. A file without the key gets the default.
func (b Bar) BarWidth() int {
	if b.Width <= 0 {
		return DefaultBarWidth
	}
	return b.Width
}

// WidgetPixels is the square a widget is laid out in. It never exceeds the
// bar thickness, so a widget cannot spill out of its bar.
func (b Bar) WidgetPixels() int {
	size := b.WidgetSize
	if size <= 0 {
		size = DefaultWidgetSize
	}
	if size > b.BarWidth() {
		return b.BarWidth()
	}
	return size
}

// IsEnabled reports whether the bar belongs on screen.
func (b Bar) IsEnabled() bool { return b.Enabled == nil || *b.Enabled }

// SetEnabled stores the enabled flag.
func (b *Bar) SetEnabled(on bool) { v := on; b.Enabled = &v }

// ReservesSpace reports whether the bar asks the compositor for room at its
// edge. A file without the key reserves space, as the first multi-bar
// release always did.
func (b Bar) ReservesSpace() bool { return b.ReserveSpace == nil || *b.ReserveSpace }

// SetReserveSpace stores the reserve-space flag.
func (b *Bar) SetReserveSpace(on bool) { v := on; b.ReserveSpace = &v }

// AutoHideMode returns the auto-hide mode, defaulting to off.
func (b Bar) AutoHideMode() string {
	switch b.AutoHide {
	case AutoHideOn, AutoHideSmart:
		return b.AutoHide
	}
	return AutoHideOff
}

// LayerMode returns the layer mode, defaulting to the top layer.
func (b Bar) LayerMode() string {
	switch b.Layer {
	case LayerOverlay, LayerAuto:
		return b.Layer
	}
	return LayerTop
}

// CornerRadius returns the effective radius of one corner: its override
// when it has one, the global radius otherwise. The index is clockwise from
// the top-left, as BarCorners is.
func (b Bar) CornerRadius(index int) int {
	var value int
	switch index {
	case 0:
		value = b.Corners.TopLeft
	case 1:
		value = b.Corners.TopRight
	case 2:
		value = b.Corners.BottomRight
	case 3:
		value = b.Corners.BottomLeft
	}
	if value == BarCornerInherit {
		return b.Radius
	}
	return value
}

// LayoutMode is how the bar spreads its three widget sections along its
// length. A file without the key keeps the spreading layout.
func (b Bar) LayoutMode() string {
	switch b.Layout {
	case LayoutAdjust, LayoutCompact:
		return b.Layout
	}
	return LayoutStretch
}

// Gaps returns the distance between the start and center sections and the
// distance between the center and end sections, in DIP. A gap that follows
// takes the shared blank space; a gap of its own keeps its own value.
func (b Bar) Gaps() (int, int) {
	start, end := b.GapStart, b.GapEnd
	if b.GapStartFollow {
		start = b.Gap
	}
	if b.GapEndFollow {
		end = b.Gap
	}
	return start, end
}

// RotationIntervals lists the wallpaper rotation intervals in seconds, from
// the shortest to the longest.
var RotationIntervals = []int{5, 10, 30, 60, 300, 600, 1800, 3600, 21600, 86400}

// DefaultRotationInterval is the interval a fresh install rotates with.
const DefaultRotationInterval = 3600

// RotationIntervalLabel names an interval for the settings window.
func RotationIntervalLabel(seconds int) string {
	switch seconds {
	case 5:
		return "5 秒"
	case 10:
		return "10 秒"
	case 30:
		return "30 秒"
	case 60:
		return "1 分钟"
	case 300:
		return "5 分钟"
	case 600:
		return "10 分钟"
	case 1800:
		return "30 分钟"
	case 3600:
		return "1 小时"
	case 21600:
		return "6 小时"
	case 86400:
		return "24 小时"
	}
	return "1 小时"
}

// RotationIntervalSeconds returns the seconds an interval label stands for,
// or the default when the label is unknown.
func RotationIntervalSeconds(label string) int {
	for _, candidate := range RotationIntervals {
		if RotationIntervalLabel(candidate) == label {
			return candidate
		}
	}
	return DefaultRotationInterval
}

// Cross-section limits keep the window count and the view cost bounded.
const (
	MaxBars          = 8
	MaxWidgetsPerBar = 32
)

// Accent selects one of the expressive accent presets.
type Accent string

const (
	AccentRose     Accent = "rose"
	AccentLavender Accent = "lavender"
	AccentPeach    Accent = "peach"
	AccentMint     Accent = "mint"
)

// Algorithm is one of matugen's scheme generation algorithms.
type Algorithm string

const (
	AlgorithmTonalSpot  Algorithm = "tonal-spot"
	AlgorithmExpressive Algorithm = "expressive"
	AlgorithmFidelity   Algorithm = "fidelity"
	AlgorithmContent    Algorithm = "content"
	AlgorithmFruitSalad Algorithm = "fruit-salad"
	AlgorithmMonochrome Algorithm = "monochrome"
	AlgorithmNeutral    Algorithm = "neutral"
	AlgorithmRainbow    Algorithm = "rainbow"
)

// Algorithms lists matugen's scheme types in display order.
func Algorithms() []Algorithm {
	return []Algorithm{
		AlgorithmTonalSpot, AlgorithmExpressive, AlgorithmFidelity,
		AlgorithmContent, AlgorithmFruitSalad, AlgorithmMonochrome,
		AlgorithmNeutral, AlgorithmRainbow,
	}
}

// Clock holds the taskbar clock preferences.
type Clock struct {
	Use24h  bool `json:"use24h"`
	Seconds bool `json:"seconds"`
	Date    bool `json:"date"`
}

// Transition names one wallpaper animation.
type Transition string

const (
	TransitionFade    Transition = "fade"
	TransitionWipe    Transition = "wipe"
	TransitionDisc    Transition = "disc"
	TransitionStripes Transition = "stripes"
	TransitionIris    Transition = "iris"
	TransitionPixel   Transition = "pixel"
	TransitionPortal  Transition = "portal"
)

// Transitions lists the selectable animations in display order.
func Transitions() []Transition {
	return []Transition{
		TransitionFade, TransitionWipe, TransitionDisc,
		TransitionStripes, TransitionIris, TransitionPixel, TransitionPortal,
	}
}

// Wallpaper rotation modes.
const (
	RotateSequential = "sequential"
	RotateRandom     = "random"
)

// Wallpaper sort modes.
const (
	SortNameAsc  = "name-asc"
	SortNameDesc = "name-desc"
)

// Wallpaper fill modes, how a wallpaper is fitted to the screen.
const (
	// FillCover fills the screen, cropping what does not fit.
	FillCover = "cover"
	// FillContain shows the whole wallpaper, with the screen's own colour
	// around it.
	FillContain = "contain"
	// FillStretch fills the screen, changing the wallpaper's shape.
	FillStretch = "stretch"
)

// FillModes lists the ways a wallpaper is fitted to the screen, in display
// order.
func FillModes() []string {
	return []string{FillCover, FillContain, FillStretch}
}

// FillModeLabel names a fill mode in the settings.
func FillModeLabel(mode string) string {
	switch mode {
	case FillContain:
		return "完整显示"
	case FillStretch:
		return "拉伸填满"
	}
	return "裁剪填充"
}

// FillModeValue returns the fill mode a label stands for, or the default
// when the label is unknown.
func FillModeValue(label string) string {
	for _, mode := range FillModes() {
		if FillModeLabel(mode) == label {
			return mode
		}
	}
	return FillCover
}

// Wallpaper frame rates, the ones a video wallpaper may play at. Zero is no
// cap: the video plays at the rate it has.
var WallpaperFrameRates = []int{-1, 15, 24, 30, 60}

// DefaultWallpaperFrameRate is the rate a video wallpaper plays at unless
// the setting says otherwise.
const DefaultWallpaperFrameRate = 30

// WallpaperFrameRateLabel names a frame rate in the settings.
func WallpaperFrameRateLabel(fps int) string {
	if fps < 0 {
		return "不限"
	}
	if fps == 0 {
		return WallpaperFrameRateLabel(DefaultWallpaperFrameRate)
	}
	return fmt.Sprintf("%d fps", fps)
}

// WallpaperFrameRateValue returns the frame rate a label stands for, or the
// default when the label is unknown.
func WallpaperFrameRateValue(label string) int {
	for _, fps := range WallpaperFrameRates {
		if WallpaperFrameRateLabel(fps) == label {
			return fps
		}
	}
	return DefaultWallpaperFrameRate
}

// Wallpaper transition length limits, in milliseconds.
const (
	DefaultTransitionMS = 500
	MinTransitionMS     = 100
	MaxTransitionMS     = 3000
	TransitionMSStep    = 50
)

// Wallpaper names the selected background. Path is an absolute file path
// chosen from the file portal; Preset is a built-in used on a fresh install.
// Seed caches the colour matugen extracted from the image. Rotate turns the
// wallpaper rotation on, and RotateInterval is its period in seconds.
type Wallpaper struct {
	Preset string `json:"preset"`
	Path   string `json:"path"`
	Seed   string `json:"seed"`

	Rotate         bool   `json:"rotate,omitempty"`
	RotateInterval int    `json:"rotateInterval,omitempty"`
	RotateMode     string `json:"rotateMode,omitempty"`
	TransitionMS   int    `json:"transitionMs,omitempty"`
	Sort           string `json:"sort,omitempty"`

	// MaxFPS caps the rate a video wallpaper plays at; zero leaves it at
	// the rate the video has.
	MaxFPS int `json:"maxFps,omitempty"`
	// Fill says how the wallpaper is fitted to the screen.
	Fill string `json:"fill,omitempty"`
}

// RotationMode returns the rotation mode, defaulting to sequential.
func (w Wallpaper) RotationMode() string {
	if w.RotateMode == RotateRandom {
		return RotateRandom
	}
	return RotateSequential
}

// SortMode returns the gallery sort mode, defaulting to ascending names.
func (w Wallpaper) SortMode() string {
	if w.Sort == SortNameDesc {
		return SortNameDesc
	}
	return SortNameAsc
}

// FrameRate returns the rate a video wallpaper plays at, zero when it is
// not capped.
func (w Wallpaper) FrameRate() int {
	if w.MaxFPS == 0 {
		// The setting is not there yet: the default it stands for.
		return DefaultWallpaperFrameRate
	}
	for _, fps := range WallpaperFrameRates {
		if w.MaxFPS == fps {
			return fps
		}
	}
	return DefaultWallpaperFrameRate
}

// FillMode returns how the wallpaper is fitted to the screen, defaulting to
// covering it.
func (w Wallpaper) FillMode() string {
	switch w.Fill {
	case FillContain, FillStretch:
		return w.Fill
	}
	return FillCover
}

// TransitionDuration is how long a wallpaper switch animates.
func (w Wallpaper) TransitionDuration() time.Duration {
	ms := normalizeTransitionMS(w.TransitionMS)
	return time.Duration(ms) * time.Millisecond
}

// Motion holds the wallpaper transition preferences. Every switch picks one
// of Included at random.
type Motion struct {
	Included []Transition `json:"included"`
}

// The values of MotionUI. An empty field means the default, so a file from
// v0.2.2 or earlier gets expressive motion at the default speed.
const (
	MotionUISchemeStandard   = "standard"
	MotionUISchemeExpressive = "expressive"
	MotionUISpeedFast        = "fast"
	MotionUISpeedDefault     = "default"
	MotionUISpeedSlow        = "slow"
)

// MotionUI holds the interface motion preferences: whether the shell animates
// at all, which spring scheme it uses and the overall speed.
type MotionUI struct {
	Off    bool   `json:"off,omitempty"`
	Scheme string `json:"scheme,omitempty"`
	Speed  string `json:"speed,omitempty"`
}

// Normalized fills empty or unknown values with the expressive defaults.
func (m MotionUI) Normalized() MotionUI {
	switch m.Scheme {
	case MotionUISchemeStandard, MotionUISchemeExpressive:
	default:
		m.Scheme = MotionUISchemeExpressive
	}
	switch m.Speed {
	case MotionUISpeedFast, MotionUISpeedDefault, MotionUISpeedSlow:
	default:
		m.Speed = MotionUISpeedDefault
	}
	return m
}

// Launcher placement, layout and search positions.
const (
	LauncherTop          = "top"
	LauncherBottom       = "bottom"
	LauncherTopLeft      = "top-left"
	LauncherTopCenter    = "top-center"
	LauncherTopRight     = "top-right"
	LauncherLeftCenter   = "left-center"
	LauncherCenter       = "center"
	LauncherRightCenter  = "right-center"
	LauncherBottomLeft   = "bottom-left"
	LauncherBottomCenter = "bottom-center"
	LauncherBottomRight  = "bottom-right"
)

// Launcher layout modes.
const (
	LauncherGrid = "grid"
	LauncherList = "list"
)

// Launcher card size and grid limits, in DIP.
const (
	DefaultLauncherWidth   = 760
	MinLauncherWidth       = 480
	MaxLauncherWidth       = 1400
	DefaultLauncherHeight  = 560
	MinLauncherHeight      = 320
	MaxLauncherHeight      = 900
	DefaultLauncherColumns = 5
	MinLauncherColumns     = 3
	MaxLauncherColumns     = 8
	LauncherSizeStep       = 20
	DefaultLauncherEdgeGap = 1

	DefaultLauncherBorderWidth = 1
	MaxLauncherBorderWidth     = 6
	DefaultLauncherShadowSize  = 0
	MaxLauncherShadowSize      = 80
	LauncherShadowStep         = 1

	// DefaultLauncherOpacity is the alpha of the launcher card. The card is
	// opaque by default, so the launcher stands out from the desktop.
	DefaultLauncherOpacity = 1.0
	MinLauncherOpacity     = 0.1
	MaxLauncherOpacity     = 1.0

	// DefaultLauncherSearchOpacity is the alpha of the search box inside the
	// launcher. It is independent of the launcher card so the box can recede
	// while the card stays opaque.
	DefaultLauncherSearchOpacity = 1.0
	MinLauncherSearchOpacity     = 0.1
	MaxLauncherSearchOpacity     = 1.0
)

// Launcher holds where the application launcher appears and how it lays out
// its results.
type Launcher struct {
	Position    string `json:"position,omitempty"`
	Mode        string `json:"mode,omitempty"`
	Search      string `json:"search,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Columns     int    `json:"columns,omitempty"`
	BorderWidth int    `json:"borderWidth"`
	BorderColor string `json:"borderColor,omitempty"`
	ShadowSize  int    `json:"shadowSize"`
	// ShadowColor is the colour role of the launcher shadow.
	ShadowColor string  `json:"shadowColor,omitempty"`
	Opacity     float64 `json:"opacity,omitempty"`
	// SearchOpacity is the alpha of the search box, independent of the card.
	SearchOpacity float64 `json:"searchOpacity,omitempty"`
}

// PositionMode returns the nine-way placement, defaulting to the center.
func (l Launcher) PositionMode() string {
	switch l.Position {
	case LauncherTop:
		return LauncherTopCenter
	case LauncherBottom:
		return LauncherBottomCenter
	case LauncherTopLeft, LauncherTopCenter, LauncherTopRight,
		LauncherLeftCenter, LauncherCenter, LauncherRightCenter,
		LauncherBottomLeft, LauncherBottomCenter, LauncherBottomRight:
		return l.Position
	}
	return LauncherCenter
}

// LayoutMode returns the result layout, defaulting to a grid.
func (l Launcher) LayoutMode() string {
	if l.Mode == LauncherList {
		return LauncherList
	}
	return LauncherGrid
}

// SearchMode returns where the search box sits, defaulting to the top.
func (l Launcher) SearchMode() string {
	if l.Search == LauncherBottom {
		return LauncherBottom
	}
	return LauncherTop
}

// Clipboard configures the in-memory clipboard history.
type Clipboard struct {
	Enabled bool `json:"enabled"`
}

// Settings is the whole configuration file.
type Settings struct {
	Version      int       `json:"version"`
	Theme        Theme     `json:"theme"`
	ThemeMode    ThemeMode `json:"themeMode"`
	Accent       Accent    `json:"accent"`
	Clock        Clock     `json:"clock"`
	Wallpaper    Wallpaper `json:"wallpaper"`
	Launcher     Launcher  `json:"launcher,omitempty"`
	Dashboard    Dashboard `json:"dashboard,omitempty"`
	DynamicColor bool      `json:"dynamicColor"`
	StaticColor  string    `json:"staticColor"`
	Algorithm    Algorithm `json:"algorithm"`
	Motion       Motion    `json:"motion"`
	MotionUI     MotionUI  `json:"motionUI"`
	Bars         []Bar     `json:"bars"`

	// Edge configures the eight screen-edge zones.
	Edge Edge `json:"edge,omitempty"`
	// Notifications configures lintel's notification daemon and cards.
	Notifications Notifications `json:"notifications,omitempty"`
	// OSD configures the on-screen display.
	OSD OSD `json:"osd,omitempty"`
	// Appearance holds font and icon settings that only affect lintel.
	Appearance Appearance `json:"appearance,omitempty"`
	// Clipboard configures the clipboard history. The field is always
	// written so an explicit false survives a reload.
	Clipboard Clipboard `json:"clipboard"`

	// Blur asks the compositor to blur the background of the bars, the
	// popouts and the launcher. The compositor decides whether it can; a
	// compositor without the protocol ignores the request.
	Blur bool `json:"blur,omitempty"`

	// migrated marks a file that was written by an older build and has been
	// upgraded in memory. The app writes it back once so the next start does
	// not migrate again.
	migrated bool
}

// Migrated reports whether the loaded file came from an older schema and was
// upgraded in memory.
func (s Settings) Migrated() bool { return s.migrated }

// CurrentVersion is the schema version this build writes. A file with a
// lower version is migrated on load.
const CurrentVersion = 15

var presetSeeds = map[string]string{
	"dark":   "#6a4eaa",
	"bloom":  "#c2457f",
	"orchid": "#6e59c8",
	"garden": "#3f8f6a",
	"field":  "#b98a3c",
	"dune":   "#b4632f",
}

// DefaultBars returns the bar layout of a fresh install, matching the
// single left taskbar of v0.2.1.
func DefaultBars() []Bar {
	return []Bar{{
		ID:         "bar-1",
		Position:   BarLeft,
		Opacity:    1,
		Width:      DefaultBarWidth,
		WidgetSize: DefaultWidgetSize,
		Radius:     12,
		Corners: BarCorners{
			BarCornerInherit, BarCornerInherit, BarCornerInherit, BarCornerInherit,
		},
		Layout:         LayoutStretch,
		Gap:            DefaultBarGap,
		GapStartFollow: true,
		GapEndFollow:   true,
		Widgets: []Widget{
			{ID: "widget-1", Kind: WidgetWorkspaces, Section: SectionStart},
			{ID: "widget-2", Kind: WidgetClock, Section: SectionCenter},
			{ID: "widget-3", Kind: WidgetControl, Section: SectionEnd},
			{ID: "widget-4", Kind: WidgetLauncher, Section: SectionEnd},
		},
	}}
}

// Default returns the settings a fresh install uses.
func Default() Settings {
	return Settings{
		Version:   CurrentVersion,
		Theme:     ThemeDark,
		ThemeMode: ThemeModeManual,
		Accent:    AccentRose,
		Clock: Clock{
			Use24h:  true,
			Seconds: true,
			Date:    true,
		},
		Wallpaper: Wallpaper{
			Preset:         "dark",
			Seed:           presetSeeds["dark"],
			RotateInterval: DefaultRotationInterval,
			RotateMode:     RotateSequential,
			TransitionMS:   DefaultTransitionMS,
			Sort:           SortNameAsc,
		},
		Launcher: Launcher{
			Position:      LauncherCenter,
			Mode:          LauncherGrid,
			Search:        LauncherTop,
			Width:         DefaultLauncherWidth,
			Height:        DefaultLauncherHeight,
			Columns:       DefaultLauncherColumns,
			BorderWidth:   DefaultLauncherBorderWidth,
			ShadowSize:    DefaultLauncherShadowSize,
			Opacity:       DefaultLauncherOpacity,
			SearchOpacity: DefaultLauncherSearchOpacity,
		},
		Dashboard: Dashboard{
			Width:             DefaultDashboardWidth,
			Height:            DefaultDashboardHeight,
			BorderWidth:       DefaultDashboardBorderWidth,
			ShadowSize:        DefaultDashboardShadowSize,
			Opacity:           DefaultDashboardOpacity,
			ForegroundOpacity: DefaultDashboardForegroundOpacity,
		},
		Edge: Edge{},
		Notifications: Notifications{
			Timeout:    5,
			MaxVisible: 3,
		},
		OSD: OSD{
			Position: OSDPosRightMiddle,
			Duration: 2,
		},
		Appearance: Appearance{
			FontFamily: DefaultFontFamily,
			FontScale:  100,
		},
		Clipboard:    Clipboard{Enabled: true},
		DynamicColor: true,
		StaticColor:  "#3f9e82",
		Algorithm:    AlgorithmTonalSpot,
		Motion: Motion{
			Included: Transitions(),
		},
		Bars: DefaultBars(),
	}
}

// Normalize replaces unknown enum values with defaults. It never mutates
// booleans, so an explicit false in the file is preserved.
func (s Settings) Normalize() Settings {
	if s.Version <= 0 {
		s.Version = CurrentVersion
	}
	switch s.Theme {
	case ThemeDark, ThemeLight:
	default:
		s.Theme = ThemeDark
	}
	if s.ThemeMode != ThemeModeAuto {
		s.ThemeMode = ThemeModeManual
	}
	switch s.Accent {
	case AccentRose, AccentLavender, AccentPeach, AccentMint:
	default:
		s.Accent = AccentRose
	}
	switch s.Algorithm {
	case AlgorithmTonalSpot, AlgorithmExpressive, AlgorithmFidelity,
		AlgorithmContent, AlgorithmFruitSalad, AlgorithmMonochrome,
		AlgorithmNeutral, AlgorithmRainbow:
	default:
		s.Algorithm = AlgorithmTonalSpot
	}
	if s.Wallpaper.Path != "" {
		s.Wallpaper.Preset = ""
	} else if s.Wallpaper.Preset != "" {
		if _, ok := presetSeeds[s.Wallpaper.Preset]; !ok {
			s.Wallpaper.Preset = ""
			s.Wallpaper.Seed = ""
		}
	}
	if s.Wallpaper.Seed != "" && !validSeed(s.Wallpaper.Seed) {
		if seed, ok := presetSeeds[s.Wallpaper.Preset]; ok {
			s.Wallpaper.Seed = seed
		} else {
			s.Wallpaper.Seed = ""
		}
	}
	if s.Wallpaper.Seed == "" && s.Wallpaper.Preset != "" {
		s.Wallpaper.Seed = presetSeeds[s.Wallpaper.Preset]
	}
	s.Wallpaper.Seed = strings.ToLower(s.Wallpaper.Seed)
	if !validRotationInterval(s.Wallpaper.RotateInterval) {
		s.Wallpaper.RotateInterval = DefaultRotationInterval
	}
	s.Wallpaper.RotateMode = s.Wallpaper.RotationMode()
	s.Wallpaper.TransitionMS = normalizeTransitionMS(s.Wallpaper.TransitionMS)
	s.Wallpaper.Sort = s.Wallpaper.SortMode()
	s.Wallpaper.MaxFPS = s.Wallpaper.FrameRate()
	s.Wallpaper.Fill = s.Wallpaper.FillMode()
	s.Launcher = normalizeLauncher(s.Launcher)
	s.Dashboard = normalizeDashboard(s.Dashboard)
	s.Edge = normalizeEdge(s.Edge)
	s.Notifications = normalizeNotifications(s.Notifications)
	s.OSD = normalizeOSD(s.OSD)
	s.Appearance = normalizeAppearance(s.Appearance)
	if !validSeed(s.StaticColor) {
		s.StaticColor = "#3f9e82"
	}
	s.StaticColor = strings.ToLower(s.StaticColor)
	s.Bars = normalizeBars(s.Bars)
	s.Motion.Included = normalizeIncluded(s.Motion.Included)
	s.MotionUI = s.MotionUI.Normalized()
	return s
}

// normalizeLauncher fills zero values with defaults, validates colours and
// clamps the card size, grid columns, border and shadow into their ranges.
func normalizeLauncher(l Launcher) Launcher {
	switch l.Position {
	case LauncherTop:
		l.Position = LauncherTopCenter
	case LauncherBottom:
		l.Position = LauncherBottomCenter
	}
	switch l.Position {
	case LauncherTopLeft, LauncherTopCenter, LauncherTopRight,
		LauncherLeftCenter, LauncherCenter, LauncherRightCenter,
		LauncherBottomLeft, LauncherBottomCenter, LauncherBottomRight:
	default:
		l.Position = LauncherCenter
	}
	switch l.Mode {
	case LauncherGrid, LauncherList:
	default:
		l.Mode = LauncherGrid
	}
	switch l.Search {
	case LauncherTop, LauncherBottom:
	default:
		l.Search = LauncherTop
	}
	if l.Width <= 0 {
		l.Width = DefaultLauncherWidth
	}
	l.Width = clampInt(l.Width, MinLauncherWidth, MaxLauncherWidth)
	l.Width = (l.Width + LauncherSizeStep/2) / LauncherSizeStep * LauncherSizeStep
	if l.Height <= 0 {
		l.Height = DefaultLauncherHeight
	}
	l.Height = clampInt(l.Height, MinLauncherHeight, MaxLauncherHeight)
	l.Height = (l.Height + LauncherSizeStep/2) / LauncherSizeStep * LauncherSizeStep
	if l.Columns <= 0 {
		l.Columns = DefaultLauncherColumns
	}
	l.Columns = clampInt(l.Columns, MinLauncherColumns, MaxLauncherColumns)
	if l.BorderWidth < 0 {
		l.BorderWidth = 0
	}
	l.BorderWidth = clampInt(l.BorderWidth, 0, MaxLauncherBorderWidth)
	if !validColorRole(l.BorderColor) {
		l.BorderColor = ColorAuto
	}
	if l.ShadowSize < 0 {
		l.ShadowSize = 0
	}
	l.ShadowSize = clampInt(l.ShadowSize, 0, MaxLauncherShadowSize)
	l.ShadowSize = (l.ShadowSize + LauncherShadowStep/2) / LauncherShadowStep * LauncherShadowStep
	if !validColorRole(l.ShadowColor) {
		l.ShadowColor = ColorAuto
	}
	if l.Opacity <= 0 {
		l.Opacity = DefaultLauncherOpacity
	}
	l.Opacity = clampFloat(l.Opacity, MinLauncherOpacity, MaxLauncherOpacity)
	if l.SearchOpacity <= 0 {
		l.SearchOpacity = DefaultLauncherSearchOpacity
	}
	l.SearchOpacity = clampFloat(l.SearchOpacity, MinLauncherSearchOpacity, MaxLauncherSearchOpacity)
	return l
}

// The dashboard card size and decoration, in DIP.
const (
	DefaultDashboardWidth   = 960
	MinDashboardWidth       = 480
	MaxDashboardWidth       = 1600
	DefaultDashboardHeight  = 620
	MinDashboardHeight      = 360
	MaxDashboardHeight      = 900
	DashboardSizeStep       = 20
	DefaultDashboardEdgeGap = 1

	DefaultDashboardBorderWidth = 1
	MaxDashboardBorderWidth     = 6
	DefaultDashboardShadowSize  = 0
	MaxDashboardShadowSize      = 80
	DashboardShadowStep         = 1

	// DefaultDashboardOpacity is the alpha of the dashboard card. It is
	// slightly translucent so the wallpaper shows through the card.
	DefaultDashboardOpacity = 0.92
	MinDashboardOpacity     = 0.1
	MaxDashboardOpacity     = 1.0

	// DefaultDashboardForegroundOpacity is the alpha of the cards inside the
	// dashboard. It is separate from the card so the foreground can recede
	// while the dashboard background keeps its own transparency.
	DefaultDashboardForegroundOpacity = 1.0
	MinDashboardForegroundOpacity     = 0.1
	MaxDashboardForegroundOpacity     = 1.0
)

// Dashboard holds the size and the decoration of the dashboard card.
type Dashboard struct {
	Width             int     `json:"width,omitempty"`
	Height            int     `json:"height,omitempty"`
	BorderWidth       int     `json:"borderWidth"`
	BorderColor       string  `json:"borderColor,omitempty"`
	ShadowSize        int     `json:"shadowSize"`
	ShadowColor       string  `json:"shadowColor,omitempty"`
	Opacity           float64 `json:"opacity,omitempty"`
	ForegroundOpacity float64 `json:"foregroundOpacity,omitempty"`
}

// normalizeDashboard fills zero values with defaults, validates colours and
// clamps the card size, border and shadow into their ranges.
func normalizeDashboard(d Dashboard) Dashboard {
	if d.Width <= 0 {
		d.Width = DefaultDashboardWidth
	}
	d.Width = clampInt(d.Width, MinDashboardWidth, MaxDashboardWidth)
	d.Width = (d.Width + DashboardSizeStep/2) / DashboardSizeStep * DashboardSizeStep
	if d.Height <= 0 {
		d.Height = DefaultDashboardHeight
	}
	d.Height = clampInt(d.Height, MinDashboardHeight, MaxDashboardHeight)
	d.Height = (d.Height + DashboardSizeStep/2) / DashboardSizeStep * DashboardSizeStep
	if d.BorderWidth < 0 {
		d.BorderWidth = 0
	}
	d.BorderWidth = clampInt(d.BorderWidth, 0, MaxDashboardBorderWidth)
	if !validColorRole(d.BorderColor) {
		d.BorderColor = ColorAuto
	}
	if d.ShadowSize < 0 {
		d.ShadowSize = 0
	}
	d.ShadowSize = clampInt(d.ShadowSize, 0, MaxDashboardShadowSize)
	d.ShadowSize = (d.ShadowSize + DashboardShadowStep/2) / DashboardShadowStep * DashboardShadowStep
	if !validColorRole(d.ShadowColor) {
		d.ShadowColor = ColorAuto
	}
	if d.Opacity <= 0 {
		d.Opacity = DefaultDashboardOpacity
	}
	d.Opacity = clampFloat(d.Opacity, MinDashboardOpacity, MaxDashboardOpacity)
	if d.ForegroundOpacity <= 0 {
		d.ForegroundOpacity = DefaultDashboardForegroundOpacity
	}
	d.ForegroundOpacity = clampFloat(d.ForegroundOpacity, MinDashboardForegroundOpacity, MaxDashboardForegroundOpacity)
	return d
}

// DefaultFontFamily is the font lintel uses when the setting is empty.
const DefaultFontFamily = "HarmonyOS Sans SC"

// Screen corner limits, in DIP. Zero turns the rounded screen off.
const (
	MinScreenRadius     = 0
	MaxScreenRadius     = 48
	DefaultScreenRadius = 0
)

// EdgeAction is what a screen-edge zone triggers.
type EdgeAction string

const (
	EdgeActionNone      EdgeAction = "none"
	EdgeActionLauncher  EdgeAction = "launcher"
	EdgeActionDashboard EdgeAction = "dashboard"
	EdgeActionOverview  EdgeAction = "overview"
)

// EdgeActions lists the actions the edge dropdowns offer.
func EdgeActions() []EdgeAction {
	return []EdgeAction{EdgeActionNone, EdgeActionLauncher, EdgeActionDashboard, EdgeActionOverview}
}

// validEdgeAction reports whether a names one of the offered actions.
func validEdgeAction(a EdgeAction) bool {
	switch a {
	case EdgeActionNone, EdgeActionLauncher, EdgeActionDashboard, EdgeActionOverview:
		return true
	}
	return false
}

// Edge configures what each of the eight screen-edge zones triggers. The
// four corners are shared by the two strips that meet there.
type Edge struct {
	Enabled     *bool      `json:"enabled,omitempty"`
	TopLeft     EdgeAction `json:"topLeft,omitempty"`
	Top         EdgeAction `json:"top,omitempty"`
	TopRight    EdgeAction `json:"topRight,omitempty"`
	Right       EdgeAction `json:"right,omitempty"`
	BottomRight EdgeAction `json:"bottomRight,omitempty"`
	Bottom      EdgeAction `json:"bottom,omitempty"`
	BottomLeft  EdgeAction `json:"bottomLeft,omitempty"`
	Left        EdgeAction `json:"left,omitempty"`
}

// IsEnabled reports whether edge triggering is on; a missing key means on.
func (e Edge) IsEnabled() bool { return e.Enabled == nil || *e.Enabled }

// SetEnabled writes the switch without losing an explicit false.
func (e *Edge) SetEnabled(on bool) { e.Enabled = &on }

// Action returns the action of one zone.
func (e Edge) Action(zone string) EdgeAction {
	switch zone {
	case "top-left":
		return e.TopLeft
	case "top":
		return e.Top
	case "top-right":
		return e.TopRight
	case "right":
		return e.Right
	case "bottom-right":
		return e.BottomRight
	case "bottom":
		return e.Bottom
	case "bottom-left":
		return e.BottomLeft
	case "left":
		return e.Left
	}
	return EdgeActionNone
}

// MaxNotificationsVisible bounds how many notification cards may show at
// once; the toast window pool in the app is sized to it.
const MaxNotificationsVisible = 10

// Notifications configures the notification daemon, cards and history.
type Notifications struct {
	Enabled      *bool `json:"enabled,omitempty"`
	DoNotDisturb bool  `json:"doNotDisturb,omitempty"`
	ShowToasts   *bool `json:"showToasts,omitempty"`
	// Timeout is how long a normal card stays, in seconds.
	Timeout int `json:"timeout,omitempty"`
	// MaxVisible is how many cards may show at once.
	MaxVisible int `json:"maxVisible,omitempty"`
}

// IsEnabled reports whether lintel should serve notifications; a missing
// key means on.
func (n Notifications) IsEnabled() bool { return n.Enabled == nil || *n.Enabled }

// SetEnabled writes the switch without losing an explicit false.
func (n *Notifications) SetEnabled(on bool) { n.Enabled = &on }

// IsShowToasts reports whether cards should pop up; history and the unread
// count keep working when it is off.
func (n Notifications) IsShowToasts() bool { return n.ShowToasts == nil || *n.ShowToasts }

// SetShowToasts writes the switch without losing an explicit false.
func (n *Notifications) SetShowToasts(on bool) { n.ShowToasts = &on }

// OSD positions. The first six sit on a side, the last is centred on top.
const (
	OSDPosRightTop    = "right-top"
	OSDPosRightMiddle = "right-middle"
	OSDPosRightBottom = "right-bottom"
	OSDPosLeftTop     = "left-top"
	OSDPosLeftMiddle  = "left-middle"
	OSDPosLeftBottom  = "left-bottom"
	OSDPosTopCenter   = "top-center"
)

// OSDPositions lists the offered OSD positions in display order.
func OSDPositions() []string {
	return []string{
		OSDPosRightTop, OSDPosRightMiddle, OSDPosRightBottom,
		OSDPosLeftTop, OSDPosLeftMiddle, OSDPosLeftBottom,
		OSDPosTopCenter,
	}
}

// OSD configures the on-screen display.
type OSD struct {
	Enabled  *bool  `json:"enabled,omitempty"`
	Position string `json:"position,omitempty"`
	// Duration is how long a card stays, in seconds.
	Duration    int   `json:"duration,omitempty"`
	Volume      *bool `json:"volume,omitempty"`
	Brightness  *bool `json:"brightness,omitempty"`
	InputMethod *bool `json:"inputMethod,omitempty"`
	Workspace   *bool `json:"workspace,omitempty"`
}

// IsEnabled reports whether the OSD is on; a missing key means on.
func (o OSD) IsEnabled() bool { return o.Enabled == nil || *o.Enabled }

// SetEnabled writes the switch without losing an explicit false.
func (o *OSD) SetEnabled(on bool) { o.Enabled = &on }

// IsVolume reports whether volume changes show an OSD.
func (o OSD) IsVolume() bool { return o.Volume == nil || *o.Volume }

// SetVolume writes the switch without losing an explicit false.
func (o *OSD) SetVolume(on bool) { o.Volume = &on }

// IsBrightness reports whether brightness changes show an OSD.
func (o OSD) IsBrightness() bool { return o.Brightness == nil || *o.Brightness }

// SetBrightness writes the switch without losing an explicit false.
func (o *OSD) SetBrightness(on bool) { o.Brightness = &on }

// IsInputMethod reports whether input-method changes show an OSD.
func (o OSD) IsInputMethod() bool { return o.InputMethod == nil || *o.InputMethod }

// SetInputMethod writes the switch without losing an explicit false.
func (o *OSD) SetInputMethod(on bool) { o.InputMethod = &on }

// IsWorkspace reports whether workspace changes show an OSD.
func (o OSD) IsWorkspace() bool { return o.Workspace == nil || *o.Workspace }

// SetWorkspace writes the switch without losing an explicit false.
func (o *OSD) SetWorkspace(on bool) { o.Workspace = &on }

// Appearance holds font and icon settings that apply to lintel only.
type Appearance struct {
	// FontFamily is a fontconfig family name; empty uses DefaultFontFamily.
	FontFamily string `json:"fontFamily,omitempty"`
	// FontScale is a percentage of the type scale.
	FontScale int `json:"fontScale,omitempty"`
	// IconTheme is a directory name under an icon theme root; empty follows
	// the system default.
	IconTheme string `json:"iconTheme,omitempty"`
	// ScreenRadius rounds the four corners of every output with a dark
	// mask, in DIP. Zero leaves the screen square.
	ScreenRadius int `json:"screenRadius,omitempty"`
	// MatugenTemplates runs the user's matugen templates whenever lintel
	// rebuilds its palette. The templates live in ~/.config/matugen.
	MatugenTemplates bool `json:"matugenTemplates,omitempty"`
}

// FontFamilyOr returns the configured family or the built-in default.
func (a Appearance) FontFamilyOr() string {
	if f := strings.TrimSpace(a.FontFamily); f != "" {
		return f
	}
	return DefaultFontFamily
}

// normalizeEdge validates the eight actions and leaves the switch alone.
func normalizeEdge(e Edge) Edge {
	for _, action := range []*EdgeAction{
		&e.TopLeft, &e.Top, &e.TopRight, &e.Right,
		&e.BottomRight, &e.Bottom, &e.BottomLeft, &e.Left,
	} {
		if !validEdgeAction(*action) {
			*action = EdgeActionNone
		}
	}
	return e
}

// normalizeNotifications fills the timeout and visible count with defaults
// and clamps them into their ranges.
func normalizeNotifications(n Notifications) Notifications {
	if n.Timeout <= 0 {
		n.Timeout = 5
	}
	n.Timeout = clampInt(n.Timeout, 3, 15)
	if n.MaxVisible <= 0 {
		n.MaxVisible = 3
	}
	n.MaxVisible = clampInt(n.MaxVisible, 1, MaxNotificationsVisible)
	return n
}

// normalizeOSD validates the position and clamps the duration.
func normalizeOSD(o OSD) OSD {
	valid := false
	for _, position := range OSDPositions() {
		if o.Position == position {
			valid = true
			break
		}
	}
	if !valid {
		o.Position = OSDPosRightMiddle
	}
	if o.Duration <= 0 {
		o.Duration = 2
	}
	o.Duration = clampInt(o.Duration, 1, 5)
	return o
}

// normalizeAppearance trims the strings, truncates them to a sane length and
// clamps the font scale to the offered steps.
func normalizeAppearance(a Appearance) Appearance {
	a.FontFamily = strings.TrimSpace(a.FontFamily)
	a.FontFamily = truncateUTF8(a.FontFamily, 128)
	if a.FontFamily == DefaultFontFamily {
		a.FontFamily = ""
	}
	if a.FontScale <= 0 {
		a.FontScale = 100
	}
	a.FontScale = clampInt(a.FontScale, 85, 115)
	a.FontScale = (a.FontScale + 2) / 5 * 5
	a.FontScale = clampInt(a.FontScale, 85, 115)
	a.IconTheme = strings.TrimSpace(a.IconTheme)
	a.IconTheme = truncateUTF8(a.IconTheme, 128)
	a.ScreenRadius = clampInt(a.ScreenRadius, MinScreenRadius, MaxScreenRadius)
	return a
}

// truncateUTF8 cuts s to at most n bytes without splitting a rune.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// validColorRole reports whether c names one of the colour roles the
// dropdowns offer.
func validColorRole(c string) bool {
	switch c {
	case ColorAuto, ColorNone, ColorOutline, ColorOutlineVariant, ColorShadow,
		ColorPrimary, ColorSecondary, ColorTertiary, ColorError:
		return true
	}
	return false
}

func validPosition(p BarPosition) bool {
	switch p {
	case BarTop, BarBottom, BarLeft, BarRight:
		return true
	}
	return false
}

// validRotationInterval reports whether an interval is one of the offered
// ones.
// normalizeTransitionMS clamps a transition length into range and rounds it
// to the slider's step.
func normalizeTransitionMS(ms int) int {
	if ms <= 0 {
		return DefaultTransitionMS
	}
	ms = clampInt(ms, MinTransitionMS, MaxTransitionMS)
	step := TransitionMSStep
	return (ms + step/2) / step * step
}

func validRotationInterval(seconds int) bool {
	for _, candidate := range RotationIntervals {
		if candidate == seconds {
			return true
		}
	}
	return false
}

func validSection(section BarSection) bool {
	switch section {
	case SectionStart, SectionCenter, SectionEnd:
		return true
	}
	return false
}

func validWidget(kind WidgetKind) bool {
	switch kind {
	case WidgetWorkspaces, WidgetClock, WidgetControl, WidgetLauncher, WidgetDashboard, WidgetNotifications:
		return true
	}
	return false
}

// normalizeBars keeps an explicit empty slice empty: it is the way the user
// asks for zero bars. A nil slice means the file had no bars key or had
// "bars": null, so it falls back to the default layout.
func normalizeBars(in []Bar) []Bar {
	if in == nil {
		return DefaultBars()
	}
	if len(in) > MaxBars {
		in = in[:MaxBars]
	}
	out := make([]Bar, 0, len(in))
	used := make(map[string]bool, len(in))
	for _, b := range in {
		if !validPosition(b.Position) {
			b.Position = BarLeft
		}
		id := b.ID
		if id == "" || used[id] {
			id = nextID("bar-", used)
		}
		used[id] = true
		b.ID = id
		b.Widgets = normalizeWidgets(b.Widgets)
		b = normalizeBarStyle(b)
		out = append(out, b)
	}
	return out
}

func normalizeBarStyle(b Bar) Bar {
	b.Name = strings.TrimSpace(b.Name)
	if runes := []rune(b.Name); len(runes) > MaxBarNameRunes {
		b.Name = string(runes[:MaxBarNameRunes])
	}
	if b.Opacity <= 0 || b.Opacity > 1 {
		b.Opacity = 1
	}
	if b.Width <= 0 {
		b.Width = DefaultBarWidth
	}
	b.Width = clampInt(b.Width, MinBarWidth, MaxBarWidth)
	if b.WidgetSize <= 0 {
		b.WidgetSize = DefaultWidgetSize
	}
	b.WidgetSize = clampInt(b.WidgetSize, MinWidgetSize, MaxWidgetSize)
	if b.WidgetSize > b.Width {
		b.WidgetSize = b.Width
	}
	b.Radius = clampCorner(b.Radius)
	b.Corners.TopLeft = clampOverride(b.Corners.TopLeft)
	b.Corners.TopRight = clampOverride(b.Corners.TopRight)
	b.Corners.BottomRight = clampOverride(b.Corners.BottomRight)
	b.Corners.BottomLeft = clampOverride(b.Corners.BottomLeft)
	switch b.AutoHide {
	case AutoHideOn, AutoHideSmart:
	default:
		b.AutoHide = AutoHideOff
	}
	switch b.Layer {
	case LayerOverlay, LayerAuto:
	default:
		b.Layer = LayerTop
	}
	// The width is shown and edited in whole pixels; rounding keeps the
	// effective outline of a file written when it had a fractional step.
	b.BorderWidth = float32(math.Round(float64(b.BorderWidth)))
	if b.BorderWidth < 0 {
		b.BorderWidth = 0
	}
	if b.BorderWidth > MaxBarBorderWidth {
		b.BorderWidth = MaxBarBorderWidth
	}
	switch b.BorderColor {
	case ColorAuto, ColorNone, ColorOutline, ColorOutlineVariant, ColorShadow,
		ColorPrimary, ColorSecondary, ColorTertiary, ColorError:
	default:
		b.BorderColor = DefaultBarBorderCol
	}
	b.ShadowSize = clampInt(b.ShadowSize, 0, MaxBarShadowSize)
	switch b.ShadowColor {
	case ColorAuto, ColorNone, ColorOutline, ColorOutlineVariant, ColorShadow,
		ColorPrimary, ColorSecondary, ColorTertiary, ColorError:
	default:
		b.ShadowColor = DefaultBarShadowCol
	}
	b.WidgetBorderWidth = float32(math.Round(float64(b.WidgetBorderWidth)))
	if b.WidgetBorderWidth < MinWidgetBorderWidth {
		b.WidgetBorderWidth = MinWidgetBorderWidth
	}
	if b.WidgetBorderWidth > MaxWidgetBorderWidth {
		b.WidgetBorderWidth = MaxWidgetBorderWidth
	}
	switch b.WidgetBorderColor {
	case ColorAuto, ColorNone, ColorOutline, ColorOutlineVariant, ColorShadow,
		ColorPrimary, ColorSecondary, ColorTertiary, ColorError:
	default:
		b.WidgetBorderColor = DefaultWidgetBorderCol
	}
	if b.WidgetCapsuleOpacity <= 0 || b.WidgetCapsuleOpacity > 1 {
		b.WidgetCapsuleOpacity = DefaultWidgetCapsuleOpacity
	}
	b.WidgetCapsuleOpacity = clampFloat(b.WidgetCapsuleOpacity, MinWidgetCapsuleOpacity, 1)
	b.Offset = clampInt(b.Offset, 0, MaxBarOffset)
	switch b.Layout {
	case LayoutAdjust, LayoutCompact, LayoutStretch:
	default:
		b.Layout = LayoutStretch
	}
	b.Gap = clampInt(b.Gap, 0, MaxBarGap)
	b.GapStart = clampInt(b.GapStart, 0, MaxBarGap)
	b.GapEnd = clampInt(b.GapEnd, 0, MaxBarGap)
	b.LegacyGapTotal = 0
	return b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampCorner(r int) int {
	if r < 0 {
		return 0
	}
	if r > MaxBarCorner {
		return MaxBarCorner
	}
	return r
}

// clampOverride keeps a corner override inside 0..MaxBarCorner, and turns
// anything below zero into "follow the global radius".
func clampOverride(r int) int {
	if r < 0 {
		return BarCornerInherit
	}
	return clampCorner(r)
}

// migrate brings an older configuration file up to the current schema
// version. Version 2 replaced the four absolute corner radii with a global
// radius plus per-corner overrides. Version 3 added the bar offset, the
// section layout and the gaps between the sections. Version 4 turned the two
// gaps into one blank space that each of them follows on its own. Version 5
// replaces the launcher and settings buttons of the control widget with a
// dedicated launcher widget, inserted right after the control widget. Version 6
// replaces the on/off switch of the bar shadow with a shadow size and a
// shadow colour. Version 7 gives every widget instance its own settings and
// its own clock preferences. Version 8 gives the widget outline a width and a
// colour, the launcher a shadow colour and the shell a blur switch; the
// colour roles themselves keep their old names, so only the new fields need
// a default, which the normaliser fills. Version 9 removes the widget border
// switch: a border that was off becomes a width of zero, an old width stays.
// Version 11 adds the edge, notification, OSD and appearance groups; every
// default is filled by the normaliser, so the migration only bumps the
// version. Version 12 adds the rounded-screen radius; zero leaves the
// corners square, so the migration only bumps the version too. Version 13
// adds the wallpaper's frame rate cap and fill mode; both have a default,
// so the migration only bumps the version as well. Version 14 adds the
// matugen template switch and the dashboard foreground / launcher search
// opacities; the normaliser fills their defaults, so this only bumps the
// version.
func (s *Settings) migrate() {
	if s.Version >= CurrentVersion {
		return
	}
	if s.Version < 2 {
		for i := range s.Bars {
			s.Bars[i] = migrateBarCorners(s.Bars[i])
		}
	}
	if s.Version < 3 {
		for i := range s.Bars {
			s.Bars[i] = migrateBarGaps(s.Bars[i])
		}
	}
	if s.Version < 4 {
		for i := range s.Bars {
			s.Bars[i] = migrateBarGap(s.Bars[i])
		}
	}
	if s.Version < 5 {
		for i := range s.Bars {
			s.Bars[i] = migrateLauncherWidget(s.Bars[i])
		}
	}
	if s.Version < 6 {
		for i := range s.Bars {
			s.Bars[i] = migrateBarShadow(s.Bars[i])
		}
	}
	if s.Version < 7 {
		s.migrateWidgetInstances()
	}
	if s.Version < 9 {
		for i := range s.Bars {
			b := &s.Bars[i]
			if !b.WidgetBorder {
				b.WidgetBorderWidth = 0
			} else if b.WidgetBorderWidth <= 0 {
				b.WidgetBorderWidth = DefaultWidgetBorderWidth
			}
			b.WidgetBorder = false
		}
	}
	s.Version = CurrentVersion
}

// migrateWidgetInstances gives every widget instance its own configuration.
// The clock widget inherits the global clock preferences, and it is the only
// widget that offers a settings panel so far.
func (s *Settings) migrateWidgetInstances() {
	for i := range s.Bars {
		for j := range s.Bars[i].Widgets {
			w := &s.Bars[i].Widgets[j]
			if !Configurable(w.Kind) {
				continue
			}
			w.Settings = true
			w.Config.Clock = s.Clock
		}
	}
}

// migrateBarShadow turns the old on/off switch of the shadow into a shadow
// size, so a bar that had a shadow keeps it.
func migrateBarShadow(b Bar) Bar {
	if b.LegacyShadow && b.ShadowSize == 0 {
		b.ShadowSize = DefaultBarShadowSize
	}
	b.LegacyShadow = false
	return b
}

// migrateLauncherWidget inserts the standalone launcher widget after the
// control widget, replacing the two buttons that left it in version 5.
func migrateLauncherWidget(b Bar) Bar {
	hasLauncher := false
	for _, w := range b.Widgets {
		if w.Kind == WidgetLauncher {
			hasLauncher = true
			break
		}
	}
	if hasLauncher {
		return b
	}
	for i, w := range b.Widgets {
		if w.Kind != WidgetControl {
			continue
		}
		out := make([]Widget, 0, len(b.Widgets)+1)
		out = append(out, b.Widgets[:i+1]...)
		out = append(out, Widget{ID: "widget-launcher", Kind: WidgetLauncher, Section: w.Section})
		out = append(out, b.Widgets[i+1:]...)
		b.Widgets = out
		return b
	}
	return b
}

// migrateBarGap gives the bars of an older file the blank space of the new
// layout. The space takes the value the following gap had under the old
// total, so the bar keeps the spacing the user already saw.
func migrateBarGap(b Bar) Bar {
	switch {
	case b.GapStartFollow && b.GapEndFollow:
		b.Gap = b.LegacyGapTotal / 2
	case b.GapStartFollow:
		b.Gap = b.LegacyGapTotal - b.GapEnd
		if b.Gap < 0 {
			b.Gap = 0
		}
	case b.GapEndFollow:
		b.Gap = b.LegacyGapTotal - b.GapStart
		if b.Gap < 0 {
			b.Gap = 0
		}
	default:
		b.Gap = b.LegacyGapTotal
	}
	b.LegacyGapTotal = 0
	return b
}

// migrateBarGaps gives the bars of an older file the section layout: the
// sections spread over the whole bar and both gaps follow a medium total.
func migrateBarGaps(b Bar) Bar {
	b.Layout = LayoutStretch
	b.LegacyGapTotal = legacyBarGapTotal
	b.GapStartFollow = true
	b.GapEndFollow = true
	return b
}

// migrateBarCorners folds the absolute corner radii of the first multi-bar
// release into a global radius and per-corner overrides, so the bar keeps
// the shape the user already saw.
func migrateBarCorners(b Bar) Bar {
	c := b.Corners
	if c.TopLeft < 0 || c.TopRight < 0 || c.BottomRight < 0 || c.BottomLeft < 0 {
		// Already the current shape: the corners follow the global radius.
		return b
	}
	if c.TopLeft == c.TopRight && c.TopRight == c.BottomRight && c.BottomRight == c.BottomLeft {
		b.Radius = c.TopLeft
		b.Corners = BarCorners{BarCornerInherit, BarCornerInherit, BarCornerInherit, BarCornerInherit}
		return b
	}
	b.Radius = c.TopLeft
	b.Corners = BarCorners{BarCornerInherit, c.TopRight, c.BottomRight, c.BottomLeft}
	return b
}

func normalizeWidgets(in []Widget) []Widget {
	if len(in) > MaxWidgetsPerBar {
		in = in[:MaxWidgetsPerBar]
	}
	out := make([]Widget, 0, len(in))
	used := make(map[string]bool, len(in))
	for _, w := range in {
		if !validWidget(w.Kind) {
			continue
		}
		if !validSection(w.Section) {
			w.Section = SectionCenter
		}
		id := w.ID
		if id == "" || used[id] {
			id = nextID("widget-", used)
		}
		used[id] = true
		w.ID = id
		// Configurable widgets always expose their gear. The field stays in
		// the file for compatibility, but the normalizer is authoritative so
		// a stale false value cannot hide the only entry to the detail page.
		w.Settings = Configurable(w.Kind)
		out = append(out, w)
	}
	return out
}

func nextID(prefix string, used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("%s%d", prefix, i)
		if !used[id] {
			return id
		}
	}
}

// NextBarID returns the first unused bar ID, so an action can append a new
// bar without colliding with the current layout.
func NextBarID(bars []Bar) string {
	used := make(map[string]bool, len(bars))
	for _, b := range bars {
		used[b.ID] = true
	}
	return nextID("bar-", used)
}

// NextWidgetID returns the first unused widget ID within one bar.
func NextWidgetID(widgets []Widget) string {
	used := make(map[string]bool, len(widgets))
	for _, w := range widgets {
		used[w.ID] = true
	}
	return nextID("widget-", used)
}

func validSeed(seed string) bool {
	if len(seed) != 7 || seed[0] != '#' {
		return false
	}
	for _, c := range seed[1:] {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

func normalizeIncluded(in []Transition) []Transition {
	known := map[Transition]bool{}
	for _, t := range Transitions() {
		known[t] = true
	}
	seen := map[Transition]bool{}
	out := make([]Transition, 0, len(in))
	for _, t := range in {
		if known[t] && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return Transitions()
	}
	return out
}

// SeedForPreset returns the fallback color of a built-in wallpaper. It is the
// accent seed for unknown IDs.
func SeedForPreset(id string) string {
	if seed, ok := presetSeeds[id]; ok {
		return seed
	}
	return presetSeeds["dark"]
}

// Path returns the configuration file location. It is resolved on every
// call so tests and XDG changes are honoured.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("settings: config dir: %w", err)
	}
	return filepath.Join(dir, "lintel", "settings.json"), nil
}

// Load reads the configuration. A missing file is not an error: it means
// the defaults. A malformed file returns the defaults together with the
// parse error so the caller can log it and keep running.
func Load() (Settings, error) {
	s := Default()
	p, err := Path()
	if err != nil {
		return s, err
	}

	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("settings: read %s: %w", p, err)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Default(), fmt.Errorf("settings: parse %s: %w", p, err)
	}
	// The file may come from a build that did not write a version. Reading the
	// version tells the migration which shape the data has, instead of the
	// default of the current build.
	var probe struct {
		Version int `json:"version"`
	}
	_ = json.Unmarshal(data, &probe)
	s.Version = probe.Version
	s.migrated = probe.Version < CurrentVersion
	s.migrate()
	return s.Normalize(), nil
}

// Save writes the configuration atomically: a temporary file in the same
// directory is synced and then renamed over the target, so a crash cannot
// leave a half-written file.
func (s Settings) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("settings: create %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(s.Normalize(), "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".settings-*.json")
	if err != nil {
		return fmt.Errorf("settings: temp file: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("settings: write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("settings: sync %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("settings: close %s: %w", name, err)
	}
	if err := os.Rename(name, p); err != nil {
		return fmt.Errorf("settings: rename %s: %w", p, err)
	}
	return nil
}
