//go:build linux

package app

// The compositor draws the blur, the client only asks for a region of a
// surface to blur. The protocol is ext_background_effect_v1, a staging
// protocol: libwayland-client ships no C helpers for it, so every request is
// described by hand and sent with wl_proxy_marshal_array_flags.
//
// Nothing in here may break the shell. A compositor that does not know the
// protocol, a missing library or a failed request all end in a blur that is
// simply not there.

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/ekumel/lintel/internal/logx"
)

// The C structures libwayland reads while it marshals a request.
type (
	// wlInterface mirrors struct wl_interface.
	wlInterface struct {
		name        *byte
		version     uint32
		methodCount uint32
		methods     unsafe.Pointer
		eventCount  uint32
		events      unsafe.Pointer
	}

	// wlMessage mirrors struct wl_message.
	wlMessage struct {
		name      *byte
		signature *byte
		types     unsafe.Pointer
	}

	// wlArgument mirrors union wl_argument, which is as wide as a pointer:
	// every member shares the same eight bytes.
	wlArgument struct {
		value uintptr
	}

	// wlRegistryListener mirrors struct wl_registry_listener.
	wlRegistryListener struct {
		global       uintptr
		globalRemove uintptr
	}

	// blurManagerListener mirrors struct ext_background_effect_manager_v1_listener.
	blurManagerListener struct {
		capabilities uintptr
	}
)

// Opcodes of the core requests and of ext_background_effect_v1.
const (
	opDisplayGetRegistry         = 1
	opRegistryBind               = 0
	opCompositorCreateRegion     = 1
	opRegionAdd                  = 1
	opRegionDestroy              = 0
	opManagerGetBackgroundEffect = 1
	opSurfaceSetBlurRegion       = 1
	opSurfaceDestroy             = 0
)

const (
	// wlMarshalFlagDestroy lets libwayland free the proxy once the request
	// was sent.
	wlMarshalFlagDestroy = 1

	// blurCapability is the bit of the capabilities event that says the
	// compositor can blur.
	blurCapability = 1

	blurManagerInterfaceName = "ext_background_effect_manager_v1"
	blurSurfaceInterfaceName = "ext_background_effect_surface_v1"
	blurCompositorName       = "wl_compositor"
)

// blurCStrings keeps the NUL-terminated protocol strings alive as long as
// libwayland may read them.
var blurCStrings [][]byte

// blurCString returns a NUL-terminated copy of s.
func blurCString(s string) *byte {
	buf := make([]byte, len(s)+1)
	copy(buf, s)
	blurCStrings = append(blurCStrings, buf)
	return &buf[0]
}

