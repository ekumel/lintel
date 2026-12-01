// Package app wires lintel's bar layer surfaces and settings window to niri
// and the desktop probes. Views are pure builders over snapshots; every side
// effect lives in an action method here.
package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/clipboard"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/matugen"
	"github.com/ekumel/lintel/internal/media"
	"github.com/ekumel/lintel/internal/niri"
	"github.com/ekumel/lintel/internal/player"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
	"github.com/ekumel/lintel/internal/system"
	"github.com/ekumel/lintel/internal/wallpaper"
)

// barWindow is one persistent taskbar layer surface.
type barWindow struct {
	id   string
	win  *mygo.Window
	side shell.BarSide
	// rect is the whole layer surface, bar the band the widgets live in.
	// They differ when the bar draws a shadow: the surface keeps a room for
	// it on the side that faces the desktop.
	rect shell.Rect
	bar  shell.Rect
	// inset is the distance the bar keeps from the screen edges it does
	// not touch.
	inset int
	// hidden marks a bar that the auto-hide mode took off screen.
	hidden bool
	// surface identifies the drawn bar inside the window, so the blur can
	// follow the compact surface instead of the whole bar band.
	surface ui.Handle
	// blurRect is the surface's committed rectangle in window DIPs, and
	// blurSet says it has been measured at least once.
	blurRect  shell.Rect
	blurSet   bool
	blurTried bool
	// widgetHandles identify each widget inside the bar so a popup can
	// follow the widget's real box instead of its section.
	widgetHandles map[string]*ui.Handle
}

// App owns the bar windows, the settings window, the two background clients
// and the small amount of shared UI state.
type App struct {
	mu sync.RWMutex

	cfg        settings.Settings
	cfgDirty   bool
	theme      *m3.Theme
	accentDots map[settings.Accent]ui.Color
	dark       bool
	now        time.Time
	version    string
	// matugenKey is the seed/mode/scheme key of the last template run. It
	// dedupes palette rebuilds that do not change the source color.
	matugenKey string
	// matugenMu serialises template runs so the newest request is the last
	// one to write; matugenSeq identifies that request.
	matugenMu  sync.Mutex
	matugenSeq uint64

	bars        map[string]*barWindow
	settingsWin *mygo.Window
	page        settingsPage
	railOpen    bool
	colorOpen   bool

	started          bool
	pendingSettings  bool
	pendingLauncher  bool
	pendingDashboard bool
	launcher         launcherState
	dashboard        dashboardState
	// playback is the MPRIS client behind the dashboard's media page. It
	// stays nil when the session bus cannot be reached.
	playback      *player.Client
	clockPop      clockPopState
	controlPop    controlPopState
	osd           osdState
	edge          edgeState
	notifications notifState
	// notifCancel stops the notification daemon.
	notifCancel context.CancelFunc
	// clipboard is the floating history panel, clipboardMgr the Wayland
	// history module, and clipboardServer its Unix socket.
	clipboard       clipboardState
	clipboardMgr    *clipboard.Manager
	clipboardServer *clipboard.Server
	// pendingClipboard asks Start to open the panel once the window exists.
	pendingClipboard bool
	// osdWatchKey is the watcher configuration the running goroutines were
	// started for, and osdWatcherCancel stops them.
	osdWatchKey      string
	osdWatcherCancel context.CancelFunc
	caffeineOK       bool
	caffeine         bool
	caffeineProc     *exec.Cmd
	caffeineCancel   context.CancelFunc
	// widgetBar and widgetID mark the widget instance whose settings
	// the settings window shows.
	widgetBar string
	widgetID  string

	barAddOpen    map[string]*bool
	barDeleteID   string
	barDeleteTill time.Time

	// barRenameOpen and barRenameDraft hold the rename popover of every bar.
	// The draft must outlive the build, because MyGo binds it to the input.
	barRenameOpen  map[string]*bool
	barRenameDraft map[string]*string

	// selectedBar is the bar the settings pages edit.
	selectedBar string

	// barSliders and barSelects hold the live value of every slider and
	// drop-down of the bars pages. The values must outlive the build that
	// created them, because MyGo binds them to the widget.
	barSliders     map[string]*float64
	barSliderSaved map[string]float64
	barSelects     map[string]*string
	barSelectSaved map[string]string
	barSelectOpen  map[string]*bool

	niri         *niri.Client
	system       *system.System
	volumeMu     sync.Mutex
	brightnessMu sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc

	powerUntil time.Time

	wpPromoter   *layerPromoter
	wpWindows    map[int64]*wallpaperWindow
	wpCurrent    *wallpaper.Art
	wpPrevious   *ui.Bitmap
	wpLive       *ui.Bitmap
	wpSource     media.Source
	wpCancel     context.CancelFunc
	wpKind       settings.Transition
	wpStart      time.Time
	wpSeq        uint64
	wpChooseSeq  uint64
	wpSeedSeq    uint64
	wpStatus     string
	wpThumbs     map[string]*ui.Bitmap
	wpGallery    []string
	thumbPending map[string]bool
	thumbTried   map[string]bool

	// wpRotateAt is when the wallpaper rotation turns over, and
	// wpRotateIndex the place in the gallery it comes from.
	wpRotateAt    time.Time
	wpRotateIndex int
	wpDuration    time.Duration

	// wpPendingPath is the wallpaper the user just picked, before it is
	// installed, so the gallery can mark its card right away.
	wpPendingPath string

	// corners holds one rounded-corner mask per output, keyed by display
	// ID. They are overlay surfaces that ignore the mouse.
	corners map[int64]*cornerWindow

	// settingsScroll and galleryScroll are the two scroll areas of the
	// settings window. Until they lapse, the view keeps their bars shown.
	settingsScroll ui.ScrollState
	galleryScroll  ui.ScrollState
	galleryWatch   galleryWatch
	// settingsReturnY is the bar-page scroll offset to restore when the
	// widget detail page closes.
	settingsReturnY     float32
	settingsReturnValid bool
	settingsBarUntil    time.Time
	galleryBarUntil     time.Time
	settingsBarHover    bool
	galleryBarHover     bool

	// fontFamilies is loaded once from fontconfig and kept so the
	// appearance page does not run fc-list on every frame.
	fontFamilies []string
	fontsLoaded  bool
	// iconThemes lists the icon themes found in the XDG data directories.
	iconThemes []iconTheme
}

