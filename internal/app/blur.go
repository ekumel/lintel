package app

// The blur itself is a Wayland protocol thing, so the platform part lives in
// blur_linux.go. This file keeps the small interface the rest of the shell
// uses and stays quiet when no compositor can blur.

// blurBackend is the platform part of the background effect protocol. It
// stays nil on a platform without an implementation.
var blurBackend blurBackender

// blurBackender is what a platform backend of the background effect protocol
// has to offer.
type blurBackender interface {
	// supported tells whether the compositor can blur a background.
	supported() bool
	// setRegionRounded asks the compositor to blur a rounded rectangle of a
	// widget surface. The compositor can only blur rectangles, so the corner
	// arcs are approximated with a few strips. Each corner may have its own
	// radius; zero corners are plain right angles.
	setRegionRounded(handle uintptr, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int)
	// clearRegion takes the blur off a widget surface.
	clearRegion(handle uintptr)
	// forget releases the background effect object of a widget surface.
	// Call it before the widget's window is destroyed, so a recycled
	// wl_surface does not inherit an effect bound to the old surface.
	forget(handle uintptr)
}

// blurSupported reports whether the compositor implements the background
// effect protocol and offers the blur capability.
func blurSupported() bool {
	if blurBackend == nil {
		return false
	}
	return blurBackend.supported()
}

// blurSurfaceRounded asks the compositor to blur a rounded rectangle of the
// surface of the given GTK widget. The corner arcs keep the blur inside the
// shape of a rounded card instead of showing a rectangular patch at its
// corners.
func blurSurfaceRounded(handle uintptr, x, y, w, h, radius int) {
	blurSurfaceCorners(handle, x, y, w, h, radius, radius, radius, radius)
}

// blurSurfaceCorners is blurSurfaceRounded with a radius per corner, in
// clockwise order. A bar can round its four corners differently.
func blurSurfaceCorners(handle uintptr, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft int) {
	if blurBackend == nil || handle == 0 {
		return
	}
	blurBackend.setRegionRounded(handle, x, y, w, h, topLeft, topRight, bottomRight, bottomLeft)
}

// blurClear removes the blur of the surface of the given GTK widget and
// releases its background effect object. Keeping the effect across a hide is
// unsafe: GDK can destroy the wl_surface while the window is hidden, and the
// compositor then answers the next set_blur_region on that effect with a
// protocol error that disconnects the client.
func blurClear(handle uintptr) {
	if blurBackend == nil || handle == 0 {
		return
	}
	blurBackend.clearRegion(handle)
}

// blurForget releases the background effect of a widget before its window is
// destroyed. Without it a later window that reuses the wl_surface pointer
// would inherit an effect whose surface the compositor already destroyed.
func blurForget(handle uintptr) {
	if blurBackend == nil || handle == 0 {
		return
	}
	blurBackend.forget(handle)
}
