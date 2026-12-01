package shell

import (
	"fmt"
	"time"
)

// Clock is the formatted content of the centre widget.
type Clock struct {
	HourMinute string
	Hour       string
	Minute     string
	Seconds    string
	Period     string
	Date       string
	MonthDay   string
	Month      string
	Day        string
	Weekday    string
	Greeting   string
}

// ClockOptions selects the user's clock presentation.
type ClockOptions struct {
	Use24h      bool
	ShowSeconds bool
	ShowDate    bool
}

// DefaultClockOptions matches the historical FormatClock output.
func DefaultClockOptions() ClockOptions {
	return ClockOptions{Use24h: true, ShowSeconds: true, ShowDate: true}
}

var weekdays = [...]string{
	"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六",
}

var weekdaysShort = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// FormatClock formats t in the machine's local time zone with the default
// options.
func FormatClock(t time.Time) Clock {
	return FormatClockWith(t, DefaultClockOptions())
}

// FormatClockWith formats t according to the user's clock preferences.
func FormatClockWith(t time.Time, opts ClockOptions) Clock {
	c := Clock{Greeting: Greeting(t.Hour())}

	if opts.Use24h {
		c.HourMinute = t.Format("15:04")
		c.Hour = t.Format("15")
	} else {
		c.HourMinute = t.Format("3:04")
		c.Hour = t.Format("3")
		c.Period = period(t.Hour())
	}
	c.Minute = t.Format("04")
	if opts.ShowSeconds {
		c.Seconds = t.Format("05")
	}
	if opts.ShowDate {
		c.Date = fmt.Sprintf("%d月%d日 %s", int(t.Month()), t.Day(), weekdays[t.Weekday()])
		c.MonthDay = t.Format("01/02")
		c.Month = t.Format("1")
		c.Day = t.Format("2")
		c.Weekday = weekdaysShort[t.Weekday()]
	}
	return c
}

func period(hour int) string {
	if hour < 12 {
		return "上午"
	}
	return "下午"
}

// Greeting returns a time-of-day greeting in Chinese.
func Greeting(hour int) string {
	switch {
	case hour >= 5 && hour < 11:
		return "早上好"
	case hour >= 11 && hour < 14:
		return "中午好"
	case hour >= 14 && hour < 18:
		return "下午好"
	case hour >= 18 && hour < 23:
		return "晚上好"
	default:
		return "夜深了"
	}
}