// New loads the saved settings and returns an app. The version is shown in
// the settings window.
func New(version string) *App {
	cfg, err := settings.Load()
	if err != nil {
		logx.Warnf("lintel: %v", err)
	}
	a := &App{
		cfg:            cfg,
		dark:           cfg.Theme != settings.ThemeLight,
		now:            time.Now(),
		version:        version,
		railOpen:       true,
		bars:           make(map[string]*barWindow),
		barAddOpen:     make(map[string]*bool),
		barRenameOpen:  make(map[string]*bool),
		barRenameDraft: make(map[string]*string),
		thumbPending:   make(map[string]bool),
		thumbTried:     make(map[string]bool),
	}
	// Every floating card has a spring of its own.
	a.dashboard.anim = &popAnim{}
	a.clockPop.anim = &popAnim{}
	a.controlPop.anim = &popAnim{}
	a.launcher.anim = &popAnim{}
	a.clipboard.anim = &popAnim{}
	a.refreshTheme()
	a.configureMotion()
	// A file from an older build was migrated in memory: write it back once
	// so the next start does not migrate again.
	if cfg.Migrated() {
		a.cfgDirty = true
	}
	return a
}

// Start is called from mygo.App.WhenReady. It loads the wallpaper and creates
// one overlay surface per configured bar, then starts niri IPC, system probes
// and the one-second clock.
func (a *App) Start() {
	a.applyThemeSource()

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.ctx, a.cancel = ctx, cancel
	a.mu.Unlock()

	// Load the wallpaper before the first bar paints so automatic mode can
	// already use its brightness.
	a.startWallpaper()

	a.mu.Lock()
	a.now = time.Now()
	a.mu.Unlock()

	a.loadAppearance()
	a.syncBars()
	a.createLauncherWindow()
	a.createDashboardWindow()
	a.createClipboardWindow()
	a.createClockPopWindow()
	a.createControlPopWindow()
	a.createOSDWindow()
	a.createToastWindows()
	a.syncEdgeStrips()
	a.syncScreenCorners()
	if _, err := exec.LookPath("systemd-inhibit"); err == nil {
		a.caffeineOK = true
	}

	nc := niri.New()
	nc.OnChange(func() {
		a.invalidateBars()
		go func() { mygo.RunOnMain(func() { a.osdWorkspaceChanged() }) }()
	})
	a.mu.Lock()
	a.niri = nc
	a.mu.Unlock()
	nc.Start(ctx)

	sys := system.New()
	sys.OnChange(func() {
		a.invalidateBars()
		a.invalidate(a.clockPopWindow())
		a.invalidate(a.controlPopWindow())
	})
	a.mu.Lock()
	a.system = sys
	a.mu.Unlock()
	sys.Start(ctx)

	go a.startPlayback(ctx)

	go a.tick(ctx)
	go a.watchScrollbars(ctx)
	a.reconfigureOSD()
	a.reconfigureNotifications()
	a.reconfigureClipboard()

	mygo.Screen.OnDisplaysChanged(func() { a.reflow() })

	a.mu.Lock()
	a.started = true
	show := a.pendingSettings || len(a.cfg.Bars) == 0
	showLauncher := a.pendingLauncher
	showDashboard := a.pendingDashboard
	showClipboard := a.pendingClipboard
	a.pendingSettings = false
	a.pendingLauncher = false
	a.pendingDashboard = false
	a.pendingClipboard = false
	a.mu.Unlock()
	if show {
		a.showSettings()
	}
	if showLauncher {
		a.showLauncher()
	}
	if showDashboard {
		a.showDashboard()
	}
	if showClipboard {
		a.showClipboard()
	}
}