// blurCStringValue reads a C string.
func blurCStringValue(addr uintptr) string {
	if addr == 0 {
		return ""
	}
	ptr := blurPtr(addr)
	out := make([]byte, 0, 32)
	for i := uintptr(0); ; i++ {
		c := *(*byte)(unsafe.Add(ptr, i))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return string(out)
}

// blurPtr turns a pointer that arrived as an integer back into a pointer.
// go vet rejects a plain unsafe.Pointer conversion of a uintptr, so the
// value is read from its own address instead, the way purego hands an
// unsafe.Pointer back from a C call.
func blurPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// blurProtocol holds the hand-written description of ext_background_effect_v1
// the way the Wayland scanner writes it.
type blurProtocol struct {
	manager *wlInterface
	surface *wlInterface
	types   []*wlInterface
}

// newBlurProtocol describes the protocol. The interfaces of the core objects
// come from libwayland itself, only the two protocol interfaces are written
// down here.
func newBlurProtocol(surfaceIface, regionIface *wlInterface) *blurProtocol {
	p := &blurProtocol{}
	p.manager = &wlInterface{
		name:    blurCString(blurManagerInterfaceName),
		version: 1,
	}
	p.surface = &wlInterface{
		name:    blurCString(blurSurfaceInterfaceName),
		version: 1,
	}

	// The scanner keeps one table of interface types for the whole protocol
	// and the request descriptions point into it.
	p.types = make([]*wlInterface, 4)
	p.types[1] = p.surface
	p.types[2] = surfaceIface
	p.types[3] = regionIface

	managerRequests := []wlMessage{
		{name: blurCString("destroy"), signature: blurCString(""), types: unsafe.Pointer(&p.types[0])},
		{name: blurCString("get_background_effect"), signature: blurCString("no"), types: unsafe.Pointer(&p.types[1])},
	}
	managerEvents := []wlMessage{
		{name: blurCString("capabilities"), signature: blurCString("u"), types: unsafe.Pointer(&p.types[0])},
	}
	surfaceRequests := []wlMessage{
		{name: blurCString("destroy"), signature: blurCString(""), types: unsafe.Pointer(&p.types[0])},
		{name: blurCString("set_blur_region"), signature: blurCString("?o"), types: unsafe.Pointer(&p.types[3])},
	}

	p.manager.methodCount = uint32(len(managerRequests))
	p.manager.methods = unsafe.Pointer(&managerRequests[0])
	p.manager.eventCount = uint32(len(managerEvents))
	p.manager.events = unsafe.Pointer(&managerEvents[0])
	p.surface.methodCount = uint32(len(surfaceRequests))
	p.surface.methods = unsafe.Pointer(&surfaceRequests[0])
	return p
}

// blurLibs holds the symbols of the libraries the blur backend needs.
type blurLibs struct {
	marshalArrayFlags func(proxy uintptr, opcode uint32, iface unsafe.Pointer, version uint32, flags uint32, args unsafe.Pointer) uintptr
	addListener       func(proxy uintptr, implementation unsafe.Pointer, data unsafe.Pointer) int32
	destroyProxy      func(proxy uintptr)
	roundtrip         func(display uintptr) int32
	proxyVersion      func(proxy uintptr) uint32

	registryInterface   *wlInterface
	compositorInterface *wlInterface
	regionInterface     *wlInterface
	surfaceInterface    *wlInterface

	gtkWidgetGetWindow          func(widget uintptr) uintptr
	gtkWidgetAllocatedWidth     func(widget uintptr) int32
	gtkWidgetAllocatedHeight    func(widget uintptr) int32
	gdkDisplayGetDefault        func() uintptr
	gdkWaylandDisplayGetDisplay func(display uintptr) uintptr
	gdkWaylandWindowGetSurface  func(window uintptr) uintptr
	gdkWaylandDisplayGetType    func() uint64
	gTypeCheckInstanceIsA       func(instance unsafe.Pointer, gtype uint64) int32
}

// isWaylandDisplay tells whether a GDK display is a Wayland display. The
// Wayland functions of GDK complain loudly about any other display, so the
// type is checked before they are called.
func (l *blurLibs) isWaylandDisplay(display uintptr) bool {
	if l.gdkWaylandDisplayGetType == nil || l.gTypeCheckInstanceIsA == nil {
		return false
	}
	return l.gTypeCheckInstanceIsA(blurPtr(display), l.gdkWaylandDisplayGetType()) != 0
}

// bindBlurLibs resolves the symbols of libwayland-client, GTK and GDK. It
// returns an error instead of panicking when a library or a symbol is
// missing, so the shell keeps running without a blur.
func bindBlurLibs() (*blurLibs, error) {
	wayland, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("wayland-client: %w", err)
	}
	gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("gtk3: %w", err)
	}
	gdk, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("gdk3: %w", err)
	}
	gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("gobject: %w", err)
	}

	l := &blurLibs{}
	funcs := []struct {
		lib  uintptr
		name string
		dst  any
	}{
		{wayland, "wl_proxy_marshal_array_flags", &l.marshalArrayFlags},
		{wayland, "wl_proxy_add_listener", &l.addListener},
		{wayland, "wl_proxy_destroy", &l.destroyProxy},
		{wayland, "wl_display_roundtrip", &l.roundtrip},
		{wayland, "wl_proxy_get_version", &l.proxyVersion},
		{gtk, "gtk_widget_get_window", &l.gtkWidgetGetWindow},
		{gtk, "gtk_widget_get_allocated_width", &l.gtkWidgetAllocatedWidth},
		{gtk, "gtk_widget_get_allocated_height", &l.gtkWidgetAllocatedHeight},
		{gdk, "gdk_display_get_default", &l.gdkDisplayGetDefault},
		{gdk, "gdk_wayland_display_get_wl_display", &l.gdkWaylandDisplayGetDisplay},
		{gdk, "gdk_wayland_window_get_wl_surface", &l.gdkWaylandWindowGetSurface},
		{gdk, "gdk_wayland_display_get_type", &l.gdkWaylandDisplayGetType},
		{gobject, "g_type_check_instance_is_a", &l.gTypeCheckInstanceIsA},
	}
	for _, f := range funcs {
		addr, err := purego.Dlsym(f.lib, f.name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		purego.RegisterFunc(f.dst, addr)
	}

	// The core interfaces are data symbols of libwayland-client.
	symbols := []struct {
		lib  uintptr
		name string
		dst  **wlInterface
	}{
		{wayland, "wl_registry_interface", &l.registryInterface},
		{wayland, "wl_compositor_interface", &l.compositorInterface},
		{wayland, "wl_region_interface", &l.regionInterface},
		{wayland, "wl_surface_interface", &l.surfaceInterface},
	}
	for _, s := range symbols {
		addr, err := purego.Dlsym(s.lib, s.name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.name, err)
		}
		*s.dst = (*wlInterface)(blurPtr(addr))
	}
	return l, nil
}

