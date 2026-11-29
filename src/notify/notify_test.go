package notify

import (
	"image"
	"testing"
)

func TestClean(t *testing.T) {
	cases := []struct{ in, want string }{
		{"<b>你好</b>  世界", "你好 世界"},
		{"a &amp; b", "a & b"},
		{"  line\n\tbreak  ", "line break"},
		{"<i>没有</i>闭合", "没有闭合"},
	}
	for _, c := range cases {
		if got := Clean(c.in, 0); got != c.want {
			t.Errorf("Clean(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Clean("一二三四", 3); got != "一二三" {
		t.Errorf("Clean limit = %q", got)
	}
}

func TestImageFromData(t *testing.T) {
	data := []byte{
		255, 0, 0, 255, 0, 255, 0, 128,
		0, 0, 255, 255, 255, 255, 255, 255,
	}
	got, err := imageFromData([]any{int32(2), int32(2), int32(8), true, int32(8), int32(4), data})
	if err != nil {
		t.Fatalf("imageFromData: %v", err)
	}
	if got.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("bounds = %v", got.Bounds())
	}
	if _, _, _, a := got.At(0, 1).RGBA(); a != 0xffff {
		t.Errorf("alpha = %v", a)
	}
	bad := []struct {
		name string
		args []any
	}{
		{"short", []any{int32(2)}},
		{"zero width", []any{int32(0), int32(2), int32(8), true, int32(8), int32(4), data}},
		{"bits", []any{int32(2), int32(2), int32(8), true, int32(16), int32(4), data}},
		{"stride", []any{int32(2), int32(2), int32(2), true, int32(8), int32(4), data}},
		{"channels", []any{int32(2), int32(2), int32(8), true, int32(8), int32(2), data}},
	}
	for _, b := range bad {
		if _, err := imageFromData(b.args); err == nil {
			t.Errorf("%s: expected an error", b.name)
		}
	}
}

func TestNotifyIDs(t *testing.T) {
	s := NewServer("test", Callbacks{})
	body := func(replaces uint32) []any {
		return []any{"app", replaces, "icon", "summary", "body", []any{}, map[string]any{}, int32(5000)}
	}
	if _, id, err := s.notify(body(0)); err != nil || id[0].(uint32) != 1 {
		t.Fatalf("first id = %v, err = %v", id, err)
	}
	if _, id, _ := s.notify(body(0)); id[0].(uint32) != 2 {
		t.Fatalf("second id = %v", id)
	}
	if _, id, _ := s.notify(body(2)); id[0].(uint32) != 2 {
		t.Fatalf("replaced id = %v", id)
	}
	if _, id, _ := s.notify(body(99)); id[0].(uint32) != 3 {
		t.Fatalf("unknown replaces id = %v", id)
	}
}

func TestParseHints(t *testing.T) {
	urgency, resident, desktop, path, data := parseHints(map[string]any{
		"urgency":       uint8(2),
		"resident":      true,
		"desktop-entry": "firefox",
		"image-path":    "/tmp/a.png",
		"image-data":    []any{},
	})
	if urgency != 2 || !resident || desktop != "firefox" || path != "/tmp/a.png" || data == nil {
		t.Fatalf("hints = %d %v %q %q %v", urgency, resident, desktop, path, data)
	}
	if urgency, _, _, _, _ := parseHints(nil); urgency != 1 {
		t.Fatalf("default urgency = %d", urgency)
	}
}
