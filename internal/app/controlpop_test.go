package app

import (
	"testing"
	"time"

	"github.com/ekumel/lintel/internal/settings"
)

func TestFormatUptime(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{10 * time.Second, "刚刚"},
		{7 * time.Minute, "7 分钟"},
		{2*time.Hour + 9*time.Minute, "2 小时 9 分钟"},
		{26*time.Hour + 5*time.Minute, "1 天 2 小时"},
	}
	for _, tc := range cases {
		if got := formatUptime(tc.d); got != tc.want {
			t.Errorf("formatUptime(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestNavIDForWidgetDetail(t *testing.T) {
	if got := navIDFor(pageWidgetDetail); got != "bars" {
		t.Errorf("detail page rail ID = %q, want bars", got)
	}
	if got := navIDFor(pageBars); got != "bars" {
		t.Errorf("bar page rail ID = %q, want bars", got)
	}
}

func TestPopupAlong(t *testing.T) {
	const start, size, barStart, barEnd = 0, 1000, 40, 1400
	extent, margin := 200, 12
	cases := []struct {
		section settings.BarSection
		want    int
	}{
		{settings.SectionStart, barStart + margin},
		{settings.SectionCenter, start + (size-extent)/2},
		{settings.SectionEnd, barEnd - extent - margin},
	}
	for _, tc := range cases {
		if got := popupAlong(start, size, barStart, barEnd, tc.section, extent, margin); got != tc.want {
			t.Errorf("popupAlong(%s) = %d, want %d", tc.section, got, tc.want)
		}
	}
}
