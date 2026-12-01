package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// launcherState is the live state of the application launcher. The window is
// created once and hidden between uses, so the search handle and the icons
// survive across openings.
type launcherState struct {
	win     *mygo.Window
	open    bool
	query   string
	input   ui.Handle
	apps    []mygo.InstalledApp
	results []mygo.InstalledApp
	chosen  int
	loading bool
	failed  bool
	icons   map[string]*ui.Bitmap
	missed  map[string]bool
	scroll  ui.ScrollState

	cardW, cardH float32
	// cardX and cardY place the card inside the full-screen surface.
	cardX, cardY float32
	// scrollToChosen asks the next build to bring the chosen result into
	// view. It is set only when the choice or the filter changes, so the
	// user's own scrolling is never fought.
	scrollToChosen bool
	loadSeq        uint64
	// anim is the spring of the card.
	anim *popAnim
	// blur is the region currently set on the card surface.
	blur popBlur
}

// createLauncherWindow builds the hidden launcher surface. It is called once
// from Start; showing it only changes its bounds, layer and visibility.
func (a *App) createLauncherWindow() {
	a.mu.Lock()
	if a.launcher.win != nil {
		a.mu.Unlock()
		return
	}
	cfg := a.cfg
	a.mu.Unlock()

	bounds := a.displayBounds()
	win, card := launcherRect(bounds, cfg.Launcher)
	w := a.overlayHidden("lintel-launcher", win, a.launcherView)

	a.mu.Lock()
	a.launcher.win = w
	a.launcher.cardW = float32(card.W)
	a.launcher.cardH = float32(card.H)
	a.launcher.cardX = float32(card.X - bounds.X)
	a.launcher.cardY = float32(card.Y - bounds.Y)
	a.launcher.icons = make(map[string]*ui.Bitmap)
	a.launcher.missed = make(map[string]bool)
	a.mu.Unlock()

	w.OnBlur(func() {
		a.mu.RLock()
		open := a.launcher.open
		a.mu.RUnlock()
		if open {
			a.hideLauncher()
		}
	})
}

// launcherWindow returns the launcher window, if it has been created.
func (a *App) launcherWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.launcher.win
}

// showLauncher opens the launcher, resets its query and takes the keyboard.
func (a *App) showLauncher() {
	w := a.launcherWindow()
	if w == nil {
		return
	}
	a.clearEdgeDismiss()
	// The dashboard is keyboard-exclusive too; only one of the two overlay
	// cards may hold the keyboard at a time.
	a.hideDashboard()

	a.mu.Lock()
	a.launcher.open = true
	a.launcher.query = ""
	a.launcher.chosen = 0
	a.launcher.scroll.X, a.launcher.scroll.Y = 0, 0
	a.launcher.results = rankLauncherApps(a.launcher.apps, "")
	a.launcher.scrollToChosen = true
	input := a.launcher.input
	a.mu.Unlock()
	a.launcherAnim().open()

	a.layoutLauncher()
	w.Show()
	w.Focus()
	a.placeLauncherWindow()
	// The blur has to go on after Show: only then does the widget have a
	// Wayland surface the compositor can attach the effect to. The region
	// is part of the next commit, so the frosted card is there from the
	// first frame while the entrance animates the content inside it.
	if a.blurEnabled() {
		a.blurLauncher(true)
	}
	a.invalidate(w)
	// The search box can only take focus once the surface is mapped, so ask
	// again after showing it and once more after the next frame.
	input.Focus()
	w.Update(func() {
		input.Focus()
		a.invalidate(w)
	})
	a.loadLauncherApps()
}

// hideLauncher releases the keyboard and lets the card leave on its spring.
// The surface hides itself once the card has come to rest. It is safe to
// call when the launcher is already closed.
func (a *App) hideLauncher() {
	a.clearEdgeDismiss()
	w := a.launcherWindow()
	a.mu.Lock()
	open := a.launcher.open
	a.launcher.open = false
	a.mu.Unlock()
	if w == nil || !open {
		return
	}
	if p, err := wallpaperPromoter(); err == nil {
		mygo.RunOnMain(func() {
			p.setKeyboardMode(w.NativeHandle(), layerKeyboardNone)
		})
	}
	// Take the blur off before the card starts to shrink.
	mygo.RunOnMain(func() { a.launcher.blur.sync(w, false, 0, 0, 0, 0, 0) })
	a.launcherAnim().close()
	a.invalidate(w)
}

