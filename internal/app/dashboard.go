package app

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/niri"
	"github.com/ekumel/lintel/internal/player"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
	"github.com/ekumel/lintel/internal/system"
)

// dashboardPage is one tab of the dashboard card.
type dashboardPage int

const (
	dashOverview dashboardPage = iota
	dashMedia
	dashWallpaper
)

var dashboardTabLabels = []string{"概览", "媒体", "壁纸"}

var dashboardTabIcons = []string{"overview", "video", "image"}

// dashboardArtMax caps the size of a cover file read from disk.
const dashboardArtMax = 4 << 20

// dashboardState is everything the dashboard card draws from.
type dashboardState struct {
	win  *mygo.Window
	open bool
	page dashboardPage
	// card is the position and size of the card inside the surface, in
	// surface coordinates.
	cardX, cardY, cardW, cardH float32
	// calYear and calMonth are the month the calendar shows.
	calYear  int
	calMonth time.Month
	// media is the last reading of the MPRIS player.
	media    player.State
	mediaErr string
	// mediaArt is the decoded cover; mediaArtURL and mediaArtFail remember
	// what was already decoded and what could not be, so the cover is read
	// once per track.
	mediaArt     *ui.Bitmap
	mediaArtURL  string
	mediaArtFail string
	// sortOpen and sortValue belong to the wallpaper sort dropdown.
	sortOpen  bool
	sortValue string
	// galleryScroll keeps the position of the wallpaper gallery.
	galleryScroll ui.ScrollState
	// locatePending asks the next wallpaper page build to bring the current
	// wallpaper into view.
	locatePending bool
	// pickReturn reopens the dashboard after the file dialog closes.
	pickReturn bool
	anim       *popAnim
	blur       popBlur
}

// createDashboardWindow builds the hidden dashboard surface. Like the
// launcher it is a full-output surface with the card positioned inside it.
func (a *App) createDashboardWindow() {
	a.mu.Lock()
	if a.dashboard.win != nil {
		a.mu.Unlock()
		return
	}
	cfg := a.cfg
	a.mu.Unlock()

	bounds := a.displayBounds()
	win, card := dashboardRect(bounds, cfg.Dashboard)
	w := a.overlayHidden("lintel-dashboard", win, a.dashboardView)

	a.mu.Lock()
	a.dashboard.win = w
	a.dashboard.cardW = float32(card.W)
	a.dashboard.cardH = float32(card.H)
	a.dashboard.cardX = float32(card.X - bounds.X)
	a.dashboard.cardY = float32(card.Y - bounds.Y)
	if a.dashboard.calYear == 0 {
		now := a.now
		if now.IsZero() {
			now = time.Now()
		}
		a.dashboard.calYear, a.dashboard.calMonth = now.Year(), now.Month()
	}
	a.mu.Unlock()

	w.OnBlur(func() {
		a.mu.RLock()
		open := a.dashboard.open
		a.mu.RUnlock()
		if open {
			a.hideDashboard()
		}
	})
}

// dashboardWindow returns the dashboard surface, if it has been created.
func (a *App) dashboardWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.dashboard.win
}

// dashboardAnim returns the spring of the dashboard card.
func (a *App) dashboardAnim() *popAnim {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.dashboard.anim
}

// showDashboard opens the card on its overview page and takes the keyboard.
func (a *App) showDashboard() {
	a.showDashboardAt(dashOverview)
}

// showDashboardAt opens the card on one page. The launcher and the popups
// release the keyboard first: two exclusive surfaces cannot share it.
func (a *App) showDashboardAt(page dashboardPage) {
	w := a.dashboardWindow()
	if w == nil {
		return
	}
	a.clearEdgeDismiss()
	a.hideLauncher()
	a.hideControlPop()
	a.hideClockPop()

	now := a.clockNow()
	a.mu.Lock()
	a.dashboard.open = true
	a.dashboard.page = page
	if now.IsZero() {
		now = time.Now()
	}
	a.dashboard.calYear, a.dashboard.calMonth = now.Year(), now.Month()
	a.dashboard.galleryScroll.X, a.dashboard.galleryScroll.Y = 0, 0
	a.dashboard.locatePending = false
	a.mu.Unlock()
	a.dashboardAnim().open()

	a.layoutDashboard()
	w.Show()
	w.Focus()
	a.placeDashboardWindow()
	// The blur has to go on after Show: only then does the widget have a
	// Wayland surface the compositor can attach the effect to. The region
	// is part of the next commit, so the frosted card is there from the
	// first frame while the entrance animates the content inside it.
	if a.blurEnabled() {
		a.blurDashboard(true)
	}
	a.invalidate(w)
	if page == dashMedia {
		a.refreshMedia()
	}
}

