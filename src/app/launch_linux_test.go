//go:build linux

package app

import (
	"strings"
	"testing"
)

func TestLaunchUnitName(t *testing.T) {
	cases := []struct {
		id string
		// want contains a substring the escaped form must have.
		want string
	}{
		{"org.gnome.Nautilus.desktop", "app-lintel-org.gnome.Nautilus.desktop-"},
		{"org/example/App.desktop", "app-lintel-org-example-App.desktop-"},
		{"a b@c", `app-lintel-a\x20b\x40c-`},
		{"", "app-lintel-app-"},
	}
	for _, tc := range cases {
		name := launchUnitName(tc.id)
		if !strings.HasPrefix(name, tc.want) {
			t.Errorf("launchUnitName(%q) = %q, want prefix %q", tc.id, name, tc.want)
		}
		if len(name) > 255 {
			t.Errorf("launchUnitName(%q) is %d bytes, want at most 255", tc.id, len(name))
		}
	}
}

func TestLaunchUnitNameBoundsLongIDs(t *testing.T) {
	name := launchUnitName(strings.Repeat("x", 4096))
	if len(name) > 255 {
		t.Fatalf("launchUnitName(long id) is %d bytes, want at most 255", len(name))
	}
	if !strings.HasPrefix(name, "app-lintel-") {
		t.Fatalf("launchUnitName(long id) = %q, want the app-lintel- prefix", name)
	}
}