// hideLauncherWindow puts the launcher surface away once its card has left.
func (a *App) hideLauncherWindow() {
	w := a.launcherWindow()
	if w == nil {
		return
	}
	w.Update(func() {
		a.launcher.blur.sync(w, false, 0, 0, 0, 0, 0)
		w.Hide()
	})
}

// launcherAnim returns the spring of the launcher card.
func (a *App) launcherAnim() *popAnim {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.launcher.anim
}

// layoutLauncher applies the configured placement and size to the hidden or
// visible launcher window and re-applies its layer anchors.
func (a *App) layoutLauncher() {
	w := a.launcherWindow()
	if w == nil {
		return
	}
	cfg := a.config()
	bounds := a.displayBounds()
	win, card := launcherRect(bounds, cfg.Launcher)
	a.mu.Lock()
	a.launcher.cardW = float32(card.W)
	a.launcher.cardH = float32(card.H)
	a.launcher.cardX = float32(card.X - bounds.X)
	a.launcher.cardY = float32(card.Y - bounds.Y)
	a.mu.Unlock()
	a.setBounds(w, win)
	a.placeLauncherWindow()
}

// placeLauncherWindow moves the surface to the overlay layer and gives it the
// keyboard while it is open.
func (a *App) placeLauncherWindow() {
	w := a.launcherWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	win, _ := launcherRect(bounds, a.config().Launcher)
	a.mu.RLock()
	keyboard := int32(layerKeyboardNone)
	if a.launcher.open {
		keyboard = layerKeyboardExclusive
	}
	a.mu.RUnlock()
	mygo.RunOnMain(func() {
		if err := p.placeLauncher(w.NativeHandle(), mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, win, keyboard); err != nil {
			logx.Warnf("lintel: 启动器层级: %v", err)
		}
	})
}

// launcherRect computes the full-screen surface rectangle and the card
// rectangle inside it. The surface covers the output so a click anywhere
// outside the card can dismiss the launcher; the card sits at one of the
// nine anchors with a small edge gap.
func launcherRect(bounds shell.Rect, l settings.Launcher) (win, card shell.Rect) {
	gap := settings.DefaultLauncherEdgeGap

	cw := l.Width
	if cw <= 0 {
		cw = settings.DefaultLauncherWidth
	}
	ch := l.Height
	if ch <= 0 {
		ch = settings.DefaultLauncherHeight
	}

	// Keep a small margin for the shadow and some breathing room on a
	// screen that is smaller than the configured card.
	maxW := bounds.W - 2*gap
	if maxW > 0 && cw > maxW {
		cw = maxW
	}
	maxH := bounds.H - 2*gap
	if maxH > 0 && ch > maxH {
		ch = maxH
	}
	if cw < 1 {
		cw = 1
	}
	if ch < 1 {
		ch = 1
	}

	x := bounds.X + (bounds.W-cw)/2
	switch l.PositionMode() {
	case settings.LauncherTopLeft, settings.LauncherLeftCenter, settings.LauncherBottomLeft:
		x = bounds.X + gap
	case settings.LauncherTopRight, settings.LauncherRightCenter, settings.LauncherBottomRight:
		x = bounds.Right() - gap - cw
	}

	y := bounds.Y + (bounds.H-ch)/2
	switch l.PositionMode() {
	case settings.LauncherTopLeft, settings.LauncherTopCenter, settings.LauncherTopRight:
		y = bounds.Y + gap
	case settings.LauncherBottomLeft, settings.LauncherBottomCenter, settings.LauncherBottomRight:
		y = bounds.Bottom() - gap - ch
	}

	if x < bounds.X {
		x = bounds.X
	}
	if x+cw > bounds.Right() {
		x = bounds.Right() - cw
	}
	if y < bounds.Y {
		y = bounds.Y
	}
	if y+ch > bounds.Bottom() {
		y = bounds.Bottom() - ch
	}

	return bounds, shell.Rect{X: x, Y: y, W: cw, H: ch}
}

