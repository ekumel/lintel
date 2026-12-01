package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/icons"
	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/notify"
	"github.com/ekumel/lintel/internal/settings"
	"github.com/ekumel/lintel/internal/shell"
)

// Notification windows: toasts sit under the top-right corner, the centre is
// a card in the middle of the output.
const (
	toastWidth       = 360
	toastHeight      = 128
	toastGap         = 12
	notifyCenterW    = 460
	notifyCenterH    = 600
	notifyHistoryMax = 100
)

// notifState is the shell's view of the notification daemon.
type notifState struct {
	server *notify.Server
	status notify.Status

	history []notify.Notification
	// dismissed marks the notifications whose toast the user closed; they
	// stay in the centre until they are cleared.
	dismissed map[uint32]bool
	timers    map[uint32]*time.Timer
	images    map[uint32]*ui.Bitmap
	toastIDs  [settings.MaxNotificationsVisible]uint32
	toasts    [settings.MaxNotificationsVisible]*mygo.Window

	center       *mygo.Window
	centerOpen   bool
	centerScroll ui.ScrollState
}

// reconfigureNotifications starts or stops the daemon to match the settings.
func (a *App) reconfigureNotifications() {
	cfg := a.config()
	enabled := cfg.Notifications.IsEnabled()
	a.mu.Lock()
	if a.notifications.dismissed == nil {
		a.notifications.dismissed = map[uint32]bool{}
	}
	if a.notifications.timers == nil {
		a.notifications.timers = map[uint32]*time.Timer{}
	}
	if a.notifications.images == nil {
		a.notifications.images = map[uint32]*ui.Bitmap{}
	}
	a.mu.Unlock()
	if !enabled {
		if a.notifCancel != nil {
			a.notifCancel()
			a.notifCancel = nil
		}
		a.mu.Lock()
		a.notifications.server = nil
		a.notifications.status = notify.Status{}
		a.mu.Unlock()
		a.hideToasts()
		a.hideNotificationCenter()
		return
	}
	if a.notifications.server != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.notifCancel = cancel
	cb := notify.Callbacks{
		Notify: func(n notify.Notification) {
			mygo.RunOnMain(func() { a.addNotification(n) })
		},
		Removed: func(id uint32) {
			mygo.RunOnMain(func() { a.removeNotification(id) })
		},
		Status: func(st notify.Status) {
			mygo.RunOnMain(func() {
				a.mu.Lock()
				a.notifications.status = st
				a.mu.Unlock()
				a.invalidate(a.settingsWindow())
			})
		},
	}
	server := notify.NewServer(a.version, cb)
	a.notifications.server = server
	server.Start(ctx)
}

// addNotification records a notification and shows its toast.
func (a *App) addNotification(n notify.Notification) {
	a.mu.Lock()
	cfg := a.cfg
	if !cfg.Notifications.IsEnabled() {
		a.mu.Unlock()
		return
	}
	replaced := -1
	for i := range a.notifications.history {
		if a.notifications.history[i].ID == n.ID {
			replaced = i
			break
		}
	}
	if replaced >= 0 {
		if t := a.notifications.timers[n.ID]; t != nil {
			t.Stop()
		}
		delete(a.notifications.images, n.ID)
		a.notifications.history[replaced] = n
	} else {
		a.notifications.history = append(a.notifications.history, n)
		if len(a.notifications.history) > notifyHistoryMax {
			drop := a.notifications.history[0]
			a.notifications.history = a.notifications.history[1:]
			a.notifications.dismissed[drop.ID] = true
			if t := a.notifications.timers[drop.ID]; t != nil {
				t.Stop()
				delete(a.notifications.timers, drop.ID)
			}
		}
	}
	delete(a.notifications.dismissed, n.ID)
	a.mu.Unlock()

	if !cfg.Notifications.DoNotDisturb && cfg.Notifications.IsShowToasts() {
		a.armNotificationTimer(n)
	} else if t := a.notifications.timers[n.ID]; t != nil {
		t.Stop()
		delete(a.notifications.timers, n.ID)
	}
	a.syncToasts()
	a.invalidateNotificationViews()
}