// blurRegistryGlobals holds the globals the registry listener saw.
type blurRegistryGlobals struct {
	mu                sync.Mutex
	managerName       uint32
	managerVersion    uint32
	compositorName    uint32
	compositorVersion uint32
}

// set remembers a global of interest.
func (g *blurRegistryGlobals) set(interfaceName string, name, version uint32) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch interfaceName {
	case blurManagerInterfaceName:
		g.managerName = name
		g.managerVersion = version
	case blurCompositorName:
		g.compositorName = name
		g.compositorVersion = version
	}
}

// manager returns the name and the version of the background effect manager.
func (g *blurRegistryGlobals) manager() (uint32, uint32) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.managerName, g.managerVersion
}

// compositor returns the name and the version of the compositor.
func (g *blurRegistryGlobals) compositor() (uint32, uint32) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.compositorName, g.compositorVersion
}

// The listeners run on the thread that waits for the compositor, which is
// the main thread, so they only touch package state.
var (
	blurGlobals      blurRegistryGlobals
	blurCapabilities atomic.Uint32
)

// blurRegistryGlobal is the global listener of the registry.
func blurRegistryGlobal(data uintptr, registry uintptr, name uint32, iface uintptr, version uint32) {
	blurGlobals.set(blurCStringValue(iface), name, version)
}

// blurRegistryGlobalRemove is the global_remove listener of the registry.
func blurRegistryGlobalRemove(data uintptr, registry uintptr, name uint32) {}

// blurManagerCapabilities is the capabilities listener of the manager.
func blurManagerCapabilities(data uintptr, manager uintptr, flags uint32) {
	blurCapabilities.Store(flags)
}

// blurBackendState is the state of the protocol binding.
type blurBackendState struct {
	libs       *blurLibs
	proto      *blurProtocol
	display    uintptr
	registry   uintptr
	manager    uintptr
	compositor uintptr

	registryListener wlRegistryListener
	managerListener  blurManagerListener

	mu      sync.Mutex
	effects map[uintptr]uintptr
	regions map[uintptr]uintptr
}

var (
	blurOnce sync.Once
	blurInst *blurBackendState
	blurErr  error
)

