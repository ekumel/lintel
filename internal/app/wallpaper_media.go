package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/media"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/wallpaper"
)

// wallpaperVideoWidth is the width a video wallpaper is decoded at: the
// picture is scaled to the display anyway, so a wider one only costs memory.
const wallpaperVideoWidth = 1920

// wallpaperFrameTimeout bounds the wait for a video's first frame.
const wallpaperFrameTimeout = 10 * time.Second

// wallpaperScaleTimeout bounds the scaling of a picture for the screen.
const wallpaperScaleTimeout = 20 * time.Second

// preparedWallpaper is a wallpaper file that was read off the main thread.
type preparedWallpaper struct {
	// art is the wallpaper's still picture: the image itself, or the first
	// frame of a moving wallpaper.
	art *wallpaper.Art
	// source yields the frames of a moving wallpaper; nil for a picture.
	source media.Source
	// cancel stops the source.
	cancel context.CancelFunc
	// info describes a video wallpaper.
	info media.Info
	// kind says what the file is.
	kind media.Kind
	// firstFrame holds the PNG bytes of the first frame, for the wallpapers
	// matugen cannot read itself: the moving ones and the converted ones.
	firstFrame []byte
}

// wallpaperDeviceSize returns the size of a wallpaper in device pixels: the
// largest display's own size, so that a wallpaper is prepared for the screen
// it is shown on, and is not stretched by it.
//
// It is called on the main thread: the display list belongs to the toolkit.
func wallpaperDeviceSize() image.Point {
	size := image.Point{}
	for _, d := range mygo.Screen.Displays() {
		w := int(math.Round(float64(d.Bounds.Width) * d.ScaleFactor))
		h := int(math.Round(float64(d.Bounds.Height) * d.ScaleFactor))
		if w > size.X || (w == size.X && h > size.Y) {
			size = image.Point{X: w, Y: h}
		}
	}
	return size
}

// prepareWallpaper reads a wallpaper file: a picture is decoded, a moving
// wallpaper is opened and its first frame is read. It runs off the main
// thread, because a video's first frame takes a moment.
//
// size is the screen's size in device pixels: the wallpaper is prepared for
// it, so that the screen does not stretch a picture that is too small.
func (a *App) prepareWallpaper(ctx context.Context, path string, size image.Point) (*preparedWallpaper, error) {
	switch media.KindOf(path) {
	case media.KindImage:
		art, err := stillArt(ctx, path, size)
		if err != nil {
			return nil, err
		}
		return &preparedWallpaper{art: warmTone(art), kind: media.KindImage}, nil
	case media.KindAnimated:
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", path, err)
		}
		src, err := media.Animated(data)
		if err != nil {
			return nil, err
		}
		art, frame, err := firstFrameArt(src, wallpaperFrameTimeout)
		if err != nil {
			src.Close()
			return nil, err
		}
		return &preparedWallpaper{art: art, source: src, kind: media.KindAnimated, firstFrame: frame}, nil
	case media.KindVideo:
		vctx, cancel := context.WithCancel(ctx)
		src, err := media.OpenVideo(vctx, path, media.VideoOptions{
			Width:    size.X,
			Height:   size.Y,
			MaxFPS:   a.config().Wallpaper.FrameRate(),
			Hardware: true,
		})
		if err != nil {
			cancel()
			return nil, err
		}
		art, frame, err := firstFrameArt(src, wallpaperFrameTimeout)
		if err != nil {
			src.Close()
			cancel()
			return nil, err
		}
		info, _ := media.VideoInfo(vctx, path)
		return &preparedWallpaper{
			art:        art,
			source:     src,
			cancel:     cancel,
			info:       info,
			kind:       media.KindVideo,
			firstFrame: frame,
		}, nil
	case media.KindConvert:
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		raw, err := media.ConvertToPNG(cctx, path)
		if err != nil {
			return nil, err
		}
		art, err := convertedArt(ctx, raw, size)
		if err != nil {
			return nil, err
		}
		return &preparedWallpaper{art: warmTone(art), kind: media.KindConvert, firstFrame: raw}, nil
	}
	return nil, fmt.Errorf("不支持的壁纸格式: %s", filepath.Base(path))
}