// hideDashboard releases the keyboard and lets the card leave on its spring.
// The surface hides itself once the card has come to rest.
func (a *App) hideDashboard() {
	a.clearEdgeDismiss()
	w := a.dashboardWindow()
	a.mu.Lock()
	open := a.dashboard.open
	a.dashboard.open = false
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
	mygo.RunOnMain(func() { a.dashboard.blur.sync(w, false, 0, 0, 0, 0, 0) })
	a.dashboardAnim().close()
	a.invalidate(w)
}

// hideDashboardWindow puts the surface away once its card has left.
func (a *App) hideDashboardWindow() {
	w := a.dashboardWindow()
	if w == nil {
		return
	}
	w.Update(func() {
		a.dashboard.blur.sync(w, false, 0, 0, 0, 0, 0)
		w.Hide()
	})
}

// layoutDashboard applies the configured size to the surface and re-applies
// its layer anchors.
func (a *App) layoutDashboard() {
	w := a.dashboardWindow()
	if w == nil {
		return
	}
	cfg := a.config()
	bounds := a.displayBounds()
	win, card := dashboardRect(bounds, cfg.Dashboard)
	a.mu.Lock()
	a.dashboard.cardW = float32(card.W)
	a.dashboard.cardH = float32(card.H)
	a.dashboard.cardX = float32(card.X - bounds.X)
	a.dashboard.cardY = float32(card.Y - bounds.Y)
	a.mu.Unlock()
	a.setBounds(w, win)
	a.placeDashboardWindow()
}

// placeDashboardWindow moves the surface to the overlay layer and gives it
// the keyboard while it is open.
func (a *App) placeDashboardWindow() {
	w := a.dashboardWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	win, _ := dashboardRect(bounds, a.config().Dashboard)
	a.mu.RLock()
	keyboard := int32(layerKeyboardNone)
	if a.dashboard.open {
		keyboard = layerKeyboardExclusive
	}
	a.mu.RUnlock()
	mygo.RunOnMain(func() {
		if err := p.placeOverlay(w.NativeHandle(), "lintel-dashboard", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, win, keyboard); err != nil {
			logx.Warnf("lintel: 仪表盘层级: %v", err)
		}
	})
}

// dashboardRect computes the full-screen surface and the card at the top
// centre of the output.
func dashboardRect(bounds shell.Rect, d settings.Dashboard) (win, card shell.Rect) {
	gap := settings.DefaultDashboardEdgeGap

	cw := d.Width
	if cw <= 0 {
		cw = settings.DefaultDashboardWidth
	}
	ch := d.Height
	if ch <= 0 {
		ch = settings.DefaultDashboardHeight
	}
	if maxW := bounds.W - 2*gap; maxW > 0 && cw > maxW {
		cw = maxW
	}
	if maxH := bounds.H - 2*gap; maxH > 0 && ch > maxH {
		ch = maxH
	}
	if cw < 1 {
		cw = 1
	}
	if ch < 1 {
		ch = 1
	}

	x := bounds.X + (bounds.W-cw)/2
	y := bounds.Y + gap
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

// dashboardAlpha turns the configured opacity into an alpha byte.
func dashboardAlpha(value float64) uint8 {
	if value <= 0 {
		value = settings.DefaultDashboardOpacity
	}
	if value > 1 {
		value = 1
	}
	return uint8(value*255 + 0.5)
}

// dashboardForegroundAlpha turns the configured foreground opacity into an
// alpha byte. Unlike the card background, a zero value means the default
// foreground, which is fully opaque.
func dashboardForegroundAlpha(value float64) uint8 {
	if value <= 0 {
		value = settings.DefaultDashboardForegroundOpacity
	}
	if value > 1 {
		value = 1
	}
	return uint8(value*255 + 0.5)
}

// dashboardShadowColor resolves the shadow colour role of the card.
func dashboardShadowColor(th *m3.Theme, role string) ui.Color {
	switch role {
	case settings.ColorNone:
		return ui.Transparent
	case settings.ColorAuto:
		return m3.WithAlpha(th.Scheme.Shadow, 80)
	}
	return m3.WithAlpha(colorRoleColor(th, role), 80)
}

// setDashboardPage switches the tab and starts the media reading when the
// media tab comes into view.
func (a *App) setDashboardPage(page dashboardPage) {
	a.mu.Lock()
	if a.dashboard.page == page {
		a.mu.Unlock()
		return
	}
	a.dashboard.page = page
	a.dashboard.sortOpen = false
	a.mu.Unlock()
	a.invalidateDashboard()
	if page == dashMedia {
		a.refreshMedia()
	}
}

func (a *App) invalidateDashboard() {
	a.invalidate(a.dashboardWindow())
}

// shiftDashboardMonth moves the calendar by delta months.
func (a *App) shiftDashboardMonth(delta int) {
	a.mu.Lock()
	year, month := a.dashboard.calYear, a.dashboard.calMonth
	if year == 0 {
		year, month = a.now.Year(), a.now.Month()
	}
	t := time.Date(year, month, 1, 0, 0, 0, 0, time.Local).AddDate(0, delta, 0)
	a.dashboard.calYear, a.dashboard.calMonth = t.Year(), t.Month()
	a.mu.Unlock()
	a.invalidateDashboard()
}

// refreshMedia reads the current player. It runs only while the media
// page is on screen: the position is the one value MPRIS does not signal,
// so the card follows it from here.
func (a *App) refreshMedia() {
	a.mu.RLock()
	open, page := a.dashboard.open, a.dashboard.page
	client := a.playback
	a.mu.RUnlock()
	if !open || page != dashMedia {
		return
	}
	if client == nil {
		a.mu.Lock()
		a.dashboard.mediaErr = "无法连接会话总线，媒体不可用"
		a.mu.Unlock()
		a.invalidateDashboard()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.backgroundContext(), player.Timeout)
		err := client.Refresh(ctx)
		cancel()
		state := client.State()
		mygo.RunOnMain(func() { a.applyMedia(state, err) })
	}()
}

