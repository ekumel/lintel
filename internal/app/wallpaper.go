package app

import (
	"context"
	"errors"
	"image"
	"io"
	"math/rand/v2"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/matugen"
	"github.com/ekumel/lintel/internal/media"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/wallpaper"
)

// wallpaperTransition is how long a wallpaper crossfade runs.
const wallpaperTransition = 500 * time.Millisecond

// wallpaperThumbSide bounds the thumbnail kept beside the full picture. The
// settings hero draws it at 400 DIP, so 512 leaves room for a sharper copy
// than the 320 used by the gallery grids without keeping another full-size
// picture in memory.
const wallpaperThumbSide = 512

// wallpaperWindow is one background-layer surface, kept per display.
type wallpaperWindow struct {
	win    *mygo.Window
	bounds mygo.Rectangle
}

// startWallpaper loads the configured wallpaper and creates one background
// surface per display. A missing layer-shell library only disables the
// wallpaper; the bar and settings keep working.
func (a *App) startWallpaper() {
	p, err := wallpaperPromoter()
	if err != nil {
		logx.Warnf("lintel: 桌面壁纸不可用: %v", err)
		a.setWallpaperStatus("当前环境不支持桌面壁纸")
		return
	}
	a.mu.Lock()
	a.wpPromoter = p
	a.mu.Unlock()

	cfg := a.config()
	if cfg.Wallpaper.Path != "" && media.KindOf(cfg.Wallpaper.Path) != media.KindImage {
		// A moving wallpaper takes a moment to open, so it is prepared in
		// the background, like when the user picks one.
		a.choosePath(cfg.Wallpaper.Path)
		a.refreshDark()
		a.applyThemeSource()
		return
	}

	art, note := a.loadWallpaper()
	a.mu.Lock()
	a.wpCurrent = art
	a.wpGallery = a.scanGalleryLocked()
	a.mu.Unlock()
	if art != nil {
		a.syncWallpaperWindows()
	}
	a.refreshDark()
	a.applyThemeSource()
	if art != nil {
		a.invalidateAll()
	}
	if note != "" {
		a.setWallpaperStatus(note)
	}
}

// loadWallpaper decodes the configured image or built-in preset. A missing
// file clears the configuration instead of silently showing something else.
func (a *App) loadWallpaper() (*wallpaper.Art, string) {
	cfg := a.config()
	if cfg.Wallpaper.Path != "" {
		// Prepare the picture at the screen's device pixels, like a picture
		// picked while the shell runs: a 4K photo on a 1440p screen would
		// otherwise keep a full-size bitmap and texture for no visible gain.
		art, err := stillArt(context.Background(), cfg.Wallpaper.Path, wallpaperDeviceSize())
		if err != nil {
			a.updateSettings(func(s *settings.Settings) {
				s.Wallpaper = settings.Wallpaper{}
			})
			return nil, "壁纸文件不可用，已清除"
		}
		return art, ""
	}
	if cfg.Wallpaper.Preset == "" {
		return nil, ""
	}
	preset, ok := wallpaper.Lookup(cfg.Wallpaper.Preset)
	if !ok {
		return nil, ""
	}
	raw, err := preset.Bytes()
	if err != nil {
		logx.Warnf("lintel: 内置壁纸 %s: %v", preset.ID, err)
		return nil, "内置壁纸读取失败"
	}
	art, err := wallpaper.Decode(raw, wallpaperThumbSide)
	if err != nil {
		logx.Warnf("lintel: 内置壁纸 %s: %v", preset.ID, err)
		return nil, "内置壁纸解码失败"
	}
	return art, ""
}

