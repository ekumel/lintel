package shell

import (
	"testing"
	"time"
)

func TestFormatClock(t *testing.T) {
	at := time.Date(2026, time.November, 25, 15, 3, 28, 0, time.Local)
	got := FormatClock(at)
	if got.HourMinute != "15:03" {
		t.Errorf("HourMinute = %q", got.HourMinute)
	}
	if got.Hour != "15" || got.Minute != "03" {
		t.Errorf("Hour/Minute = %q/%q", got.Hour, got.Minute)
	}
	if got.Seconds != "28" {
		t.Errorf("Seconds = %q", got.Seconds)
	}
	if got.Date != "11月25日 星期三" {
		t.Errorf("Date = %q", got.Date)
	}
	if got.MonthDay != "11/25" {
		t.Errorf("MonthDay = %q", got.MonthDay)
	}
	if got.Month != "11" || got.Day != "25" {
		t.Errorf("Month/Day = %q/%q", got.Month, got.Day)
	}
	if got.Weekday != "周三" {
		t.Errorf("Weekday = %q", got.Weekday)
	}
	if got.Greeting != "下午好" {
		t.Errorf("Greeting = %q", got.Greeting)
	}
}

func TestGreeting(t *testing.T) {
	cases := map[int]string{
		0: "夜深了", 4: "夜深了", 5: "早上好", 10: "早上好",
		11: "中午好", 13: "中午好", 14: "下午好", 17: "下午好",
		18: "晚上好", 22: "晚上好", 23: "夜深了",
	}
	for hour, want := range cases {
		if got := Greeting(hour); got != want {
			t.Errorf("Greeting(%d) = %q, want %q", hour, got, want)
		}
	}
}
