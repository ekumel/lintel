package app

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"

	"github.com/ekumel/lintel/internal/shell"
)

// gtk-layer-shell anchor edges, as its enum orders them.
const (
	layerEdgeLeft   = 0
	layerEdgeRight  = 1
	layerEdgeTop    = 2
	layerEdgeBottom = 3

	layerBackground        = 0
	layerTop               = 2
	layerOverlay           = 3
	layerExclusiveOff      = -1
	layerKeyboardNone      = 0
	layerKeyboardExclusive = 1
)

// layerPromoter turns a plain MyGo overlay window into a wlr-layer-shell
// background surface. MyGo only creates overlay surfaces; a wallpaper needs
// the background layer, so the window is reconfigured through the same
// gtk-layer-shell library MyGo already loaded.
type layerPromoter struct {
	setLayer        func(handle uintptr, layer int32)
	setAnchor       func(handle uintptr, edge int32, anchor int32)
	setMargin       func(handle uintptr, edge int32, margin int32)
	setExclusive    func(handle uintptr, zone int32)
	setKeyboardMode func(handle uintptr, mode int32)
	setNamespace    func(handle uintptr, namespace string)
	setSizeRequest  func(handle uintptr, width int32, height int32)
}

var (
	layerOnce sync.Once
	layerP    *layerPromoter
	layerErr  error
)

// wallpaperPromoter binds gtk-layer-shell once. It returns an error instead of
// panicking when the library or a symbol is missing, so lintel can keep the
// bar and settings window working without a wallpaper.
func wallpaperPromoter() (*layerPromoter, error) {
	layerOnce.Do(func() {
		layerP, layerErr = bindLayerPromoter()
	})
	return layerP, layerErr
}

func bindLayerPromoter() (*layerPromoter, error) {
	shell, err := purego.Dlopen("libgtk-layer-shell.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("gtk-layer-shell: %w", err)
	}
	gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("gtk3: %w", err)
	}

	p := &layerPromoter{}
	bindings := []struct {
		lib  uintptr
		name string
		dst  any
	}{
		{shell, "gtk_layer_set_layer", &p.setLayer},
		{shell, "gtk_layer_set_anchor", &p.setAnchor},
		{shell, "gtk_layer_set_margin", &p.setMargin},
		{shell, "gtk_layer_set_exclusive_zone", &p.setExclusive},
		{shell, "gtk_layer_set_keyboard_mode", &p.setKeyboardMode},
		{shell, "gtk_layer_set_namespace", &p.setNamespace},
		{gtk, "gtk_widget_set_size_request", &p.setSizeRequest},
	}
	for _, b := range bindings {
		addr, err := purego.Dlsym(b.lib, b.name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", b.name, err)
		}
		purego.RegisterFunc(b.dst, addr)
	}
	return p, nil
}

// placeLauncher pins a plain overlay window to the overlay layer at an exact
// spot on the screen and takes the keyboard while it is open. MyGo only
// exposes the overlay layer with all four edges anchored, so the surface
// covers the whole output and the card positions itself inside the view.
func (p *layerPromoter) placeLauncher(handle uintptr, bounds mygo.Rectangle, rect shell.Rect, keyboard int32) error {
	return p.placeOverlay(handle, "lintel-launcher", bounds, rect, keyboard)
}

