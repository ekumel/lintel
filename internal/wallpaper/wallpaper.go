// Package wallpaper owns lintel's built-in wallpapers, image import and the
// scaled copies used by transitions. It has no window or theme code: the app
// decides what to draw.
package wallpaper

import (
	"embed"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Preset is one of the wallpapers embedded in the binary.
type Preset struct {
	ID   string
	Name string
	// Seed is the fallback color used when matugen is unavailable.
	Seed string
}

//go:embed assets/*.jpg
var assets embed.FS

var presets = []Preset{
	{ID: "dark", Name: "Dark", Seed: "#6A4EAA"},
	{ID: "bloom", Name: "Bloom", Seed: "#C2457F"},
	{ID: "orchid", Name: "Orchid", Seed: "#6E59C8"},
	{ID: "garden", Name: "Garden", Seed: "#3F8F6A"},
	{ID: "field", Name: "Field", Seed: "#B98A3C"},
	{ID: "dune", Name: "Dune", Seed: "#B4632F"},
}

// Presets lists the built-in wallpapers in display order.
func Presets() []Preset {
	out := make([]Preset, len(presets))
	copy(out, presets)
	return out
}

// Lookup finds a preset by ID.
func Lookup(id string) (Preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// Default returns the preset shown on a fresh install.
func Default() Preset {
	p, _ := Lookup("dark")
	return p
}

// Bytes returns the encoded JPEG of a built-in wallpaper.
func (p Preset) Bytes() ([]byte, error) {
	return assets.ReadFile("assets/" + p.ID + ".jpg")
}

// CacheFile writes a built-in wallpaper to the cache directory and returns
// the path, so tools that only read files (matugen) can inspect it. The file
// is reused when it already has the embedded size.
func (p Preset) CacheFile() (string, error) {
	data, err := p.Bytes()
	if err != nil {
		return "", err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("wallpaper: cache dir: %w", err)
	}
	dir := filepath.Join(base, "lintel", "wallpaper")
	path := filepath.Join(dir, p.ID+".jpg")
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(data)) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("wallpaper: create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".preset-*")
	if err != nil {
		return "", fmt.Errorf("wallpaper: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", fmt.Errorf("wallpaper: write %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("wallpaper: close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", fmt.Errorf("wallpaper: rename %s: %w", path, err)
	}
	return path, nil
}

// Art is one decoded wallpaper: the full image, a thumbnail and, on demand,
// the low-resolution copies a pixelated transition needs.
type Art struct {
	Full  *ui.Bitmap
	Thumb *ui.Bitmap

	raw []byte

	mu  sync.Mutex
	pix [3]*ui.Bitmap

	toneOnce sync.Once
	tone     Tone
}

// Decode decodes raw image bytes. The thumbnail is no larger than thumbSide
// pixels on its long edge.
func Decode(raw []byte, thumbSide int) (*Art, error) {
	full, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil, fmt.Errorf("wallpaper: decode: %w", err)
	}
	thumb, err := ui.DecodeBitmapScaled(raw, thumbSide)
	if err != nil {
		return nil, fmt.Errorf("wallpaper: decode thumbnail: %w", err)
	}
	return &Art{Full: full, Thumb: thumb, raw: raw}, nil
}

// Pixel returns the pixelated bitmap at level 0 (64 px), 1 (128 px) or 2
// (256 px). It returns nil when the copy cannot be decoded.
func (a *Art) Pixel(level int) *ui.Bitmap {
	if level < 0 || level >= len(a.pix) {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pix[level] != nil {
		return a.pix[level]
	}
	side := []int{64, 128, 256}[level]
	b, err := ui.DecodeBitmapScaled(a.raw, side)
	if err != nil {
		return nil
	}
	b = b.Pixelated()
	a.pix[level] = b
	return b
}

// FileSize reads the pixel size of a picture without decoding it. It reports
// false for a format the standard library does not know, such as the ones
// ffmpeg converts.
func FileSize(path string) (image.Point, bool) {
	file, err := os.Open(path)
	if err != nil {
		return image.Point{}, false
	}
	defer file.Close()
	cfg, _, err := image.DecodeConfig(file)
	if err != nil {
		return image.Point{}, false
	}
	return image.Pt(cfg.Width, cfg.Height), true
}

// DecodeFile reads and decodes an image file.
func DecodeFile(path string, thumbSide int) (*Art, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("wallpaper: read %s: %w", path, err)
	}
	art, err := Decode(data, thumbSide)
	if err != nil {
		return nil, err
	}
	return art, nil
}