// startPlayback connects to the session bus and follows the players. A
// missing bus is reported on the card, not fatal.
func (a *App) startPlayback(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	client, err := player.Dial(ctx, func() {
		mygo.RunOnMain(func() { a.mediaChanged() })
	})
	if err != nil {
		logx.Warnf("lintel: 媒体: %v", err)
		a.mu.Lock()
		a.dashboard.mediaErr = "无法连接会话总线，媒体不可用"
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	a.playback = client
	a.mu.Unlock()
	state := client.State()
	mygo.RunOnMain(func() { a.applyMedia(state, nil) })
}

// mediaChanged copies the client's latest snapshot into the card.
func (a *App) mediaChanged() {
	a.mu.RLock()
	client := a.playback
	a.mu.RUnlock()
	if client == nil {
		return
	}
	a.applyMedia(client.State(), nil)
}

// applyMedia stores a snapshot, starts reading a new cover, and repaints.
func (a *App) applyMedia(state player.State, err error) {
	a.mu.Lock()
	if err != nil {
		a.dashboard.mediaErr = "无法读取媒体信息"
	} else {
		a.dashboard.mediaErr = ""
	}
	a.dashboard.media = state
	url := state.ArtURL
	needArt := url != "" && url != a.dashboard.mediaArtURL && url != a.dashboard.mediaArtFail
	if url == "" {
		a.dashboard.mediaArt = nil
		a.dashboard.mediaArtURL = ""
	}
	a.mu.Unlock()
	a.invalidateDashboard()
	if needArt {
		a.loadCover(url)
	}
}

// loadCover decodes a cover in the background and keeps it when the player
// still shows the same track.
func (a *App) loadCover(url string) {
	go func() {
		art := loadMediaArt(url)
		mygo.RunOnMain(func() {
			a.mu.Lock()
			if a.dashboard.media.ArtURL != url {
				a.mu.Unlock()
				return
			}
			a.dashboard.mediaArtURL = url
			if art != nil {
				a.dashboard.mediaArt = art
				a.dashboard.mediaArtFail = ""
			} else {
				a.dashboard.mediaArt = nil
				a.dashboard.mediaArtFail = url
			}
			a.mu.Unlock()
			a.invalidateDashboard()
		})
	}()
}

// dashboardControl sends one player command and refreshes the card.
func (a *App) dashboardControl(action player.Action) {
	a.mu.RLock()
	client := a.playback
	a.mu.RUnlock()
	if client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.backgroundContext(), player.Timeout)
		err := client.Control(ctx, action)
		if err != nil {
			logx.Warnf("lintel: 媒体控制: %v", err)
		} else {
			_ = client.Refresh(ctx)
		}
		cancel()
		state := client.State()
		mygo.RunOnMain(func() { a.applyMedia(state, nil) })
	}()
}

