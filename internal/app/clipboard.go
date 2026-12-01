package app

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/clipboard"
	"github.com/ekumel/lintel/internal/components"
	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/shell"
)

const (
	clipboardCardWidth  = 560
	clipboardCardHeight = 600
	clipboardEdgeGap    = 24
)

// clipboardState is the live state of the floating clipboard panel. Like the
// launcher the window is created once and hidden between uses.
type clipboardState struct {
	win   *mygo.Window
	open  bool
	query string
	input ui.Handle

	entries []clipboard.Entry
	results []clipboard.Entry
	chosen  int
	scroll  ui.ScrollState
	// scrollToChosen asks the next build to bring the chosen row into view.
	scrollToChosen bool

	cardW, cardH float32
	cardX, cardY float32
	anim         *popAnim
	images       map[uint64]*ui.Bitmap
	missed       map[uint64]bool
	// clearUntil arms the clear button for three seconds.
	clearUntil time.Time
	errText    string
}

// reconfigureClipboard starts or stops the Wayland history module and its
// Unix socket to match the settings switch. It runs on the UI goroutine.
func (a *App) reconfigureClipboard() {
	a.mu.Lock()
	enabled := a.cfg.Clipboard.Enabled
	if !enabled {
		srv := a.clipboardServer
		mgr := a.clipboardMgr
		a.clipboardServer = nil
		a.clipboardMgr = nil
		a.clipboard.entries = nil
		a.clipboard.results = nil
		a.clipboard.chosen = 0
		a.clipboard.errText = "剪贴板历史已关闭"
		a.mu.Unlock()
		if srv != nil {
			srv.Close()
		}
		if mgr != nil {
			mgr.Close()
		}
		a.invalidateClipboard()
		a.invalidate(a.settingsWindow())
		return
	}
	if a.clipboardMgr != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	m, mErr := clipboard.NewManager(clipboard.Options{})
	if mErr != nil {
		logx.Warnf("lintel: 剪贴板历史: %v", mErr)
	}
	var srv *clipboard.Server
	var sErr error
	if m != nil {
		m.OnChange(func() {
			mygo.RunOnMain(func() {
				a.refreshClipboard()
				a.invalidateClipboard()
				a.invalidate(a.settingsWindow())
			})
		})
		srv, sErr = clipboard.NewServer(m)
		if sErr != nil {
			logx.Warnf("lintel: 剪贴板服务: %v", sErr)
			srv = nil
		}
	}
	if srv != nil {
		srv.OnPanel(func() { mygo.RunOnMain(a.showClipboard) })
	}

	a.mu.Lock()
	if !a.cfg.Clipboard.Enabled {
		a.mu.Unlock()
		if srv != nil {
			srv.Close()
		}
		if m != nil {
			m.Close()
		}
		return
	}
	a.clipboardMgr = m
	a.clipboardServer = srv
	switch {
	case m == nil:
		a.clipboard.errText = "剪贴板不可用"
	case sErr != nil:
		a.clipboard.errText = "剪贴板服务不可用"
	case m.Err() != nil:
		a.clipboard.errText = m.Err().Error()
	default:
		a.clipboard.errText = ""
	}
	a.mu.Unlock()

	a.refreshClipboard()
	a.invalidateClipboard()
	a.invalidate(a.settingsWindow())
}

func (a *App) createClipboardWindow() {
	a.mu.Lock()
	if a.clipboard.win != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	bounds := a.displayBounds()
	win, card := clipboardRect(bounds)
	w := a.overlayHidden("lintel-clipboard", win, a.clipboardView)

	a.mu.Lock()
	a.clipboard.win = w
	a.clipboard.cardW = float32(card.W)
	a.clipboard.cardH = float32(card.H)
	a.clipboard.cardX = float32(card.X - bounds.X)
	a.clipboard.cardY = float32(card.Y - bounds.Y)
	a.clipboard.images = make(map[uint64]*ui.Bitmap)
	a.clipboard.missed = make(map[uint64]bool)
	a.mu.Unlock()

	w.OnBlur(func() {
		a.mu.RLock()
		open := a.clipboard.open
		a.mu.RUnlock()
		if open {
			a.hideClipboard()
		}
	})
}

func (a *App) clipboardWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.clipboard.win
}

