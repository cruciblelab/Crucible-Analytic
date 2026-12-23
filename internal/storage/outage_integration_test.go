//go:build integration

package storage

import (
	"context"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// The same against the real server, whose connections break where a real
// one's do: between two flushes, and under a COMMIT.
func TestAnOutageLosesNoAddressAndStoresNoneTwice(t *testing.T) {
	const site = "storage-outage-test"
	admin := testdb.Admin(t)
	for _, tc := range []struct {
		name string
		away func(*testdb.Gate)
		back func(*testdb.Gate)
	}{
		{"away between two flushes", (*testdb.Gate).Close, (*testdb.Gate).Open},
		{"the server had committed", func(g *testdb.Gate) { g.CutNextCommit(testdb.AfterCommit) }, func(*testdb.Gate) {}},
		{"the server never saw the commit", func(g *testdb.Gate) { g.CutNextCommit(testdb.BeforeCommit) }, func(*testdb.Gate) {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testdb.CleanSite(t, admin, site)
			gate := testdb.NewGate(t)
			dsn := gate.DSN(testdb.Collector)
			gate.Open()
			w, err := NewWriter(context.Background(), dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			f, store := outageFlusher(t, w)
			f.SiteID, f.StoreKeeps = site, 5*time.Minute

			var since time.Time
			flush := func() { since = f.flushOnce(context.Background(), since, time.Now()) }
			store.RecordRequest(visitor(0), "ja4", time.Now())
			flush()
			tc.away(gate)
			for i := 1; i < 4; i++ {
				store.RecordRequest(visitor(i), "ja4", time.Now())
			}
			flush()
			tc.back(gate)
			store.RecordRequest(visitor(4), "ja4", time.Now())
			// Twice, for a server still noticing that its client is gone.
			for range 2 {
				time.Sleep(200 * time.Millisecond)
				flush()
			}

			var rows, addresses int
			if err := admin.QueryRow(context.Background(),
				`SELECT count(*), count(DISTINCT ip) FROM traffic_snapshots WHERE site_id = $1`, site).Scan(&rows, &addresses); err != nil {
				t.Fatal(err)
			}
			if rows != 5 || addresses != 5 {
				t.Errorf("%d addresses in %d rows, want 5 in 5", addresses, rows)
			}
			if _, lost := w.Counters(); lost != 0 {
				t.Errorf("%d rows counted as lost, want none", lost)
			}
		})
	}
}