// Stop releases background work. mygo owns actual window teardown.
func (a *App) Stop() {
	a.mu.Lock()
	cancel := a.cancel
	playback := a.playback
	watchCancel := a.osdWatcherCancel
	a.osdWatcherCancel = nil
	notifCancel := a.notifCancel
	a.notifCancel = nil
	clipboardServer := a.clipboardServer
	a.clipboardServer = nil
	clipboardMgr := a.clipboardMgr
	a.clipboardMgr = nil
	timer := a.osd.timer
	a.osd.timer = nil
	a.osd.open = false
	a.playback = nil
	a.mu.Unlock()
	if playback != nil {
		_ = playback.Close()
	}
	if watchCancel != nil {
		watchCancel()
	}
	if notifCancel != nil {
		notifCancel()
	}
	if clipboardServer != nil {
		clipboardServer.Close()
	}
	if clipboardMgr != nil {
		clipboardMgr.Close()
	}
	if timer != nil {
		timer.Stop()
	}
	if cancel != nil {
		cancel()
	}
}

func (a *App) overlay(title string, r shell.Rect, view func(*ui.Context) ui.Element) *mygo.Window {
	return a.overlayWindow(title, r, view, false)
}

// overlayHidden is overlay for a surface that is created ahead of its first
// show, as the launcher is.
func (a *App) overlayHidden(title string, r shell.Rect, view func(*ui.Context) ui.Element) *mygo.Window {
	return a.overlayWindow(title, r, view, true)
}

func (a *App) overlayWindow(title string, r shell.Rect, view func(*ui.Context) ui.Element, hidden bool) *mygo.Window {
	return mygo.NewWindow(mygo.WindowOptions{
		Hidden:          hidden,
		Title:           title,
		Width:           r.W,
		Height:          r.H,
		X:               r.X,
		Y:               r.Y,
		Frameless:       true,
		Transparent:     true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableClose:    true,
		DisableShadow:   true,
		Content: ui.View(func(c *ui.Context) {
			c.Root().Children(func() {
				view(c)
			})
			// SetTheme resets the root to the theme background, so make it
			// transparent only after the view has applied its palette.
			c.Root().Background(ui.Transparent)
		}),
	})
}

// scrollbarPoll is how often the settings scroll areas are read, and
// scrollbarHold is how long a bar stays visible after the last scroll.
const (
	scrollbarPoll = 80 * time.Millisecond
	scrollbarHold = 1200 * time.Millisecond
)

