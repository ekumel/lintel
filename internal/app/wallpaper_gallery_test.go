package app

import (
	"image"
	"testing"

	"github.com/ekumel/lintel/internal/settings"
)

func TestSortGallery(t *testing.T) {
	in := []string{"b.png", "c.png", "a.png"}
	asc := sortGallery(in, settings.SortNameAsc)
	wantAsc := []string{"a.png", "b.png", "c.png"}
	for i := range wantAsc {
		if asc[i] != wantAsc[i] {
			t.Fatalf("ascending = %v, want %v", asc, wantAsc)
		}
	}
	desc := sortGallery(in, settings.SortNameDesc)
	wantDesc := []string{"c.png", "b.png", "a.png"}
	for i := range wantDesc {
		if desc[i] != wantDesc[i] {
			t.Fatalf("descending = %v, want %v", desc, wantDesc)
		}
	}
	if in[0] != "b.png" {
		t.Errorf("sortGallery modified its input: %v", in)
	}
}

func TestGalleryNext(t *testing.T) {
	seq := func(int) int { return 0 }
	cases := []struct {
		name  string
		index int
		n     int
		mode  string
		pick  func(int) int
		want  int
	}{
		{"sequential", 0, 3, settings.RotateSequential, seq, 1},
		{"sequential wraps", 2, 3, settings.RotateSequential, seq, 0},
		{"sequential unknown", -1, 3, settings.RotateSequential, seq, 0},
		{"random never repeats", 1, 3, settings.RotateRandom, func(int) int { return 0 }, 2},
		{"random can go back", 1, 3, settings.RotateRandom, func(int) int { return 1 }, 0},
		{"random single", 0, 1, settings.RotateRandom, func(int) int { return 0 }, 0},
		{"empty", 0, 0, settings.RotateSequential, seq, -1},
	}
	for _, c := range cases {
		if got := galleryNext(c.index, c.n, c.mode, c.pick); got != c.want {
			t.Errorf("%s: galleryNext(%d,%d,%q) = %d, want %d", c.name, c.index, c.n, c.mode, got, c.want)
		}
	}
}

func TestNeedsRescaleSize(t *testing.T) {
	screen := image.Pt(2560, 1440)
	cases := []struct {
		name string
		w, h int
		want bool
	}{
		{"exact fit", 2560, 1440, false},
		{"smaller on both sides", 1280, 720, true},
		{"smaller width", 1280, 1440, true},
		{"smaller height", 2560, 720, true},
		{"larger on both sides", 3840, 2160, true},
		{"panorama", 10000, 1000, false},
		{"tall poster", 1000, 10000, false},
		{"larger width only", 3000, 1440, false},
		{"larger height only", 2560, 1600, false},
		{"unknown size", 0, 0, false},
	}
	for _, c := range cases {
		if got := needsRescaleSize(c.w, c.h, screen); got != c.want {
			t.Errorf("%s: needsRescaleSize(%d,%d) = %v, want %v", c.name, c.w, c.h, got, c.want)
		}
	}
}
