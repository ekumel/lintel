package app

import (
	"testing"
	"time"

	"github.com/ekumel/lintel/internal/settings"
)

func TestTransitionProgress(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want float32
	}{
		{-time.Second, 0},
		{0, 0},
		{wallpaperTransition / 2, 0.875},
		{wallpaperTransition, 1},
		{wallpaperTransition * 2, 1},
	}
	for _, c := range cases {
		if got := transitionProgress(c.in, wallpaperTransition); got != c.want {
			t.Errorf("transitionProgress(%s) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestTransitionProgressCustomLength(t *testing.T) {
	if got := transitionProgress(500*time.Millisecond, time.Second); got != 0.875 {
		t.Errorf("half of a one-second transition = %v, want 0.875", got)
	}
	if got := transitionProgress(time.Second, 0); got != 1 {
		t.Errorf("zero length = %v, want 1", got)
	}
}

func TestPickTransition(t *testing.T) {
	included := []settings.Transition{settings.TransitionWipe, settings.TransitionDisc}
	if got := pickTransition(included, 1); got != settings.TransitionDisc {
		t.Errorf("choice 1 = %q, want disc", got)
	}
	if got := pickTransition(included, -1); got != settings.TransitionDisc {
		t.Errorf("negative choice = %q, want disc", got)
	}
	if got := pickTransition(nil, 0); got != settings.TransitionFade {
		t.Errorf("empty included = %q, want fade", got)
	}
}