// watchScrollbars keeps the settings scroll bars visible for a moment after
// the user scrolls. MyGo shows them on hover and while dragging; this only
// extends that to "just scrolled", then lets the native behaviour take over.
func (a *App) watchScrollbars(ctx context.Context) {
	t := time.NewTicker(scrollbarPoll)
	defer t.Stop()
	var lastSettings, lastGallery float32
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			mygo.RunOnMain(func() {
				if !a.settingsVisible() {
					lastSettings, lastGallery = 0, 0
					return
				}
				settingsY, galleryY := a.settingsScroll.Y, a.galleryScroll.Y
				movedSettings := absFloat(settingsY-lastSettings) > 0.5
				movedGallery := absFloat(galleryY-lastGallery) > 0.5
				lastSettings, lastGallery = settingsY, galleryY
				now := time.Now()
				a.mu.Lock()
				settingsWasShown := !a.settingsBarUntil.IsZero()
				galleryWasShown := !a.galleryBarUntil.IsZero()
				if movedSettings {
					a.settingsBarUntil = now.Add(scrollbarHold)
				}
				if movedGallery {
					a.galleryBarUntil = now.Add(scrollbarHold)
				}
				settingsExpired := !a.settingsBarUntil.IsZero() && !now.Before(a.settingsBarUntil)
				galleryExpired := !a.galleryBarUntil.IsZero() && !now.Before(a.galleryBarUntil)
				if settingsExpired {
					a.settingsBarUntil = time.Time{}
				}
				if galleryExpired {
					a.galleryBarUntil = time.Time{}
				}
				a.mu.Unlock()
				showSettings := movedSettings && !settingsWasShown
				showGallery := movedGallery && !galleryWasShown
				if showSettings || showGallery || settingsExpired || galleryExpired {
					a.invalidate(a.settingsWindow())
				}
			})
		}
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// scrollbarHeld reports whether one of the settings scroll areas scrolled
// recently, so the view keeps its bar shown.
func (a *App) settingsScrollbarHeld() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return !a.settingsBarUntil.IsZero()
}

func (a *App) galleryScrollbarHeld() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return !a.galleryBarUntil.IsZero()
}

// noteScrollbarHover records whether the pointer is on the scroll bar's edge
// strip, rebuilding the settings window when that changes. The native bar is
// only enabled on that edge, so a pointer that comes near it must repaint the
// view to make the bar appear.
func (a *App) noteScrollbarHover(gallery, near bool) {
	a.mu.Lock()
	changed := false
	if gallery {
		changed = a.galleryBarHover != near
		a.galleryBarHover = near
	} else {
		changed = a.settingsBarHover != near
		a.settingsBarHover = near
	}
	a.mu.Unlock()
	if changed {
		a.invalidate(a.settingsWindow())
	}
}

func (a *App) tick(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			a.mu.Lock()
			a.now = now
			if !a.powerUntil.IsZero() && now.After(a.powerUntil) {
				a.powerUntil = time.Time{}
			}
			clearedDelete := false
			if a.barDeleteID != "" && !a.barDeleteTill.IsZero() && now.After(a.barDeleteTill) {
				a.barDeleteID = ""
				a.barDeleteTill = time.Time{}
				clearedDelete = true
			}
			a.mu.Unlock()
			a.flushSettings()
			a.updateBarVisibility()
			a.invalidateBars()
			// The popup of a clock widget shows the time, so it ticks too.
			if w := a.clockPopWindow(); w != nil && w.IsVisible() {
				a.invalidate(w)
			}
			if w := a.controlPopWindow(); w != nil && w.IsVisible() {
				a.invalidate(w)
			}
			// The dashboard shows the clock and, on its media page, the
			// player position.
			if w := a.dashboardWindow(); w != nil && w.IsVisible() {
				a.invalidate(w)
				a.refreshMedia()
			}
			// The wallpaper rotation turns over on the second.
			a.rotateWallpaper(now)
			// The settings window is redrawn every second, so a popover
			// that was dismissed by a press outside of it disappears.
			if w := a.settingsWindow(); w != nil && w.IsVisible() {
				a.invalidate(w)
			}
			if clearedDelete {
				a.invalidate(a.settingsWindow())
			}
		}
	}
}

func (a *App) reflow() {
	a.syncWallpaperWindows()
	a.syncScreenCorners()
	if d := mygo.Screen.PrimaryDisplay(); d.Bounds.Width <= 0 || d.Bounds.Height <= 0 {
		return
	}
	a.syncBars()
	a.layoutLauncher()
	a.layoutDashboard()
	a.syncEdgeStrips()
	if a.osd.open {
		a.placeOSD()
	}
	if a.notifications.centerOpen {
		a.placeNotificationCenter(true)
	}
	a.syncToasts()
	a.invalidateAll()
}

