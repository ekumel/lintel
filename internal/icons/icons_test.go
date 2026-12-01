package icons

import "testing"

func TestEmbedded(t *testing.T) {
	names := Names()
	if len(names) < 20 {
		t.Fatalf("only %d icons embedded", len(names))
	}
	want := []string{"logo", "wifi", "bluetooth", "volume", "brightness", "lock", "screenshot", "power"}
	for _, name := range want {
		if Get(name) == nil {
			t.Errorf("missing icon %q", name)
		}
	}
	if Get("does-not-exist") != Get("dot") {
		t.Error("unknown icon should fall back to dot")
	}
}

func TestSettingsIcons(t *testing.T) {
	for _, name := range []string{"settings", "clock", "info", "palette"} {
		if Get(name) == nil {
			t.Errorf("missing settings icon %q", name)
		}
	}
}