// stillArt reads a picture for a screen of the given device size: a picture
// smaller than the screen is enlarged once, by ffmpeg, so that the screen
// does not stretch it. A missing ffmpeg is not an error: the picture stays as
// it is.
func stillArt(ctx context.Context, path string, size image.Point) (*wallpaper.Art, error) {
	// Ask the header for the size first. Decoding a 4K picture just to learn
	// that it is too large leaves a peak of two full-size bitmaps behind,
	// and the Go heap does not give that memory back right away.
	if dim, ok := wallpaper.FileSize(path); ok && needsRescaleSize(dim.X, dim.Y, size) {
		if scaled, ok := scaleArt(ctx, path, size); ok {
			return scaled, nil
		}
	}
	art, err := wallpaper.DecodeFile(path, wallpaperThumbSide)
	if err != nil {
		return nil, err
	}
	if !needsRescale(art, size) {
		return art, nil
	}
	if scaled, ok := scaleArt(ctx, path, size); ok {
		return scaled, nil
	}
	return art, nil
}

// scaleArt re-encodes a picture at the screen's device size and decodes the
// result. It reports false when the picture keeps its own size: no ffmpeg,
// a format ffmpeg refuses, or a decode error.
func scaleArt(ctx context.Context, path string, size image.Point) (*wallpaper.Art, bool) {
	sctx, cancel := context.WithTimeout(ctx, wallpaperScaleTimeout)
	defer cancel()
	raw, err := media.ScaleCoverPNG(sctx, path, size.X, size.Y)
	if err != nil {
		logx.Warnf("lintel: 壁纸缩放 %s: %v", filepath.Base(path), err)
		return nil, false
	}
	scaled, err := wallpaper.Decode(raw, wallpaperThumbSide)
	if err != nil {
		logx.Warnf("lintel: 壁纸缩放 %s: %v", filepath.Base(path), err)
		return nil, false
	}
	return scaled, true
}

// convertedArt reads a picture that ffmpeg converted, for a screen of the
// given device size: a picture smaller than the screen is enlarged once, so
// that the screen does not stretch it.
func convertedArt(ctx context.Context, raw []byte, size image.Point) (*wallpaper.Art, error) {
	art, err := wallpaper.Decode(raw, wallpaperThumbSide)
	if err != nil {
		return nil, err
	}
	if !needsRescale(art, size) {
		return art, nil
	}
	sctx, cancel := context.WithTimeout(ctx, wallpaperScaleTimeout)
	defer cancel()
	scaledRaw, err := media.ScaleCoverPNGBytes(sctx, raw, size.X, size.Y)
	if err != nil {
		logx.Warnf("lintel: 壁纸缩放: %v", err)
		return art, nil
	}
	scaled, err := wallpaper.Decode(scaledRaw, wallpaperThumbSide)
	if err != nil {
		logx.Warnf("lintel: 壁纸缩放: %v", err)
		return art, nil
	}
	return scaled, nil
}

// needsRescale says whether a picture should be rescaled to the screen's
// device pixels: a picture smaller in either direction would be stretched by
// the screen, and a picture larger in both directions only wastes memory and
// texture upload bandwidth. A picture that is wide but short (a panorama) is
// left alone, because covering the screen would blow it up.
func needsRescale(art *wallpaper.Art, size image.Point) bool {
	if art == nil || art.Full == nil {
		return false
	}
	w, h := art.Full.Size()
	return needsRescaleSize(w, h, size)
}

// needsRescaleSize is the picture-size form of needsRescale.
func needsRescaleSize(w, h int, size image.Point) bool {
	if w <= 0 || h <= 0 || size.X <= 0 || size.Y <= 0 {
		return false
	}
	// Only pictures that are wholly smaller than the screen are enlarged,
	// and only pictures that are wholly larger are shrunk. A picture that
	// is large in one direction and small in the other (a panorama, a tall
	// poster) keeps its own size: covering the screen would blow its small
	// direction up to several times the screen.
	if w < size.X || h < size.Y {
		return w <= size.X && h <= size.Y
	}
	return w > size.X && h > size.Y
}

// firstFrameArt reads the first frame of a source and turns it into a
// wallpaper picture. It returns the picture and the frame's PNG bytes.
//
// The wait is bounded: a broken file must not hang the wallpaper.
func firstFrameArt(src media.Source, timeout time.Duration) (*wallpaper.Art, []byte, error) {
	frame, err := firstFrameWithin(src, timeout)
	if err != nil {
		return nil, nil, err
	}
	defer frame.Release()
	raw, err := encodePNG(frame.RGBA())
	if err != nil {
		return nil, nil, err
	}
	art, err := wallpaper.Decode(raw, wallpaperThumbSide)
	if err != nil {
		return nil, nil, err
	}
	return warmTone(art), raw, nil
}

