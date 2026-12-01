package wallpaper

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var seedPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func TestPresetsAreConsistent(t *testing.T) {
	seen := map[string]bool{}
	list := Presets()
	if len(list) != 6 {
		t.Fatalf("got %d presets, want 6", len(list))
	}
	for _, p := range list {
		if seen[p.ID] {
			t.Fatalf("duplicate preset ID %q", p.ID)
		}
		seen[p.ID] = true
		if p.Name == "" {
			t.Errorf("preset %q has no name", p.ID)
		}
		if !seedPattern.MatchString(p.Seed) {
			t.Errorf("preset %q seed %q is not #rrggbb", p.ID, p.Seed)
		}
		data, err := p.Bytes()
		if err != nil {
			t.Fatalf("preset %q bytes: %v", p.ID, err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("preset %q is not an image: %v", p.ID, err)
		}
		if cfg.Width != 1920 || cfg.Height != 1080 {
			t.Errorf("preset %q is %dx%d, want 1920x1080", p.ID, cfg.Width, cfg.Height)
		}
	}
	if _, ok := Lookup("missing"); ok {
		t.Fatal("Lookup accepted an unknown ID")
	}
	if Default().ID != "dark" {
		t.Fatalf("default preset is %q", Default().ID)
	}
}

func pngFile(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, G: 40, B: 90, A: 255})
	img.Set(1, 1, color.RGBA{R: 20, G: 80, B: 160, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "source.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 200, G: 40, B: 90, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wall.png")
	writePNG(t, path)
	art, err := DecodeFile(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	if art.Full == nil || art.Thumb == nil {
		t.Fatal("DecodeFile returned an incomplete art")
	}
	if _, err := DecodeFile(filepath.Join(t.TempDir(), "missing.png"), 2); err == nil {
		t.Fatal("DecodeFile accepted a missing file")
	}
}

func TestFileSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "size.png")
	writePNG(t, path)
	got, ok := FileSize(path)
	if !ok {
		t.Fatal("FileSize rejected a PNG")
	}
	if got != image.Pt(4, 4) {
		t.Fatalf("FileSize = %v, want 4x4", got)
	}
	if _, ok := FileSize(filepath.Join(t.TempDir(), "missing.png")); ok {
		t.Fatal("FileSize accepted a missing file")
	}
}