// displayBounds is the full primary output, not the work area: layer-shell
// exclusive zones for top and bottom bars would otherwise shrink the area the
// bars are laid out in, moving them off their own edge.
func (a *App) displayBounds() shell.Rect {
	bounds := shell.Rect{X: 0, Y: 0, W: 2560, H: 1440}
	if d := mygo.Screen.PrimaryDisplay(); d.Bounds.Width > 0 && d.Bounds.Height > 0 {
		bounds = shell.Rect{
			X: d.Bounds.X,
			Y: d.Bounds.Y,
			W: d.Bounds.Width,
			H: d.Bounds.Height,
		}
	}
	return bounds
}

// syncBars reconciles the configured bars with the live layer surfaces. A
// removed bar is closed, a new one is created, and an existing one keeps its
// window while its bounds change.
func (a *App) syncBars() {
	a.mu.RLock()
	configured := append([]settings.Bar(nil), a.cfg.Bars...)
	old := make(map[string]*barWindow, len(a.bars))
	for id, bw := range a.bars {
		old[id] = bw
	}
	a.mu.RUnlock()

	specs := make([]shell.BarSpec, 0, len(configured))
	sideByID := make(map[string]shell.BarSide, len(configured))
	barByID := make(map[string]settings.Bar, len(configured))
	for _, b := range configured {
		if !b.IsEnabled() {
			// A disabled bar keeps its place in the list but is not on
			// screen.
			continue
		}
		side := barSide(b.Position)
		specs = append(specs, shell.BarSpec{
			ID:        b.ID,
			Side:      side,
			Thickness: b.BarWidth(),
			Offset:    b.Offset,
			Stretch:   b.LayoutMode() == settings.LayoutStretch,
		})
		sideByID[b.ID] = side
		barByID[b.ID] = b
	}
	bounds := a.displayBounds()
	layouts := shell.BarsFor(bounds, specs)

	next := make(map[string]*barWindow, len(layouts))
	for _, layout := range layouts {
		bar := barByID[layout.ID]
		winRect := barWindowRect(layout.Rect, layout.Side, bar.ShadowSize)
		if bw := old[layout.ID]; bw != nil {
			bw.side = sideByID[layout.ID]
			bw.rect = winRect
			bw.bar = layout.Rect
			bw.inset = layout.EdgeInset
			a.setBounds(bw.win, winRect)
			a.placeBar(bw, bounds)
			next[layout.ID] = bw
			delete(old, layout.ID)
			continue
		}
		id := layout.ID
		bw := &barWindow{
			id:    id,
			side:  sideByID[id],
			rect:  winRect,
			bar:   layout.Rect,
			inset: layout.EdgeInset,
		}
		bw.win = a.overlay("lintel-bar-"+id, winRect, func(c *ui.Context) ui.Element {
			return a.barView(c, bw)
		})
		a.placeBar(bw, bounds)
		next[id] = bw
	}
	for _, bw := range old {
		blurForget(bw.win.NativeHandle())
		bw.win.Hide()
		bw.win.Close()
	}
	a.mu.Lock()
	a.bars = next
	a.mu.Unlock()
	a.updateBarVisibility()
}

func barSide(p settings.BarPosition) shell.BarSide {
	switch p {
	case settings.BarTop:
		return shell.SideTop
	case settings.BarBottom:
		return shell.SideBottom
	case settings.BarRight:
		return shell.SideRight
	default:
		return shell.SideLeft
	}
}

func (a *App) invalidateBars() {
	a.mu.RLock()
	windows := make([]*mygo.Window, 0, len(a.bars))
	for _, bw := range a.bars {
		windows = append(windows, bw.win)
	}
	a.mu.RUnlock()
	for _, w := range windows {
		a.invalidate(w)
	}
}