// armNotificationTimer schedules the automatic close of a toast.
func (a *App) armNotificationTimer(n notify.Notification) {
	cfg := a.config()
	dur := time.Duration(cfg.Notifications.Timeout) * time.Second
	switch {
	case n.Timeout == 0:
		return // the sender asked for no timeout
	case n.Timeout > 0:
		dur = time.Duration(n.Timeout) * time.Millisecond
	}
	if n.Resident || n.Urgency >= 2 {
		return
	}
	if dur <= 0 {
		dur = 5 * time.Second
	}
	if a.notifications.timers == nil {
		a.notifications.timers = map[uint32]*time.Timer{}
	}
	a.notifications.timers[n.ID] = time.AfterFunc(dur, func() {
		mygo.RunOnMain(func() { a.expireNotification(n.ID) })
	})
}

// expireNotification closes a toast once its timeout passed.
func (a *App) expireNotification(id uint32) {
	a.mu.Lock()
	delete(a.notifications.timers, id)
	a.notifications.dismissed[id] = true
	a.mu.Unlock()
	if a.notifications.server != nil {
		a.notifications.server.Close(id, 1)
	}
	a.syncToasts()
	a.invalidateNotificationViews()
}

// dismissNotification closes a toast because the user closed it or chose an
// action. It keeps the record in the centre, marked as read.
func (a *App) dismissNotification(id uint32, reason uint32) {
	a.mu.Lock()
	for i := range a.notifications.history {
		if a.notifications.history[i].ID == id {
			a.notifications.history[i].Read = true
			break
		}
	}
	if t := a.notifications.timers[id]; t != nil {
		t.Stop()
		delete(a.notifications.timers, id)
	}
	a.notifications.dismissed[id] = true
	a.mu.Unlock()
	if a.notifications.server != nil {
		a.notifications.server.Close(id, reason)
	}
	a.syncToasts()
	a.invalidateNotificationViews()
}

// removeNotification forgets a notification the bus asked to close.
func (a *App) removeNotification(id uint32) {
	a.mu.Lock()
	out := a.notifications.history[:0]
	for _, n := range a.notifications.history {
		if n.ID != id {
			out = append(out, n)
		}
	}
	a.notifications.history = out
	delete(a.notifications.dismissed, id)
	delete(a.notifications.images, id)
	if t := a.notifications.timers[id]; t != nil {
		t.Stop()
		delete(a.notifications.timers, id)
	}
	a.mu.Unlock()
	a.syncToasts()
	a.invalidateNotificationViews()
}

// syncToasts creates, moves and hides the toast windows. The newest
// notification is on top.
func (a *App) syncToasts() {
	cfg := a.config()
	limit := cfg.Notifications.MaxVisible
	if limit <= 0 {
		limit = 3
	}
	if limit > len(a.notifications.toasts) {
		limit = len(a.notifications.toasts)
	}
	a.mu.Lock()
	ids := make([]uint32, 0, limit)
	if cfg.Notifications.IsShowToasts() && !cfg.Notifications.DoNotDisturb {
		for i := len(a.notifications.history) - 1; i >= 0 && len(ids) < limit; i-- {
			n := a.notifications.history[i]
			if a.notifications.dismissed[n.ID] {
				continue
			}
			ids = append(ids, n.ID)
		}
	}
	for i := range a.notifications.toastIDs {
		a.notifications.toastIDs[i] = 0
	}
	for i, id := range ids {
		a.notifications.toastIDs[i] = id
	}
	a.mu.Unlock()

	if a.notifications.toasts[0] == nil {
		a.createToastWindows()
	}
	for i, w := range a.notifications.toasts {
		if i >= len(ids) {
			w.Hide()
			continue
		}
		a.placeToast(w, a.toastRect(i))
		w.Show()
		a.invalidate(w)
	}
}

