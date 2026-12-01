// Package icons embeds lintel's stroke icons. All icons are 24×24,
// currentColor, and drawn once at startup.
package icons

import (
	"embed"
	"path"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
)

//go:embed svg/*.svg
var fs embed.FS

var all = map[string]*ui.SVG{}

func init() {
	entries, err := fs.ReadDir("svg")
	if err != nil {
		panic("icons: " + err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".svg") {
			continue
		}
		data, err := fs.ReadFile(path.Join("svg", e.Name()))
		if err != nil {
			panic("icons: " + err.Error())
		}
		name := strings.TrimSuffix(e.Name(), ".svg")
		all[name] = ui.MustParseSVG(data)
	}
	if len(all) == 0 {
		panic("icons: no icons embedded")
	}
}

// Get returns an icon by name. Unknown names fall back to a dot so a typo
// cannot take the shell down at runtime; TestEmbedded catches them.
func Get(name string) *ui.SVG {
	if s, ok := all[name]; ok {
		return s
	}
	return all["dot"]
}

// Names lists the available icons.
func Names() []string {
	out := make([]string, 0, len(all))
	for name := range all {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// El draws an icon at size DIPs in color.
func El(c *ui.Context, name string, size float32, color ui.Color) ui.Element {
	return ui.Icon(c, Get(name)).FontSize(size).TextColor(color)
}

// Set is the embedded icon set. Its methods make it usable as an m3.IconSource
// without importing m3: the interface is structural.
type Set struct{}

// Icon returns the embedded icon by name, falling back to the dot.
func (Set) Icon(name string) *ui.SVG { return Get(name) }