// loadMediaArt decodes a cover file. MPRIS gives a file URL on most players
// and a local path on some, so both are accepted.
func loadMediaArt(artURL string) *ui.Bitmap {
	path := artURL
	if strings.HasPrefix(path, "file://") {
		u, err := url.Parse(path)
		if err != nil {
			return nil
		}
		path = u.Path
	}
	if !filepath.IsAbs(path) {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > dashboardArtMax {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmapScaled(data, 256)
	if err != nil {
		return nil
	}
	return bmp
}

// pickWallpaperFromDashboard asks for a wallpaper through the portal. The
// dashboard leaves first: its exclusive keyboard would cover the dialog.
func (a *App) pickWallpaperFromDashboard() {
	a.mu.Lock()
	a.dashboard.pickReturn = true
	a.mu.Unlock()
	a.hideDashboard()
	a.pickWallpaper()
}

// finishDashboardPick reopens the dashboard on its wallpaper page once the
// file dialog is gone. It must run on the main thread.
func (a *App) finishDashboardPick() {
	a.mu.Lock()
	want := a.dashboard.pickReturn
	a.dashboard.pickReturn = false
	a.mu.Unlock()
	if want {
		a.showDashboardAt(dashWallpaper)
	}
}

// dashboardUser is the account name shown on the user card.
func dashboardUser() string {
	for _, key := range []string{"USER", "LOGNAME"} {
		if name := os.Getenv(key); name != "" {
			return name
		}
	}
	return "用户"
}

// dashboardInitial is the letter of the avatar circle.
func dashboardInitial(name string) string {
	runes := []rune(name)
	if len(runes) == 0 {
		return "?"
	}
	return strings.ToUpper(string(runes[0]))
}

// dashboardView builds the card from a snapshot of the dashboard state.
func (a *App) dashboardView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	if c.Shortcut(0, ui.KeyEscape) {
		a.dashboardDeferred(a.hideDashboard)
	}

	cfg := a.config()
	a.mu.Lock()
	page := a.dashboard.page
	cardW, cardH := a.dashboard.cardW, a.dashboard.cardH
	cardX, cardY := a.dashboard.cardX, a.dashboard.cardY
	media := a.dashboard.media
	mediaErr := a.dashboard.mediaErr
	art := a.dashboard.mediaArt
	a.mu.Unlock()

	if cardW <= 0 {
		cardW = settings.DefaultDashboardWidth
	}
	if cardH <= 0 {
		cardH = settings.DefaultDashboardHeight
	}
	opacity := cfg.Dashboard.Opacity
	if opacity <= 0 {
		opacity = settings.DefaultDashboardOpacity
	}

	root := ui.Box(c).Fill()
	root = root.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerDown {
			return false
		}
		if ev.X >= cardX && ev.X <= cardX+cardW && ev.Y >= cardY && ev.Y <= cardY+cardH {
			return false
		}
		if a.dashboardAnim().closing() {
			return false
		}
		a.dashboardDeferred(a.hideDashboard)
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
			Alpha:    a.blurAlpha(dashboardAlpha(opacity)),
		}
		if cfg.Dashboard.BorderWidth > 0 && cfg.Dashboard.BorderColor != settings.ColorNone {
			color := colorRoleColor(th, cfg.Dashboard.BorderColor)
			color.A = 255
			spec.BorderWidth = float32(cfg.Dashboard.BorderWidth)
			spec.BorderColor = color
		}
		if cfg.Dashboard.ShadowSize > 0 {
			spec.ShadowY = 8
			spec.ShadowBlur = float32(cfg.Dashboard.ShadowSize)
			spec.ShadowColor = dashboardShadowColor(th, cfg.Dashboard.ShadowColor)
		}
		card := components.PopupCard(c, th, spec)
		a.noteEdgeHover(card.Hovered())
		card.Children(func() {
			col := ui.Column(c).FillWidth().FillHeight().Gap(12).Key(popAnimKey)
			progress, gone := a.dashboardAnim().progress(col, th.Motion.Spatial)
			if gone {
				a.hideDashboardWindow()
			}
			if gone || a.dashboardAnim().closing() {
				popPlace(card, progress)
			} else {
				popContent(col, progress)
			}
			col.Children(func() {
				a.dashboardTabs(c, th, page)
				content := ui.Box(c).Key(int(page)).FillWidth().Grow(1).Clip().
					Transition(th.PageTransitionScaled(a.pageTransitionScale()))
				content.Children(func() {
					switch page {
					case dashMedia:
						a.dashboardMediaPage(c, th, cfg, media, mediaErr, art)
					case dashWallpaper:
						a.dashboardWallpaperPage(c, th, cfg)
					default:
						a.dashboardOverviewPage(c, th, cfg)
					}
				})
			})
		})
	})
	return root
}

// dashboardDeferred runs one state change after the build, so the view never
// mutates the state it is drawing from.
func (a *App) dashboardDeferred(fn func()) {
	if w := a.dashboardWindow(); w != nil {
		w.Update(fn)
		return
	}
	fn()
}