// syncWallpaperWindows keeps one background surface per display. It runs on
// display changes, on startup and after a wallpaper switch.
func (a *App) syncWallpaperWindows() {
	p := a.wallpaperPromoter()
	if p == nil {
		return
	}
	a.mu.RLock()
	active := a.wpCurrent != nil
	a.mu.RUnlock()
	if !active {
		a.closeWallpaperWindows()
		return
	}
	displays := mygo.Screen.Displays()
	if len(displays) == 0 {
		return
	}
	seen := make(map[int64]bool, len(displays))
	for _, d := range displays {
		b := d.Bounds
		if b.Width <= 0 || b.Height <= 0 {
			continue
		}
		seen[d.ID] = true

		a.mu.RLock()
		pw := a.wpWindows[d.ID]
		a.mu.RUnlock()
		if pw == nil {
			pw = &wallpaperWindow{bounds: b}
			w := mygo.NewWindow(mygo.WindowOptions{
				Title:           "lintel-wallpaper",
				Hidden:          true,
				Frameless:       true,
				AlwaysOnTop:     true,
				SkipTaskbar:     true,
				DisableResize:   true,
				DisableMove:     true,
				DisableMinimize: true,
				DisableMaximize: true,
				DisableClose:    true,
				DisableShadow:   true,
				X:               b.X,
				Y:               b.Y,
				Width:           b.Width,
				Height:          b.Height,
				Content: ui.View(func(c *ui.Context) {
					c.Root().Children(func() {
						a.wallpaperView(c)
					})
					c.Root().Background(ui.RGB(0, 0, 0))
				}),
			})
			pw.win = w
			a.mu.Lock()
			if a.wpWindows == nil {
				a.wpWindows = make(map[int64]*wallpaperWindow)
			}
			a.wpWindows[d.ID] = pw
			a.mu.Unlock()

			bounds := b
			mygo.RunOnMain(func() {
				if err := p.promote(w.NativeHandle(), bounds); err != nil {
					logx.Warnf("lintel: 桌面壁纸: %v", err)
				}
			})
			w.ShowInactive()
			continue
		}

		if pw.bounds != b {
			pw.bounds = b
			bounds := b
			w := pw.win
			mygo.RunOnMain(func() {
				if err := p.promote(w.NativeHandle(), bounds); err != nil {
					logx.Warnf("lintel: 桌面壁纸: %v", err)
				}
			})
			w.Invalidate()
		}
	}

	a.closeWallpaperWindowsExcept(seen)
}

// closeWallpaperWindows destroys every background surface.
func (a *App) closeWallpaperWindows() {
	a.closeWallpaperWindowsExcept(nil)
}

func (a *App) closeWallpaperWindowsExcept(keep map[int64]bool) {
	a.mu.Lock()
	var gone []*mygo.Window
	for id, pw := range a.wpWindows {
		if keep != nil && keep[id] {
			continue
		}
		gone = append(gone, pw.win)
		delete(a.wpWindows, id)
	}
	a.mu.Unlock()
	for _, w := range gone {
		w.Close()
	}
}

func (a *App) wallpaperPromoter() *layerPromoter {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.wpPromoter
}

// wallpaperFit returns how a wallpaper is fitted to the screen: the way the
// settings say.
func (a *App) wallpaperFit() ui.Fit {
	switch a.config().Wallpaper.FillMode() {
	case settings.FillContain:
		return ui.Contain
	case settings.FillStretch:
		return ui.FillBox
	default:
		return ui.Cover
	}
}

// wallpaperView draws the current art, or a crossfade from the previous one.
// A moving wallpaper draws its newest frame: the transition covers it while
// it runs.
func (a *App) wallpaperView(c *ui.Context) {
	a.mu.RLock()
	cur, prev, live := a.wpCurrent, a.wpPrevious, a.wpLive
	kind, start, total := a.wpKind, a.wpStart, a.wpDuration
	a.mu.RUnlock()
	fit := a.wallpaperFit()

	if cur == nil {
		ui.Box(c).Fill().Background(ui.RGB(0, 0, 0))
		return
	}
	if prev == nil || start.IsZero() {
		fillPicture(c, targetBitmap(cur, live), fit)
		return
	}
	p := transitionProgress(time.Since(start), total)
	if p >= 1 {
		fillPicture(c, targetBitmap(cur, live), fit)
		return
	}
	transitionStack(c, prev, cur, live, kind, p, fit)
}