// rankLauncherApps filters apps by query and orders the matches: prefix
// matches first, then matches at a word start, then substrings, then in-order
// letters. The list keeps its name order within one rank.
func rankLauncherApps(apps []mygo.InstalledApp, query string) []mygo.InstalledApp {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return apps
	}
	type ranked struct {
		app  mygo.InstalledApp
		rank int
	}
	matches := make([]ranked, 0, len(apps))
	for _, app := range apps {
		name := strings.ToLower(app.Name)
		rank := -1
		switch {
		case strings.HasPrefix(name, q):
			rank = 0
		case atWordStart(name, q):
			rank = 1
		case strings.Contains(name, q):
			rank = 2
		case inOrder(name, q):
			rank = 3
		}
		if rank >= 0 {
			matches = append(matches, ranked{app: app, rank: rank})
		}
	}
	slices.SortStableFunc(matches, func(x, y ranked) int {
		return x.rank - y.rank
	})
	out := make([]mygo.InstalledApp, len(matches))
	for i, m := range matches {
		out[i] = m.app
	}
	return out
}

// atWordStart reports whether q starts a word of name.
func atWordStart(name, q string) bool {
	for i := 1; i < len(name); i++ {
		if name[i-1] == ' ' || name[i-1] == '-' || name[i-1] == '_' ||
			name[i-1] == '.' || name[i-1] == '/' {
			if strings.HasPrefix(name[i:], q) {
				return true
			}
		}
	}
	return false
}

// inOrder reports whether every rune of q appears in name in order.
func inOrder(name, q string) bool {
	qr := []rune(q)
	i := 0
	for _, r := range name {
		if i < len(qr) && r == qr[i] {
			i++
		}
	}
	return i == len(qr)
}

// refreshLauncherResults recomputes the filtered list and optionally resets
// the choice to the first result.
func (a *App) refreshLauncherResults(reset bool) {
	a.mu.Lock()
	a.launcher.results = rankLauncherApps(a.launcher.apps, a.launcher.query)
	if reset {
		a.launcher.chosen = 0
	}
	n := len(a.launcher.results)
	if n == 0 {
		a.launcher.chosen = 0
	} else if a.launcher.chosen >= n {
		a.launcher.chosen = n - 1
	}
	if a.launcher.chosen < 0 {
		a.launcher.chosen = 0
	}
	a.launcher.scrollToChosen = true
	a.mu.Unlock()
	a.invalidateLauncher()
}

// setLauncherQuery replaces the query and refilters from the first result.
func (a *App) setLauncherQuery(query string) {
	a.mu.Lock()
	a.launcher.query = query
	a.mu.Unlock()
	a.refreshLauncherResults(true)
}

// focusLauncherInput asks the search box for the keyboard.
func (a *App) focusLauncherInput() {
	a.mu.RLock()
	input := a.launcher.input
	a.mu.RUnlock()
	input.Focus()
}

// moveLauncherChoice moves the chosen result by delta, clamped to the list.
func (a *App) moveLauncherChoice(delta int) {
	a.mu.Lock()
	n := len(a.launcher.results)
	if n == 0 {
		a.mu.Unlock()
		return
	}
	next := a.launcher.chosen + delta
	if next < 0 {
		next = 0
	}
	if next >= n {
		next = n - 1
	}
	a.launcher.chosen = next
	a.launcher.scrollToChosen = true
	a.mu.Unlock()
	a.invalidateLauncher()
}

// launchChosen opens the keyboard-chosen application.
func (a *App) launchChosen() {
	a.mu.RLock()
	open := a.launcher.open
	chosen := a.launcher.chosen
	results := append([]mygo.InstalledApp(nil), a.launcher.results...)
	a.mu.RUnlock()
	if !open || chosen < 0 || chosen >= len(results) {
		return
	}
	a.launchLauncherApp(results[chosen])
}

// launchLauncherApp hides the surface first so the launched window takes the
// keyboard back, then asks the desktop to start the application.
func (a *App) launchLauncherApp(app mygo.InstalledApp) {
	a.hideLauncher()
	if err := launchApp(app); err != nil {
		logx.Warnf("lintel: 启动 %s: %v", app.Name, err)
	}
}

// launcherDeferred runs fn after the current build, so hiding or launching
// from a key handler never tears down the surface mid-frame.
func (a *App) launcherDeferred(fn func()) {
	if w := a.launcherWindow(); w != nil {
		w.Update(fn)
		return
	}
	fn()
}

