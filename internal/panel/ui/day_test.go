package ui

import (
	"testing"
	"time"
)

// dayZones change their clocks at midnight (Santiago, Havana, Beirut),
// by half an hour (Lord Howe), by two hours (Troll), or the usual way.
var dayZones = []string{
	"America/Santiago", "America/Havana", "Asia/Beirut",
	"Australia/Lord_Howe", "Antarctica/Troll",
	"Europe/Berlin", "America/New_York", "Europe/Istanbul",
}

func zoneOrSkip(t *testing.T, name string) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("no tzdata for %s on this host", name)
	}
	return zone
}

// TestADayWithoutAMidnightStartsWhenItsClockDoes.
//
// On 6 September 2026 the clock in Santiago goes from 23:59 on the 5th
// to 01:00. time.Date answers "midnight on the 6th" with 23:00 on the
// 5th, an hour that belongs to another day.
func TestADayWithoutAMidnightStartsWhenItsClockDoes(t *testing.T) {
	zone := zoneOrSkip(t, "America/Santiago")
	noon := time.Date(2026, 9, 6, 12, 0, 0, 0, zone)
	if naive := time.Date(2026, 9, 6, 0, 0, 0, 0, zone); naive.Day() == 6 && naive.Hour() == 0 {
		t.Fatal("this host's tzdata has a midnight on 6 September 2026 in Santiago, so this test measures nothing")
	}
	for days, want := range map[int]string{
		-1: "2026-09-05T00:00:00-04:00",
		0:  "2026-09-06T01:00:00-03:00",
		1:  "2026-09-07T00:00:00-03:00",
	} {
		if got := DayStart(noon, days).Format(time.RFC3339); got != want {
			t.Errorf("DayStart(%d) = %s, want %s", days, got, want)
		}
	}
}

// TestEveryColumnCarriesItsOwnDateAllYear walks every start day of a year
// in every zone above, at the two widths the longer periods are drawn at.
//
// One column a day, dated the day it holds. Before DayStart a chart whose
// first day had no midnight started at 23:00 and dated every column the
// day before, all the way to the right-hand edge.
func TestEveryColumnCarriesItsOwnDateAllYear(t *testing.T) {
	for _, name := range dayZones {
		t.Run(name, func(t *testing.T) {
			zone := zoneOrSkip(t, name)
			for start := range 366 {
				noon := time.Date(2026, 1, 1+start, 12, 0, 0, 0, zone)

				daily := bucketStarts(DayStart(noon, 0), DayStart(noon, 90), 24*time.Hour)
				if len(daily) != 90 {
					t.Fatalf("90 days from %s are %d columns", noon.Format("2 January"), len(daily))
				}
				for i, slot := range daily {
					want := time.Date(2026, 1, 1+start+i, 12, 0, 0, 0, zone)
					if slot.YearDay() != want.YearDay() {
						t.Fatalf("column %d of the 90 days from %s is dated %s, want %s",
							i, noon.Format("2 January"), slot.Format("2 January 15:04"), want.Format("2 January"))
					}
				}

				quarters := bucketStarts(DayStart(noon, 0), DayStart(noon, 7), 6*time.Hour)
				if len(quarters) != 28 {
					t.Fatalf("7 days from %s are %d six-hour columns, want 28: %v", noon.Format("2 January"), len(quarters), quarters)
				}
				for i, slot := range quarters {
					want := time.Date(2026, 1, 1+start+i/4, 12, 0, 0, 0, zone)
					if slot.YearDay() != want.YearDay() || slot.Hour()/6 != i%4 {
						t.Fatalf("six-hour column %d of the 7 days from %s is at %s, want quarter %d of %s",
							i, noon.Format("2 January"), slot.Format("2 January 15:04"), i%4, want.Format("2 January"))
					}
				}
			}
		})
	}
}
