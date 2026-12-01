package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/wallpaper"
)

// transitionProgress turns elapsed time into eased progress. total is the
// configured length of the transition.
func transitionProgress(d, total time.Duration) float32 {
	if total <= 0 {
		total = wallpaperTransition
	}
	p := float32(d) / float32(total)
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	// easeOutCubic: fast start, soft landing.
	q := 1 - p
	return 1 - q*q*q
}

// fillPicture draws a picture the way the settings say it is fitted to the
// screen: covering it, fitting into it, or stretched over it. The picture
// takes the whole screen first, and the way it is fitted in that box decides
// what shows: the sides are cropped, the picture is letterboxed, or it is
// pulled out of shape. A picture that fits into the screen leaves the
// screen's own color at its sides, so a dimmed copy of it is drawn behind.
func fillPicture(c *ui.Context, b *ui.Bitmap, fit ui.Fit) ui.Element {
	if b == nil {
		return ui.Box(c)
	}
	if fit != ui.Contain {
		return stretch(ui.Image(c, b).Fit(fit))
	}
	box := ui.Box(c).Fill()
	box.Children(func() {
		stretch(ui.Image(c, b).Fit(ui.Cover)).Opacity(0.4)
		stretch(ui.Image(c, b).Fit(ui.Contain))
	})
	return box
}

// stretch pins an element to its parent's whole box.
func stretch(e ui.Element) ui.Element {
	return e.Absolute().Left(0).Top(0).Right(0).Bottom(0)
}

// targetBitmap returns the picture a transition reveals: the live frame of a
// moving wallpaper, or the still picture.
func targetBitmap(art *wallpaper.Art, live *ui.Bitmap) *ui.Bitmap {
	if live != nil {
		return live
	}
	if art == nil {
		return nil
	}
	return art.Full
}

// transitionStack draws the old wallpaper and the transition's new layer.
// Both are pictures: the old wallpaper's last one and the new wallpaper's
// newest one, so that the transition works the same for a picture and for a
// moving wallpaper.
func transitionStack(c *ui.Context, from *ui.Bitmap, to *wallpaper.Art, live *ui.Bitmap, kind settings.Transition, p float32, fit ui.Fit) {
	box := ui.Box(c).Fill()
	box.Children(func() {
		stretch(fillPicture(c, from, fit))
		stretch(transitionTop(c, to, live, kind, p, fit))
	})
}

func transitionTop(c *ui.Context, art *wallpaper.Art, live *ui.Bitmap, kind settings.Transition, p float32, fit ui.Fit) ui.Element {
	img := fillPicture(c, targetBitmap(art, live), fit)
	switch kind {
	case settings.TransitionWipe:
		return img.ClipInsetPercent(0, (1-p)*100, 0, 0, 0)
	case settings.TransitionDisc:
		return img.MaskRadialGradient(radialMask(p))
	case settings.TransitionIris:
		s := 0.92 + 0.08*p
		return img.MaskRadialGradient(radialMask(p)).Scale(s, s)
	case settings.TransitionPortal:
		s := 1.05 - 0.05*p
		return img.MaskRadialGradient(radialMask(p)).Scale(s, s).Rotate((1 - p) * -6)
	case settings.TransitionStripes:
		return img.MaskLinearGradient(stripeMask(p))
	case settings.TransitionPixel:
		if art == nil {
			// A thumbnail has no pixelation levels: fade it in instead of
			// covering the old picture at the first stage.
			return img.Opacity(p)
		}
		return pixelTop(c, art, live, p, fit)
	default:
		return img.Opacity(p)
	}
}

// radialMask reveals a centered disc. The radius is fixed to the farthest
// corner and the solid stop grows with progress.
func radialMask(p float32) ui.RadialGradient {
	white := ui.RGBA(255, 255, 255, 255)
	clear := ui.RGBA(0, 0, 0, 0)
	const feather = 0.035
	end := p + feather
	if end > 1 {
		end = 1
	}
	return ui.RadialGradient{Stops: []ui.GradientStop{
		{Color: white, At: 0},
		{Color: white, At: p},
		{Color: clear, At: end},
		{Color: clear, At: 1},
	}}
}

// stripeMask reveals eight vertical bars whose width grows with progress.
func stripeMask(p float32) ui.LinearGradient {
	white := ui.RGBA(255, 255, 255, 255)
	clear := ui.RGBA(0, 0, 0, 0)
	const bands = 8
	step := float32(1) / float32(bands)
	stops := make([]ui.GradientStop, 0, bands*4)
	for i := 0; i < bands; i++ {
		x := float32(i) * step
		w := x + step*p
		stops = append(stops,
			ui.GradientStop{Color: clear, At: x},
			ui.GradientStop{Color: white, At: x},
			ui.GradientStop{Color: white, At: w},
			ui.GradientStop{Color: clear, At: w},
		)
	}
	return ui.LinearGradient{Angle: 90, Stops: stops}
}

// pixelTop crossfades through 64, 128 and 256 pixel wide copies before the
// full image: a resolution ramp rather than a plain fade.
func pixelTop(c *ui.Context, art *wallpaper.Art, live *ui.Bitmap, p float32, fit ui.Fit) ui.Element {
	stage := int(p * 4)
	if stage > 3 {
		stage = 3
	}
	if stage >= 3 {
		return fillPicture(c, targetBitmap(art, live), fit)
	}
	local := p*4 - float32(stage)
	box := ui.Box(c)
	box.Children(func() {
		stretch(stageImage(c, art, live, stage, fit))
		stretch(stageImage(c, art, live, stage+1, fit)).Opacity(local)
	})
	return box
}

func stageImage(c *ui.Context, art *wallpaper.Art, live *ui.Bitmap, stage int, fit ui.Fit) ui.Element {
	if stage >= 3 {
		return fillPicture(c, targetBitmap(art, live), fit)
	}
	if art != nil {
		if b := art.Pixel(stage); b != nil {
			return fillPicture(c, b, fit)
		}
	}
	return fillPicture(c, targetBitmap(art, live), fit)
}

func (a *App) cachedThumb(key string) *ui.Bitmap {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.wpThumbs[key]
}

// pruneThumbsLocked drops the cached thumbnails of files that are no longer
// in the wallpaper's gallery. Without it every directory the user visits
// keeps its thumbnails, and each one holds a decoded picture. The caller
// holds a.mu.
func (a *App) pruneThumbsLocked(gallery []string) {
	present := make(map[string]bool, len(gallery))
	for _, path := range gallery {
		present["path:"+path] = true
	}
	for key := range a.wpThumbs {
		if !present[key] {
			delete(a.wpThumbs, key)
		}
	}
	for key := range a.thumbPending {
		if !present[key] {
			delete(a.thumbPending, key)
		}
	}
	for key := range a.thumbTried {
		if !present[key] {
			delete(a.thumbTried, key)
		}
	}
}

func (a *App) storeThumb(key string, b *ui.Bitmap) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.wpThumbs == nil {
		a.wpThumbs = make(map[string]*ui.Bitmap)
	}
	a.wpThumbs[key] = b
}

// pickTransition draws from the included set with choice; an empty set falls
// back to a fade.
func pickTransition(included []settings.Transition, choice int) settings.Transition {
	if len(included) == 0 {
		return settings.TransitionFade
	}
	if choice < 0 {
		choice = -choice
	}
	return included[choice%len(included)]
}