// blurBackendState returns the bound protocol. It returns nil when the
// compositor does not know the protocol or when the binding failed.
func blurBoundState() *blurBackendState {
	blurOnce.Do(func() {
		blurInst, blurErr = newBlurBackendState()
		if blurErr != nil {
			logx.Warnf("lintel: 背景模糊不可用: %v", blurErr)
		}
	})
	return blurInst
}

// newBlurBackendState binds the protocol and asks the compositor what it can
// do. A panic in the binding would take the whole shell down, so it is
// turned into an error.
func newBlurBackendState() (state *blurBackendState, err error) {
	defer func() {
		if r := recover(); r != nil {
			state = nil
			err = fmt.Errorf("blur: %v", r)
		}
	}()

	libs, err := bindBlurLibs()
	if err != nil {
		return nil, err
	}
	gdkDisplay := libs.gdkDisplayGetDefault()
	if gdkDisplay == 0 {
		return nil, errors.New("blur: no display")
	}
	if !libs.isWaylandDisplay(gdkDisplay) {
		return nil, errors.New("blur: the display is not a wayland display")
	}
	display := libs.gdkWaylandDisplayGetDisplay(gdkDisplay)
	if display == 0 {
		return nil, errors.New("blur: no wayland display")
	}

	state = &blurBackendState{
		libs:    libs,
		proto:   newBlurProtocol(libs.surfaceInterface, libs.regionInterface),
		display: display,
		effects: map[uintptr]uintptr{},
		regions: map[uintptr]uintptr{},
	}

	registry := state.getRegistry()
	if registry == 0 {
		return nil, errors.New("blur: no registry")
	}
	state.registry = registry
	state.registryListener.global = purego.NewCallback(blurRegistryGlobal)
	state.registryListener.globalRemove = purego.NewCallback(blurRegistryGlobalRemove)
	if libs.addListener(registry, unsafe.Pointer(&state.registryListener), nil) != 0 {
		return nil, errors.New("blur: the registry listener failed")
	}
	if libs.roundtrip(display) < 0 {
		return nil, errors.New("blur: the registry round trip failed")
	}

	managerName, managerVersion := blurGlobals.manager()
	if managerName == 0 {
		return nil, errors.New("blur: the compositor has no background effect manager")
	}
	compositorName, compositorVersion := blurGlobals.compositor()
	if compositorName == 0 {
		return nil, errors.New("blur: the compositor has no wl_compositor")
	}

	manager := state.bind(managerName, state.proto.manager, minVersion(managerVersion, 1))
	if manager == 0 {
		return nil, errors.New("blur: cannot bind the background effect manager")
	}
	state.manager = manager
	state.managerListener.capabilities = purego.NewCallback(blurManagerCapabilities)
	if libs.addListener(manager, unsafe.Pointer(&state.managerListener), nil) != 0 {
		return nil, errors.New("blur: the manager listener failed")
	}
	if libs.roundtrip(display) < 0 {
		return nil, errors.New("blur: the manager round trip failed")
	}
	if blurCapabilities.Load()&blurCapability == 0 {
		return nil, errors.New("blur: the compositor cannot blur")
	}

	compositor := state.bind(compositorName, libs.compositorInterface, minVersion(compositorVersion, 7))
	if compositor == 0 {
		return nil, errors.New("blur: cannot bind the compositor")
	}
	state.compositor = compositor
	return state, nil
}

// minVersion keeps the smaller of a wanted and an offered interface version.
func minVersion(wanted, offered uint32) uint32 {
	if offered < wanted {
		return offered
	}
	return wanted
}

