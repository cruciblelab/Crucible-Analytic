//go:build integration

package ui

import (
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// TestTheDatabasesBucketsLandInTheirOwnColumns.
//
// The chart lays its columns out with Go's time package and the read API
// cuts its buckets with PostgreSQL's time_bucket, and the two answer a
// local time that does not exist, or exists twice, by rules of their own.
// So the buckets here are the database's: one instant every quarter of
// an hour, counted by time_bucket, over the ranges the panel draws around
// every clock change of the year.
//
// What is compared is a count per column against the same instants
// counted by their own local date and hour, which needs neither side's
// rule. No table is read.
func TestTheDatabasesBucketsLandInTheirOwnColumns(t *testing.T) {
	pool := testdb.Pool(t, "analytics_reader")

	for _, name := range dayZones {
		t.Run(name, func(t *testing.T) {
			zone := zoneOrSkip(t, name)

			// Every day of the year whose length is not 24 hours, and
			// one ordinary day so a zone without a change still asks.
			changes := []time.Time{time.Date(2026, 7, 15, 12, 0, 0, 0, zone)}
			for d := range 365 {
				noon := time.Date(2026, 1, 1+d, 12, 0, 0, 0, zone)
				if DayStart(noon, 1).Sub(DayStart(noon, 0)) != 24*time.Hour {
					changes = append(changes, noon)
				}
			}
			if name != "Europe/Istanbul" && len(changes) < 2 {
				t.Fatal("no clock change found in 2026, so nothing here was tested")
			}

			for _, change := range changes {
				for _, tc := range []struct {
					interval  string
					step      time.Duration
					first, to int
				}{
					// The change on the first day, in the middle, on the last.
					{"1 hour", time.Hour, 0, 1},
					{"6 hours", 6 * time.Hour, 0, 7},
					{"6 hours", 6 * time.Hour, -3, 4},
					{"6 hours", 6 * time.Hour, -6, 1},
					{"1 day", 24 * time.Hour, 0, 30},
					{"1 day", 24 * time.Hour, -15, 15},
					{"1 day", 24 * time.Hour, -89, 1},
				} {
					from, to := DayStart(change, tc.first), DayStart(change, tc.to)
					rows, err := pool.Query(t.Context(), `
						SELECT time_bucket($3::interval, at, $4::text), count(*)
						  FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 second', interval '15 minutes') at
						 GROUP BY 1`, from, to, tc.interval, name)
					if err != nil {
						t.Fatal(err)
					}
					var points []ChartPoint
					for rows.Next() {
						var p ChartPoint
						if err := rows.Scan(&p.At, &p.Value); err != nil {
							t.Fatal(err)
						}
						points = append(points, p)
					}
					if err := rows.Err(); err != nil {
						t.Fatal(err)
					}

					slots := bucketStarts(from, to, tc.step)
					got := fillSeries(slots, to, points)

					label := func(at time.Time) string {
						at = at.In(zone)
						width := max(int(tc.step/time.Hour), 1)
						return at.Format("2006-01-02 ") + time.Duration(at.Hour()/width*width*int(time.Hour)).String()
					}
					want := map[string]int{}
					for at := from; at.Before(to); at = at.Add(15 * time.Minute) {
						want[label(at)]++
					}
					if len(slots) != len(want) {
						t.Errorf("%s by %s from %s: %d columns for %d local intervals",
							name, tc.interval, from.Format(time.RFC3339), len(slots), len(want))
					}
					for i, slot := range slots {
						if got[i] != want[label(slot)] {
							t.Errorf("%s by %s from %s: the column at %s holds %d instants, %d fall in it",
								name, tc.interval, from.Format(time.RFC3339), slot.Format(time.RFC3339), got[i], want[label(slot)])
						}
					}
				}
			}
		})
	}
}