func clipboardRect(bounds shell.Rect) (win, card shell.Rect) {
	cw := clipboardCardWidth
	ch := clipboardCardHeight
	if maxW := bounds.W - 2*clipboardEdgeGap; maxW > 0 && cw > maxW {
		cw = maxW
	}
	if maxH := bounds.H - 2*clipboardEdgeGap; maxH > 0 && ch > maxH {
		ch = maxH
	}
	if cw < 280 {
		cw = 280
	}
	if ch < 240 {
		ch = 240
	}
	return bounds, shell.Rect{
		X: bounds.X + (bounds.W-cw)/2,
		Y: bounds.Y + (bounds.H-ch)/2,
		W: cw,
		H: ch,
	}
}

func (a *App) showClipboard() {
	w := a.clipboardWindow()
	if w == nil {
		return
	}
	a.clearEdgeDismiss()
	a.hideLauncher()
	a.hideDashboard()

	a.mu.Lock()
	a.clipboard.open = true
	a.clipboard.query = ""
	a.clipboard.chosen = 0
	a.clipboard.scroll.X, a.clipboard.scroll.Y = 0, 0
	a.clipboard.scrollToChosen = true
	a.clipboard.clearUntil = time.Time{}
	input := a.clipboard.input
	a.mu.Unlock()
	a.refreshClipboard()
	a.clipboard.anim.open()

	a.layoutClipboard()
	w.Show()
	w.Focus()
	a.placeClipboardWindow()
	a.invalidate(w)
	input.Focus()
	w.Update(func() {
		input.Focus()
		a.invalidate(w)
	})
}

func (a *App) hideClipboard() {
	a.clearEdgeDismiss()
	w := a.clipboardWindow()
	a.mu.Lock()
	open := a.clipboard.open
	a.clipboard.open = false
	a.mu.Unlock()
	if w == nil || !open {
		return
	}
	if p, err := wallpaperPromoter(); err == nil {
		mygo.RunOnMain(func() {
			p.setKeyboardMode(w.NativeHandle(), layerKeyboardNone)
		})
	}
	a.clipboard.anim.close()
	a.invalidate(w)
}

func (a *App) hideClipboardWindow() {
	w := a.clipboardWindow()
	if w == nil {
		return
	}
	w.Update(func() {
		w.Hide()
	})
}

func (a *App) layoutClipboard() {
	w := a.clipboardWindow()
	if w == nil {
		return
	}
	bounds := a.displayBounds()
	win, card := clipboardRect(bounds)
	a.mu.Lock()
	a.clipboard.cardW = float32(card.W)
	a.clipboard.cardH = float32(card.H)
	a.clipboard.cardX = float32(card.X - bounds.X)
	a.clipboard.cardY = float32(card.Y - bounds.Y)
	a.mu.Unlock()
	a.setBounds(w, win)
	a.placeClipboardWindow()
}

func (a *App) placeClipboardWindow() {
	w := a.clipboardWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	winRect, _ := clipboardRect(bounds)
	a.mu.RLock()
	keyboard := int32(layerKeyboardNone)
	if a.clipboard.open {
		keyboard = layerKeyboardExclusive
	}
	a.mu.RUnlock()
	mygo.RunOnMain(func() {
		if err := p.placeOverlay(w.NativeHandle(), "lintel-clipboard", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, winRect, keyboard); err != nil {
			logx.Warnf("lintel: 剪贴板面板层级: %v", err)
		}
	})
}

// refreshClipboard copies the manager's current history and applies the
// search filter. Safe to call from the clipboard callback or the UI.
func (a *App) refreshClipboard() {
	a.mu.RLock()
	m := a.clipboardMgr
	a.mu.RUnlock()
	var entries []clipboard.Entry
	if m != nil {
		entries = m.Entries()
	}
	a.mu.Lock()
	a.clipboard.entries = entries
	a.clipboard.filterLocked()
	errText := a.clipboard.errText
	if m == nil && errText == "" {
		errText = "剪贴板历史已关闭"
	}
	a.clipboard.errText = errText
	a.mu.Unlock()
}

// filterLocked rebuilds results from entries and query. The caller holds mu.
func (s *clipboardState) filterLocked() {
	q := strings.ToLower(strings.TrimSpace(s.query))
	s.results = s.results[:0]
	for _, e := range s.entries {
		if q != "" && !strings.Contains(strings.ToLower(e.Preview), q) && !strings.Contains(strings.ToLower(e.MIME), q) {
			continue
		}
		s.results = append(s.results, e)
	}
	if s.chosen >= len(s.results) {
		s.chosen = max(0, len(s.results)-1)
	}
}

func (a *App) clipboardQueryChanged() {
	a.mu.Lock()
	a.clipboard.filterLocked()
	a.clipboard.scrollToChosen = true
	a.mu.Unlock()
	a.invalidateClipboard()
}

