package m3

import (
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/src/icons"
)

// A rail folds from a labelled column down to a strip of icons.
const (
	RailCollapsed float32 = 72
	RailExpanded  float32 = 200
)

const (
	railPad                float32 = 12
	railRowHeight          float32 = 60
	railRowGap             float32 = 4
	railIconSize           float32 = 20
	railToggleIcon         float32 = 24
	railIndicatorCollapsed float32 = 32
	railIndicatorExpanded  float32 = 48
	// The icon keeps the same distance to the left edge of its row, so it
	// sits in the middle of the folded rail and on the left of the open
	// one.
	railIconLeft          float32 = 14
	railIconTopCollapsed  float32 = 14
	railIconTopExpanded   float32 = 20
	railLabelLeftExpanded float32 = 46
	railLabelTopCollapsed float32 = 42
	railLabelTopExpanded  float32 = 20
	// railLabelClipHeight is the height of the text box that the two labels
	// are clipped inside while the rail folds.
	railLabelClipHeight float32 = 22
)

// railCollapsedRowWidth is the width of a row while the rail is folded.
const railCollapsedRowWidth = RailCollapsed - 2*railPad

// RailItem is one entry of a rail.
type RailItem struct {
	ID    string
	Icon  string
	Label string
}

// RailSpec describes a rail: its entries, the selected one and whether it is
// unfolded.
type RailSpec struct {
	Items    []RailItem
	Selected string
	Expanded bool
	// OnSelect is called with the ID of the entry the user chose.
	OnSelect func(id string)
	// OnToggle is called when the user folds or unfolds the rail.
	OnToggle func()
	// ExpandLabel and CollapseLabel are the accessibility names and
	// tooltips of the toggle. The caller owns the copy.
	ExpandLabel   string
	CollapseLabel string
}

// Rail builds a navigation rail. Its width, its labels and the pill that
// marks the selected entry move on one spring, so folding the rail reads as
// a single gesture rather than three.
func Rail(c *ui.Context, t *Theme, spec RailSpec) ui.Element {
	rail := ui.Column(c.Key("m3-rail"))
	target := float32(0)
	if spec.Expanded {
		target = 1
	}
	p := clamp01(rail.AnimateTo("expand", target, Spatial))
	labels := rail.AnimateTo("labels", target, Spatial)
	width := RailCollapsed + (RailExpanded-RailCollapsed)*p

	// The rail is drawn straight on the window surface: no card tone and no
	// rounded container, so the page sheet is the only raised surface in the
	// settings window.
	rail.Width(width).
		FillHeight().
		Shrink(0).
		ClipX().
		Padding(railPad)

	rail.Children(func() {
		railToggle(c, t, p, spec.Expanded, spec.ExpandLabel, spec.CollapseLabel, spec.OnToggle)

		ui.Box(c).Height(12)

		nav := ui.Column(c.Key("m3-rail-nav")).FillWidth()
		nav.Children(func() {
			// The container that marks the selected entry sits in a box of its
			// own, so it is painted before the rows that cover it.
			behind := ui.Box(c.Key("m3-rail-behind"))
			behind.Children(func() {
				railPill(c, t, spec, width, p)
			})

			for i, item := range spec.Items {
				item := item
				row := railRow(c, t, item, item.ID == spec.Selected, p, labels, func() {
					if spec.OnSelect != nil {
						spec.OnSelect(item.ID)
					}
				})
				if i > 0 {
					row = row.Margin(railRowGap, 0, 0, 0)
				}
			}
		})
	})
	return rail
}

// railToggle is the button at the top of the rail. It folds the rail and
// swaps between the plain and the open mark while the rail moves.
func railToggle(c *ui.Context, t *Theme, p float32, expanded bool, expandLabel, collapseLabel string, onToggle func()) {
	name := expandLabel
	if expanded {
		name = collapseLabel
	}

	b := ui.ButtonBase(c).
		Width(MinTarget).
		Height(MinTarget).
		Radius(ShapeFull).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(name).
		Tooltip(name)

	bg := ui.Transparent
	if b.Hovered() {
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StateHover)
	}
	if b.Pressed() {
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StatePress)
	}
	b = b.Background(bg).Transition(ColorTransition())
	if onToggle != nil {
		b = b.OnClick(onToggle)
	}

	b.Children(func() {
		mark := ui.Box(c).Size(32, 32).Radius(ShapeM).Center()
		mark.Children(func() {
			icons.El(c, "menu", railToggleIcon, t.Scheme.OnSurfaceVariant).
				Absolute().Top(0).Left(0).Size(24, 24).
				Rotate(180 * p).Opacity(1 - p)
			icons.El(c, "menu-open", railToggleIcon, t.Scheme.OnSurfaceVariant).
				Absolute().Top(0).Left(0).Size(24, 24).
				Rotate(180 * (p - 1)).Opacity(p)
		})
	})
}