// warmTone classifies the picture's brightness off the main thread. The
// automatic theme needs it when the wallpaper is installed, and decoding it
// there would make the click wait.
func warmTone(art *wallpaper.Art) *wallpaper.Art {
	if art != nil {
		art.Tone()
	}
	return art
}

// firstFrameWithin reads the first frame of a source, giving up after the
// timeout. The frame is read on its own goroutine, so a source that stalls
// does not block the caller; the caller closes the source afterwards.
func firstFrameWithin(src media.Source, timeout time.Duration) (media.Frame, error) {
	type result struct {
		frame media.Frame
		err   error
	}
	done := make(chan result, 1)
	go func() {
		frame, err := src.Next()
		done <- result{frame: frame, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.frame, r.err
	case <-timer.C:
		return media.Frame{}, fmt.Errorf("等待首帧超过 %s", timeout)
	}
}

// encodePNG turns a picture into PNG bytes, so that the wallpaper package can
// decode it like any other picture.
func encodePNG(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, errors.New("空图片")
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("编码图片失败: %w", err)
	}
	return buf.Bytes(), nil
}

// installWallpaper shows a prepared wallpaper: it makes it the current one,
// starts the transition from the old one and, when the wallpaper moves, plays
// its frames.
func (a *App) installWallpaper(prep *preparedWallpaper, path string) {
	if prep == nil || prep.art == nil {
		return
	}
	cfg := a.config()
	seed := accentSeedHex(cfg.Accent)
	// The rotation settings belong to the wallpaper and stay as they are.
	wp := cfg.Wallpaper
	wp.Path = path
	wp.Seed = seed

	a.mu.Lock()
	prev := a.wpCurrent
	prevLive := a.wpLive
	oldCancel := a.wpCancel
	oldSource := a.wpSource

	// The transition starts from the old wallpaper's last picture: the live
	// frame of a moving one, or its picture. The new wallpaper is only shown
	// once it is ready in device pixels, so it is sharp from the first frame.
	snapshot := prevLive
	if snapshot == nil && prev != nil {
		snapshot = prev.Full
	}
	if a.wpPendingPath == path {
		a.wpPendingPath = ""
	}

	a.wpCurrent = prep.art
	a.wpLive = nil
	a.wpSource = prep.source
	a.wpCancel = prep.cancel

	a.wpPrevious = snapshot
	a.wpKind = a.pickTransitionLocked()
	a.wpDuration = a.cfg.Wallpaper.TransitionDuration()
	a.wpStart = time.Time{}
	a.wpSeq++
	if snapshot != nil && !mygo.Theme.Preferences().ReduceMotion {
		a.wpStart = time.Now()
	}
	animating := !a.wpStart.IsZero()
	seq := a.wpSeq
	// The gallery follows the wallpaper's own directory, not the one the
	// settings still name: they are updated only after this.
	a.wpGallery = sortGallery(media.Gallery(filepath.Dir(path)), a.cfg.Wallpaper.SortMode())
	a.pruneThumbsLocked(a.wpGallery)
	a.wpRotateIndex = a.galleryIndexLocked(path)
	a.wpRotateAt = a.nextRotationLocked()
	a.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}
	if oldSource != nil {
		oldSource.Close()
	}
	if prep.source != nil {
		a.runWallpaperFrames(a.backgroundContext(), prep.source, seq)
	}

	a.updateSettings(func(s *settings.Settings) { s.Wallpaper = wp })
	// The gallery follows the new directory while the settings window is
	// open. Choosing a picture in the same directory keeps the old watch.
	a.watchGallery()

	a.refreshDark()
	a.applyThemeSource()
	a.syncWallpaperWindows()
	a.invalidateAll()
	a.invalidateWallpapers()
	if animating {
		a.runWallpaperAnimation(seq)
	}

	if !a.config().DynamicColor {
		a.setWallpaperStatus("")
		return
	}
	if len(prep.firstFrame) > 0 {
		// matugen reads pictures, not videos: the moving wallpapers give it
		// their first frame.
		a.seedFromBytes(prep.firstFrame)
		return
	}
	a.extractSeed(path)
}

// seedFromBytes takes the colour of a picture held in memory, by writing it
// to a temporary file for matugen.
func (a *App) seedFromBytes(raw []byte) {
	a.extractSeedCleanup(func() (string, error) {
		return writeTempPNG(raw)
	}, func(path string) {
		os.Remove(path)
	})
}

