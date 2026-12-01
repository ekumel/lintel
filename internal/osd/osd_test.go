package osd

import "testing"

func TestParseVolume(t *testing.T) {
	cases := []struct {
		in    string
		value int
		muted bool
		ok    bool
	}{
		{"Volume: 0.42", 42, false, true},
		{"Volume: 0.05 [MUTED]", 5, true, true},
		{"Volume: 1.00", 100, false, true},
		{"Volume: 1.50", 100, false, true},
		{"Volume: 0.00", 0, false, true},
	}
	for _, c := range cases {
		ev, ok := ParseVolume(c.in)
		if ok != c.ok || ev.Value != c.value || ev.Muted != c.muted {
			t.Errorf("ParseVolume(%q) = %+v, %v; want %d/%v/%v", c.in, ev, ok, c.value, c.muted, c.ok)
		}
	}
}

func TestParseBacklight(t *testing.T) {
	cases := []struct {
		raw   string
		max   string
		value int
		ok    bool
	}{
		{"0", "100", 0, true},
		{"100", "100", 100, true},
		{"51", "100", 51, true},
		{"1", "3", 33, true},
		{"2", "3", 67, true},
		{"120", "100", 100, true},
		{"", "100", 0, false},
		{"10", "0", 0, false},
		{"-1", "100", 0, false},
		{"10", "", 0, false},
	}
	for _, c := range cases {
		value, ok := ParseBacklight(c.raw, c.max)
		if ok != c.ok || value != c.value {
			t.Errorf("ParseBacklight(%q, %q) = %d, %v; want %d, %v", c.raw, c.max, value, ok, c.value, c.ok)
		}
	}
}

func TestParseInputMethod(t *testing.T) {
	body := []any{"rime", "中州韵", "", "fcitx-rime", "ㄓ", "zh", "rime", true, "", map[string]any{}}
	label, ok := ParseInputMethod(body)
	if !ok || label != "中州韵" {
		t.Fatalf("ParseInputMethod = %q, %v", label, ok)
	}
	if _, ok := ParseInputMethod(nil); ok {
		t.Fatal("empty reply should not report a label")
	}
	if label, ok := ParseInputMethod([]any{"keyboard-us", ""}); !ok || label != "keyboard-us" {
		t.Fatalf("id fallback = %q, %v", label, ok)
	}
}
