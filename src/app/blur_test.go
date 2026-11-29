package app

import "testing"

func TestPopBlurRectFollowsTheCard(t *testing.T) {
	x, y, w, h, r := popBlurRect(100, 200, 400, 300, 24, 1)
	if x != 100 || y != 200 || w != 400 || h != 300 || r != 24 {
		t.Fatalf("open card = %d,%d %dx%d r%d, want 100,200 400x300 r24", x, y, w, h, r)
	}

	x, y, w, h, r = popBlurRect(100, 200, 400, 300, 24, 0)
	if x != 112 || y != 209 || w != 376 || h != 282 || r != 23 {
		t.Fatalf("closed card = %d,%d %dx%d r%d, want 112,209 376x282 r23", x, y, w, h, r)
	}
	if x+w/2 != 300 || y+h/2 != 350 {
		t.Fatalf("closed card centre = %d,%d, want 300,350", x+w/2, y+h/2)
	}
}