// placeOverlay pins a full-output overlay surface, such as the launcher or
// the dashboard, to the overlay layer and takes the keyboard while it is
// open. The card positions itself inside the surface.
func (p *layerPromoter) placeOverlay(handle uintptr, namespace string, bounds mygo.Rectangle, rect shell.Rect, keyboard int32) error {
	if handle == 0 {
		return errors.New("overlay: empty window handle")
	}
	if namespace == "" {
		return errors.New("overlay: empty namespace")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 || rect.W <= 0 || rect.H <= 0 {
		return errors.New("overlay: empty bounds")
	}
	p.setNamespace(handle, namespace)
	p.setLayer(handle, layerOverlay)
	for edge := int32(layerEdgeLeft); edge <= layerEdgeBottom; edge++ {
		p.setAnchor(handle, edge, 0)
		p.setMargin(handle, edge, 0)
	}
	// The surface is full-output: the card is positioned inside the view, so
	// clicks outside it land on the surface and dismiss it.
	p.setAnchor(handle, layerEdgeTop, 1)
	p.setAnchor(handle, layerEdgeBottom, 1)
	p.setAnchor(handle, layerEdgeLeft, 1)
	p.setAnchor(handle, layerEdgeRight, 1)
	p.setMargin(handle, layerEdgeTop, 0)
	p.setMargin(handle, layerEdgeBottom, 0)
	p.setMargin(handle, layerEdgeLeft, 0)
	p.setMargin(handle, layerEdgeRight, 0)
	p.setExclusive(handle, layerExclusiveOff)
	p.setKeyboardMode(handle, keyboard)
	p.setSizeRequest(handle, int32(rect.W), int32(rect.H))
	return nil
}

// placeZone pins a plain overlay window to an exact rectangle on the output
// and keeps it the size of that rectangle. Every edge is anchored and the
// anchored box is shrunk with margins; a size request alone is not enough
// because a compositor may stretch a four-edge anchored surface over the
// whole output.
func (p *layerPromoter) placeZone(handle uintptr, namespace string, bounds mygo.Rectangle, rect shell.Rect) error {
	if handle == 0 {
		return errors.New("zone: empty window handle")
	}
	if namespace == "" {
		return errors.New("zone: empty namespace")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 || rect.W <= 0 || rect.H <= 0 {
		return errors.New("zone: empty bounds")
	}
	if rect.X < 0 || rect.Y < 0 || rect.X+rect.W > bounds.Width || rect.Y+rect.H > bounds.Height {
		return errors.New("zone: rect outside output")
	}
	p.setNamespace(handle, namespace)
	p.setLayer(handle, layerOverlay)
	for edge := int32(layerEdgeLeft); edge <= layerEdgeBottom; edge++ {
		p.setAnchor(handle, edge, 1)
	}
	p.setMargin(handle, layerEdgeLeft, int32(rect.X))
	p.setMargin(handle, layerEdgeRight, int32(bounds.Width-rect.Right()))
	p.setMargin(handle, layerEdgeTop, int32(rect.Y))
	p.setMargin(handle, layerEdgeBottom, int32(bounds.Height-rect.Bottom()))
	p.setExclusive(handle, layerExclusiveOff)
	p.setKeyboardMode(handle, layerKeyboardNone)
	p.setSizeRequest(handle, int32(rect.W), int32(rect.H))
	return nil
}

// placePopup pins a plain overlay window to the overlay layer and centers it
// on the output. The window asks for its own size, so it stays a small card
// instead of covering the whole screen.
func (p *layerPromoter) placePopup(handle uintptr, namespace string, bounds mygo.Rectangle, rect shell.Rect) error {
	centered := shell.Rect{
		X: (bounds.Width - rect.W) / 2,
		Y: (bounds.Height - rect.H) / 2,
		W: rect.W,
		H: rect.H,
	}
	return p.placeZone(handle, namespace, bounds, centered)
}

// promote switches handle to the background layer and stretches it over the
// whole display. The caller must run it on the main thread.
func (p *layerPromoter) promote(handle uintptr, bounds mygo.Rectangle) error {
	if handle == 0 {
		return errors.New("wallpaper: empty window handle")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return errors.New("wallpaper: empty display bounds")
	}
	p.setNamespace(handle, "lintel-wallpaper")
	p.setLayer(handle, layerBackground)
	for edge := int32(layerEdgeLeft); edge <= layerEdgeBottom; edge++ {
		p.setAnchor(handle, edge, 1)
		p.setMargin(handle, edge, 0)
	}
	p.setExclusive(handle, layerExclusiveOff)
	p.setKeyboardMode(handle, layerKeyboardNone)
	// An anchored layer surface still sizes to its content unless asked
	// explicitly; without this the wallpaper stays a small centered box.
	p.setSizeRequest(handle, int32(bounds.Width), int32(bounds.Height))
	return nil
}

// placeBar moves an already-created overlay surface to the layer the bar
// asked for and anchors it to its configured display edge. Top and bottom
// bars span the whole width; side bars span the height between the horizontal
// bars. Every side may reserve the distance from its screen edge to the
// outermost bar, so tiled and maximized windows stop inside the bar stack.
//
// The anchor matters for the exclusive zone: a surface anchored to both of a
// pair of opposite edges has no unambiguous exclusive direction, and the
// compositor then ignores the zone. A top bar is therefore anchored to the
// top edge plus both horizontal edges, never to the bottom one; side bars
// anchor to their own edge plus the two opposite vertical edges.
//
// The inset is the distance the bar keeps from the screen edges it does not
// touch; it is only used by the horizontal bars, whose side bars already
// carry it in their own rectangle.
//
// MyGo only exposes the overlay layer with a top-left anchor. After every
// SetBounds it re-applies that anchor, so the caller must call this again
// whenever a bar rectangle changes.
func (p *layerPromoter) placeBar(handle uintptr, bounds mygo.Rectangle, rect shell.Rect, side shell.BarSide, layer, exclusive int32, inset int) error {
	if handle == 0 {
		return errors.New("bar: empty window handle")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 || rect.W <= 0 || rect.H <= 0 {
		return errors.New("bar: empty bounds")
	}
	p.setNamespace(handle, "lintel-bar")
	p.setLayer(handle, layer)
	for edge := int32(layerEdgeLeft); edge <= layerEdgeBottom; edge++ {
		p.setAnchor(handle, edge, 0)
		p.setMargin(handle, edge, 0)
	}
	p.setKeyboardMode(handle, layerKeyboardNone)

	top := int32(rect.Y - int(bounds.Y))
	bottom := int32(int(bounds.Y+bounds.Height) - rect.Bottom())

	switch side {
	case shell.SideTop:
		p.setAnchor(handle, layerEdgeTop, 1)
		p.setAnchor(handle, layerEdgeLeft, 1)
		p.setAnchor(handle, layerEdgeRight, 1)
		p.setMargin(handle, layerEdgeTop, top)
		p.setMargin(handle, layerEdgeLeft, int32(inset))
		p.setMargin(handle, layerEdgeRight, int32(inset))
		p.setExclusive(handle, exclusive)
	case shell.SideBottom:
		p.setAnchor(handle, layerEdgeBottom, 1)
		p.setAnchor(handle, layerEdgeLeft, 1)
		p.setAnchor(handle, layerEdgeRight, 1)
		p.setMargin(handle, layerEdgeBottom, bottom)
		p.setMargin(handle, layerEdgeLeft, int32(inset))
		p.setMargin(handle, layerEdgeRight, int32(inset))
		p.setExclusive(handle, exclusive)
	case shell.SideRight:
		p.setAnchor(handle, layerEdgeRight, 1)
		p.setAnchor(handle, layerEdgeTop, 1)
		p.setAnchor(handle, layerEdgeBottom, 1)
		p.setMargin(handle, layerEdgeRight, int32(int(bounds.X+bounds.Width)-rect.Right()))
		p.setMargin(handle, layerEdgeTop, top)
		p.setMargin(handle, layerEdgeBottom, bottom)
		p.setExclusive(handle, exclusive)
	default:
		p.setAnchor(handle, layerEdgeLeft, 1)
		p.setAnchor(handle, layerEdgeTop, 1)
		p.setAnchor(handle, layerEdgeBottom, 1)
		p.setMargin(handle, layerEdgeLeft, int32(rect.X-int(bounds.X)))
		p.setMargin(handle, layerEdgeTop, top)
		p.setMargin(handle, layerEdgeBottom, bottom)
		p.setExclusive(handle, exclusive)
	}
	return nil
}
