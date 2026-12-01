// Package shell holds the pure formatting and geometry helpers of lintel.
package shell

import (
	"fmt"
	"time"
)

var monthNames = []string{
	"一月", "二月", "三月", "四月", "五月", "六月",
	"七月", "八月", "九月", "十月", "十一月", "十二月",
}

var weekdayNames = []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}

// WeekdayHeader is the calendar's column header, Monday first.
func WeekdayHeader() []string {
	return append([]string(nil), weekdayNames...)
}

// MonthTitle is the calendar's month heading, as "十一月 2026".
func MonthTitle(year int, month time.Month) string {
	return fmt.Sprintf("%s %d", monthNames[int(month)-1], year)
}

// MonthGrid returns the six weeks the calendar shows for a month, starting on
// the Monday of the week that holds the first day. Cells outside the month
// belong to the neighbouring months; the fixed 42 cells keep the card height
// stable while months change.
func MonthGrid(year int, month time.Month) [42]time.Time {
	var grid [42]time.Time
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	// time.Weekday counts Sunday as zero; the calendar starts on Monday.
	offset := (int(first.Weekday()) + 6) % 7
	start := first.AddDate(0, 0, -offset)
	for i := range grid {
		grid[i] = start.AddDate(0, 0, i)
	}
	return grid
}

// SameDay reports whether two instants fall on the same calendar day.
func SameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// MonthDayLabel is the short date under the dashboard clock, as
// "11月28日 周六".
func MonthDayLabel(t time.Time) string {
	weekday := weekdayNames[(int(t.Weekday())+6)%7]
	return fmt.Sprintf("%d月%d日 %s", int(t.Month()), t.Day(), weekday)
}

// ClockLabel is the 24-hour time of the dashboard clock, as "13:05".
func ClockLabel(t time.Time) string {
	return t.Format("15:04")
}