func (a *App) setClipboardQuery(q string) {
	a.mu.Lock()
	a.clipboard.query = q
	a.clipboard.filterLocked()
	a.clipboard.scrollToChosen = true
	a.mu.Unlock()
	a.invalidateClipboard()
}

func (a *App) focusClipboardInput() {
	a.mu.RLock()
	input := a.clipboard.input
	a.mu.RUnlock()
	input.Focus()
}

func (a *App) moveClipboardChoice(delta int) {
	a.mu.Lock()
	n := len(a.clipboard.results)
	if n == 0 {
		a.mu.Unlock()
		return
	}
	next := a.clipboard.chosen + delta
	if next < 0 {
		next = 0
	}
	if next >= n {
		next = n - 1
	}
	a.clipboard.chosen = next
	a.clipboard.scrollToChosen = true
	a.mu.Unlock()
	a.invalidateClipboard()
}

func (a *App) clipboardCopyChosen() {
	a.mu.RLock()
	open := a.clipboard.open
	chosen := a.clipboard.chosen
	results := append([]clipboard.Entry(nil), a.clipboard.results...)
	m := a.clipboardMgr
	a.mu.RUnlock()
	if !open || chosen < 0 || chosen >= len(results) || m == nil {
		return
	}
	if err := m.CopyEntry(results[chosen].ID); err != nil {
		logx.Warnf("lintel: 复制剪贴板条目: %v", err)
		return
	}
	a.hideClipboard()
}

func (a *App) clipboardDeleteChosen() {
	a.mu.RLock()
	chosen := a.clipboard.chosen
	results := append([]clipboard.Entry(nil), a.clipboard.results...)
	m := a.clipboardMgr
	a.mu.RUnlock()
	if chosen < 0 || chosen >= len(results) || m == nil {
		return
	}
	if !m.Delete(results[chosen].ID) {
		return
	}
	a.refreshClipboard()
	a.invalidateClipboard()
}

func (a *App) clipboardClearRequested() {
	now := time.Now()
	a.mu.Lock()
	armed := now.Before(a.clipboard.clearUntil)
	if !armed {
		a.clipboard.clearUntil = now.Add(3 * time.Second)
	}
	m := a.clipboardMgr
	a.mu.Unlock()
	if !armed {
		a.invalidateClipboard()
		return
	}
	if m != nil {
		m.Clear()
	}
	a.mu.Lock()
	a.clipboard.clearUntil = time.Time{}
	a.mu.Unlock()
	a.refreshClipboard()
	a.invalidateClipboard()
}

func (a *App) clipboardDeferred(fn func()) {
	if w := a.clipboardWindow(); w != nil {
		w.Update(fn)
		return
	}
	fn()
}

func (a *App) invalidateClipboard() {
	a.invalidate(a.clipboardWindow())
}

func (a *App) clipboardStats() (count, bytes int, available bool, errText string) {
	a.mu.RLock()
	m := a.clipboardMgr
	errText = a.clipboard.errText
	a.mu.RUnlock()
	if m == nil {
		return 0, 0, false, errText
	}
	return m.Count(), m.Bytes(), m.Available(), errText
}