// loadLauncherApps reads the desktop entries in the background. The old list
// stays visible while the new one loads.
func (a *App) loadLauncherApps() {
	a.mu.Lock()
	if a.launcher.loading {
		a.mu.Unlock()
		return
	}
	a.launcher.loading = true
	a.launcher.loadSeq++
	seq := a.launcher.loadSeq
	a.mu.Unlock()
	a.invalidateLauncher()

	go func() {
		apps, err := mygo.Shell.InstalledApps()
		if err != nil {
			logx.Warnf("lintel: 读取应用列表: %v", err)
		}
		mygo.RunOnMain(func() {
			a.mu.Lock()
			if a.launcher.loadSeq != seq {
				a.mu.Unlock()
				return
			}
			a.launcher.loading = false
			a.launcher.failed = err != nil
			if err == nil {
				a.launcher.apps = apps
			}
			a.launcher.results = rankLauncherApps(a.launcher.apps, a.launcher.query)
			if a.launcher.chosen >= len(a.launcher.results) {
				a.launcher.chosen = max(0, len(a.launcher.results)-1)
			}
			a.launcher.scrollToChosen = true
			a.mu.Unlock()
			a.invalidateLauncher()
		})
	}()
}

func (a *App) invalidateLauncher() {
	a.invalidate(a.launcherWindow())
}

// openLauncherSettings jumps from the launcher to its settings page.
func (a *App) openLauncherSettings() {
	a.hideLauncher()
	a.setSettingsPage(pageLauncher)
	a.showSettings()
}

// launcherIcon returns the cached icon bitmap for one app at size pixels. A
// missing or undecodable icon is remembered so it is looked up only once.
func (a *App) launcherIcon(app mygo.InstalledApp, size int) *ui.Bitmap {
	key := fmt.Sprintf("%s:%d", app.Path, size)
	a.mu.Lock()
	if a.launcher.icons == nil {
		a.launcher.icons = make(map[string]*ui.Bitmap)
	}
	if a.launcher.missed == nil {
		a.launcher.missed = make(map[string]bool)
	}
	if bmp, ok := a.launcher.icons[key]; ok {
		a.mu.Unlock()
		return bmp
	}
	if a.launcher.missed[key] {
		a.mu.Unlock()
		return nil
	}
	a.mu.Unlock()

	data, err := mygo.Shell.FileIcon(app.Path, size)
	if err != nil || len(data) == 0 {
		a.mu.Lock()
		a.launcher.missed[key] = true
		a.mu.Unlock()
		return nil
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		a.mu.Lock()
		a.launcher.missed[key] = true
		a.mu.Unlock()
		return nil
	}
	a.mu.Lock()
	a.launcher.icons[key] = bmp
	a.mu.Unlock()
	return bmp
}

// launcherIconPixels converts a DIP icon size to device pixels for the
// sharpest output across the connected displays.
func launcherIconPixels(size float32) int {
	scale := 1.0
	for _, d := range mygo.Screen.Displays() {
		if d.ScaleFactor > scale {
			scale = d.ScaleFactor
		}
	}
	px := int(float32(scale)*size + 0.5)
	if px < 16 {
		px = 16
	}
	if px > 512 {
		px = 512
	}
	return px
}