func (a *App) invalidateWallpapers() {
	a.mu.RLock()
	wins := make([]*mygo.Window, 0, len(a.wpWindows))
	for _, pw := range a.wpWindows {
		wins = append(wins, pw.win)
	}
	a.mu.RUnlock()
	for _, w := range wins {
		w.Invalidate()
	}
}

// choosePath switches to a wallpaper file and starts a transition. The file
// is read in the background: a large photo used to freeze the settings window
// until the decode finished, and a video's first frame takes even longer.
func (a *App) choosePath(path string) {
	a.mu.Lock()
	a.wpChooseSeq++
	seq := a.wpChooseSeq
	a.wpPendingPath = path
	a.mu.Unlock()

	a.setWallpaperStatus("正在加载壁纸…")
	// Mark the card at once. The desktop keeps the old wallpaper until the
	// new one is ready in device pixels: a 512-pixel thumbnail blown up to
	// the screen would show up blurry first and sharpen later.
	a.invalidateGalleries()
	// The wallpaper is prepared in device pixels, and the display is asked
	// for them on the main thread.
	var size image.Point
	mygo.RunOnMain(func() { size = wallpaperDeviceSize() })
	go func() {
		ctx := a.backgroundContext()
		prep, err := a.prepareWallpaper(ctx, path, size)
		mygo.RunOnMain(func() {
			a.mu.RLock()
			current := a.wpChooseSeq == seq
			a.mu.RUnlock()
			if !current {
				if prep != nil {
					stopPrepared(prep)
				}
				return
			}
			if err != nil {
				a.setWallpaperStatus(wallpaperErrorText(err))
				a.mu.Lock()
				a.wpPendingPath = ""
				a.mu.Unlock()
				a.invalidateGalleries()
				a.invalidateWallpapers()
				return
			}
			a.installWallpaper(prep, path)
			a.invalidateAll()
		})
	}()
}

// invalidateGalleries repaints both wallpaper galleries: the one in the
// settings window and the one in the dashboard.
func (a *App) invalidateGalleries() {
	a.invalidate(a.settingsWindow())
	a.mu.RLock()
	dash := a.dashboard.win
	a.mu.RUnlock()
	a.invalidate(dash)
}

// wallpaperSelected reports whether path is the current wallpaper or the one
// being loaded. The galleries mark it before the file is installed.
func (a *App) wallpaperSelected(path string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Wallpaper.Path == path || a.wpPendingPath == path
}

// stopPrepared closes a wallpaper that was never shown.
func stopPrepared(prep *preparedWallpaper) {
	if prep == nil {
		return
	}
	if prep.cancel != nil {
		prep.cancel()
	}
	if prep.source != nil {
		prep.source.Close()
	}
}

// wallpaperErrorText says what went wrong in a wallpaper file, in the words
// the user reads.
func wallpaperErrorText(err error) string {
	switch {
	case errors.Is(err, media.ErrNotFound):
		return "未找到 ffmpeg，无法播放视频壁纸"
	case errors.Is(err, io.EOF):
		return "无法读取这个文件"
	}
	if err != nil {
		logx.Warnf("lintel: 壁纸: %v", err)
	}
	return "无法读取这张壁纸"
}

// clearWallpaper removes the wallpaper and the gallery.
func (a *App) clearWallpaper() {
	a.updateSettings(func(s *settings.Settings) {
		// The rotation is a preference of the user and stays.
		rotate, interval := s.Wallpaper.Rotate, s.Wallpaper.RotateInterval
		s.Wallpaper = settings.Wallpaper{Rotate: rotate, RotateInterval: interval}
	})
	a.stopWallpaperFrames()
	a.mu.Lock()
	a.wpSeq++
	a.wpCurrent = nil
	a.wpPrevious = nil
	a.wpPendingPath = ""
	a.wpStart = time.Time{}
	a.wpGallery = nil
	a.wpRotateAt = time.Time{}
	a.wpRotateIndex = 0
	a.mu.Unlock()

	a.syncWallpaperWindows()
	a.refreshDark()
	a.applyThemeSource()
	a.invalidateAll()
	a.setWallpaperStatus("已清除壁纸")
}

