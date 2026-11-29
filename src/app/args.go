package app

import "github.com/egoist/mygo"

// SettingsRequested reports whether args ask lintel to open its settings
// window. It is the recovery path when the configuration has zero bars.
func SettingsRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--settings" {
			return true
		}
	}
	return false
}

// LauncherRequested reports whether args ask lintel to open the launcher.
func LauncherRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--launcher" {
			return true
		}
	}
	return false
}

// DashboardRequested reports whether args ask lintel to open the dashboard.
func DashboardRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--dashboard" {
			return true
		}
	}
	return false
}

// HandleArgs is called for the first instance before Start and for later
// instances while the first one is running.
func (a *App) HandleArgs(args []string) {
	settingsWanted := SettingsRequested(args)
	launcherWanted := LauncherRequested(args)
	dashboardWanted := DashboardRequested(args)
	if !settingsWanted && !launcherWanted && !dashboardWanted {
		return
	}
	a.mu.Lock()
	started := a.started
	if !started {
		if settingsWanted {
			a.pendingSettings = true
		}
		if launcherWanted {
			a.pendingLauncher = true
		}
		if dashboardWanted {
			a.pendingDashboard = true
		}
	}
	a.mu.Unlock()
	if !started {
		return
	}
	mygo.RunOnMain(func() {
		if settingsWanted {
			a.showSettings()
		}
		if launcherWanted {
			a.showLauncher()
		}
		if dashboardWanted {
			a.showDashboard()
		}
	})
}
