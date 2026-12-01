package components

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/m3"
)

// PopupSpec describes the raised card shared by the overlay popups. A zero
// width or height makes the card fill its surface; X and Y are only read
// when Absolute is set.
type PopupSpec struct {
	Width, Height float32
	X, Y          float32
	Absolute      bool
	Radius        float32
	Padding       float32
	Alpha         uint8
	BorderWidth   float32
	BorderColor   ui.Color
	ShadowY       float32
	ShadowBlur    float32
	ShadowSpread  float32
	ShadowColor   ui.Color
	Center        bool
}

// PopupCard builds the card of a popup: a rounded surface container with
// the shadow, border and opacity the caller asked for. The caller attaches
// the content itself, so the card can be referenced while the content is
// built.
func PopupCard(c *ui.Context, t *m3.Theme, spec PopupSpec) ui.Element {
	card := ui.Box(c)
	if spec.Absolute {
		card = card.Absolute().Left(spec.X).Top(spec.Y)
	}
	if spec.Width > 0 && spec.Height > 0 {
		card = card.Width(spec.Width).Height(spec.Height)
	} else {
		card = card.Fill()
	}
	card = card.
		Radius(spec.Radius).
		Padding(spec.Padding).
		Background(m3.WithAlpha(t.Scheme.SurfaceContainerHigh, spec.Alpha)).
		Transition(t.ColorTransition())
	if spec.BorderWidth > 0 {
		card = card.Border(spec.BorderWidth, spec.BorderColor)
	}
	if spec.ShadowY > 0 || spec.ShadowBlur > 0 || spec.ShadowSpread > 0 {
		card = card.Shadow(0, spec.ShadowY, spec.ShadowBlur, spec.ShadowSpread, spec.ShadowColor)
	}
	if spec.Center {
		card = card.AlignItems(ui.Center).Justify(ui.Center)
	}
	return card
}