// railPill is the container that marks the selected entry. It slides to the
// entry that is selected instead of jumping there, and it grows with the
// rail.
func railPill(c *ui.Context, t *Theme, spec RailSpec, width, p float32) {
	idx := 0
	for i, item := range spec.Items {
		if item.ID == spec.Selected {
			idx = i
			break
		}
	}

	height := railIndicatorCollapsed + (railIndicatorExpanded-railIndicatorCollapsed)*p
	iconCenter := railIconTopCollapsed + (railIconTopExpanded-railIconTopCollapsed)*p + railIconSize/2
	top := float32(idx)*(railRowHeight+railRowGap) + iconCenter - height/2

	pill := ui.Box(c.Key("m3-rail-pill")).Absolute()
	y := pill.AnimateTo("y", top, Spatial)
	pill.Left(0).
		Top(y).
		Width(width - 2*railPad).
		Height(height).
		Radius(ShapeFull).
		Background(t.Scheme.SecondaryContainer)
}

// railRow is one entry of the rail: an icon, and its label. While the rail
// is folded the label sits under the icon, while it is open the label sits
// next to it. Both labels ride the fold spring: the folded one drifts up and
// out, the open one slides in from the icon, and the two cross-fade over the
// whole movement instead of swapping at its midpoint.
func railRow(c *ui.Context, t *Theme, item RailItem, selected bool, p, labels float32, onClick func()) ui.Element {
	fg := t.Scheme.OnSurfaceVariant
	if selected {
		fg = t.Scheme.OnSecondaryContainer
	}

	b := ui.ButtonBase(c).
		FillWidth().
		Height(railRowHeight).
		Radius(ShapeFull).
		AlignItems(ui.Center).
		Label(item.Label)

	bg := ui.Transparent
	if b.Hovered() && !selected {
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StateHover)
	}
	if b.Pressed() {
		bg = StateLayer(ui.Transparent, t.Scheme.OnSurface, StatePress)
	}
	b = b.Background(bg).Transition(ColorTransition())
	if onClick != nil {
		b = b.OnClick(onClick)
	}

	b.Children(func() {
		iconTop := railIconTopCollapsed + (railIconTopExpanded-railIconTopCollapsed)*p
		icons.El(c, item.Icon, railIconSize, fg).
			Absolute().Top(iconTop).Left(railIconLeft)

		// The folded label sits under the icon, the unfolded one next to it.
		// Neither label fades: the folded box collapses its height while the
		// unfolded box grows its width, so the two texts are revealed and
		// hidden by clipping. The boxes move on the same spring as the rail,
		// which keeps the change physical instead of a cross-fade.
		folded := ui.Box(c).
			Absolute().
			Top(railLabelTopCollapsed - 4*labels).
			Left(0).
			Width(railCollapsedRowWidth).
			Height(railLabelClipHeight * (1 - clamp01(labels))).
			Clip()
		folded.Children(func() {
			t.TextColor(c, item.Label, LabelMedium, fg).
				SingleLine().
				TextAlign(ui.Center).
				Width(railCollapsedRowWidth)
		})

		unfoldedWidth := (RailExpanded - 2*railPad - railLabelLeftExpanded) * clamp01(labels)
		unfolded := ui.Box(c).
			Absolute().
			Top(railLabelTopExpanded).
			Left(railLabelLeftExpanded - 8*(1-labels)).
			Width(unfoldedWidth).
			Height(railLabelClipHeight).
			ClipX()
		unfolded.Children(func() {
			t.TextColor(c, item.Label, LabelLarge, fg).
				SingleLine().
				Width(RailExpanded - 2*railPad - railLabelLeftExpanded)
		})
	})
	return b
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
