package engine

import "time"

// Holiday returns the name of a US holiday (or holiday eve) that is known to
// distort Chicago ride-hail demand, or "" if the date is ordinary. The baseline
// is built from ordinary weeks, so on these days it is less trustworthy.
func Holiday(d time.Time) string {
	y, m, day := d.Date()
	switch {
	case m == time.January && day == 1:
		return "New Year's Day"
	case m == time.July && day == 4:
		return "Independence Day"
	case m == time.December && day == 24:
		return "Christmas Eve"
	case m == time.December && day == 25:
		return "Christmas Day"
	case m == time.December && day == 31:
		return "New Year's Eve"
	case m == time.March && day == 17:
		return "St. Patrick's Day"
	}
	switch {
	case sameDay(d, nthWeekday(y, time.May, time.Monday, -1)):
		return "Memorial Day"
	case sameDay(d, nthWeekday(y, time.September, time.Monday, 1)):
		return "Labor Day"
	case sameDay(d, nthWeekday(y, time.November, time.Thursday, 4)):
		return "Thanksgiving"
	case sameDay(d, nthWeekday(y, time.November, time.Thursday, 4).AddDate(0, 0, -1)):
		return "Thanksgiving Eve"
	case sameDay(d, nthWeekday(y, time.November, time.Thursday, 4).AddDate(0, 0, 1)):
		return "Black Friday"
	}
	return ""
}

// nthWeekday returns the n-th weekday of a month; n = -1 means the last one.
func nthWeekday(year int, month time.Month, wd time.Weekday, n int) time.Time {
	if n > 0 {
		first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
		offset := (int(wd) - int(first.Weekday()) + 7) % 7
		return first.AddDate(0, 0, offset+7*(n-1))
	}
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	offset := (int(last.Weekday()) - int(wd) + 7) % 7
	return last.AddDate(0, 0, -offset)
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