// placeBar promotes a bar window to its layer and anchors it to its edge.
// It is called after creation and after every bounds change, because MyGo's
// SetBounds resets the anchor to top-left.
func (a *App) placeBar(bw *barWindow, bounds shell.Rect) {
	if bw == nil || bw.win == nil {
		return
	}
	// The layer surface may have moved: the measured surface lives in the
	// old window geometry until the next build measures it again.
	bw.blurSet = false
	bw.blurTried = false
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	win, rect, side := bw.win, bw.bar, bw.side
	layer := a.barLayer(bw.id)
	exclusive := int32(0)
	if bar, ok := a.barConfig(bw.id); ok && bar.ReservesSpace() {
		// Reserve up to the outer edge of the outermost bar on this side.
		// A side with two 64 DIP bars therefore keeps 128 DIP of work area,
		// and left/right bars stop covering maximized windows as well.
		switch side {
		case shell.SideTop:
			exclusive = int32(rect.Bottom() - bounds.Y)
		case shell.SideBottom:
			exclusive = int32(bounds.Bottom() - rect.Y)
		case shell.SideLeft:
			exclusive = int32(rect.Right() - bounds.X)
		case shell.SideRight:
			exclusive = int32(bounds.Right() - rect.X)
		}
		if exclusive < 0 {
			exclusive = 0
		}
	}
	mygo.RunOnMain(func() {
		if err := p.placeBar(win.NativeHandle(), mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, rect, side, layer, exclusive, bw.inset); err != nil {
			logx.Warnf("lintel: 条栏层级: %v", err)
		}
	})
	a.blurBar(bw)
}

// barLayer resolves the layer of one bar: the top layer, the overlay layer,
// or the automatic choice, which sits on the overlay layer while the
// settings window is open and on the top layer otherwise.
func (a *App) barLayer(id string) int32 {
	bar, ok := a.barConfig(id)
	if !ok {
		return layerTop
	}
	switch bar.LayerMode() {
	case settings.LayerOverlay:
		return layerOverlay
	case settings.LayerAuto:
		if a.settingsVisible() {
			return layerOverlay
		}
		return layerTop
	default:
		return layerTop
	}
}

// barConfig returns the stored configuration of one bar.
func (a *App) barConfig(id string) (settings.Bar, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, b := range a.cfg.Bars {
		if b.ID == id {
			return b, true
		}
	}
	return settings.Bar{}, false
}

// shadowRoom is the space a bar window keeps for its shadow, on the side
// that faces the desktop. It follows the size of the shadow, so a bigger
// shadow is not cut off by the surface.
func shadowRoom(size int) int {
	if size <= 0 {
		return 0
	}
	return size + 4
}

// barWindowRect grows the bar band by the shadow room, so the shadow has
// room to fall without being cut off by the surface.
func barWindowRect(rect shell.Rect, side shell.BarSide, shadowSize int) shell.Rect {
	room := shadowRoom(shadowSize)
	if room == 0 {
		return rect
	}
	switch side {
	case shell.SideTop:
		return shell.Rect{X: rect.X, Y: rect.Y, W: rect.W, H: rect.H + room}
	case shell.SideBottom:
		return shell.Rect{X: rect.X, Y: rect.Y - room, W: rect.W, H: rect.H + room}
	case shell.SideLeft:
		return shell.Rect{X: rect.X, Y: rect.Y, W: rect.W + room, H: rect.H}
	default:
		return shell.Rect{X: rect.X - room, Y: rect.Y, W: rect.W + room, H: rect.H}
	}
}

// updateBarVisibility applies the smart auto-hide: a bar in that mode hides
// while the focused workspace holds windows, and comes back when the
// workspace is empty.
func (a *App) updateBarVisibility() {
	snap := a.niriSnapshot()
	busy := false
	if focused, ok := snap.FocusedWorkspace(); ok {
		busy = snap.WindowCount(focused.ID) > 0
	}
	a.mu.RLock()
	bars := make(map[string]*barWindow, len(a.bars))
	for id, bw := range a.bars {
		bars[id] = bw
	}
	a.mu.RUnlock()

	for id, bw := range bars {
		bar, ok := a.barConfig(id)
		if !ok {
			continue
		}
		want := bar.AutoHideMode() == settings.AutoHideSmart && busy
		if bw.hidden == want {
			continue
		}
		bw.hidden = want
		if want {
			// Take the blur off before the surface leaves: a hidden layer
			// surface must not keep a background effect alive.
			a.blurWindowCorners(bw.win, false, 0, 0, 0, 0, 0, 0, 0, 0)
			bw.win.Hide()
		} else {
			bw.win.Show()
			a.blurBar(bw)
		}
	}
}

func (a *App) setBounds(w *mygo.Window, r shell.Rect) {
	if w == nil {
		return
	}
	w.SetBounds(mygo.Rectangle{X: r.X, Y: r.Y, Width: r.W, Height: r.H})
}

func (a *App) invalidate(w *mygo.Window) {
	if w != nil {
		w.Invalidate()
	}
}