// marshal sends a request. iface is the interface of the object the request
// creates and is nil for a request without a new object.
func (s *blurBackendState) marshal(proxy uintptr, opcode uint32, iface *wlInterface, version uint32, flags uint32, args []wlArgument) uintptr {
	var argPtr unsafe.Pointer
	if len(args) > 0 {
		argPtr = unsafe.Pointer(&args[0])
	}
	var ifacePtr unsafe.Pointer
	if iface != nil {
		ifacePtr = unsafe.Pointer(iface)
	}
	res := s.libs.marshalArrayFlags(proxy, opcode, ifacePtr, version, flags, argPtr)
	runtime.KeepAlive(args)
	return res
}

// getRegistry creates the registry of the display.
func (s *blurBackendState) getRegistry() uintptr {
	// The signature of the request is "n", so the array holds one slot for
	// the new object.
	args := []wlArgument{{}}
	return s.marshal(s.display, opDisplayGetRegistry, s.libs.registryInterface, s.libs.proxyVersion(s.display), 0, args)
}

// bind creates the proxy of a global.
func (s *blurBackendState) bind(name uint32, iface *wlInterface, version uint32) uintptr {
	// The signature of the request is "usun", the last slot belongs to the
	// new object.
	args := []wlArgument{
		{value: uintptr(name)},
		{value: uintptr(unsafe.Pointer(iface.name))},
		{value: uintptr(version)},
		{},
	}
	return s.marshal(s.registry, opRegistryBind, iface, version, 0, args)
}

// createRegion creates the region that tells the compositor what to blur.
func (s *blurBackendState) createRegion() uintptr {
	// The signature of the request is "n".
	args := []wlArgument{{}}
	return s.marshal(s.compositor, opCompositorCreateRegion, s.libs.regionInterface, s.libs.proxyVersion(s.compositor), 0, args)
}

// regionAdd adds a rectangle to a region.
func (s *blurBackendState) regionAdd(region uintptr, x, y, w, h int32) {
	args := []wlArgument{
		{value: uintptr(uint32(x))},
		{value: uintptr(uint32(y))},
		{value: uintptr(uint32(w))},
		{value: uintptr(uint32(h))},
	}
	s.marshal(region, opRegionAdd, nil, s.libs.proxyVersion(region), 0, args)
}

// destroyRegion sends the destroy request of a region and lets libwayland
// free the proxy.
func (s *blurBackendState) destroyRegion(region uintptr) {
	s.marshal(region, opRegionDestroy, nil, s.libs.proxyVersion(region), wlMarshalFlagDestroy, nil)
}

// getBackgroundEffect creates the background effect object of a surface.
func (s *blurBackendState) getBackgroundEffect(surface uintptr) uintptr {
	// The signature of the request is "no", the first slot belongs to the
	// new object and the second one holds the surface.
	args := []wlArgument{
		{},
		{value: uintptr(blurPtr(surface))},
	}
	return s.marshal(s.manager, opManagerGetBackgroundEffect, s.proto.surface, s.libs.proxyVersion(s.manager), 0, args)
}

// setBlurRegion tells the compositor which part of the surface to blur. A
// region of zero removes the blur.
func (s *blurBackendState) setBlurRegion(effect uintptr, region uintptr) {
	args := []wlArgument{{}}
	if region != 0 {
		args[0].value = uintptr(blurPtr(region))
	}
	s.marshal(effect, opSurfaceSetBlurRegion, nil, s.libs.proxyVersion(effect), 0, args)
}

// effect returns the background effect object of a surface. The compositor
// raises a protocol error when a surface gets a second one, so the object is
// kept as long as the surface lives.
func (s *blurBackendState) effect(surface uintptr) uintptr {
	if surface == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if proxy, ok := s.effects[surface]; ok {
		return proxy
	}
	proxy := s.getBackgroundEffect(surface)
	if proxy == 0 {
		return 0
	}
	s.effects[surface] = proxy
	return proxy
}

// surfaceOf returns the Wayland surface of a GTK widget. It returns zero
// when the widget has no window anymore, for example after it was closed.
func (s *blurBackendState) surfaceOf(handle uintptr) uintptr {
	window := s.libs.gtkWidgetGetWindow(handle)
	if window == 0 {
		return 0
	}
	return s.libs.gdkWaylandWindowGetSurface(window)
}

