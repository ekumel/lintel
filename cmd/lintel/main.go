// Command lintel starts the Wayland desktop shell. It must run inside a
// Wayland session; on niri it creates layer-shell overlay bars.
package main

import (
	"os"

	"github.com/egoist/mygo"

	"github.com/ekumel/lintel/internal/app"
	"github.com/ekumel/lintel/internal/clipboard"
	"github.com/ekumel/lintel/internal/logx"
)

// appVersion is stamped by the flake release build.
var appVersion = "0.5.0-clipboard-cli"

func main() {
	logx.Init()
	defer logx.Close()
	// RecoverPanic also runs during a panic on the main goroutine; the fatal
	// signal handler covers the C boundary.
	defer logx.RecoverPanic()
	logx.InstallCrashHandler()
	// The clipboard CLI must not initialize GTK or take the single-instance
	// lock; it talks to a running lintel over a Unix socket.
	if code, handled := clipboard.RunCLI(os.Args[1:]); handled {
		logx.Close()
		os.Exit(code)
	}
	mygo.App.SetName("lintel")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := app.New(appVersion)
	a.HandleArgs(os.Args[1:])
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		a.HandleArgs(args)
	})
	mygo.App.WhenReady(a.Start)
	if err := mygo.App.Run(); err != nil {
		logx.Fatalf("lintel %s: %v", appVersion, err)
	}
}
