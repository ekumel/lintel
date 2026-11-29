package shell

import (
	"testing"
	"time"
)

func TestMonthGridStartsOnMonday(t *testing.T) {
	// 2026-11-01 is a Sunday, so the grid opens on Monday 2026-10-26.
	grid := MonthGrid(2026, time.November)
	if got := grid[0]; !got.Equal(time.Date(2026, time.October, 26, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("first cell = %v, want 2026-10-26", got)
	}
	if grid[0].Weekday() != time.Monday {
		t.Errorf("first cell weekday = %v, want Monday", grid[0].Weekday())
	}
	if got := grid[41]; !got.Equal(time.Date(2026, time.December, 6, 0, 0, 0, 0, time.Local)) {
		t.Errorf("last cell = %v, want 2026-12-06", got)
	}
}

func TestMonthGridCoversEveryDay(t *testing.T) {
	cases := []struct {
		year  int
		month time.Month
		days  int
	}{
		{2026, time.November, 30},
		{2024, time.February, 29},
		{2026, time.February, 28},
		{2026, time.January, 31},
	}
	for _, tc := range cases {
		grid := MonthGrid(tc.year, tc.month)
		seen := 0
		for _, day := range grid {
			if day.Year() == tc.year && day.Month() == tc.month {
				seen++
			}
		}
		if seen != tc.days {
			t.Errorf("%s %d has %d cells, want %d", tc.month, tc.year, seen, tc.days)
		}
		// The first and last cells must belong to the same week rows.
		if grid[0].Weekday() != time.Monday {
			t.Errorf("%s %d does not start on Monday", tc.month, tc.year)
		}
		if grid[41].Weekday() != time.Sunday {
			t.Errorf("%s %d does not end on Sunday", tc.month, tc.year)
		}
	}
}

func TestMonthTitle(t *testing.T) {
	if got := MonthTitle(2026, time.November); got != "十一月 2026" {
		t.Errorf("MonthTitle = %q, want 十一月 2026", got)
	}
	if got := MonthTitle(2027, time.January); got != "一月 2027" {
		t.Errorf("MonthTitle = %q, want 一月 2027", got)
	}
}

func TestMonthDayAndClockLabels(t *testing.T) {
	day := time.Date(2026, time.November, 28, 13, 5, 0, 0, time.Local)
	if got := MonthDayLabel(day); got != "11月28日 周六" {
		t.Errorf("MonthDayLabel = %q", got)
	}
	if got := ClockLabel(day); got != "13:05" {
		t.Errorf("ClockLabel = %q", got)
	}
}

func TestSameDay(t *testing.T) {
	a := time.Date(2026, time.November, 28, 0, 1, 0, 0, time.Local)
	b := time.Date(2026, time.November, 28, 23, 59, 0, 0, time.Local)
	c := time.Date(2026, time.November, 29, 0, 0, 0, 0, time.Local)
	if !SameDay(a, b) {
		t.Error("SameDay morning/evening = false")
	}
	if SameDay(a, c) {
		t.Error("SameDay across midnight = true")
	}
}

func TestWeekdayHeader(t *testing.T) {
	header := WeekdayHeader()
	if len(header) != 7 || header[0] != "周一" || header[6] != "周日" {
		t.Errorf("WeekdayHeader = %v", header)
	}
}