// sizeOf returns the size a widget asks for.
func (s *blurBackendState) sizeOf(handle uintptr) (int, int) {
	width := int(s.libs.gtkWidgetAllocatedWidth(handle))
	height := int(s.libs.gtkWidgetAllocatedHeight(handle))
	if width <= 0 || height <= 0 {
		// The compositor clips the region to the surface, so a region that
		// is too large still covers everything.
		return 1 << 15, 1 << 15
	}
	return width, height
}

// commitRegion sets the pending blur region and keeps the wl_region alive
// until the next update. The protocol copies the region, so destroying it
// immediately is legal, but keeping it until it is superseded costs one
// object per surface and avoids creating a new object on every frame.
func (s *blurBackendState) commitRegion(effect, region uintptr) {
	s.setBlurRegion(effect, region)
	s.mu.Lock()
	previous := s.regions[effect]
	s.regions[effect] = region
	s.mu.Unlock()
	if previous != 0 {
		s.destroyRegion(previous)
	}
}

// setRegion asks the compositor to blur a rectangle of a surface.
func (s *blurBackendState) setRegion(surface uintptr, x, y, w, h int) {
	if surface == 0 {
		return
	}
	effect := s.effect(surface)
	if effect == 0 {
		return
	}
	region := s.createRegion()
	if region == 0 {
		return
	}
	s.regionAdd(region, int32(x), int32(y), int32(w), int32(h))
	s.commitRegion(effect, region)
}

// setRegionRounded blurs a rounded rectangle. The protocol only knows
// rectangles, so the corner arcs are approximated with horizontal strips.
// Each corner may have its own radius; the strips use the inset of their
// outer edge, which keeps the blur inside the rounded outline.
func (s *blurBackendState) setRegionRounded(surface uintptr, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int) {
	if w <= 0 || h <= 0 {
		return
	}
	limit := w / 2
	if h/2 < limit {
		limit = h / 2
	}
	clamp := func(r int) int {
		if r < 0 {
			return 0
		}
		if r > limit {
			return limit
		}
		return r
	}
	topLeft, topRight = clamp(topLeft), clamp(topRight)
	bottomRight, bottomLeft = clamp(bottomRight), clamp(bottomLeft)
	if topLeft == 0 && topRight == 0 && bottomRight == 0 && bottomLeft == 0 {
		s.setRegion(surface, x, y, w, h)
		return
	}
	if surface == 0 {
		return
	}
	effect := s.effect(surface)
	if effect == 0 {
		return
	}
	region := s.createRegion()
	if region == 0 {
		return
	}

	const steps = 8
	maxInt := func(a, b int) int {
		if a > b {
			return a
		}
		return b
	}
	// insetAt is how far the rounded outline has moved in from the edge at
	// distance d from that edge. Beyond the corner radius the outline is
	// straight again.
	insetAt := func(radius int, d float64) int {
		if radius <= 0 || d >= float64(radius) {
			return 0
		}
		r := float64(radius)
		return int(math.Ceil(r - math.Sqrt(r*r-(r-d)*(r-d))))
	}
	addBand := func(edge, radiusLeft, radiusRight int, fromBottom bool) {
		if edge <= 0 {
			return
		}
		for i := 0; i < steps; i++ {
			d0 := float64(edge) * float64(i) / steps
			d1 := float64(edge) * float64(i+1) / steps
			left := insetAt(radiusLeft, d0)
			right := insetAt(radiusRight, d0)
			y0 := y + int(math.Round(d0))
			y1 := y + int(math.Round(d1))
			if fromBottom {
				y0 = y + h - int(math.Round(d1))
				y1 = y + h - int(math.Round(d0))
			}
			if y1 <= y0 || w-left-right <= 0 {
				continue
			}
			s.regionAdd(region, int32(x+left), int32(y0), int32(w-left-right), int32(y1-y0))
		}
	}

	top := maxInt(topLeft, topRight)
	bottom := maxInt(bottomLeft, bottomRight)
	addBand(top, topLeft, topRight, false)
	addBand(bottom, bottomLeft, bottomRight, true)
	if center := h - top - bottom; center > 0 {
		s.regionAdd(region, int32(x), int32(y+top), int32(w), int32(center))
	}
	s.setBlurRegion(effect, region)
	s.destroyRegion(region)
}