// seedFromPath takes the colour of the first frame of a wallpaper that matugen
// cannot read directly: an animation, a video or a format that needs
// converting.
func (a *App) seedFromPath(path string) {
	a.extractSeedCleanup(func() (string, error) {
		ctx, cancel := context.WithTimeout(a.backgroundContext(), 20*time.Second)
		defer cancel()
		raw, err := media.FirstFramePNG(ctx, path)
		if err != nil {
			return "", err
		}
		return writeTempPNG(raw)
	}, func(temp string) {
		os.Remove(temp)
	})
}

// runWallpaperFrames plays the frames of a moving wallpaper: they are read
// off the main thread and shown one by one. Only the newest frame waits to
// be shown, so a slow display does not make the picture lag behind.
//
// The frames keep their own time: the n-th frame of a video is shown at the
// n-th frame's time, so that the wallpaper plays as fast as it was made and
// not as fast as it is read.
func (a *App) runWallpaperFrames(ctx context.Context, src media.Source, seq uint64) {
	if src == nil {
		return
	}
	var (
		slot    sync.Mutex
		pending media.Frame
		shown   media.Frame
	)
	wake := make(chan struct{}, 1)

	// The painter shows the newest frame on the main thread: MyGo updates a
	// bitmap only there.
	go func() {
		defer func() {
			slot.Lock()
			old := shown
			shown = media.Frame{}
			slot.Unlock()
			old.Release()
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			}
			slot.Lock()
			frame := pending
			pending = media.Frame{}
			slot.Unlock()
			if frame.Img == nil && frame.YUV == nil {
				continue
			}
			mygo.RunOnMain(func() {
				a.mu.Lock()
				if a.wpSeq != seq {
					a.mu.Unlock()
					frame.Release()
					return
				}
				if a.wpLive == nil {
					a.wpLive = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
				}
				if frame.YUV != nil {
					a.wpLive.UpdateYUV(frame.YUV)
				} else {
					a.wpLive.Update(frame.Img)
				}
				a.mu.Unlock()
				a.invalidateWallpapers()
			})
			// The frame is on the screen now: the one it replaces may go
			// back to the pool, for the frames to come.
			slot.Lock()
			old := shown
			shown = frame
			slot.Unlock()
			old.Release()
		}
	}()

	// The reader decodes the frames off the main thread.
	go func() {
		defer func() {
			slot.Lock()
			frame := pending
			pending = media.Frame{}
			slot.Unlock()
			frame.Release()
		}()
		start := time.Now()
		count := 0
		for {
			frame, err := src.Next()
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, media.ErrClosed) && ctx.Err() == nil {
					logx.Warnf("lintel: 壁纸帧: %v", err)
				}
				return
			}
			duration := frame.Duration
			if duration <= 0 {
				duration = 100 * time.Millisecond
			}
			// The frame has its own time: the n-th one waits for the n-th
			// frame's time, and not for the reading of it.
			count++
			due := start.Add(time.Duration(count) * duration)
			slot.Lock()
			if pending.Img != nil || pending.YUV != nil {
				// The frame that was not shown goes back to the pool.
				pending.Release()
			}
			pending = frame
			slot.Unlock()
			select {
			case wake <- struct{}{}:
			default:
			}
			wait := time.Until(due)
			if wait <= 0 {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
}

// stopWallpaperFrames closes the running frame source, if any.
func (a *App) stopWallpaperFrames() {
	a.mu.Lock()
	cancel := a.wpCancel
	source := a.wpSource
	a.wpCancel = nil
	a.wpSource = nil
	a.wpLive = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if source != nil {
		source.Close()
	}
}

// galleryIndexLocked returns the place of path in the gallery. The caller
// holds a.mu.
func (a *App) galleryIndexLocked(path string) int {
	for i, p := range a.wpGallery {
		if p == path {
			return i
		}
	}
	return -1
}

// nextRotationLocked returns when the wallpaper rotation turns over, or the
// zero time when it is off. The caller holds a.mu.
func (a *App) nextRotationLocked() time.Time {
	if !a.cfg.Wallpaper.Rotate {
		return time.Time{}
	}
	interval := time.Duration(a.cfg.Wallpaper.RotateInterval) * time.Second
	if interval <= 0 {
		return time.Time{}
	}
	return time.Now().Add(interval)
}