// clipboardView builds the panel from a snapshot.
func (a *App) clipboardView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)

	if c.Shortcut(0, ui.KeyEscape) {
		a.clipboardDeferred(a.hideClipboard)
	}
	if c.Shortcut(0, ui.KeyDown) {
		a.moveClipboardChoice(1)
	}
	if c.Shortcut(0, ui.KeyUp) {
		a.moveClipboardChoice(-1)
	}
	if c.Shortcut(0, ui.KeyPageDown) {
		a.moveClipboardChoice(8)
	}
	if c.Shortcut(0, ui.KeyPageUp) {
		a.moveClipboardChoice(-8)
	}
	if c.Shortcut(0, ui.KeyEnter) {
		a.clipboardDeferred(a.clipboardCopyChosen)
	}
	a.mu.RLock()
	query := a.clipboard.query
	results := append([]clipboard.Entry(nil), a.clipboard.results...)
	chosen := a.clipboard.chosen
	cardW, cardH := a.clipboard.cardW, a.clipboard.cardH
	cardX, cardY := a.clipboard.cardX, a.clipboard.cardY
	scrollTo := a.clipboard.scrollToChosen
	a.clipboard.scrollToChosen = false
	clearArmed := time.Now().Before(a.clipboard.clearUntil)
	errText := a.clipboard.errText
	m := a.clipboardMgr
	a.mu.RUnlock()

	if cardW <= 0 {
		cardW = clipboardCardWidth
	}
	if cardH <= 0 {
		cardH = clipboardCardHeight
	}

	root := ui.Box(c).Fill()
	root = root.ObserveInput(func(ev ui.InputEvent) {
		// The search field owns Delete while it has focus, so the panel
		// catches it before the field does. With a query, Delete belongs
		// to the text; with no query, it removes the chosen entry.
		if query == "" && ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyDelete && !ev.Repeat {
			a.clipboardDeferred(a.clipboardDeleteChosen)
		}
	})
	root = root.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerDown {
			return false
		}
		if ev.X >= cardX && ev.X <= cardX+cardW && ev.Y >= cardY && ev.Y <= cardY+cardH {
			return false
		}
		if a.clipboard.anim.closing() {
			return false
		}
		a.clipboardDeferred(a.hideClipboard)
		return true
	})
	root.Children(func() {
		spec := components.PopupSpec{
			Width:       cardW,
			Height:      cardH,
			Absolute:    true,
			X:           cardX,
			Y:           cardY,
			Radius:      m3.ShapeXXXL,
			Padding:     16,
			Alpha:       255,
			ShadowY:     8,
			ShadowBlur:  40,
			ShadowColor: m3.WithAlpha(th.Scheme.Shadow, 80),
		}
		card := components.PopupCard(c, th, spec)
		a.noteEdgeHover(card.Hovered())
		card.Children(func() {
			col := ui.Column(c).FillWidth().FillHeight().Gap(12).Key(popAnimKey)
			progress, gone := a.clipboard.anim.progress(col, th.Motion.Spatial)
			if gone {
				a.hideClipboardWindow()
			}
			if gone || a.clipboard.anim.closing() {
				popPlace(card, progress)
			} else {
				popContent(col, progress)
			}
			col.Children(func() {
				a.clipboardHeader(c, th, len(results), clearArmed, m != nil)
				a.clipboardSearch(c, th)
				if errText != "" && len(results) == 0 {
					a.clipboardEmpty(c, th, errText)
				} else {
					a.clipboardResults(c, th, results, chosen, scrollTo)
				}
				a.clipboardFooter(c, th)
			})
		})
	})
	return root
}

func (a *App) clipboardHeader(c *ui.Context, th *m3.Theme, count int, clearArmed, canClear bool) {
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
	row.Children(func() {
		icons.El(c, "files", 24, th.Scheme.Primary)
		th.TextColor(c, "剪贴板", m3.TitleMedium, th.Scheme.OnSurface).FontWeight(600)
		th.TextColor(c, fmt.Sprintf("%d 条", count), m3.BodySmall, th.Scheme.OnSurfaceVariant)
		ui.Box(c).Grow(1)
		if clearArmed {
			th.TextColor(c, "再点一次清空", m3.LabelSmall, th.Scheme.Error)
		}
		if canClear {
			m3.IconButtonSized(c, th, "delete", "清空历史", 36, 20, clearArmed, a.clipboardClearRequested)
		}
	})
}

func (a *App) clipboardSearch(c *ui.Context, th *m3.Theme) {
	focused := a.clipboard.input.Focused(c)
	border := th.Scheme.OutlineVariant
	if focused {
		border = th.Scheme.Primary
	}
	box := ui.Box(c).
		FillWidth().
		Height(52).
		Radius(m3.ShapeFull).
		Background(th.Scheme.SurfaceContainerHighest).
		Border(1, border).
		PaddingX(16).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Transition(th.ColorTransition())
	box.Children(func() {
		row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
		row.Children(func() {
			icons.El(c, "search", 22, th.Scheme.OnSurfaceVariant)
			input := ui.TextInputBase(c, &a.clipboard.query).
				Bind(&a.clipboard.input).
				Grow(1).
				FontSize(18).
				Placeholder("搜索剪贴板").
				Label("搜索剪贴板").
				Background(ui.Transparent)
			input.OnSubmit(func() { a.clipboardDeferred(a.clipboardCopyChosen) })
			input.OnChange(a.clipboardQueryChanged)
			if a.clipboard.query != "" {
				m3.IconButtonSized(c, th, "close", "清除搜索", 32, 16, false, func() {
					a.setClipboardQuery("")
					a.focusClipboardInput()
				})
			}
		})
	})
}

