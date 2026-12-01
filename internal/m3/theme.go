package m3

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Shape is the Material 3 Expressive shape scale, in DIP.
const (
	ShapeNone float32 = 0
	ShapeXS   float32 = 4
	ShapeS    float32 = 8
	ShapeM    float32 = 12
	ShapeL    float32 = 16
	ShapeXL   float32 = 20
	ShapeXXL  float32 = 24
	ShapeXXXL float32 = 28
	ShapeFull float32 = 9999
)

// State layer opacities.
const (
	StateHover    float32 = 0.08
	StateFocus    float32 = 0.10
	StatePress    float32 = 0.10
	StateDrag     float32 = 0.16
	StateDisabled float32 = 0.38
)

// Config selects a scheme, the typeface and the motion used for its roles.
type Config struct {
	Seed    ui.Color
	Dark    bool
	Font    string
	Variant Variant
	// Scale multiplies every type role. Zero means 1.
	Scale float64
	// Motion selects the springs. The zero value is expressive motion at
	// the default speed.
	Motion MotionConfig
	// Icons supplies the SVG artwork the controls draw. It may be nil when
	// the caller builds no controls.
	Icons IconSource
}

// Theme is a colour scheme plus the MyGo theme and type scale derived from
// it. Views receive it explicitly; there is no global registry.
type Theme struct {
	Scheme Scheme
	Dark   bool
	Font   string
	Scale  float64
	UI     ui.Theme
	Motion Motion
	Icons  IconSource
}

// New builds a theme from cfg. The seed and the font are the caller's; the
// library supplies no default colour or typeface.
func New(cfg Config) *Theme {
	if cfg.Scale <= 0 {
		cfg.Scale = 1
	}
	s := NewSchemeVariant(cfg.Seed, cfg.Dark, cfg.Variant)
	t := &Theme{
		Scheme: s,
		Dark:   cfg.Dark,
		Font:   cfg.Font,
		Scale:  cfg.Scale,
		Motion: NewMotion(cfg.Motion),
		Icons:  cfg.Icons,
	}
	t.UI = ui.Theme{
		Dark:            cfg.Dark,
		Background:      s.Surface,
		Surface:         s.SurfaceContainer,
		SurfaceHover:    s.SurfaceContainerHigh,
		SurfacePressed:  s.SurfaceContainerHighest,
		Border:          s.OutlineVariant,
		Text:            s.OnSurface,
		TextMuted:       s.OnSurfaceVariant,
		Accent:          s.Primary,
		AccentHover:     Mix(s.Primary, s.OnPrimary, 0.10),
		AccentPressed:   Mix(s.Primary, s.OnPrimary, 0.18),
		AccentText:      s.OnPrimary,
		InactiveAccent:  s.SecondaryContainer,
		Danger:          s.Error,
		Warning:         s.Tertiary,
		Selection:       WithAlpha(s.Primary, 82),
		Focus:           s.Primary,
		FocusRingWidth:  2,
		FocusRingOffset: 2,
		Inverse:         s.InverseSurface,
		InverseText:     s.InverseOnSurface,
		Scrollbar:       WithAlpha(s.OnSurfaceVariant, 170),
		ScrollbarWidth:  6,
		Radius:          ShapeM,
		Spacing:         8,
		FontSize:        scaled(14, cfg.Scale),
		Font:            cfg.Font,
	}
	return t
}

// Role is one of the fifteen Material 3 type roles.
type Role int

const (
	DisplayLarge Role = iota
	DisplayMedium
	DisplaySmall
	HeadlineLarge
	HeadlineMedium
	HeadlineSmall
	TitleLarge
	TitleMedium
	TitleSmall
	BodyLarge
	BodyMedium
	BodySmall
	LabelLarge
	LabelMedium
	LabelSmall
)

// TypeStyle is one resolved type role.
type TypeStyle struct {
	Size     float32
	Line     float32
	Weight   int
	Tracking float32
}

var typeScale = [...]TypeStyle{
	DisplayLarge:   {57, 64, 400, -0.25},
	DisplayMedium:  {45, 52, 400, 0},
	DisplaySmall:   {36, 44, 400, 0},
	HeadlineLarge:  {32, 40, 400, 0},
	HeadlineMedium: {28, 36, 400, 0},
	HeadlineSmall:  {24, 32, 400, 0},
	TitleLarge:     {22, 28, 400, 0},
	TitleMedium:    {16, 24, 500, 0.15},
	TitleSmall:     {14, 20, 500, 0.1},
	BodyLarge:      {16, 24, 400, 0.5},
	BodyMedium:     {14, 20, 400, 0.25},
	BodySmall:      {12, 16, 400, 0.4},
	LabelLarge:     {14, 20, 500, 0.1},
	LabelMedium:    {12, 16, 500, 0.5},
	LabelSmall:     {11, 16, 500, 0.5},
}

// Type resolves a role, scaled by the theme's font scale.
func (t *Theme) Type(role Role) TypeStyle {
	if role < 0 || int(role) >= len(typeScale) {
		role = BodyMedium
	}
	st := typeScale[role]
	scale := t.Scale
	if scale <= 0 {
		scale = 1
	}
	st.Size = scaled(st.Size, scale)
	st.Line = scaled(st.Line, scale)
	return st
}

// scaled multiplies a type size and rounds it to a whole DIP, so a fractional
// scale cannot blur text rendering.
func scaled(v float32, scale float64) float32 {
	if scale <= 0 {
		scale = 1
	}
	return float32(math.Round(float64(v) * scale))
}

// Text builds a text element in the scheme's normal text colour.
func (t *Theme) Text(c *ui.Context, text string, role Role) ui.Element {
	return t.TextColor(c, text, role, t.Scheme.OnSurface)
}

// TextColor builds a text element in an explicit colour.
func (t *Theme) TextColor(c *ui.Context, text string, role Role, color ui.Color) ui.Element {
	st := t.Type(role)
	e := ui.Text(c, text).
		FontSize(st.Size).
		FontWeight(st.Weight).
		LetterSpacing(st.Tracking).
		TextColor(color)
	if st.Size > 0 {
		e = e.LineHeight(st.Line / st.Size)
	}
	return e
}

// Emphasized is the expressive heavier cut of a role.
func (t *Theme) Emphasized(c *ui.Context, text string, role Role, color ui.Color) ui.Element {
	return t.TextColor(c, text, role, color).FontWeight(700)
}

// Muted is body text in the secondary text colour.
func (t *Theme) Muted(c *ui.Context, text string, role Role) ui.Element {
	return t.TextColor(c, text, role, t.Scheme.OnSurfaceVariant)
}
