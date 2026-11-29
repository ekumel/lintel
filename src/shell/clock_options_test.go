package shell

import (
	"testing"
	"time"
)

func TestFormatClockTwelveHour(t *testing.T) {
	at := time.Date(2026, time.November, 25, 15, 3, 28, 0, time.Local)
	got := FormatClockWith(at, ClockOptions{Use24h: false, ShowSeconds: true, ShowDate: true})
	if got.HourMinute != "3:03" {
		t.Errorf("HourMinute = %q", got.HourMinute)
	}
	if got.Period != "下午" {
		t.Errorf("Period = %q", got.Period)
	}
}

func TestFormatClockMidnightIsMorning(t *testing.T) {
	at := time.Date(2026, time.November, 25, 0, 5, 0, 0, time.Local)
	got := FormatClockWith(at, ClockOptions{Use24h: false})
	if got.HourMinute != "12:05" {
		t.Errorf("HourMinute = %q", got.HourMinute)
	}
	if got.Period != "上午" {
		t.Errorf("Period = %q", got.Period)
	}
}

func TestFormatClockHidesOptionalParts(t *testing.T) {
	at := time.Date(2026, time.November, 25, 15, 3, 28, 0, time.Local)
	got := FormatClockWith(at, ClockOptions{Use24h: true, ShowSeconds: false, ShowDate: false})
	if got.Seconds != "" || got.Date != "" || got.MonthDay != "" || got.Weekday != "" {
		t.Errorf("optional parts not hidden: %+v", got)
	}
	if got.HourMinute != "15:03" {
		t.Errorf("HourMinute = %q", got.HourMinute)
	}
}