// dashboardTabs is the row of page tabs at the top of the card.
func (a *App) dashboardTabs(c *ui.Context, th *m3.Theme, page dashboardPage) {
	row := ui.Row(c).FillWidth().Height(56).Gap(4).AlignItems(ui.Center)
	row.Children(func() {
		for i, label := range dashboardTabLabels {
			i, label := i, label
			active := int(page) == i
			btn := ui.ButtonBase(c).
				Grow(1).
				Height(48).
				Radius(m3.ShapeFull).
				AlignItems(ui.Center).
				Justify(ui.Center).
				Label(label).
				Transition(th.ColorTransition())
			bg := ui.Transparent
			fg := th.Scheme.OnSurfaceVariant
			switch {
			case active:
				bg = th.Scheme.SecondaryContainer
				fg = th.Scheme.OnSecondaryContainer
			case btn.Hovered():
				bg = m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StateHover)
			}
			if btn.Pressed() {
				bg = m3.StateLayer(ui.Transparent, th.Scheme.OnSurface, m3.StatePress)
			}
			btn = btn.Background(bg).OnClick(func() { a.setDashboardPage(dashboardPage(i)) })
			btn.Children(func() {
				inner := ui.Column(c).AlignItems(ui.Center).Justify(ui.Center).Gap(2)
				inner.Children(func() {
					icons.El(c, dashboardTabIcons[i], 20, fg)
					th.TextColor(c, label, m3.LabelMedium, fg)
				})
			})
		}
	})
}

// dashboardOverviewPage shows the user, the clock and the month calendar.
func (a *App) dashboardOverviewPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	now := a.clockNow()
	sys := a.systemSnapshot()
	fg := dashboardForegroundAlpha(cfg.Dashboard.ForegroundOpacity)

	col := ui.Column(c).FillWidth().FillHeight().Gap(12)
	col.Children(func() {
		top := ui.Row(c).FillWidth().Height(150).Gap(12)
		top.Children(func() {
			a.dashboardUserCard(c, th, sys, fg)
			a.dashboardClockCard(c, th, now, fg)
		})
		a.dashboardCalendarCard(c, th, now, fg)
	})
}

// dashboardUserCard is the account card: avatar, name, session uptime and a
// shortcut to the settings window.
func (a *App) dashboardUserCard(c *ui.Context, th *m3.Theme, sys system.Snapshot, fg uint8) {
	name := dashboardUser()
	card := ui.Box(c).
		Grow(1).
		Height(150).
		Radius(m3.ShapeXXL).
		Background(m3.WithAlpha(th.Scheme.SurfaceContainerLow, fg)).
		Padding(20)
	card.Children(func() {
		row := ui.Row(c).FillWidth().FillHeight().Gap(14).AlignItems(ui.Center)
		row.Children(func() {
			avatar := ui.Box(c).
				Width(56).Height(56).
				Radius(m3.ShapeFull).
				Background(th.Scheme.PrimaryContainer).
				AlignItems(ui.Center).
				Justify(ui.Center)
			avatar.Children(func() {
				th.TextColor(c, dashboardInitial(name), m3.HeadlineSmall, th.Scheme.OnPrimaryContainer).FontWeight(600)
			})

			info := ui.Column(c).Grow(1).Gap(2)
			info.Children(func() {
				th.TextColor(c, name, m3.TitleMedium, th.Scheme.OnSurface).FontWeight(600).SingleLine()
				th.TextColor(c, "已运行 "+formatUptime(sys.Uptime), m3.BodySmall, th.Scheme.OnSurfaceVariant).SingleLine()
			})
			m3.IconButtonSized(c, th, "settings", "打开设置", 40, 20, false, func() {
				a.hideDashboard()
				a.showSettings()
			})
		})
	})
}

// dashboardClockCard is the time and date card next to the user card.
func (a *App) dashboardClockCard(c *ui.Context, th *m3.Theme, now time.Time, fg uint8) {
	if now.IsZero() {
		now = time.Now()
	}
	card := ui.Box(c).
		Width(260).
		Height(150).
		Radius(m3.ShapeXXL).
		Background(m3.WithAlpha(th.Scheme.SurfaceContainerLow, fg)).
		Padding(20)
	card.Children(func() {
		col := ui.Column(c).FillWidth().FillHeight().AlignItems(ui.Center).Justify(ui.Center).Gap(2)
		col.Children(func() {
			th.TextColor(c, now.Format("15:04"), m3.DisplayMedium, th.Scheme.OnSurface).FontWeight(500)
			th.TextColor(c, shell.MonthDayLabel(now), m3.BodyMedium, th.Scheme.OnSurfaceVariant)
		})
	})
}

