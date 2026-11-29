package media

import "testing"

func TestVideoBudget(t *testing.T) {
	cases := []struct {
		name         string
		w, h         int
		wantW, wantH int
	}{
		{"1080p keeps its size", 1920, 1080, 1920, 1080},
		{"1440p drops to 1080p", 2560, 1440, 1920, 1080},
		{"4K drops to three quarters", 3840, 2160, 2880, 1620},
		{"a small screen keeps its size", 1366, 768, 1366, 768},
		{"no screen has no budget", 0, 0, 0, 0},
	}
	for _, c := range cases {
		w, h := videoBudget(c.w, c.h)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: videoBudget(%d, %d) = %d, %d, want %d, %d", c.name, c.w, c.h, w, h, c.wantW, c.wantH)
		}
	}
}

func TestFitBox(t *testing.T) {
	cases := []struct {
		name             string
		w, h, maxW, maxH int
		wantW, wantH     int
	}{
		{"a wide picture shrinks to the box", 3840, 2160, 1920, 1080, 1920, 1080},
		{"a tall picture shrinks to the box", 1080, 1920, 1920, 1080, 608, 1080},
		{"a picture inside the box keeps its size", 640, 480, 1920, 1080, 640, 480},
		{"no limits keep the size", 3840, 2160, 0, 0, 3840, 2160},
	}
	for _, c := range cases {
		w, h := fitBox(c.w, c.h, c.maxW, c.maxH)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: fitBox(%d, %d, %d, %d) = %d, %d, want %d, %d", c.name, c.w, c.h, c.maxW, c.maxH, w, h, c.wantW, c.wantH)
		}
	}
}