// pickWallpaper asks for a wallpaper file through the system file chooser.
func (a *App) pickWallpaper() {
	parent := a.settingsWindow()
	a.setWallpaperStatus("正在选择壁纸…")
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: parent,
			Title:  "选择壁纸",
			Filters: []mygo.FileFilter{
				{
					Name: "支持的媒体",
					Extensions: []string{
						"png", "jpg", "jpeg", "webp", "bmp",
						"gif", "apng",
						"mp4", "mkv", "webm", "mov", "avi", "m4v",
						"tif", "tiff", "avif", "heic", "heif", "jxl", "ico",
					},
				},
				{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp"}},
				{Name: "动图", Extensions: []string{"gif", "apng"}},
				{Name: "视频", Extensions: []string{"mp4", "mkv", "webm", "mov", "avi", "m4v"}},
				{Name: "其它格式", Extensions: []string{"tif", "tiff", "avif", "heic", "heif", "jxl", "ico"}},
			},
		})
		if err != nil {
			a.setWallpaperStatus("无法打开文件选择器")
			mygo.RunOnMain(a.finishDashboardPick)
			return
		}
		if len(paths) == 0 {
			a.setWallpaperStatus("")
			mygo.RunOnMain(a.finishDashboardPick)
			return
		}
		mygo.RunOnMain(func() {
			a.choosePath(paths[0])
			a.finishDashboardPick()
		})
	}()
}

func (a *App) runWallpaperAnimation(seq uint64) {
	ctx := a.backgroundContext()
	a.mu.RLock()
	total := a.wpDuration
	a.mu.RUnlock()
	if total <= 0 {
		total = wallpaperTransition
	}
	deadline := time.Now().Add(total + 40*time.Millisecond)
	go func() {
		t := time.NewTicker(16 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if time.Now().After(deadline) {
					a.finishWallpaper(seq)
					return
				}
				a.invalidateWallpapers()
			}
		}
	}()
}

func (a *App) finishWallpaper(seq uint64) {
	a.mu.Lock()
	if a.wpSeq != seq {
		a.mu.Unlock()
		return
	}
	a.wpPrevious = nil
	a.wpStart = time.Time{}
	a.mu.Unlock()
	a.invalidateWallpapers()
}