func (a *App) clipboardResults(c *ui.Context, th *m3.Theme, entries []clipboard.Entry, chosen int, scrollTo bool) {
	if len(entries) == 0 {
		a.clipboardEmpty(c, th, "没有匹配的记录")
		return
	}
	scroll := ui.Scroll(c).Grow(1).FillWidth()
	scroll = themedScroll(c, th, scroll).TrackScroll(&a.clipboard.scroll)
	scroll.Children(func() {
		col := ui.Column(c).FillWidth().Gap(4)
		col.Children(func() {
			for i, e := range entries {
				row := a.clipboardRow(c, th, e, i == chosen)
				if scrollTo && i == chosen {
					row = row.ScrollIntoView(ui.ScrollIntoViewOptions{
						Block:     ui.ScrollNearest,
						Animation: &th.Motion.Spatial,
					})
				}
			}
		})
	})
}

func (a *App) clipboardEmpty(c *ui.Context, th *m3.Theme, text string) {
	box := ui.Box(c).FillWidth().Grow(1).AlignItems(ui.Center).Justify(ui.Center)
	box.Children(func() {
		col := ui.Column(c).AlignItems(ui.Center).Gap(10)
		col.Children(func() {
			icons.El(c, "files", 32, th.Scheme.OnSurfaceVariant)
			th.TextColor(c, text, m3.BodyMedium, th.Scheme.OnSurfaceVariant)
		})
	})
}

func (a *App) clipboardRow(c *ui.Context, th *m3.Theme, e clipboard.Entry, chosen bool) ui.Element {
	row := ui.ButtonBase(c).
		FillWidth().
		Height(64).
		Radius(m3.ShapeL).
		PaddingX(10).
		AlignItems(ui.Center)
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
	row.OnClick(func() {
		a.mu.Lock()
		for i := range a.clipboard.results {
			if a.clipboard.results[i].ID == e.ID {
				a.clipboard.chosen = i
				break
			}
		}
		a.mu.Unlock()
		a.clipboardDeferred(a.clipboardCopyChosen)
	})
	row.Children(func() {
		r := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
		r.Children(func() {
			a.clipboardIcon(c, th, e, fg)
			col := ui.Column(c).Grow(1).Gap(2)
			col.Children(func() {
				th.TextColor(c, e.Preview, m3.BodyMedium, fg).MaxLines(1)
				meta := fmt.Sprintf("%s · %s · %s", e.MIME, clipboard.FormatSize(e.Size), e.Created.Local().Format("01-02 15:04"))
				th.TextColor(c, meta, m3.LabelSmall, th.Scheme.OnSurfaceVariant).MaxLines(1)
			})
			m3.IconButtonSized(c, th, "close", "删除", 32, 16, false, func() {
				a.clipboardDeleteEntry(e.ID)
			})
		})
	})
	return row
}

func (a *App) clipboardIcon(c *ui.Context, th *m3.Theme, e clipboard.Entry, fg ui.Color) {
	if e.Kind == clipboard.KindImage {
		if bmp := a.clipboardThumb(e); bmp != nil {
			ui.Image(c, bmp).Size(40, 40).Fit(ui.Cover)
			return
		}
		icons.El(c, "image", 24, fg)
		return
	}
	icon := "edit"
	if e.Kind == clipboard.KindFiles {
		icon = "files"
	}
	icons.El(c, icon, 24, fg)
}

func (a *App) clipboardThumb(e clipboard.Entry) *ui.Bitmap {
	a.mu.RLock()
	bmp := a.clipboard.images[e.ID]
	missed := a.clipboard.missed[e.ID]
	a.mu.RUnlock()
	if bmp != nil || missed {
		return bmp
	}
	img, _, err := image.Decode(bytes.NewReader(e.Data))
	if err != nil {
		a.mu.Lock()
		a.clipboard.missed[e.ID] = true
		a.mu.Unlock()
		return nil
	}
	bmp = ui.NewBitmap(img)
	a.mu.Lock()
	a.clipboard.images[e.ID] = bmp
	a.mu.Unlock()
	return bmp
}

func (a *App) clipboardDeleteEntry(id uint64) {
	a.mu.RLock()
	m := a.clipboardMgr
	a.mu.RUnlock()
	if m == nil {
		return
	}
	if m.Delete(id) {
		a.refreshClipboard()
		a.invalidateClipboard()
	}
}

func (a *App) clipboardFooter(c *ui.Context, th *m3.Theme) {
	row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12)
	row.Children(func() {
		th.TextColor(c, "↑↓ 选择", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		th.TextColor(c, "Enter 复制", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		th.TextColor(c, "Del 删除", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		th.TextColor(c, "Esc 关闭", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
		ui.Box(c).Grow(1)
		th.TextColor(c, "仅保存在内存", m3.LabelSmall, th.Scheme.OnSurfaceVariant)
	})
}