// launcherView builds the surface from a snapshot of the launcher state.
func (a *App) launcherView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	if c.Shortcut(0, ui.KeyEscape) {
		a.launcherDeferred(a.hideLauncher)
	}
	if c.Shortcut(0, ui.KeyDown) {
		a.moveLauncherChoice(1)
	}
	if c.Shortcut(0, ui.KeyUp) {
		a.moveLauncherChoice(-1)
	}
	if c.Shortcut(0, ui.KeyPageDown) {
		a.moveLauncherChoice(8)
	}
	if c.Shortcut(0, ui.KeyPageUp) {
		a.moveLauncherChoice(-8)
	}
	if c.Shortcut(0, ui.KeyEnter) {
		a.launcherDeferred(a.launchChosen)
	}

	a.mu.Lock()
	query := a.launcher.query
	results := append([]mygo.InstalledApp(nil), a.launcher.results...)
	chosen := a.launcher.chosen
	loading := a.launcher.loading
	failed := a.launcher.failed
	cardW, cardH := a.launcher.cardW, a.launcher.cardH
	cardX, cardY := a.launcher.cardX, a.launcher.cardY
	scrollTo := a.launcher.scrollToChosen
	a.launcher.scrollToChosen = false
	mode := a.cfg.Launcher.LayoutMode()
	columns := a.cfg.Launcher.Columns
	if columns <= 0 {
		columns = settings.DefaultLauncherColumns
	}
	searchTop := a.cfg.Launcher.SearchMode() == settings.LauncherTop
	borderWidth := a.cfg.Launcher.BorderWidth
	borderColor := a.cfg.Launcher.BorderColor
	shadowSize := a.cfg.Launcher.ShadowSize
	shadowColor := a.cfg.Launcher.ShadowColor
	opacity := a.cfg.Launcher.Opacity
	if opacity <= 0 {
		opacity = settings.DefaultLauncherOpacity
	}
	searchOpacity := a.cfg.Launcher.SearchOpacity
	if searchOpacity <= 0 {
		searchOpacity = settings.DefaultLauncherSearchOpacity
	}
	a.mu.Unlock()

	if cardW <= 0 {
		cardW = settings.DefaultLauncherWidth
	}
	if cardH <= 0 {
		cardH = settings.DefaultLauncherHeight
	}

	root := ui.Box(c).Fill()
	root = root.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerDown {
			return false
		}
		if ev.X >= cardX && ev.X <= cardX+cardW && ev.Y >= cardY && ev.Y <= cardY+cardH {
			return false
		}
		// While the card is leaving, the surface lets the press through
		// instead of taking it for itself.
		if a.launcherAnim().closing() {
			return false
		}
		a.launcherDeferred(a.hideLauncher)
		return true
	})
	root.Children(func() {
		spec := components.PopupSpec{
			Width:    cardW,
			Height:   cardH,
			Absolute: true,
			X:        cardX,
			Y:        cardY,
			Radius:   m3.ShapeXXXL,
			Padding:  16,
			Alpha:    a.blurAlpha(launcherAlpha(opacity)),
		}
		if borderWidth > 0 && borderColor != settings.ColorNone {
			color := colorRoleColor(th, borderColor)
			color.A = 255
			spec.BorderWidth = float32(borderWidth)
			spec.BorderColor = color
		}
		if shadowSize > 0 {
			// The shadow follows the colour role the user picked.
			spec.ShadowY = 8
			spec.ShadowBlur = float32(shadowSize)
			spec.ShadowColor = launcherShadowColor(th, shadowColor)
		}
		card := components.PopupCard(c, th, spec)
		a.noteEdgeHover(card.Hovered())
		card.Children(func() {
			col := ui.Column(c).FillWidth().FillHeight().Gap(12).Key(popAnimKey)
			progress, gone := a.launcherAnim().progress(col, th.Motion.Spatial)
			if gone {
				a.hideLauncherWindow()
			}
			if gone || a.launcherAnim().closing() {
				popPlace(card, progress)
			} else {
				popContent(col, progress)
			}
			col.Children(func() {
				if searchTop {
					a.launcherSearch(c, th, query, searchOpacity)
				}
				a.launcherHeader(c, th, len(results), query != "")
				a.launcherResults(c, th, results, chosen, mode, columns, loading, failed, scrollTo)
				if !searchTop {
					a.launcherSearch(c, th, query, searchOpacity)
				}
				a.launcherFooter(c, th)
			})
		})
	})
	return root
}

// launcherSearch is the capsule search box. It sits at the top or the bottom
// of the card, but binds to the same query either way.
func (a *App) launcherSearch(c *ui.Context, th *m3.Theme, query string, opacity float64) {
	focused := a.launcher.input.Focused(c)
	border := th.Scheme.OutlineVariant
	if focused {
		border = th.Scheme.Primary
	}
	box := ui.Box(c).
		FillWidth().
		Height(56).
		Radius(m3.ShapeFull).
		Background(m3.WithAlpha(th.Scheme.SurfaceContainerHighest, launcherAlpha(opacity))).
		Border(1, border).
		PaddingX(16).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Transition(th.ColorTransition())

	box.Children(func() {
		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
		row.Children(func() {
			icons.El(c, "search", 22, th.Scheme.OnSurfaceVariant)

			input := ui.TextInputBase(c, &a.launcher.query).
				Bind(&a.launcher.input).
				Grow(1).
				FontSize(20).
				Placeholder("搜索应用").
				Label("搜索应用").
				Background(ui.Transparent)
			input.OnSubmit(func() { a.launcherDeferred(a.launchChosen) })
			input.OnChange(func() { a.refreshLauncherResults(true) })

			if query != "" {
				m3.IconButtonSized(c, th, "close", "清除搜索", 32, 16, false, func() {
					a.setLauncherQuery("")
					a.focusLauncherInput()
				})
			}
		})
	})
}