// toastRect is the screen position of one toast slot.
func (a *App) toastRect(index int) shell.Rect {
	bounds := a.displayBounds()
	right := a.barExtent(shell.SideRight)
	top := a.barExtent(shell.SideTop)
	x := bounds.X + bounds.W - toastWidth - 16 - right
	if x < bounds.X {
		x = bounds.X
	}
	return shell.Rect{
		X: x,
		Y: bounds.Y + top + 16 + index*(toastHeight+toastGap),
		W: toastWidth,
		H: toastHeight,
	}
}

// createToastWindows pre-creates the toast surfaces. Creating one on
// demand and showing it immediately can be lost while GTK is still realizing
// the window, so the slots exist from startup and only change their contents.
func (a *App) createToastWindows() {
	for i := range a.notifications.toasts {
		slot := i
		a.notifications.toasts[i] = a.overlayHidden(fmt.Sprintf("lintel-toast-%d", slot), a.toastRect(slot),
			func(c *ui.Context) ui.Element { return a.toastSlotView(c, slot) })
	}
}

// toastSlotView draws the notification currently assigned to one slot.
func (a *App) toastSlotView(c *ui.Context, slot int) ui.Element {
	a.mu.RLock()
	id := a.notifications.toastIDs[slot]
	a.mu.RUnlock()
	n, ok := a.notificationByID(id)
	if id == 0 || !ok {
		th := a.m3Theme()
		c.SetTheme(&th.UI)
		return ui.Box(c).Fill()
	}
	return a.toastView(c, n)
}

// placeToast puts one toast window at its slot.
func (a *App) placeToast(w *mygo.Window, rect shell.Rect) {
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	mygo.RunOnMain(func() {
		if err := p.placeZone(w.NativeHandle(), "lintel-toast", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, rect); err != nil {
			logx.Warnf("lintel: 通知卡片层级: %v", err)
		}
	})
}

// hideToasts hides every toast window.
func (a *App) hideToasts() {
	for _, w := range a.notifications.toasts {
		if w != nil {
			w.Hide()
		}
	}
}

// notificationByID returns a notification from the history.
func (a *App) notificationByID(id uint32) (notify.Notification, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, n := range a.notifications.history {
		if n.ID == id {
			return n, true
		}
	}
	return notify.Notification{}, false
}

// toastView draws one notification card.
func (a *App) toastView(c *ui.Context, n notify.Notification) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)
	card := ui.ButtonBase(c).Fill().Padding(12).Radius(m3.ShapeXL).
		Background(th.Scheme.SurfaceContainerHigh).
		Border(1, th.Scheme.OutlineVariant)
	card = card.OnClick(func() {
		// Clicking the card runs the default action, as the specification
		// recommends; a card without one only closes from its buttons.
		for _, action := range n.Actions {
			if action.ID != "default" {
				continue
			}
			if a.notifications.server != nil {
				a.notifications.server.Action(n.ID, "default")
			}
			if !n.Resident {
				a.dismissNotification(n.ID, 2)
			}
			return
		}
	})
	card.Children(func() {
		row := ui.Row(c).Fill().Gap(10).AlignItems(ui.Start)
		row.Children(func() {
			a.notificationIcon(c, n, 36)
			col := ui.Column(c).Grow(1).Gap(2)
			col.Children(func() {
				head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6)
				head.Children(func() {
					th.TextColor(c, n.AppName, m3.LabelMedium, th.Scheme.OnSurfaceVariant)
					ui.Box(c).Grow(1)
					th.TextColor(c, n.Created.Format("15:04"), m3.LabelSmall, th.Scheme.OnSurfaceVariant)
					m3.IconButtonSized(c, th, "close", "关闭通知", 26, 14, false, func() {
						a.dismissNotification(n.ID, 2)
					})
				})
				th.TextColor(c, n.Summary, m3.LabelLarge, th.Scheme.OnSurface).MaxLines(1)
				th.TextColor(c, n.Body, m3.BodySmall, th.Scheme.OnSurfaceVariant).MaxLines(2)
				if len(n.Actions) > 0 {
					actions := ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center)
					actions.Children(func() {
						for i, action := range n.Actions {
							if i >= 3 {
								break
							}
							a.notificationAction(c, th, n, action)
						}
					})
				}
			})
		})
	})
	return card
}

