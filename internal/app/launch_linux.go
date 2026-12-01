//go:build linux

package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"

	"github.com/ekumel/lintel/internal/logx"
)

// launchTimeout bounds the systemd-run call, not the application: gio leaves
// the scope and exits right after it hands the application to systemd.
const launchTimeout = 2 * time.Second

// launchApp starts a desktop entry in a session of its own and in a transient
// systemd scope, so the application outlives lintel, the terminal that started
// lintel and lintel's cgroup. The scope is PartOf the graphical session, so it
// still stops when niri ends the session. The plain MyGo launcher is the
// fallback when gio, systemd-run or the scope request is unavailable.
func launchApp(app mygo.InstalledApp) error {
	gio, err := exec.LookPath("gio")
	if err != nil {
		return mygo.Shell.LaunchApp(app)
	}
	runner, err := exec.LookPath("systemd-run")
	if err != nil {
		return mygo.Shell.LaunchApp(app)
	}

	unit := launchUnitName(app.ID)
	ctx, cancel := context.WithTimeout(context.Background(), launchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, runner,
		"--user", "--scope", "--collect", "--quiet", "--unit="+unit,
		// The scope belongs to the graphical session, not to niri's own unit:
		// niri-session stops graphical-session.target on exit, so the app dies
		// with the session, while a compositor-only restart leaves it alone.
		"--property=PartOf=graphical-session.target",
		"--", gio, "launch", app.Path)
	// setsid keeps the transient command out of lintel's process group, so a
	// Ctrl-C that ends lintel does not reach it either.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		defer devnull.Close()
		cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, devnull, devnull
	}
	logx.Debugf("lintel: 启动器启动 %s（unit %s）", app.ID, unit)
	if err := cmd.Start(); err != nil {
		logx.Warnf("lintel: systemd-run 启动 %s: %v，回退", app.Name, err)
		return mygo.Shell.LaunchApp(app)
	}
	err = cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		logx.Warnf("lintel: 启动 %s 超时，已交给 systemd", app.Name)
		return nil
	}
	if err != nil {
		logx.Warnf("lintel: gio 启动 %s: %v，回退", app.Name, err)
		return mygo.Shell.LaunchApp(app)
	}
	return nil
}

// launchUnitName builds the transient unit name: app-lintel-<escaped id>-<suffix>.
// systemd.unit(5) keeps letters, digits, ':', '_' and '.', turns '/' into '-'
// and escapes every other byte as \xNN. The id is cut before escaping so the
// escaping cannot push the name past the 255 byte limit.
func launchUnitName(id string) string {
	if id == "" {
		id = "app"
	}
	const prefix = "app-lintel-"
	suffix := "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	maxID := (255 - len(prefix) - len(suffix)) / 4
	if len(id) > maxID {
		id = id[:maxID]
	}
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == ':', c == '_', c == '.':
			b.WriteByte(c)
		case c == '/':
			b.WriteByte('-')
		default:
			fmt.Fprintf(&b, `\x%02x`, c)
		}
	}
	b.WriteString(suffix)
	return b.String()
}