// dashboardCalendarCard is the six-row month grid with month navigation.
func (a *App) dashboardCalendarCard(c *ui.Context, th *m3.Theme, now time.Time, fg uint8) {
	a.mu.RLock()
	year, month := a.dashboard.calYear, a.dashboard.calMonth
	a.mu.RUnlock()
	if year == 0 {
		if now.IsZero() {
			now = time.Now()
		}
		year, month = now.Year(), now.Month()
	}

	card := ui.Box(c).
		FillWidth().
		Grow(1).
		Radius(m3.ShapeXXL).
		Background(m3.WithAlpha(th.Scheme.SurfaceContainerLow, fg)).
		Padding(16)
	card.Children(func() {
		col := ui.Column(c).FillWidth().FillHeight().Gap(6)
		col.Children(func() {
			header := ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center).Gap(4)
			header.Children(func() {
				th.TextColor(c, shell.MonthTitle(year, month), m3.TitleMedium, th.Scheme.OnSurface).FontWeight(600)
				ui.Box(c).Grow(1)
				m3.IconButtonSized(c, th, "chevron-left", "上个月", 36, 20, false, func() {
					a.shiftDashboardMonth(-1)
				})
				m3.IconButtonSized(c, th, "chevron-right", "下个月", 36, 20, false, func() {
					a.shiftDashboardMonth(1)
				})
			})

			weekdays := ui.Row(c).FillWidth().Height(24)
			weekdays.Children(func() {
				for _, label := range shell.WeekdayHeader() {
					cell := ui.Box(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center)
					cell.Children(func() {
						th.TextColor(c, label, m3.LabelSmall, th.Scheme.OnSurfaceVariant)
					})
				}
			})

			grid := ui.Grid(c).FillWidth().Grow(1).Columns(7).Gap(4)
			grid.Children(func() {
				for _, day := range shell.MonthGrid(year, month) {
					day := day
					today := shell.SameDay(day, now)
					inMonth := day.Month() == month
					cell := ui.Box(c).
						FillWidth().
						Height(38).
						AlignItems(ui.Center).
						Justify(ui.Center)
					fg := th.Scheme.OnSurface
					if !inMonth {
						fg = m3.WithAlpha(th.Scheme.OnSurfaceVariant, 0x88)
					}
					if today {
						fg = th.Scheme.OnPrimary
					}
					cell.Children(func() {
						chip := ui.Box(c).
							Size(36, 36).
							Radius(m3.ShapeFull).
							AlignItems(ui.Center).
							Justify(ui.Center)
						if today {
							chip.Background(th.Scheme.Primary)
						}
						chip.Children(func() {
							th.TextColor(c, fmt.Sprintf("%d", day.Day()), m3.BodyMedium, fg)
						})
					})
				}
			})
		})
	})
}

// dashboardMediaPage shows the current MPRIS track and its controls.
func (a *App) dashboardMediaPage(c *ui.Context, th *m3.Theme, cfg settings.Settings, state player.State, errText string, art *ui.Bitmap) {
	fg := dashboardForegroundAlpha(cfg.Dashboard.ForegroundOpacity)
	col := ui.Column(c).FillWidth().FillHeight().Gap(16)
	col.Children(func() {
		row := ui.Row(c).FillWidth().Grow(1).Gap(24).AlignItems(ui.Center)
		row.Children(func() {
			cover := ui.Box(c).
				Size(180, 180).
				Radius(m3.ShapeXL).
				Background(m3.WithAlpha(th.Scheme.SurfaceContainerHighest, fg)).
				Clip()
			cover.Children(func() {
				if art != nil {
					ui.Image(c, art).Fit(ui.Cover).Fill()
				} else {
					placeholder := ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center)
					placeholder.Children(func() {
						icons.El(c, "music", 52, th.Scheme.OnSurfaceVariant)
					})
				}
			})

			info := ui.Column(c).Grow(1).Height(180).Justify(ui.Center).Gap(4)
			info.Children(func() {
				if !state.HasTrack() {
					title, hint := "没有正在播放的媒体", "播放音乐后会显示在这里"
					if errText != "" {
						title, hint = "媒体不可用", errText
					}
					th.TextColor(c, title, m3.TitleLarge, th.Scheme.OnSurface)
					th.TextColor(c, hint, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
					return
				}
				th.TextColor(c, state.Title, m3.HeadlineSmall, th.Scheme.OnSurface).SingleLine()
				if state.Artist != "" {
					th.TextColor(c, state.Artist, m3.TitleSmall, th.Scheme.OnSurfaceVariant).SingleLine()
				}
				if state.Album != "" {
					th.TextColor(c, state.Album, m3.BodySmall, th.Scheme.OnSurfaceVariant).SingleLine()
				}
				ui.Box(c).Height(8)
				th.TextColor(c, a.mediaStatusText(state), m3.LabelMedium, th.Scheme.Primary)
				a.mediaProgressBar(c, th, state)
				times := ui.Row(c).FillWidth()
				times.Children(func() {
					th.TextColor(c, player.FormatPosition(state.Position), m3.LabelSmall, th.Scheme.OnSurfaceVariant)
					ui.Box(c).Grow(1)
					th.TextColor(c, player.FormatPosition(state.Length), m3.LabelSmall, th.Scheme.OnSurfaceVariant)
				})
			})
		})

		controls := ui.Row(c).FillWidth().Height(56).AlignItems(ui.Center).Justify(ui.Center).Gap(16)
		controls.Children(func() {
			enabled := state.HasTrack()
			var prev, next func()
			if enabled {
				prev = func() { a.dashboardControl(player.ActionPrevious) }
				next = func() { a.dashboardControl(player.ActionNext) }
			}
			m3.IconButtonSized(c, th, "skip-previous", "上一首", 48, 24, false, prev)
			var toggle func()
			if enabled {
				toggle = func() { a.dashboardControl(player.ActionPlayPause) }
			}
			icon := "play"
			if state.Playing() {
				icon = "pause"
			}
			m3.IconButtonSized(c, th, icon, "播放或暂停", 56, 28, enabled, toggle)
			m3.IconButtonSized(c, th, "skip-next", "下一首", 48, 24, false, next)
		})
	})
}