// notificationAction draws one action button.
func (a *App) notificationAction(c *ui.Context, th *m3.Theme, n notify.Notification, action notify.Action) {
	btn := ui.ButtonBase(c).Height(24).Padding(10, 0).Radius(m3.ShapeFull).
		AlignItems(ui.Center).Justify(ui.Center).
		OnClick(func() {
			if a.notifications.server != nil {
				a.notifications.server.Action(n.ID, action.ID)
			}
			if !n.Resident {
				a.dismissNotification(n.ID, 2)
			}
		})
	btn.Children(func() {
		th.TextColor(c, action.Label, m3.LabelSmall, th.Scheme.Primary)
	})
}

// notificationIcon draws the image the sender provided, the application
// icon of its desktop entry, or the bell.
func (a *App) notificationIcon(c *ui.Context, n notify.Notification, size float32) {
	a.mu.Lock()
	bmp := a.notifications.images[n.ID]
	a.mu.Unlock()
	if bmp == nil && n.Image != nil {
		bmp = ui.NewBitmap(n.Image)
		a.mu.Lock()
		a.notifications.images[n.ID] = bmp
		a.mu.Unlock()
	}
	if bmp == nil && n.DesktopEntry != "" {
		if path := desktopEntryPath(n.DesktopEntry); path != "" {
			if data, err := mygo.Shell.FileIcon(path, int(size*2)); err == nil && len(data) > 0 {
				if decoded, err := ui.DecodeBitmap(data); err == nil {
					bmp = decoded
					a.mu.Lock()
					a.notifications.images[n.ID] = bmp
					a.mu.Unlock()
				}
			}
		}
	}
	if bmp != nil {
		ui.Image(c, bmp).Size(size, size).Fit(ui.Cover)
		return
	}
	icons.El(c, "bell", size, a.m3Theme().Scheme.Primary)
}

// desktopEntryPath finds the desktop file of a notification's
// desktop-entry hint under the XDG application directories.
func desktopEntryPath(entry string) string {
	name := entry
	if !strings.HasSuffix(name, ".desktop") {
		name += ".desktop"
	}
	dirs := []string{os.Getenv("XDG_DATA_HOME") + "/applications"}
	for _, dir := range strings.Split(os.Getenv("XDG_DATA_DIRS"), ":") {
		if dir != "" {
			dirs = append(dirs, dir+"/applications")
		}
	}
	if os.Getenv("XDG_DATA_HOME") == "" {
		if home, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, home+"/.local/share/applications")
		}
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// invalidateNotificationViews redraws the surfaces that show notifications.
func (a *App) invalidateNotificationViews() {
	a.invalidateBars()
	a.invalidate(a.settingsWindow())
	a.invalidate(a.notificationCenterWindow())
}

// notificationCenterWindow returns the centre surface if it exists.
func (a *App) notificationCenterWindow() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.notifications.center
}

