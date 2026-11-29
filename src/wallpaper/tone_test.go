package wallpaper

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func solid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestClassifySolidColors(t *testing.T) {
	cases := []struct {
		name string
		c    color.NRGBA
		want Tone
	}{
		{"black", color.NRGBA{0, 0, 0, 255}, ToneDark},
		{"white", color.NRGBA{255, 255, 255, 255}, ToneLight},
		{"navy", color.NRGBA{32, 32, 96, 255}, ToneDark},
		{"cream", color.NRGBA{240, 224, 192, 255}, ToneLight},
		{"mid gray", color.NRGBA{128, 128, 128, 255}, ToneLight},
	}
	for _, c := range cases {
		if got := Classify(solid(32, 32, c.c)); got != c.want {
			t.Errorf("Classify(%s) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestClassifyIgnoresTransparentPixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 255})
	img.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 0})
	if got := Classify(img); got != ToneLight {
		t.Errorf("Classify(one white, one transparent) = %v, want light", got)
	}
	if got := Classify(solid(4, 4, color.NRGBA{0, 0, 0, 0})); got != ToneUnknown {
		t.Errorf("Classify(all transparent) = %v, want unknown", got)
	}
}

func TestClassifyEmptyImage(t *testing.T) {
	if got := Classify(nil); got != ToneUnknown {
		t.Errorf("Classify(nil) = %v, want unknown", got)
	}
	if got := Classify(image.NewNRGBA(image.Rect(0, 0, 0, 0))); got != ToneUnknown {
		t.Errorf("Classify(empty) = %v, want unknown", got)
	}
}

func TestArtToneOnce(t *testing.T) {
	img := solid(64, 64, color.NRGBA{0, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	art := &Art{raw: buf.Bytes()}
	if got := art.Tone(); got != ToneDark {
		t.Errorf("Art.Tone() = %v, want dark", got)
	}
	if got := (&Art{}).Tone(); got != ToneUnknown {
		t.Errorf("empty Art.Tone() = %v, want unknown", got)
	}
}