// rotateWallpaper turns the wallpaper over when the rotation is on and its
// time has come. It cycles through the gallery, in the order the files are
// listed in.
func (a *App) rotateWallpaper(now time.Time) {
	cfg := a.config()
	if !cfg.Wallpaper.Rotate {
		return
	}
	interval := time.Duration(cfg.Wallpaper.RotateInterval) * time.Second
	if interval <= 0 {
		return
	}
	a.mu.RLock()
	due := !a.wpRotateAt.IsZero() && !now.Before(a.wpRotateAt)
	gallery := append([]string(nil), a.wpGallery...)
	index := a.wpRotateIndex
	a.mu.RUnlock()
	if !due || len(gallery) < 2 {
		return
	}
	next := galleryNext(index, len(gallery), cfg.Wallpaper.RotationMode(), rand.IntN)
	a.choosePath(gallery[next])
}

// setWallpaperRotation turns the rotation on or off and restarts its timer.
func (a *App) setWallpaperRotation(on bool) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.Rotate = on })
	a.mu.Lock()
	a.wpRotateAt = a.nextRotationLocked()
	a.mu.Unlock()
	a.invalidateAll()
}

// setWallpaperRotationInterval changes the time between two wallpapers.
func (a *App) setWallpaperRotationInterval(seconds int) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.RotateInterval = seconds })
	a.mu.Lock()
	a.wpRotateAt = a.nextRotationLocked()
	a.mu.Unlock()
	a.invalidateAll()
}

// setWallpaperRotationMode changes the order the rotation visits the
// gallery in and restarts its timer.
func (a *App) setWallpaperRotationMode(mode string) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.RotateMode = mode })
	a.mu.Lock()
	a.wpRotateAt = a.nextRotationLocked()
	a.mu.Unlock()
	a.invalidateAll()
}

// setWallpaperTransitionMS changes how long a wallpaper switch animates.
func (a *App) setWallpaperTransitionMS(ms int) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.TransitionMS = ms })
	a.invalidateAll()
}

// setWallpaperFillMode changes how a wallpaper is fitted to the screen. The
// wallpaper is drawn again, with the new way of filling.
func (a *App) setWallpaperFillMode(mode string) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.Fill = mode })
	a.invalidateWallpapers()
}

// setWallpaperFrameRate caps the rate a video wallpaper plays at. The video
// is opened again, so that the new rate takes effect.
func (a *App) setWallpaperFrameRate(fps int) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.MaxFPS = fps })
	a.reloadWallpaper()
}

// reloadWallpaper opens the current wallpaper again, so that a change of its
// settings takes effect.
func (a *App) reloadWallpaper() {
	cfg := a.config()
	if cfg.Wallpaper.Path == "" {
		return
	}
	a.choosePath(cfg.Wallpaper.Path)
}

// setWallpaperSort changes the gallery order. The current wallpaper keeps
// its selection, and the rotation follows the new order.
func (a *App) setWallpaperSort(mode string) {
	a.updateSettings(func(s *settings.Settings) { s.Wallpaper.Sort = mode })
	a.mu.Lock()
	path := a.cfg.Wallpaper.Path
	if path != "" {
		a.wpGallery = sortGallery(media.Gallery(filepath.Dir(path)), a.cfg.Wallpaper.SortMode())
		a.wpRotateIndex = a.galleryIndexLocked(path)
		a.wpRotateAt = a.nextRotationLocked()
	}
	a.mu.Unlock()
	a.invalidateAll()
}

// galleryNext returns the next place in the gallery. Sequential rotation
// walks the list, random rotation picks any other entry so a wallpaper never
// repeats twice in a row.
func galleryNext(index, n int, mode string, pick func(int) int) int {
	if n <= 0 {
		return -1
	}
	if index < 0 || index >= n {
		if mode == settings.RotateRandom && n > 1 {
			return pick(n)
		}
		return 0
	}
	if mode == settings.RotateRandom && n > 1 {
		return (index + pick(n-1) + 1) % n
	}
	return (index + 1) % n
}

// writeTempPNG writes picture bytes to a file and returns its path, so that
// matugen, which reads files, can look at it.
func writeTempPNG(raw []byte) (string, error) {
	file, err := os.CreateTemp("", "lintel-wallpaper-*.png")
	if err != nil {
		return "", fmt.Errorf("写入临时文件失败: %w", err)
	}
	name := file.Name()
	if _, err := file.Write(raw); err != nil {
		file.Close()
		os.Remove(name)
		return "", fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(name)
		return "", fmt.Errorf("写入临时文件失败: %w", err)
	}
	return name, nil
}
