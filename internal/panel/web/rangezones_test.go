package web

import (
	"net/url"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/api"
	"github.com/cruciblelab/crucible-analytic/internal/panel/analytics"
)

// changingZones is where a day is not always 24 hours, chosen for how
// they change rather than for where they are.
//
// Berlin and New York change in the small hours; Santiago and Havana
// change at midnight, so one day a year has no 00:00 at all; Beirut does
// the same east of Greenwich, where time.Date resolves the missing hour
// the other way; Lord Howe moves by half an hour and Troll by two.
var changingZones = []string{
	"Europe/Berlin", "America/New_York",
	"America/Santiago", "America/Havana", "Asia/Beirut",
	"Australia/Lord_Howe", "Antarctica/Troll",
	"Europe/Istanbul", "UTC",
}

// TestEveryOfferedRangeIsAnsweredInEveryZoneAllYear.
//
// The page offers whole local days and the read API caps a range in
// hours. Ninety local days across an autumn change are 2161 hours, the
// cap was 2160, and the API answered 400 - so in every zone with a
// daylight saving change the 90-day button emptied the whole page for
// about three months a year, with nothing wrong anywhere.
//
// Asked of the API's own parser with the parameters the panel's client
// sends, because the defect was two numbers in two packages that nobody
// compared. The boundaries are checked in the same walk: each has to be
// the first instant of its local day, on a day that has no midnight too.
func TestEveryOfferedRangeIsAnsweredInEveryZoneAllYear(t *testing.T) {
	firstOfDay := func(at time.Time, year int, month time.Month, day int) bool {
		y, m, d := at.Date()
		_, _, before := at.Add(-time.Second).Date()
		return y == year && m == month && d == day && before != d
	}
	for _, name := range changingZones {
		t.Run(name, func(t *testing.T) {
			zone, err := time.LoadLocation(name)
			if err != nil {
				t.Skipf("no tzdata for %s on this host", name)
			}
			for day := range 366 {
				// Half past midnight, noon and an hour before midnight:
				// the three places a day's own start can be got wrong.
				for _, minute := range []int{90, 12 * 60, 23 * 60} {
					now := time.Date(2026, 1, 1+day, 0, minute, 0, 0, zone)
					for _, days := range rangeDays {
						from, to := wholeDays(now, days)

						q := url.Values{
							"from": {from.UTC().Format(time.RFC3339)},
							"to":   {to.UTC().Format(time.RFC3339)},
						}
						if _, _, err := api.ParseRange(q, now); err != nil {
							t.Fatalf("on %s the %d-day range is refused by the read API: %v",
								now.Format(time.RFC3339), days, err)
						}

						first := time.Date(now.Year(), now.Month(), now.Day()-(days-1), 12, 0, 0, 0, zone)
						if !firstOfDay(from, first.Year(), first.Month(), first.Day()) {
							t.Fatalf("on %s the %d-day range starts at %s, not where %s starts",
								now.Format(time.RFC3339), days, from.Format(time.RFC3339), first.Format("2 January"))
						}
						after := time.Date(now.Year(), now.Month(), now.Day()+1, 12, 0, 0, 0, zone)
						if !firstOfDay(to, after.Year(), after.Month(), after.Day()) {
							t.Fatalf("on %s the %d-day range ends at %s, not where %s starts",
								now.Format(time.RFC3339), days, to.Format(time.RFC3339), after.Format("2 January"))
						}
					}
				}
			}
		})
	}
}

// TestTheWalkedZonesDoChange: the walk above says nothing if this host's
// tzdata has no change in it, and a day without a midnight is what two of
// its zones are there for.
func TestTheWalkedZonesDoChange(t *testing.T) {
	longest := rangeDays[len(rangeDays)-1]
	for name, want := range map[string]time.Duration{
		"Europe/Berlin":       time.Hour,
		"Australia/Lord_Howe": 30 * time.Minute,
		"Antarctica/Troll":    2 * time.Hour,
	} {
		zone, err := time.LoadLocation(name)
		if err != nil {
			t.Skipf("no tzdata for %s on this host", name)
		}
		var extra time.Duration
		for day := range 366 {
			from, to := wholeDays(time.Date(2026, 1, 1+day, 12, 0, 0, 0, zone), longest)
			extra = max(extra, to.Sub(from)-time.Duration(longest)*24*time.Hour)
		}
		if extra != want {
			t.Errorf("%s: %d local days are at most %v longer than %d×24 h, want %v", name, longest, extra, longest, want)
		}
	}
	if interval, _ := analytics.Interval(longest); interval != "1 day" {
		t.Errorf("the longest range is drawn by %q; the chart tests in internal/panel/ui walk it by day", interval)
	}
}
