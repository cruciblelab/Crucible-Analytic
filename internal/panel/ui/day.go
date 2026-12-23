package ui

import "time"

// DayStart is the first instant of the local day that lies days after
// t's own; zero is t's day and a negative number goes back.
//
// Not time.Date(y, m, d, 0, ...), and not AddDate from a midnight. Where
// the clocks change at midnight - Santiago, Havana, Beirut, Cairo - one
// day a year has no 00:00, and west of Greenwich time.Date answers that
// with 23:00 of the day before. Measured in America/Santiago, where 6
// September 2026 is such a day: "today" on it was missing its last hour,
// a range that begins with it began an hour early, and since every later
// day was reached by adding to that 23:00, each column of its chart
// carried the date of the day before.
func DayStart(t time.Time, days int) time.Time {
	y, m, d := t.Date()
	return wallClock(y, m, d+days, 0, t.Location())
}

// wallClock is the first instant at which the clock of loc shows hour on
// that date, or, when a change skips that hour, the instant it is
// skipped at.
//
// time.Date answers for a skipped hour too, with either of the two
// offsets around the change: an hour early in New York, up to an hour
// late in Troll. Both answers are next to the change, so the zone's own
// bounds give it exactly. PostgreSQL's time_bucket names the same
// instant for a bucket whose start is skipped, which is what puts a
// point in its own column.
func wallClock(year int, month time.Month, day, hour int, loc *time.Location) time.Time {
	t := time.Date(year, month, day, hour, 0, 0, 0, loc)
	// The same reading in UTC, where nothing is skipped: comparing the
	// two says which way a skipped hour was answered.
	want := time.Date(year, month, day, hour, 0, 0, 0, time.UTC)
	_, offset := t.Zone()
	shown := t.Add(time.Duration(offset) * time.Second)
	switch {
	case shown.Before(want):
		_, change := t.ZoneBounds()
		return change
	case shown.After(want):
		change, _ := t.ZoneBounds()
		return change
	}
	return t
}