// mediaStatusText is the short state line under the track.
func (a *App) mediaStatusText(state player.State) string {
	switch {
	case !state.HasTrack():
		return "没有正在播放的媒体"
	case state.Playing():
		if state.PlayerName != "" {
			return "正在播放 · " + state.PlayerName
		}
		return "正在播放"
	default:
		if state.Status == "Paused" {
			return "已暂停"
		}
		return "已停止"
	}
}

// mediaProgressBar draws the position as a filled bar.
func (a *App) mediaProgressBar(c *ui.Context, th *m3.Theme, state player.State) {
	frac := float32(0)
	if state.Length > 0 {
		frac = float32(state.Position) / float32(state.Length)
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	bar := ui.Row(c).FillWidth().Height(6).Radius(m3.ShapeFull).
		Background(th.Scheme.SurfaceContainerHighest).Clip()
	bar.Children(func() {
		if frac <= 0 {
			return
		}
		ui.Box(c).Height(6).Grow(frac).Background(th.Scheme.Primary)
		if frac < 1 {
			ui.Box(c).Height(6).Grow(1 - frac)
		}
	})
}

// dashboardWallpaperPage shows the gallery, the controls and the caption of
// the current wallpaper.
func (a *App) dashboardWallpaperPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	paths := a.gallery()
	sortValue := "名称升序"
	if cfg.Wallpaper.SortMode() == settings.SortNameDesc {
		sortValue = "名称降序"
	}
	a.mu.Lock()
	a.dashboard.sortValue = sortValue
	a.mu.Unlock()

	a.mu.RLock()
	total := len(a.wpGallery)
	index := a.galleryIndexLocked(cfg.Wallpaper.Path)
	locateIndex := -1
	locate := a.dashboard.locatePending
	a.mu.RUnlock()
	if locate {
		a.mu.Lock()
		a.dashboard.locatePending = false
		a.mu.Unlock()
		if index >= 0 {
			locateIndex = index
		}
	}

	col := ui.Column(c).FillWidth().FillHeight().Gap(10)
	col.Children(func() {
		gallery := ui.Scroll(c).FillWidth().Grow(1)
		gallery = themedScroll(c, th, gallery).
			TrackScroll(&a.dashboard.galleryScroll).
			KeepScrollbars(false)
		gallery.Children(func() {
			if len(paths) == 0 {
				empty := ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8)
				empty.Children(func() {
					icons.El(c, "image", 40, th.Scheme.OnSurfaceVariant)
					text := "还没有可选的壁纸。"
					if cfg.Wallpaper.Path == "" && cfg.Wallpaper.Preset != "" {
						text = "当前使用内置默认壁纸。"
					}
					th.TextColor(c, text, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
				})
				return
			}
			grid := ui.Grid(c).FillWidth().Columns(5).Gap(10)
			grid.Children(func() {
				for i, path := range paths {
					path := path
					selected := a.wallpaperSelected(path)
					card := a.galleryCard(c, th, path, selected, func() { a.choosePath(path) })
					if i == locateIndex {
						card.ScrollIntoView(ui.ScrollIntoViewOptions{
							Block:     ui.ScrollCenter,
							Animation: &th.Motion.Spatial,
						})
					}
				}
			})
		})

		controls := ui.Row(c).FillWidth().Height(56).AlignItems(ui.Center).Justify(ui.Center).Gap(12)
		controls.Children(func() {
			m3.IconButtonSized(c, th, "target", "定位当前壁纸", 48, 22, false, a.locateWallpaper)
			m3.IconButtonSized(c, th, "files", "选择壁纸", 48, 22, false, a.pickWallpaperFromDashboard)
			m3.Select(c, th, &a.dashboard.sortOpen, &a.dashboard.sortValue,
				[]string{"名称升序", "名称降序"}, "排序方式", 150,
				func(value string) {
					mode := settings.SortNameAsc
					if value == "名称降序" {
						mode = settings.SortNameDesc
					}
					a.setWallpaperSort(mode)
					a.invalidateDashboard()
				}, func() {
					a.invalidateDashboard()
				})
		})

		caption := wallpaperCaption(cfg.Wallpaper.Path, index, total)
		line := ui.Row(c).FillWidth().Justify(ui.Center)
		line.Children(func() {
			th.TextColor(c, caption, m3.LabelSmall, th.Scheme.OnSurfaceVariant).SingleLine()
		})
	})
}

