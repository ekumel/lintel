package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/ekumel/lintel/internal/m3"
	"github.com/ekumel/lintel/internal/settings"
)

// TestRefreshThemeDoesNotDeadlock guards against taking the settings lock a
// second time while refreshTheme already holds it.
func TestRefreshThemeDoesNotDeadlock(t *testing.T) {
	a := &App{cfg: settings.Default(), dark: true}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.refreshTheme()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("refreshTheme did not finish; the settings lock is re-entered")
	}
}

func TestRefreshThemeUsesConfiguredAlgorithm(t *testing.T) {
	a := &App{cfg: settings.Default(), dark: true}
	a.cfg.Algorithm = settings.AlgorithmMonochrome
	a.refreshTheme()
	seed := ui.Hex(a.cfg.StaticColor)
	want := m3.NewSchemeVariant(seed, true, m3.VariantMonochrome)
	if a.theme.Scheme.Primary != want.Primary {
		t.Fatalf("primary = %v, want monochrome %v", a.theme.Scheme.Primary, want.Primary)
	}
	if want.Primary == m3.NewSchemeVariant(seed, true, m3.VariantTonalSpot).Primary {
		t.Fatal("monochrome and tonal-spot produced the same primary; test seed is not discriminating")
	}
}
