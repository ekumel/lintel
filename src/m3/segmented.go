package m3

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
)

// The metrics of the segmented control, in DIP.
const (
	segmentTrackHeight = 44
	segmentPadding     = 4
	segmentGap         = 4
	segmentHeight      = 36
)

// Segmented is a Material 3 Expressive segmented control: a pill slides to
// the chosen segment, and the text of the chosen one turns to the colour of
// the pill.
//
// It returns the track and the selected index after input has been applied;
// compare the index with the caller's value to detect a change.
//
// width fixes the width of the control, which keeps it compact enough to sit
// at the right end of a settings row. Zero fills the available width; the
// pill needs a width to slide over, so the chosen segment keeps a fill of
// its own then.
func Segmented(c *ui.Context, t *Theme, selected int, labels []string, label string, width float32) (ui.Element, int) {
	sel := selected
	parts := ui.SegmentedBase(c, &sel, len(labels))
	track := parts.Track.
		Row().
		FillWidth().
		Height(segmentTrackHeight).
		Padding(segmentPadding).
		Gap(segmentGap).
		Radius(ShapeFull).
		Background(t.Scheme.SurfaceContainerHighest).
		Label(label).
		Transition(ColorTransition())

	// The pill is a share of the track, which only a fixed width gives.
	share := float32(0)
	if width > 0 && len(labels) > 0 {
		share = (width - 2*segmentPadding - segmentGap*float32(len(labels)-1)) / float32(len(labels))
	}
	if share > 0 {
		target := float32(sel) * (share + segmentGap)
		x := track.AnimateTo("pill", target, Spatial)
		// The pill is painted with the track itself: an absolutely placed
		// child would draw over the text of the segments. The box of the
		// track keeps its padding, so the pill starts at the padding.
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			pill := ui.Rect{
				X: r.X + segmentPadding + x,
				Y: r.Y + segmentPadding,
				W: share,
				H: r.H - 2*segmentPadding,
			}
			p.Fill(pill, t.Scheme.SecondaryContainer, ShapeFull)
		})
	}

	track.Children(func() {
		for i, name := range labels {
			seg := parts.Segment(i)
			active := sel == i
			fg := t.Scheme.OnSurfaceVariant
			seg = seg.
				Height(segmentHeight).
				Radius(ShapeFull).
				AlignItems(ui.Center).
				Justify(ui.Center).
				Label(name)
			switch {
			case active:
				fg = t.Scheme.OnSecondaryContainer
				if share <= 0 {
					seg = seg.Background(t.Scheme.SecondaryContainer)
				}
			case seg.Hovered():
				seg = seg.Background(StateLayer(ui.Transparent, t.Scheme.OnSurface, StateHover))
			}
			seg = seg.Transition(ColorTransition())
			seg.Children(func() {
				// The label colour cross-fades as the pill passes under it.
				t.TextColor(c, name, LabelLarge, fg).Transition(ColorTransition())
			})
		}
	})

	track = track.FillEqually()
	if width > 0 {
		track = track.Width(width)
	}
	track.Changed()
	return track, sel
}

// Switch is a 52×32 Material 3 switch with an animated thumb. It returns
// the element and its value after input has been applied.
func Switch(c *ui.Context, t *Theme, on bool, label string) (ui.Element, bool) {
	b := ui.ButtonBase(c).
		Width(52).
		Height(32).
		Radius(ShapeFull).
		AlignItems(ui.Center).
		Justify(ui.Start).
		Label("开关：" + label)

	if b.Clicked() {
		on = !on
	}

	track := t.Scheme.SurfaceContainerHighest
	thumb := t.Scheme.Outline
	if on {
		track = t.Scheme.Primary
		thumb = t.Scheme.OnPrimary
	}
	if b.Hovered() {
		track = StateLayer(track, t.Scheme.OnSurface, StateHover)
	}
	if b.Pressed() {
		track = StateLayer(track, t.Scheme.OnSurface, StatePress)
	}

	offset := float32(4)
	if on {
		offset = 24
	}
	start := b.AnimateTo("thumb", offset, Spatial)
	b = b.
		PaddingStart(start).
		PaddingEnd(4).
		Background(track).
		Transition(ColorTransition())

	b.Children(func() {
		knob := ui.Box(c).
			Width(24).
			Height(24).
			Radius(ShapeFull).
			Background(thumb).
			AlignItems(ui.Center).
			Justify(ui.Center).
			Transition(ColorTransition())
		if on {
			knob.Children(func() {
				icons.El(c, "check", 16, t.Scheme.Primary)
			})
		}
	})
	return b, on
}