func (a *App) backgroundContext() context.Context {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// extractSeed asks matugen for a color and rebuilds the theme when it arrives.
// Results from a superseded switch are ignored. The source is resolved in the
// background too, because extracting a built-in preset writes it to the cache
// first.
func (a *App) extractSeed(path string) {
	a.extractSeedSource(func() (string, error) { return path, nil })
}

// extractSeedSource runs one extraction whose image is resolved lazily, off
// the UI thread.
func (a *App) extractSeedSource(source func() (string, error)) {
	a.extractSeedCleanup(source, nil)
}

// extractSeedCleanup runs one extraction and, when the picture was a
// temporary file, removes it afterwards.
func (a *App) extractSeedCleanup(source func() (string, error), cleanup func(string)) {
	cfg := a.config()
	a.mu.Lock()
	a.wpSeedSeq++
	seq := a.wpSeedSeq
	a.mu.Unlock()

	a.setWallpaperStatus("正在从壁纸取色…")
	go func() {
		path, err := source()
		if cleanup != nil {
			defer cleanup(path)
		}
		if err != nil {
			a.mu.RLock()
			current := a.wpSeedSeq == seq
			a.mu.RUnlock()
			if current {
				a.setWallpaperStatus("无法准备壁纸")
			}
			return
		}
		ctx, cancel := context.WithTimeout(a.backgroundContext(), 8*time.Second)
		defer cancel()
		seed, err := matugen.Seed(ctx, path, string(cfg.Algorithm))

		a.mu.RLock()
		current := a.wpSeedSeq == seq
		a.mu.RUnlock()
		if !current {
			return
		}
		if err != nil {
			if errors.Is(err, matugen.ErrNotFound) {
				a.setWallpaperStatus("未找到 matugen，已使用预设颜色")
				return
			}
			logx.Warnf("lintel: matugen: %v", err)
			a.setWallpaperStatus("取色失败，已使用预设颜色")
			return
		}
		if !a.config().DynamicColor {
			return
		}
		a.updateSettings(func(s *settings.Settings) { s.Wallpaper.Seed = seed })
		a.refreshTheme()
		a.invalidateAll()
		a.setWallpaperStatus("已从壁纸取色")
	}()
}

// setDynamicColor selects matugen-driven colours or the saved static colour.
func (a *App) setDynamicColor(on bool) {
	a.updateSettings(func(s *settings.Settings) { s.DynamicColor = on })
	if !on {
		a.setWallpaperStatus("使用静态颜色")
		a.refreshTheme()
		a.invalidateAll()
		return
	}
	cfg := a.config()
	if cfg.Wallpaper.Seed == "" {
		seed := accentSeedHex(cfg.Accent)
		if cfg.Wallpaper.Preset != "" {
			if preset, ok := wallpaper.Lookup(cfg.Wallpaper.Preset); ok {
				seed = preset.Seed
			}
		}
		if !a.config().DynamicColor {
			return
		}
		a.updateSettings(func(s *settings.Settings) { s.Wallpaper.Seed = seed })
	}
	a.refreshTheme()
	a.invalidateAll()
	a.extractSeedForCurrent()
}

// setStaticColor picks a fixed seed colour and leaves dynamic extraction.
func (a *App) setStaticColor(hex string) {
	a.updateSettings(func(s *settings.Settings) {
		s.StaticColor = hex
		s.DynamicColor = false
	})
	a.setWallpaperStatus("使用静态颜色")
	a.refreshTheme()
	a.invalidateAll()
}

// setAlgorithm changes the matugen scheme and extracts again when dynamic
// color is on.
func (a *App) setAlgorithm(algo settings.Algorithm) {
	a.updateSettings(func(s *settings.Settings) { s.Algorithm = algo })
	if a.config().DynamicColor {
		a.extractSeedForCurrent()
		return
	}
	a.refreshTheme()
	a.invalidateAll()
}

// setThemeMode records manual or automatic theme switching. Automatic mode is
// a placeholder in this release.
func (a *App) setThemeMode(mode settings.ThemeMode) {
	a.updateSettings(func(s *settings.Settings) { s.ThemeMode = mode })
	a.refreshDark()
	a.applyThemeSource()
	a.invalidateAll()
}

func (a *App) extractSeedForCurrent() {
	if !a.config().DynamicColor {
		return
	}
	cfg := a.config()
	switch {
	case cfg.Wallpaper.Path != "":
		switch media.KindOf(cfg.Wallpaper.Path) {
		case media.KindAnimated, media.KindVideo, media.KindConvert:
			// matugen reads pictures: a moving or converted wallpaper gives
			// it its first frame, as when it was installed.
			a.seedFromPath(cfg.Wallpaper.Path)
		default:
			a.extractSeed(cfg.Wallpaper.Path)
		}
	case cfg.Wallpaper.Preset != "":
		if preset, ok := wallpaper.Lookup(cfg.Wallpaper.Preset); ok {
			a.extractSeedSource(preset.CacheFile)
		}
	default:
		a.setWallpaperStatus("当前没有壁纸")
	}
}

// scanGalleryLocked lists the directory of the current wallpaper. The caller
// holds a.mu or is on the view thread before publishing the result.
func (a *App) scanGalleryLocked() []string {
	path := a.cfg.Wallpaper.Path
	if path == "" {
		return nil
	}
	return sortGallery(media.Gallery(filepath.Dir(path)), a.cfg.Wallpaper.SortMode())
}

// sortGallery returns the files in display order. media.Gallery lists names
// ascending, so the descending mode is the same list reversed.
func sortGallery(paths []string, mode string) []string {
	out := append([]string(nil), paths...)
	sort.Strings(out)
	if mode == settings.SortNameDesc {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// gallery returns a copy of the current gallery.
func (a *App) gallery() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]string(nil), a.wpGallery...)
}

