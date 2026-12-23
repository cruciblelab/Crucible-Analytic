//go:build integration

package api

import (
	"context"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// The two sources are compared over the time both were running.
//
// Every case is one site over the last three days. The collector's
// addresses and the beacon's differ in when they begin, and the question
// is always the same: which rows may the coverage be computed from.
func TestStore_RealTimescaleDB_TheCrossoverStartsWhereBothSourcesHadStarted(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	from, to := now.Add(-72*time.Hour), now.Add(time.Minute)
	ago := func(h float64) time.Time { return now.Add(-time.Duration(h * float64(time.Hour))) }
	ptr := func(at time.Time) *time.Time { return &at }

	type visit struct {
		ip string
		at time.Time
	}
	for _, c := range []struct {
		name, site        string
		collector, beacon []visit

		seen, ranJS, beaconOnly int
		silent                  []string
		start                   *time.Time
		beaconEver              bool
	}{
		{
			// Four addresses came before the snippet did. None of them
			// can have run it, and they are not evidence that nobody does.
			name: "the snippet was added yesterday", site: "api-kesisim-yeni-snippet",
			collector: []visit{
				{"203.0.113.10", ago(70)}, {"203.0.113.11", ago(60)}, {"203.0.113.12", ago(50)}, {"203.0.113.13", ago(30)},
				{"203.0.113.20", ago(9)}, {"203.0.113.21", ago(8)}},
			beacon: []visit{{"203.0.113.20", ago(10)}},
			seen:   2, ranJS: 1, silent: []string{"203.0.113.21"},
			start: ptr(ago(10)), beaconEver: true,
		},
		{
			// The mirror: visitors measured before there was a collector
			// are not visitors who got past it.
			name: "the collector was put in front yesterday", site: "api-kesisim-yeni-collector",
			collector: []visit{{"203.0.113.20", ago(10)}, {"203.0.113.21", ago(9)}},
			beacon: []visit{{"203.0.113.10", ago(70)}, {"203.0.113.11", ago(40)},
				{"203.0.113.20", ago(9)}},
			seen: 2, ranJS: 1, silent: []string{"203.0.113.21"},
			start: ptr(ago(10)), beaconEver: true,
		},
		{
			// Both wrote the evening before the period began. The snippet
			// had nobody to report until later, and the bots that came by
			// meanwhile were really silent.
			name: "a quiet night is not a source that was missing", site: "api-kesisim-sakin-gece",
			collector: []visit{{"203.0.113.10", ago(75)}, {"203.0.113.11", ago(71)}, {"203.0.113.20", ago(60)}},
			beacon:    []visit{{"203.0.113.10", ago(75)}, {"203.0.113.20", ago(60)}},
			seen:      2, ranJS: 1, silent: []string{"203.0.113.11"},
			start: ptr(from), beaconEver: true,
		},
		{
			// Tried once long before, taken out, and installed yesterday.
			name: "a snippet tried out long ago was not running since", site: "api-kesisim-deneme",
			collector: []visit{{"203.0.113.10", ago(300)}, {"203.0.113.11", ago(73)}, {"203.0.113.12", ago(50)}, {"203.0.113.20", ago(9)}},
			beacon:    []visit{{"203.0.113.10", ago(300)}, {"203.0.113.20", ago(10)}},
			seen:      1, ranJS: 1,
			start: ptr(ago(10)), beaconEver: true,
		},
		{
			// Its first hours are the period's first hours too. Only the
			// neighbour was here before them.
			name: "the collector arrived on the period's first night", site: "api-kesisim-ilk-gece-c",
			collector: []visit{{"203.0.113.20", ago(60)}, {"203.0.113.21", ago(59)}},
			beacon:    []visit{{"203.0.113.10", ago(75)}, {"203.0.113.11", ago(71)}, {"203.0.113.20", ago(58)}},
			seen:      2, ranJS: 1, silent: []string{"203.0.113.21"},
			start: ptr(ago(60)), beaconEver: true,
		},
		{
			name: "the snippet arrived on the period's first night", site: "api-kesisim-ilk-gece-b",
			collector: []visit{{"203.0.113.10", ago(75)}, {"203.0.113.11", ago(71)},
				{"203.0.113.20", ago(59)}, {"203.0.113.21", ago(58)}},
			beacon: []visit{{"203.0.113.20", ago(60)}},
			seen:   2, ranJS: 1, silent: []string{"203.0.113.21"},
			start: ptr(ago(60)), beaconEver: true,
		},
		{
			name: "the snippet was never installed", site: "api-kesisim-snippetsiz",
			collector: []visit{{"203.0.113.10", ago(50)}, {"203.0.113.11", ago(1)}},
			seen:      2, silent: []string{"203.0.113.10", "203.0.113.11"},
		},
		{
			// Installed, and silent for the whole period: a measurement.
			name: "the snippet stopped before the period", site: "api-kesisim-susmus",
			collector: []visit{{"203.0.113.10", ago(300)}, {"203.0.113.11", ago(1)}},
			beacon:    []visit{{"203.0.113.10", ago(300)}},
			seen:      1, silent: []string{"203.0.113.11"}, beaconEver: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			// A neighbour with both sources running since before the period:
			// its rows must not decide where this site's comparison starts.
			neighbour := c.site + "-komsu"
			beacon := []beaconSeed{{site: neighbour, visitor: "k", at: ago(74), ip: "198.51.100.1", path: "/"},
				{site: neighbour, visitor: "k", at: ago(71), ip: "198.51.100.1", path: "/"}}
			for _, v := range c.beacon {
				beacon = append(beacon, beaconSeed{site: c.site, visitor: v.ip, at: v.at, ip: v.ip, path: "/"})
			}
			if len(c.beacon) == 0 {
				// seedBeacon clears the sites it is handed, and this one
				// has nothing to seed.
				testdb.CleanSite(t, testdb.Admin(t), c.site)
			}
			store := seedBeacon(t, beacon)
			traffic := []seedRow{{site: neighbour, ip: "198.51.100.1", at: ago(74), rate: 1, score: 5},
				{site: neighbour, ip: "198.51.100.1", at: ago(71), rate: 1, score: 5}}
			for _, v := range c.collector {
				traffic = append(traffic, seedRow{site: c.site, ip: v.ip, at: v.at, rate: 1, score: 5})
			}
			seedSnapshotsFor(t, traffic)

			got, err := store.CrossoverSummary(context.Background(), c.site, from, to)
			if err != nil {
				t.Fatalf("CrossoverSummary: %v", err)
			}
			if got.IPsSeen != c.seen || got.IPsRanJS != c.ranJS || got.BeaconOnlyIPs != c.beaconOnly {
				t.Errorf("seen %d, ran JS %d, beacon only %d; want %d, %d, %d",
					got.IPsSeen, got.IPsRanJS, got.BeaconOnlyIPs, c.seen, c.ranJS, c.beaconOnly)
			}
			if !got.From.Equal(from) || !got.To.Equal(to) {
				t.Errorf("the answer says it is about %v - %v, not the range it was asked for", got.From, got.To)
			}

			silent, total, compared, err := store.SilentIPs(context.Background(), c.site, from, to, 50, 0)
			if err != nil {
				t.Fatalf("SilentIPs: %v", err)
			}
			var addresses []string
			for _, s := range silent {
				addresses = append(addresses, s.IP)
			}
			if total != len(c.silent) || !sameSet(addresses, c.silent) {
				t.Errorf("silent addresses = %v (total %d), want %v", addresses, total, c.silent)
			}

			for where, cmp := range map[string]Comparison{"summary": got.Comparison, "silent list": compared} {
				if !sameInstant(cmp.ComparedFrom, c.start) {
					t.Errorf("%s: compared from %v, want %v", where, cmp.ComparedFrom, c.start)
				}
				if cmp.BeaconEverSeen != c.beaconEver {
					t.Errorf("%s: beacon_ever_seen = %v, want %v", where, cmp.BeaconEverSeen, c.beaconEver)
				}
				if want := firstIn(from, to, c.collector, func(v visit) time.Time { return v.at }); !sameInstant(cmp.CollectorFirstSeen, want) {
					t.Errorf("%s: collector_first_seen = %v, want %v", where, cmp.CollectorFirstSeen, want)
				}
				if want := firstIn(from, to, c.beacon, func(v visit) time.Time { return v.at }); !sameInstant(cmp.BeaconFirstSeen, want) {
					t.Errorf("%s: beacon_first_seen = %v, want %v", where, cmp.BeaconFirstSeen, want)
				}
			}
		})
	}
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func sameSet(a, b []string) bool {
	in := map[string]bool{}
	for _, s := range a {
		in[s] = true
	}
	for _, s := range b {
		if !in[s] {
			return false
		}
	}
	return len(a) == len(b)
}

// firstIn is the earliest instant inside [from, to), or nil.
func firstIn[T any](from, to time.Time, all []T, at func(T) time.Time) *time.Time {
	var first *time.Time
	for _, v := range all {
		if when := at(v); !when.Before(from) && when.Before(to) && (first == nil || when.Before(*first)) {
			first = &when
		}
	}
	return first
}
