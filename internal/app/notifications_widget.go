package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/niri"
	"github.com/ekumel/lintel/internal/system"
)

// notificationsWidget is the bell button of the bars. An unread count sits
// on its top-right corner.
func (a *App) notificationsWidget(c *ui.Context, env widgetEnv, th *m3.Theme, _ niri.Snapshot, _ system.Snapshot, _ bool) {
	size := float32(env.Size)
	if size <= 0 {
		size = 32
	}
	scale := size / 32
	target := size - 6*scale
	a.mu.RLock()
	unread := a.unreadCount()
	a.mu.RUnlock()

	box := ui.Box(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center)
	box.Children(func() {
		m3.IconButtonSized(c, th, "bell", "通知", target, target*0.55, false, a.toggleNotificationCenter)
		if unread <= 0 {
			return
		}
		badge := ui.Box(c).Absolute().Right(0).Top(0).
			Height(16).MinWidth(16).Padding(3, 0).
			Radius(8).Background(th.Scheme.Primary).
			AlignItems(ui.Center).Justify(ui.Center)
		badge.Children(func() {
			label := fmt.Sprintf("%d", unread)
			if unread > 9 {
				label = "9+"
			}
			th.TextColor(c, label, m3.LabelSmall, th.Scheme.OnPrimary)
		})
	})
}
