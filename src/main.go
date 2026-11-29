// Command lintel starts the Wayland desktop shell. It must run inside a
// Wayland session; on niri it creates layer-shell overlay bars.
package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"

	"github.com/ekumel/lintel/src/app"
)

// appVersion is stamped by the flake release build.
var appVersion = "0.4.5-wallpaper-playback"

func main() {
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
		log.Fatalf("lintel %s: %v", appVersion, err)
	}
}