// galleryThumb returns a cached thumbnail and starts a background decode on
// the first request. Building the settings view must stay cheap: decoding a
// directory of 4K JPEGs on the view thread made opening settings feel hung.
//
// The decode goes through the shared pool, so that a directory of videos
// starts a couple of ffmpeg at a time and not one per file.
func (a *App) galleryThumb(path string) *ui.Bitmap {
	key := "path:" + path
	if b := a.cachedThumb(key); b != nil {
		return b
	}
	a.mu.Lock()
	if a.thumbPending[key] || a.thumbTried[key] {
		a.mu.Unlock()
		return nil
	}
	a.thumbPending[key] = true
	a.mu.Unlock()

	thumbs.submit(path, func() {
		art, err := wallpaperThumb(path)
		mygo.RunOnMain(func() {
			a.mu.Lock()
			delete(a.thumbPending, key)
			a.thumbTried[key] = true
			a.mu.Unlock()
			if err == nil && art != nil {
				a.storeThumb(key, art)
			}
			a.invalidate(a.settingsWindow())
			a.invalidate(a.dashboardWindow())
		})
	})
	return nil
}

// wallpaperThumb returns the small picture of a wallpaper file: a picture is
// scaled down, a moving one is shown by its first frame.
func wallpaperThumb(path string) (*ui.Bitmap, error) {
	if media.KindOf(path) == media.KindUnknown {
		return nil, errors.New("不支持的壁纸格式")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return media.Thumbnail(ctx, path, media.ThumbnailWidth)
}

// thumbWorkers is how many thumbnails are made at the same time. Making one
// may run an ffmpeg, and a directory of videos used to start one per file,
// which froze the whole interface.
const thumbWorkers = 2

// thumbJob is one thumbnail to make.
type thumbJob struct {
	path string
	run  func()
}

// thumbPool makes the thumbnails of the gallery, a few at a time. The queue
// holds the paths waiting, and a path already waiting is asked for only
// once: the gallery asks again every time it draws.
type thumbPool struct {
	mu     sync.Mutex
	cond   *sync.Cond
	queue  []thumbJob
	queued map[string]bool
}

// thumbs is the pool every thumbnail of the gallery goes through.
var thumbs = newThumbPool(thumbWorkers)

func newThumbPool(workers int) *thumbPool {
	p := &thumbPool{queued: make(map[string]bool)}
	p.cond = sync.NewCond(&p.mu)
	for i := 0; i < workers; i++ {
		go p.work()
	}
	return p
}

// submit asks for a job to be made. A path already waiting is ignored.
func (p *thumbPool) submit(path string, run func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.queued[path] {
		return
	}
	p.queued[path] = true
	p.queue = append(p.queue, thumbJob{path: path, run: run})
	p.cond.Signal()
}

// work makes the jobs of the queue, one after another.
func (p *thumbPool) work() {
	for {
		p.mu.Lock()
		for len(p.queue) == 0 {
			p.cond.Wait()
		}
		job := p.queue[0]
		p.queue = p.queue[1:]
		p.mu.Unlock()

		// A file that makes the decoder panic must not take a worker
		// away from the other files.
		func() {
			defer func() {
				if r := recover(); r != nil {
					logx.Warnf("lintel: 壁纸缩略图失败: %v", r)
				}
			}()
			job.run()
		}()

		p.mu.Lock()
		delete(p.queued, job.path)
		p.mu.Unlock()
	}
}

// pickTransitionLocked returns the transition for the next switch. The caller
// holds a.mu.
func (a *App) pickTransitionLocked() settings.Transition {
	return pickTransition(a.cfg.Motion.Included, rand.Int())
}

// currentArt returns the wallpaper currently shown, if any.
func (a *App) currentArt() *wallpaper.Art {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.wpCurrent
}

func (a *App) wallpaperSeed() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg.Wallpaper.Seed
}

func (a *App) wallpaperStatus() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.wpStatus
}

func (a *App) setWallpaperStatus(s string) {
	a.mu.Lock()
	changed := a.wpStatus != s
	a.wpStatus = s
	a.mu.Unlock()
	if !changed {
		return
	}
	if w := a.settingsWindow(); w != nil && w.IsVisible() {
		w.Invalidate()
	}
}