// forget destroys the background effect of a surface. The compositor also
// destroys it when the surface goes away, but the cached proxy would then be
// stale and a later wl_surface at the same address would reuse it.
func (s *blurBackendState) forget(surface uintptr) {
	if surface == 0 {
		return
	}
	s.mu.Lock()
	effect, ok := s.effects[surface]
	if ok {
		delete(s.effects, surface)
	}
	s.mu.Unlock()
	if !ok || effect == 0 {
		return
	}
	s.mu.Lock()
	region := s.regions[effect]
	delete(s.regions, effect)
	s.mu.Unlock()
	s.marshal(effect, opSurfaceDestroy, nil, s.libs.proxyVersion(effect), wlMarshalFlagDestroy, nil)
	if region != 0 {
		s.destroyRegion(region)
	}
}

// clearRegion takes the blur off a surface and releases its effect. The
// effect has to go away with the blur: once its wl_surface is destroyed the
// compositor keeps the effect object but answers any later set_blur_region
// with the surface_destroyed protocol error (wl_display.error), which kills
// the whole connection. GDK recycles freed surface proxies, so keeping the
// effect cached by surface address would eventually hit that error. The
// protocol removes the effect regions on the next commit, so no explicit
// NULL set_blur_region is needed here.
func (s *blurBackendState) clearRegion(surface uintptr) {
	s.forget(surface)
}

// linuxBlurBackend is the Wayland backend of the blur protocol.
type linuxBlurBackend struct{}

func init() {
	blurBackend = &linuxBlurBackend{}
}

// supported tells whether the compositor knows the protocol and can blur.
func (l *linuxBlurBackend) supported() bool {
	state := blurBoundState()
	if state == nil {
		return false
	}
	return blurCapabilities.Load()&blurCapability != 0
}

// setRegion asks the compositor to blur a rectangle of a widget surface.
func (l *linuxBlurBackend) setRegion(handle uintptr, x, y, w, h int) {
	state := blurBoundState()
	if state == nil || handle == 0 {
		return
	}
	surface := state.surfaceOf(handle)
	if surface == 0 {
		return
	}
	if w <= 0 || h <= 0 {
		w, h = state.sizeOf(handle)
	}
	state.setRegion(surface, x, y, w, h)
}

// setRegionRounded asks the compositor to blur a rounded rectangle of a
// widget surface.
func (l *linuxBlurBackend) setRegionRounded(handle uintptr, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int) {
	state := blurBoundState()
	if state == nil || handle == 0 {
		return
	}
	surface := state.surfaceOf(handle)
	if surface == 0 {
		return
	}
	if w <= 0 || h <= 0 {
		w, h = state.sizeOf(handle)
	}
	state.setRegionRounded(surface, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft)
}

// clearRegion takes the blur off a widget surface.
func (l *linuxBlurBackend) clearRegion(handle uintptr) {
	state := blurBoundState()
	if state == nil || handle == 0 {
		return
	}
	surface := state.surfaceOf(handle)
	if surface == 0 {
		return
	}
	state.clearRegion(surface)
}

// forget releases the background effect of a widget surface.
func (l *linuxBlurBackend) forget(handle uintptr) {
	state := blurBoundState()
	if state == nil || handle == 0 {
		return
	}
	surface := state.surfaceOf(handle)
	if surface == 0 {
		return
	}
	state.forget(surface)
}