func (a *App) invalidateAll() {
	a.mu.RLock()
	windows := make([]*mygo.Window, 0, len(a.bars)+1)
	for _, bw := range a.bars {
		windows = append(windows, bw.win)
	}
	if a.settingsWin != nil {
		windows = append(windows, a.settingsWin)
	}
	if a.launcher.win != nil {
		windows = append(windows, a.launcher.win)
	}
	if a.dashboard.win != nil {
		windows = append(windows, a.dashboard.win)
	}
	if a.clockPop.win != nil {
		windows = append(windows, a.clockPop.win)
	}
	if a.controlPop.win != nil {
		windows = append(windows, a.controlPop.win)
	}
	if a.osd.win != nil {
		windows = append(windows, a.osd.win)
	}
	if a.notifications.center != nil {
		windows = append(windows, a.notifications.center)
	}
	for _, w := range a.notifications.toasts {
		if w != nil {
			windows = append(windows, w)
		}
	}
	a.mu.RUnlock()
	for _, w := range windows {
		a.invalidate(w)
	}
}

// m3Theme returns the cached design theme. It is rebuilt only when the
// appearance or the accent changes, never once per frame.
func (a *App) m3Theme() *m3.Theme {
	a.mu.RLock()
	th := a.theme
	a.mu.RUnlock()
	if th != nil {
		return th
	}
	a.refreshTheme()
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.theme
}

func (a *App) refreshTheme() {
	a.mu.Lock()
	cfg := a.cfg
	seedHex := accentSeedHex(cfg.Accent)
	if cfg.StaticColor != "" {
		seedHex = cfg.StaticColor
	}
	if cfg.DynamicColor && cfg.Wallpaper.Seed != "" {
		seedHex = cfg.Wallpaper.Seed
	}
	seed := ui.Hex(seedHex)
	scale := float64(cfg.Appearance.FontScale) / 100
	if scale <= 0 {
		scale = 1
	}
	variant, ok := m3.ParseVariant(string(cfg.Algorithm))
	if !ok {
		variant = m3.VariantTonalSpot
	}
	a.theme = m3.New(m3.Config{
		Seed:    seed,
		Dark:    a.dark,
		Font:    cfg.Appearance.FontFamilyOr(),
		Scale:   scale,
		Variant: variant,
		Motion:  motionConfig(cfg.MotionUI),
		Icons:   icons.Set{},
	})
	dots := make(map[settings.Accent]ui.Color, len(accentPresets))
	for _, choice := range accentPresets {
		dots[choice] = m3.NewSchemeVariant(accentSeed(choice), a.dark, variant).Primary
	}
	a.accentDots = dots
	// Run the user's matugen templates only when the source color, scheme or
	// mode actually changes. Font scale and screen radius also rebuild the
	// theme, but must not rewrite the user's templates.
	key := fmt.Sprintf("%s|%s|%t", seedHex, cfg.Algorithm, a.dark)
	runTemplates := cfg.Appearance.MatugenTemplates && key != a.matugenKey
	dark := a.dark
	var seq uint64
	if runTemplates {
		a.matugenKey = key
		a.matugenSeq++
		seq = a.matugenSeq
	}
	a.mu.Unlock()
	if runTemplates {
		go a.runMatugenTemplates(seedHex, string(cfg.Algorithm), dark, seq)
	}
}

// runMatugenTemplates renders the user's templates in the background. A
// missing matugen or a broken template never affects lintel's own palette.
// Runs are serialised and stale requests are dropped before they start, so
// the newest palette is the last one written.
func (a *App) runMatugenTemplates(hex, scheme string, dark bool, seq uint64) {
	a.matugenMu.Lock()
	defer a.matugenMu.Unlock()
	a.mu.RLock()
	current := a.matugenSeq
	enabled := a.cfg.Appearance.MatugenTemplates
	a.mu.RUnlock()
	if seq != current || !enabled {
		return
	}

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if err := matugen.ApplyColor(ctx, hex, scheme, dark); err != nil {
		if errors.Is(err, matugen.ErrNotFound) {
			return
		}
		logx.Warnf("lintel: matugen templates: %v", err)
	}
}