// launcherHeader names the result list and opens the launcher's settings.
func (a *App) launcherHeader(c *ui.Context, th *m3.Theme, count int, filtered bool) {
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
	row.Children(func() {
		th.TextColor(c, "应用", m3.TitleMedium, th.Scheme.OnSurface).FontWeight(600)
		label := fmt.Sprintf("%d 个", count)
		if filtered {
			label = fmt.Sprintf("%d 个结果", count)
		}
		th.TextColor(c, label, m3.BodySmall, th.Scheme.OnSurfaceVariant)
		ui.Box(c).Grow(1)
		m3.IconButtonSized(c, th, "settings", "启动器设置", 36, 20, false, a.openLauncherSettings)
	})
}

// launcherResults is the scrollable grid or list of apps.
func (a *App) launcherResults(c *ui.Context, th *m3.Theme, apps []mygo.InstalledApp, chosen int, mode string, columns int, loading, failed, scrollTo bool) {
	if len(apps) == 0 {
		a.launcherEmpty(c, th, loading, failed)
		return
	}

	scroll := ui.Scroll(c).Grow(1).FillWidth()
	scroll = themedScroll(c, th, scroll).TrackScroll(&a.launcher.scroll)
	scroll.Children(func() {
		if mode == settings.LauncherList {
			col := ui.Column(c).FillWidth().Gap(2)
			col.Children(func() {
				for i, app := range apps {
					row := a.launcherListRow(c, th, app, i == chosen)
					if scrollTo && i == chosen {
						row = row.ScrollIntoView(ui.ScrollIntoViewOptions{
							Block:     ui.ScrollNearest,
							Animation: &th.Motion.Spatial,
						})
					}
				}
			})
			return
		}

		grid := ui.Grid(c).FillWidth().Columns(columns).Gap(8)
		grid.Children(func() {
			for i, app := range apps {
				tile := a.launcherGridTile(c, th, app, i == chosen)
				if scrollTo && i == chosen {
					tile = tile.ScrollIntoView(ui.ScrollIntoViewOptions{
						Block:     ui.ScrollNearest,
						Animation: &th.Motion.Spatial,
					})
				}
			}
		})
	})
}

// launcherEmpty draws the loading, failure and no-result states.
func (a *App) launcherEmpty(c *ui.Context, th *m3.Theme, loading, failed bool) {
	box := ui.Box(c).FillWidth().Grow(1).AlignItems(ui.Center).Justify(ui.Center)
	box.Children(func() {
		col := ui.Column(c).AlignItems(ui.Center).Gap(10)
		col.Children(func() {
			icons.El(c, "search", 32, th.Scheme.OnSurfaceVariant)
			text := "没有找到应用"
			switch {
			case loading:
				text = "正在读取应用…"
			case failed:
				text = "无法读取应用列表"
			}
			th.TextColor(c, text, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
		})
	})
}

// launcherGridTile is one app in the grid: icon over a two-line name.
func (a *App) launcherGridTile(c *ui.Context, th *m3.Theme, app mygo.InstalledApp, chosen bool) ui.Element {
	tile := ui.ButtonBase(c).
		FillWidth().
		Height(104).
		Radius(m3.ShapeL).
		Padding(8).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(app.Name)

	bg := ui.Transparent
	fg := th.Scheme.OnSurface
	if chosen {
		bg = th.Scheme.SecondaryContainer
		fg = th.Scheme.OnSecondaryContainer
	} else if tile.Hovered() {
		bg = m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover)
	}
	if tile.Pressed() {
		bg = m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StatePress)
	}
	tile = tile.Background(bg).Transition(th.ColorTransition())
	tile.OnClick(func() { a.launchLauncherApp(app) })

	tile.Children(func() {
		col := ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(8)
		col.Children(func() {
			a.launcherIconElement(c, th, app, 40)
			th.TextColor(c, app.Name, m3.LabelMedium, fg).
				TextAlign(ui.Center).
				MaxLines(2)
		})
	})
	return tile
}

// launcherListRow is one app in the list: icon, name and desktop ID.
func (a *App) launcherListRow(c *ui.Context, th *m3.Theme, app mygo.InstalledApp, chosen bool) ui.Element {
	row := ui.ButtonBase(c).
		FillWidth().
		Height(56).
		Radius(m3.ShapeFull).
		PaddingX(12).
		AlignItems(ui.Center).
		Label(app.Name)

	bg := ui.Transparent
	fg := th.Scheme.OnSurface
	if chosen {
		bg = th.Scheme.SecondaryContainer
		fg = th.Scheme.OnSecondaryContainer
	} else if row.Hovered() {
		bg = m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover)
	}
	if row.Pressed() {
		bg = m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StatePress)
	}
	row = row.Background(bg).Transition(th.ColorTransition())
	row.OnClick(func() { a.launchLauncherApp(app) })

	row.Children(func() {
		inner := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
		inner.Children(func() {
			a.launcherIconElement(c, th, app, 28)
			text := ui.Column(c).Grow(1).Gap(1)
			text.Children(func() {
				th.TextColor(c, app.Name, m3.BodyLarge, fg).SingleLine()
				th.TextColor(c, app.ID, m3.BodySmall, th.Scheme.OnSurfaceVariant).SingleLine()
			})
		})
	})
	return row
}