// createNotificationCenterWindow builds the hidden centre surface.
func (a *App) createNotificationCenterWindow() {
	a.mu.Lock()
	if a.notifications.center != nil {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	bounds := a.displayBounds()
	w := a.overlayHidden("lintel-notifications", bounds, a.notificationCenterView)
	a.mu.Lock()
	a.notifications.center = w
	a.mu.Unlock()
	w.OnBlur(func() {
		a.mu.RLock()
		open := a.notifications.centerOpen
		a.mu.RUnlock()
		if open {
			a.hideNotificationCenter()
		}
	})
}

// toggleNotificationCenter opens or closes the centre.
func (a *App) toggleNotificationCenter() {
	a.mu.RLock()
	open := a.notifications.centerOpen
	a.mu.RUnlock()
	if open {
		a.hideNotificationCenter()
		return
	}
	a.showNotificationCenter()
}

// showNotificationCenter opens the centre, marks everything read and takes
// the keyboard so Escape works.
func (a *App) showNotificationCenter() {
	a.createNotificationCenterWindow()
	w := a.notificationCenterWindow()
	if w == nil {
		return
	}
	a.mu.Lock()
	a.notifications.centerOpen = true
	a.notifications.centerScroll.X, a.notifications.centerScroll.Y = 0, 0
	for i := range a.notifications.history {
		a.notifications.history[i].Read = true
	}
	a.mu.Unlock()
	a.hideLauncher()
	a.hideDashboard()
	a.hideControlPop()
	a.hideClockPop()
	a.placeNotificationCenter(true)
	w.Show()
	w.Focus()
	a.invalidate(w)
	a.invalidateBars()
}

// hideNotificationCenter releases the keyboard and hides the centre.
func (a *App) hideNotificationCenter() {
	w := a.notificationCenterWindow()
	a.mu.Lock()
	open := a.notifications.centerOpen
	a.notifications.centerOpen = false
	a.mu.Unlock()
	if w == nil || !open {
		return
	}
	a.placeNotificationCenter(false)
	w.Hide()
	a.invalidateBars()
}

// placeNotificationCenter sets the keyboard mode and repositions the card.
func (a *App) placeNotificationCenter(keyboard bool) {
	w := a.notificationCenterWindow()
	if w == nil {
		return
	}
	p, err := wallpaperPromoter()
	if err != nil {
		return
	}
	bounds := a.displayBounds()
	mode := int32(layerKeyboardNone)
	if keyboard {
		mode = layerKeyboardExclusive
	}
	mygo.RunOnMain(func() {
		if err := p.placeOverlay(w.NativeHandle(), "lintel-notifications", mygo.Rectangle{
			X: bounds.X, Y: bounds.Y, Width: bounds.W, Height: bounds.H,
		}, shell.Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: bounds.H}, mode); err != nil {
			logx.Warnf("lintel: 通知中心层级: %v", err)
		}
	})
}

// notificationCenterView draws the list, the do-not-disturb switch and the
// clear button.
func (a *App) notificationCenterView(c *ui.Context) ui.Element {
	th := a.m3Theme()
	c.SetTheme(&th.UI)
	if c.Shortcut(0, ui.KeyEscape) {
		a.notificationDeferred(a.hideNotificationCenter)
	}
	bounds := a.displayBounds()
	cardW, cardH := float32(notifyCenterW), float32(notifyCenterH)
	cardX := float32(bounds.W)/2 - cardW/2
	cardY := float32(bounds.H)/2 - cardH/2
	if cardX < 0 {
		cardX = 0
	}
	if cardY < 0 {
		cardY = 0
	}
	root := ui.Box(c).Fill().HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputPointerDown {
			return false
		}
		if ev.X >= cardX && ev.X <= cardX+cardW && ev.Y >= cardY && ev.Y <= cardY+cardH {
			return false
		}
		a.notificationDeferred(a.hideNotificationCenter)
		return true
	})
	cfg := a.config()
	a.mu.RLock()
	history := append([]notify.Notification(nil), a.notifications.history...)
	unread := a.unreadCount()
	a.mu.RUnlock()

	root.Children(func() {
		card := ui.Box(c).Absolute().Left(cardX).Top(cardY).Width(cardW).Height(cardH).
			Padding(16).Radius(m3.ShapeXXXL).
			Background(th.Scheme.SurfaceContainerHigh).
			Border(1, th.Scheme.OutlineVariant)
		card.Children(func() {
			col := ui.Column(c).Fill().Gap(12)
			col.Children(func() {
				head := ui.Row(c).FillWidth().Height(48).AlignItems(ui.Center).Gap(8)
				head.Children(func() {
					th.TextColor(c, "通知", m3.TitleLarge, th.Scheme.OnSurface)
					if unread > 0 {
						th.TextColor(c, fmt.Sprintf("%d 条未读", unread), m3.LabelSmall, th.Scheme.Primary)
					}
					ui.Box(c).Grow(1)
					a.centerToggle(c, th, "勿扰", cfg.Notifications.DoNotDisturb, func() {
						a.updateSettings(func(s *settings.Settings) {
							s.Notifications.DoNotDisturb = !s.Notifications.DoNotDisturb
						})
						a.syncToasts()
						a.invalidate(a.notificationCenterWindow())
					})
					a.centerToggle(c, th, "清空", false, a.clearNotifications)
					m3.IconButtonSized(c, th, "close", "关闭", 40, 20, false, func() {
						a.notificationDeferred(a.hideNotificationCenter)
					})
				})
				scroll := ui.Scroll(c).FillWidth().Grow(1)
				scroll = themedScroll(c, th, scroll).TrackScroll(&a.notifications.centerScroll)
				if len(history) == 0 {
					empty := ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center)
					empty.Children(func() {
						icons.El(c, "bell", 40, th.Scheme.OnSurfaceVariant)
						th.TextColor(c, "暂无通知", m3.BodyMedium, th.Scheme.OnSurfaceVariant)
					})
					return
				}
				scroll.Children(func() {
					list := ui.Column(c).FillWidth().Gap(8)
					list.Children(func() {
						for i := len(history) - 1; i >= 0; i-- {
							a.centerRow(c, th, history[i])
						}
					})
				})
			})
		})
	})
	return root
}

