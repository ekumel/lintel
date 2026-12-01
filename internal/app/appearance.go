package app

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/logx"
	"github.com/ekumel/lintel/internal/settings"
)

// iconTheme is one icon theme found on disk. Name is the human-readable
// [Icon Theme] Name from index.theme; Dir is the directory name GTK knows.
type iconTheme struct {
	Name string
	Dir  string
}

// loadAppearance prepares the font list and applies the saved icon theme.
// The icon theme must be set before the launcher looks up its first icon,
// which is why this runs from Start and not from the appearance page.
func (a *App) loadAppearance() {
	a.mu.Lock()
	themes := discoverIconThemes()
	cfg := a.cfg
	a.iconThemes = themes
	a.mu.Unlock()

	if cfg.Appearance.IconTheme != "" {
		if err := applyIconTheme(cfg.Appearance.IconTheme); err != nil {
			logx.Warnf("lintel: icon theme %q: %v", cfg.Appearance.IconTheme, err)
		}
	}
	a.loadFontFamilies()
}

// loadFontFamilies queries fontconfig once in the background and redraws the
// settings window when the list is ready. A missing fc-list is normal: the
// page then only offers the built-in family.
func (a *App) loadFontFamilies() {
	go func() {
		families := queryFontFamilies()
		a.mu.Lock()
		a.fontFamilies = families
		a.fontsLoaded = true
		a.mu.Unlock()
		mygo.RunOnMain(func() {
			if win := a.settingsWindow(); win != nil {
				a.invalidate(win)
			}
		})
	}()
}

// queryFontFamilies returns the fontconfig families, split at the commas
// fontconfig uses for aliases, deduplicated and sorted.
func queryFontFamilies() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-list", ":", "family").Output()
	if err != nil {
		return nil
	}
	return splitFontFamilies(string(out))
}

// splitFontFamilies turns fc-list output into a sorted family list.
func splitFontFamilies(out string) []string {
	seen := make(map[string]bool)
	var families []string
	for _, line := range strings.Split(out, "\n") {
		for _, part := range strings.Split(line, ",") {
			name := strings.TrimSpace(part)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			families = append(families, name)
		}
	}
	sort.Slice(families, func(i, j int) bool {
		return strings.ToLower(families[i]) < strings.ToLower(families[j])
	})
	return families
}

// fontFamilyOptions returns the dropdown entries: the built-in default
// first, then every family fontconfig knows.
func (a *App) fontFamilyOptions() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	options := []string{settings.DefaultFontFamily}
	for _, family := range a.fontFamilies {
		if family != settings.DefaultFontFamily {
			options = append(options, family)
		}
	}
	return options
}

// setFontFamily applies a font family to lintel only and rebuilds the theme.
func (a *App) setFontFamily(family string) {
	if family == settings.DefaultFontFamily {
		family = ""
	}
	a.updateSettings(func(s *settings.Settings) { s.Appearance.FontFamily = family })
	a.applyAppearance()
}

// setFontScale applies a type-scale percentage to lintel only.
func (a *App) setFontScale(scale int) {
	a.updateSettings(func(s *settings.Settings) { s.Appearance.FontScale = scale })
	a.applyAppearance()
}

// setMatugenTemplates turns the user's matugen templates on or off. Enabling
// it runs the templates once with the current seed, even when the palette
// itself does not change.
func (a *App) setMatugenTemplates(on bool) {
	a.updateSettings(func(s *settings.Settings) { s.Appearance.MatugenTemplates = on })
	a.mu.Lock()
	a.matugenKey = ""
	a.mu.Unlock()
	a.applyAppearance()
}

// applyAppearance rebuilds the cached theme and repaints every window. Both
// font settings take effect immediately, without a restart.
func (a *App) applyAppearance() {
	a.refreshTheme()
	a.invalidateAll()
	if win := a.settingsWindow(); win != nil {
		a.invalidate(win)
	}
}

// iconThemeOptions returns the dropdown entries, with the system default
// first. The returned list parallels a.iconThemeList.
func (a *App) iconThemeOptions() ([]string, []iconTheme) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	themes := append([]iconTheme(nil), a.iconThemes...)
	return append([]string{"系统默认"}, iconThemeNames(themes)...), themes
}

func iconThemeNames(themes []iconTheme) []string {
	names := make([]string, 0, len(themes))
	for _, theme := range themes {
		names = append(names, theme.Name)
	}
	return names
}

// setIconTheme applies a theme to lintel's GTK icon lookup. An empty
// directory restores the system theme.
func (a *App) setIconTheme(dir string) {
	a.updateSettings(func(s *settings.Settings) { s.Appearance.IconTheme = dir })
	if err := applyIconTheme(dir); err != nil {
		logx.Warnf("lintel: icon theme %q: %v", dir, err)
	}
	// Icons are cached by file path, so a new theme must not reuse them.
	a.mu.Lock()
	a.launcher.icons = make(map[string]*ui.Bitmap)
	a.launcher.missed = make(map[string]bool)
	a.mu.Unlock()
	a.invalidateAll()
	if win := a.settingsWindow(); win != nil {
		a.invalidate(win)
	}
}

// discoverIconThemes lists the icon themes below the XDG icon directories.
// Themes are searched in the same order GTK uses: the user's data directory
// first, then the system ones, then the legacy ~/.icons.
func discoverIconThemes() []iconTheme {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".local", "share", "icons"))
		roots = append(roots, filepath.Join(home, ".icons"))
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range filepath.SplitList(dataDirs) {
		if dir != "" {
			roots = append(roots, filepath.Join(dir, "icons"))
		}
	}

	seen := make(map[string]bool)
	var themes []iconTheme
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := entry.Name()
			if dir == "hicolor" || seen[dir] {
				continue
			}
			name, ok := readIconThemeName(filepath.Join(root, dir, "index.theme"))
			if !ok {
				continue
			}
			seen[dir] = true
			themes = append(themes, iconTheme{Name: name, Dir: dir})
		}
	}
	sort.Slice(themes, func(i, j int) bool {
		return strings.ToLower(themes[i].Name) < strings.ToLower(themes[j].Name)
	})
	return themes
}

// readIconThemeName reads the [Icon Theme] Name of an index.theme file.
func readIconThemeName(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 64*1024 {
		return "", false
	}
	name, ok := parseIconThemeName(data)
	if !ok {
		return "", false
	}
	return name, true
}

// parseIconThemeName extracts the Name key of the [Icon Theme] section.
func parseIconThemeName(data []byte) (string, bool) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	section := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		if section != "Icon Theme" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "Name" {
			continue
		}
		name := strings.TrimSpace(value)
		if name == "" {
			return "", false
		}
		return name, true
	}
	return "", false
}