// wallpaperCaption is the one-line description under the gallery.
func wallpaperCaption(path string, index, total int) string {
	if path == "" {
		return "没有选择壁纸"
	}
	if index < 0 {
		index = 0
	}
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d/%d · %s", index+1, total, filepath.Base(path))
}

// locateWallpaper scrolls the wallpaper page to the current wallpaper.
func (a *App) locateWallpaper() {
	a.mu.Lock()
	index := a.galleryIndexLocked(a.cfg.Wallpaper.Path)
	a.dashboard.locatePending = true
	a.mu.Unlock()
	if index < 0 {
		return
	}
	a.setDashboardPage(dashWallpaper)
	a.invalidateDashboard()
}

// dashboardSettingsPage edits the dashboard card.
func (a *App) dashboardSettingsPage(c *ui.Context, th *m3.Theme, cfg settings.Settings) {
	m3.Card(c, th, func() {
		components.SettingSection(c, th, "overview", "仪表盘")
		ui.Box(c).Height(12)
		a.settingSlider(c, th, "dashboard/width", "卡片宽度",
			float64(cfg.Dashboard.Width), settings.MinDashboardWidth, settings.MaxDashboardWidth, settings.DashboardSizeStep,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.Width = int(value) })
				a.layoutDashboard()
				a.invalidateDashboard()
			},
			func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })
		a.settingSlider(c, th, "dashboard/height", "卡片高度",
			float64(cfg.Dashboard.Height), settings.MinDashboardHeight, settings.MaxDashboardHeight, settings.DashboardSizeStep,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.Height = int(value) })
				a.layoutDashboard()
				a.invalidateDashboard()
			},
			func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		a.settingSlider(c, th, "dashboard/border", "边框粗细",
			float64(cfg.Dashboard.BorderWidth), 0, settings.MaxDashboardBorderWidth, 1,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.BorderWidth = int(value) })
				a.invalidateDashboard()
			},
			func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })
		a.settingSelect(c, th, "dashboard/bordercolor", "边框颜色",
			colorRoleLabels, colorRoleLabel(cfg.Dashboard.BorderColor), func(value string) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.BorderColor = colorRoleValue(value) })
				a.invalidateDashboard()
			})
		a.settingSlider(c, th, "dashboard/shadow", "阴影大小",
			float64(cfg.Dashboard.ShadowSize), 0, settings.MaxDashboardShadowSize, settings.DashboardShadowStep,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.ShadowSize = int(value) })
				a.invalidateDashboard()
			},
			func(value float64) string { return fmt.Sprintf("%.0f DIP", value) })
		a.settingSelect(c, th, "dashboard/shadowcolor", "阴影颜色",
			colorRoleLabels, colorRoleLabel(cfg.Dashboard.ShadowColor), func(value string) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.ShadowColor = colorRoleValue(value) })
				a.invalidateDashboard()
			})
	})

	ui.Box(c).Height(16)
	m3.Card(c, th, func() {
		a.settingSlider(c, th, "dashboard/foreground", "前景不透明度",
			cfg.Dashboard.ForegroundOpacity, settings.MinDashboardForegroundOpacity, settings.MaxDashboardForegroundOpacity, 0.01,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.ForegroundOpacity = value })
				a.invalidateDashboard()
			},
			func(value float64) string { return fmt.Sprintf("%d%%", int(value*100+0.5)) })
		a.settingSlider(c, th, "dashboard/opacity", "背景不透明度",
			cfg.Dashboard.Opacity, settings.MinDashboardOpacity, settings.MaxDashboardOpacity, 0.01,
			func(value float64) {
				a.updateSettings(func(s *settings.Settings) { s.Dashboard.Opacity = value })
				a.invalidateDashboard()
			},
			func(value float64) string { return fmt.Sprintf("%d%%", int(value*100+0.5)) })
	})
}

// dashboardWidget is the bar button that opens the dashboard.
func (a *App) dashboardWidget(c *ui.Context, env widgetEnv, th *m3.Theme, _ niri.Snapshot, _ system.Snapshot, _ bool) {
	size := float32(env.Size)
	if size <= 0 {
		size = 32
	}
	scale := size / 32
	target := size - 6*scale
	m3.IconButtonSized(c, th, "overview", "仪表盘", target, target*0.55, false, a.showDashboard)
}
