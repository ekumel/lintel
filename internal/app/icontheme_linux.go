package app

import (
	"errors"
	"fmt"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
)

// gtkIconTheme is the minimal GTK3 binding needed to switch the icon theme
// of this process. GTK has no per-window icon theme: the default
// GtkIconTheme is process-wide, so this changes lintel only and never writes
// the user's GTK configuration.
type gtkIconTheme struct {
	getDefault func() uintptr
	setCustom  func(theme uintptr, name *byte)
}

var (
	iconThemeOnce sync.Once
	iconThemeGTK  gtkIconTheme
	iconThemeErr  error
)

func bindGTKIconTheme() (gtkIconTheme, error) {
	lib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return gtkIconTheme{}, fmt.Errorf("gtk3: %w", err)
	}
	var b gtkIconTheme
	bindings := []struct {
		name string
		dst  any
	}{
		{"gtk_icon_theme_get_default", &b.getDefault},
		{"gtk_icon_theme_set_custom_theme", &b.setCustom},
	}
	for _, binding := range bindings {
		addr, err := purego.Dlsym(lib, binding.name)
		if err != nil {
			return gtkIconTheme{}, fmt.Errorf("%s: %w", binding.name, err)
		}
		purego.RegisterFunc(binding.dst, addr)
	}
	return b, nil
}

// applyIconTheme sets the process-local GTK icon theme. An empty name
// restores the system default. It must be called on the UI thread.
func applyIconTheme(name string) error {
	iconThemeOnce.Do(func() {
		iconThemeGTK, iconThemeErr = bindGTKIconTheme()
	})
	if iconThemeErr != nil {
		return iconThemeErr
	}
	theme := iconThemeGTK.getDefault()
	if theme == 0 {
		return errors.New("gtk icon theme is not available")
	}
	if name == "" {
		iconThemeGTK.setCustom(theme, nil)
		return nil
	}
	cname, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	iconThemeGTK.setCustom(theme, cname)
	return nil
}