// launcherIconElement draws a real icon, or an initial avatar when the theme
// has none for the app.
func (a *App) launcherIconElement(c *ui.Context, th *m3.Theme, app mygo.InstalledApp, size float32) {
	if bmp := a.launcherIcon(app, launcherIconPixels(size)); bmp != nil {
		ui.Image(c, bmp).Size(size, size).Fit(ui.Contain)
		return
	}
	ui.Avatar(c, app.Name, nil).Size(size, size)
}

// launcherFooter lists the keyboard shortcuts.
func (a *App) launcherFooter(c *ui.Context, th *m3.Theme) {
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
	row.Children(func() {
		th.TextColor(c, "↑↓ 选择", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		th.TextColor(c, "Enter 打开", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		th.TextColor(c, "Esc 关闭", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		ui.Box(c).Grow(1)
		th.TextColor(c, "lintel", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
	})
}

// launcherPage is the settings page for the launcher.
var launcherPositionLabels = []string{
	"左上角", "顶部居中", "右上角",
	"左侧居中", "屏幕居中", "右侧居中",
	"左下角", "底部居中", "右下角",
}

var launcherPositionValues = []string{
	settings.LauncherTopLeft, settings.LauncherTopCenter, settings.LauncherTopRight,
	settings.LauncherLeftCenter, settings.LauncherCenter, settings.LauncherRightCenter,
	settings.LauncherBottomLeft, settings.LauncherBottomCenter, settings.LauncherBottomRight,
}

// launcherShadowColor resolves the colour role of the launcher shadow.
func launcherShadowColor(th *m3.Theme, role string) ui.Color {
	switch role {
	case settings.ColorNone:
		return ui.Transparent
	case settings.ColorAuto:
		return m3.WithAlpha(th.Scheme.Shadow, 80)
	}
	return m3.WithAlpha(colorRoleColor(th, role), 80)
}

func launcherPositionLabel(position string) string {
	for i, value := range launcherPositionValues {
		if value == position {
			return launcherPositionLabels[i]
		}
	}
	return launcherPositionLabels[4]
}

func launcherPositionValue(label string) string {
	for i, value := range launcherPositionLabels {
		if value == label {
			return launcherPositionValues[i]
		}
	}
	return settings.LauncherCenter
}

// launcherAlpha turns the opacity of the launcher card into an alpha byte.
func launcherAlpha(value float64) uint8 {
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}
	return uint8(value*255 + 0.5)
}

// launcherPage draws the settings of the application launcher: where it
// appears, how it looks and where its search box sits.
func (a *App) launcherPage(c *ui.Context, th *m3.Theme) {
	cfg := a.config()
	l := cfg.Launcher

	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "desktop", "位置与布局")

			a.settingSelect(c, th, "launcher/position", "出现位置",
				launcherPositionLabels, launcherPositionLabel(l.PositionMode()),
				func(label string) {
					a.updateSettings(func(s *settings.Settings) {
						s.Launcher.Position = launcherPositionValue(label)
					})
					a.layoutLauncher()
					a.invalidate(a.settingsWindow())
				})

			modes := []string{"网格", "列表"}
			modeIndex := 0
			if l.LayoutMode() == settings.LauncherList {
				modeIndex = 1
			}
			if next := components.SettingSegment(c, th, "布局模式", modes, modeIndex, components.RowWideWidth); next != modeIndex {
				mode := settings.LauncherGrid
				if next == 1 {
					mode = settings.LauncherList
				}
				a.updateSettings(func(s *settings.Settings) { s.Launcher.Mode = mode })
				a.layoutLauncher()
				a.invalidate(a.settingsWindow())
			}

			if l.LayoutMode() == settings.LauncherGrid {
				a.settingSlider(c, th, "launcher/columns", "网格列数",
					float64(l.Columns), float64(settings.MinLauncherColumns),
					float64(settings.MaxLauncherColumns), 1, func(value float64) {
						a.updateSettings(func(s *settings.Settings) { s.Launcher.Columns = int(value) })
						a.layoutLauncher()
					}, func(value float64) string { return fmt.Sprintf("%.0f 列", value) })
			}

			a.settingSlider(c, th, "launcher/width", "卡片宽度",
				float64(l.Width), float64(settings.MinLauncherWidth),
				float64(settings.MaxLauncherWidth), float64(settings.LauncherSizeStep),
				func(value float64) {
					a.updateSettings(func(s *settings.Settings) { s.Launcher.Width = int(value) })
					a.layoutLauncher()
				}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })

			a.settingSlider(c, th, "launcher/height", "卡片高度",
				float64(l.Height), float64(settings.MinLauncherHeight),
				float64(settings.MaxLauncherHeight), float64(settings.LauncherSizeStep),
				func(value float64) {
					a.updateSettings(func(s *settings.Settings) { s.Launcher.Height = int(value) })
					a.layoutLauncher()
				}, func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })
		})
	})

	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "palette", "边框与阴影")

			a.settingSlider(c, th, "launcher/border", "边框粗细",
				float64(l.BorderWidth), 0, float64(settings.MaxLauncherBorderWidth), 1,
				func(value float64) {
					a.updateSettings(func(s *settings.Settings) { s.Launcher.BorderWidth = int(value) })
					a.invalidateLauncher()
				}, func(value float64) string {
					if value == 0 {
						return "无"
					}
					return fmt.Sprintf("%.0f DIP", value)
				})

			a.settingSelect(c, th, "launcher/border-color", "边框颜色",
				colorRoleLabels, colorRoleLabel(l.BorderColor),
				func(label string) {
					a.updateSettings(func(s *settings.Settings) {
						s.Launcher.BorderColor = colorRoleValue(label)
					})
					a.invalidateLauncher()
				})

			a.settingSlider(c, th, "launcher/shadow", "阴影大小",
				float64(l.ShadowSize), 0, float64(settings.MaxLauncherShadowSize),
				float64(settings.LauncherShadowStep), func(value float64) {
					a.updateSettings(func(s *settings.Settings) { s.Launcher.ShadowSize = int(value) })
					a.invalidateLauncher()
				}, func(value float64) string {
					if value == 0 {
						return "无"
					}
					return fmt.Sprintf("%.0f DIP", value)
				})

			a.settingSelect(c, th, "launcher/shadow-color", "阴影颜色",
				colorRoleLabels, colorRoleLabel(l.ShadowColor),
				func(label string) {
					a.updateSettings(func(s *settings.Settings) {
						s.Launcher.ShadowColor = colorRoleValue(label)
					})
					a.invalidateLauncher()
				})
		})
	})

	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "palette", "背景")

			a.settingSlider(c, th, "launcher/opacity", "背景不透明度",
				l.Opacity, settings.MinLauncherOpacity, settings.MaxLauncherOpacity,
				0.01, func(value float64) {
					a.updateSettings(func(s *settings.Settings) { s.Launcher.Opacity = value })
					a.invalidateLauncher()
				}, func(value float64) string { return fmt.Sprintf("%.0f%%", value*100) })
		})
	})

	m3.Card(c, th, func() {
		col := ui.Column(c).FillWidth().Gap(12)
		col.Children(func() {
			components.SettingSection(c, th, "search", "搜索框")

			searches := []string{"上方", "下方"}
			searchIndex := 0
			if l.SearchMode() == settings.LauncherBottom {
				searchIndex = 1
			}
			if next := components.SettingSegment(c, th, "搜索框位置", searches, searchIndex, components.RowWideWidth); next != searchIndex {
				search := settings.LauncherTop
				if next == 1 {
					search = settings.LauncherBottom
				}
				a.updateSettings(func(s *settings.Settings) { s.Launcher.Search = search })
				a.layoutLauncher()
				a.invalidate(a.settingsWindow())
			}

			a.settingSlider(c, th, "launcher/search-opacity", "搜索框不透明度",
				l.SearchOpacity, settings.MinLauncherSearchOpacity, settings.MaxLauncherSearchOpacity,
				0.01, func(value float64) {
					a.updateSettings(func(s *settings.Settings) { s.Launcher.SearchOpacity = value })
					a.invalidateLauncher()
				}, func(value float64) string { return fmt.Sprintf("%.0f%%", value*100) })
		})
	})
}