// accentDot returns the primary role of a preset in the current mode. It is
// precomputed with the theme so the settings page does not generate four
// schemes per frame.
func (a *App) accentDot(choice settings.Accent) ui.Color {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if c, ok := a.accentDots[choice]; ok {
		return c
	}
	return a.theme.Scheme.Primary
}

var accentPresets = []settings.Accent{
	settings.AccentRose,
	settings.AccentLavender,
	settings.AccentPeach,
	settings.AccentMint,
}

func accentSeed(accent settings.Accent) ui.Color {
	return ui.Hex(accentSeedHex(accent))
}

// accentSeedHex is the preset as a setting value, so a scheme can be saved
// and rebuilt without a ui.Color round trip.
func accentSeedHex(accent settings.Accent) string {
	switch accent {
	case settings.AccentLavender:
		return "#7a6bd4"
	case settings.AccentPeach:
		return "#d97a55"
	case settings.AccentMint:
		return "#3f9e82"
	default:
		return "#b0486b"
	}
}

func (a *App) clockNow() time.Time {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.now
}

func (a *App) niriSnapshot() niri.Snapshot {
	a.mu.RLock()
	client := a.niri
	a.mu.RUnlock()
	if client == nil {
		return niri.Snapshot{}
	}
	return client.Snapshot()
}

func (a *App) systemSnapshot() system.Snapshot {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys == nil {
		return system.Snapshot{}
	}
	return sys.Snapshot()
}

func (a *App) focusWorkspace(idx int) {
	if idx <= 0 {
		return
	}
	a.mu.RLock()
	client := a.niri
	a.mu.RUnlock()
	if client != nil {
		go func() {
			if err := client.FocusWorkspace(idx); err != nil {
				logx.Warnf("lintel: focus workspace: %v", err)
			}
		}()
	}
}

func (a *App) overview() {
	a.niriAction("toggle overview", func(c *niri.Client) error { return c.ToggleOverview() })
}

// stepWorkspace switches to the workspace above (-1) or below (+1) the
// focused one. niri resolves the neighbour itself, so empty workspaces and
// the ends of the column need no special case here.
func (a *App) stepWorkspace(delta int) {
	action := "focus-workspace-down"
	if delta < 0 {
		action = "focus-workspace-up"
	}
	a.niriAction(action, func(c *niri.Client) error {
		if delta < 0 {
			return c.FocusWorkspaceUp()
		}
		return c.FocusWorkspaceDown()
	})
}

func (a *App) screenshot() {
	a.niriAction("screenshot", func(c *niri.Client) error { return c.Screenshot() })
}

func (a *App) niriAction(what string, fn func(*niri.Client) error) {
	a.mu.RLock()
	client := a.niri
	a.mu.RUnlock()
	if client == nil {
		return
	}
	go func() {
		if err := fn(client); err != nil {
			logx.Warnf("lintel: %s: %v", what, err)
		}
	}()
}

func (a *App) lockSession() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "loginctl", "lock-session").Run(); err != nil {
			logx.Warnf("lintel: lock session: %v", err)
		}
	}()
}

func (a *App) toggleWifi() {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys != nil {
		go sys.ToggleWifi()
	}
}

// adjustVolume moves the default sink volume by delta percent. The lock
// serialises quick wheel steps so each one sees the previous result.
func (a *App) adjustVolume(delta int) {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys == nil {
		return
	}
	go func() {
		a.volumeMu.Lock()
		defer a.volumeMu.Unlock()
		sys.SetVolume(sys.Snapshot().Audio.Volume + delta)
	}()
}

func (a *App) toggleMute() {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys != nil {
		go sys.ToggleMute()
	}
}

func (a *App) toggleBluetooth() {
	a.mu.RLock()
	sys := a.system
	a.mu.RUnlock()
	if sys != nil {
		go sys.ToggleBluetooth()
	}
}

func (a *App) armed() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return !a.powerUntil.IsZero() && time.Now().Before(a.powerUntil)
}

func (a *App) power() {
	a.mu.Lock()
	if !a.powerUntil.IsZero() && time.Now().Before(a.powerUntil) {
		a.powerUntil = time.Time{}
		a.mu.Unlock()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := exec.CommandContext(ctx, "systemctl", "poweroff").Run(); err != nil {
				logx.Warnf("lintel: power off: %v", err)
			}
		}()
		return
	}
	a.powerUntil = time.Now().Add(4 * time.Second)
	a.mu.Unlock()
	a.invalidateBars()
}