// centerToggle draws one small text button of the centre header.
func (a *App) centerToggle(c *ui.Context, th *m3.Theme, label string, active bool, onClick func()) {
	btn := ui.ButtonBase(c).Height(36).Padding(12, 0).Radius(m3.ShapeFull).
		AlignItems(ui.Center).Justify(ui.Center).OnClick(onClick)
	fg := th.Scheme.OnSurfaceVariant
	if active {
		btn = btn.Background(th.Scheme.SecondaryContainer)
		fg = th.Scheme.OnSecondaryContainer
	}
	btn.Children(func() {
		th.TextColor(c, label, m3.LabelMedium, fg)
	})
}

// centerRow draws one notification of the list.
func (a *App) centerRow(c *ui.Context, th *m3.Theme, n notify.Notification) {
	row := ui.Box(c).FillWidth().Padding(12).Radius(m3.ShapeXL).
		Background(th.Scheme.SurfaceContainerLow)
	row.Children(func() {
		col := ui.Column(c).FillWidth().Gap(4)
		col.Children(func() {
			head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8)
			head.Children(func() {
				a.notificationIcon(c, n, 24)
				th.TextColor(c, n.AppName, m3.LabelMedium, th.Scheme.OnSurfaceVariant)
				ui.Box(c).Grow(1)
				th.TextColor(c, n.Created.Format("01-02 15:04"), m3.LabelSmall, th.Scheme.OnSurfaceVariant)
			})
			th.TextColor(c, n.Summary, m3.LabelLarge, th.Scheme.OnSurface)
			if n.Body != "" {
				th.TextColor(c, n.Body, m3.BodySmall, th.Scheme.OnSurfaceVariant).MaxLines(3)
			}
		})
	})
}

// clearNotifications drops the whole history.
func (a *App) clearNotifications() {
	a.mu.Lock()
	ids := make([]uint32, 0, len(a.notifications.history))
	for _, n := range a.notifications.history {
		ids = append(ids, n.ID)
	}
	a.notifications.history = nil
	a.notifications.dismissed = map[uint32]bool{}
	a.notifications.images = map[uint32]*ui.Bitmap{}
	for id, t := range a.notifications.timers {
		t.Stop()
		delete(a.notifications.timers, id)
	}
	a.mu.Unlock()
	if a.notifications.server != nil {
		for _, id := range ids {
			a.notifications.server.Close(id, 2)
		}
	}
	a.syncToasts()
	a.invalidateNotificationViews()
}

// unreadCount counts the notifications not marked read. Callers hold the
// lock or are on the UI thread between builds.
func (a *App) unreadCount() int {
	n := 0
	for _, item := range a.notifications.history {
		if !item.Read {
			n++
		}
	}
	return n
}

// notificationDeferred runs one centre state change after the build.
func (a *App) notificationDeferred(fn func()) {
	if w := a.notificationCenterWindow(); w != nil {
		w.Update(fn)
		return
	}
	fn()
}
