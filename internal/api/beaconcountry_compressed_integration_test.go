//go:build integration

package api

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// compressedDBName is fixed rather than random, so a run that dies leaves
// one database to find rather than a growing pile.
const compressedDBName = "ca_api_compressed_suite"

// compressedDB is a database of this test's own, because compressing a
// table changes how it is stored for every session using it.
func compressedDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	super := os.Getenv("CA_SUPERUSER_DSN")
	if super == "" {
		t.Skip("set CA_SUPERUSER_DSN; this test creates a database of its own")
	}
	ctx := context.Background()
	server, err := pgxpool.New(ctx, super)
	if err != nil {
		t.Fatalf("connecting as the superuser: %v", err)
	}
	t.Cleanup(server.Close)
	var license string
	if err := server.QueryRow(ctx,
		`SELECT current_setting('timescaledb.license', true)`).Scan(&license); err != nil {
		t.Fatalf("asking the database about its license: %v", err)
	}
	if license != "timescale" {
		t.Skip("this TimescaleDB is the Apache build; compression does not exist here")
	}

	drop := `DROP DATABASE IF EXISTS ` + compressedDBName + ` WITH (FORCE)`
	for _, sql := range []string{drop, `CREATE DATABASE ` + compressedDBName} {
		if _, err := server.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		if _, err := server.Exec(context.Background(), drop); err != nil {
			t.Errorf("%s: %v", drop, err)
		}
	})

	dsn := swapSketchDatabase(super, compressedDBName)
	if err := installLikeADeployment(ctx, dsn, compressedDBName, false); err != nil {
		t.Fatalf("building %s: %v", compressedDBName, err)
	}
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connecting to %s: %v", compressedDBName, err)
	}
	t.Cleanup(admin.Close)
	return admin
}

// A month whose older chunks are compressed still answers the country
// breakdown, and with the most recent country of every address.
//
// Compression drops the per-address index the breakdown leans on, so
// asking the compressed part address by address unpacks whole chunks once
// per address: on a site with 3,6 million rows a month the answer never
// arrived inside the API's own 55 seconds. The statement timeout here is
// the assertion about that; this data takes the old question about a
// minute and the current one well under a second.
func TestStore_RealTimescaleDB_ACompressedMonthStillHasItsCountries(t *testing.T) {
	admin := compressedDB(t)
	ctx := context.Background()
	const site, neighbour, addresses = "api-ulke-sikisik", "api-ulke-sikisik-komsu", 3000

	now := time.Now().UTC().Truncate(time.Hour)
	from, to := now.AddDate(0, 0, -29), now.Add(time.Hour)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// Every visitor was seen on days 27 to 25 before now, and its country
	// changed from ES to FR on the way: the later one is the answer. The
	// traffic after them is other people's, and it is what an address by
	// address question has to unpack before it reaches them. Its addresses
	// lie on both sides of the visitors', as real ones do: compressed
	// batches carry their lowest and highest address and are skipped by it.
	exec(`INSERT INTO traffic_snapshots
	          (time, site_id, ip, ja4, prev_window_count, curr_window_count, request_rate, bot_score, country)
	      SELECT $2::timestamptz - make_interval(days => d, secs => a), $1,
	             ('10.7.' || a / 250 || '.' || a % 250)::inet, '', 0, 1, 1, 1,
	             CASE WHEN d > 25 THEN 'ES' ELSE 'FR' END
	        FROM generate_series(25, 27) d, generate_series(0, $3::int - 1) a`, site, now, addresses)
	exec(`INSERT INTO traffic_snapshots
	          (time, site_id, ip, ja4, prev_window_count, curr_window_count, request_rate, bot_score, country)
	      SELECT $2::timestamptz - make_interval(days => d, secs => a), $1,
	             ('10.' || a % 200 || '.200.0')::inet, '', 0, 1, 1, 1, 'NL'
	        FROM generate_series(12, 24) d, generate_series(0, 19999) a`, site, now)
	insert := func(site, ip string, at time.Time, country string) {
		t.Helper()
		exec(`INSERT INTO traffic_snapshots
		          (time, site_id, ip, ja4, prev_window_count, curr_window_count, request_rate, bot_score, country)
		      VALUES ($1, $2, $3::inet, '', 0, 1, 1, 1, $4)`, at, site, ip, country)
	}
	// The first address came back yesterday from somewhere else; that
	// chunk is not compressed, and it is the more recent answer.
	insert(site, "10.7.0.0", now.AddDate(0, 0, -1), "DE")
	// The second came back unresolved, which is not an answer.
	insert(site, "10.7.0.1", now.AddDate(0, 0, -1), "")
	// The third is also another customer's visitor, and was here before
	// the period began.
	insert(neighbour, "10.7.0.2", now.AddDate(0, 0, -20), "XX")
	insert(neighbour, "10.7.0.2", now.AddDate(0, 0, -1), "XX")
	insert(site, "10.8.0.1", from.Add(-time.Hour), "YY")

	exec(`INSERT INTO beacon_events (time, site_id, visitor_id, event_type, path, ip, country)
	      SELECT $2::timestamptz - make_interval(days => 12, secs => a), $1, 'v' || a, 'pageview', '/',
	             ('10.7.' || a / 250 || '.' || a % 250)::inet, ''
	        FROM generate_series(0, $3::int - 1) a`, site, now, addresses)
	exec(`INSERT INTO beacon_events (time, site_id, visitor_id, event_type, path, ip, country)
	      VALUES ($2, $1, 'v-once', 'pageview', '/', '10.8.0.1', '')`, site, now)

	exec(`SELECT ca_set_compression('traffic_snapshots', 7)`)
	var compressed, open int
	if err := admin.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE is_compressed), count(*) FILTER (WHERE NOT is_compressed)
		  FROM timescaledb_information.chunks
		 WHERE hypertable_name = 'traffic_snapshots'`).Scan(&compressed, &open); err != nil {
		t.Fatal(err)
	}
	if compressed == 0 || open == 0 {
		t.Fatalf("%d compressed and %d open chunks; this test needs both", compressed, open)
	}

	store, err := NewStore(ctx, withParam(
		swapSketchDatabase(testdb.DSN(testdb.Reader), compressedDBName), "statement_timeout=10000"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	started := time.Now()
	countries, _, err := store.BeaconCountries(ctx, site, testBeaconParams(from, to))
	if err != nil {
		t.Fatalf("the country breakdown of a compressed month did not answer (after %v): %v",
			time.Since(started).Round(time.Millisecond), err)
	}
	t.Logf("answered in %v", time.Since(started).Round(time.Millisecond))

	got := map[string]int{}
	for _, c := range countries {
		got[c.Key] = c.Pageviews
	}
	want := map[string]int{"FR": addresses - 1, "DE": 1, "": 1}
	if len(got) != len(want) {
		t.Errorf("countries = %v, want %v", got, want)
	}
	for key, n := range want {
		if got[key] != n {
			t.Errorf("country %q has %d pageview(s), want %d (whole answer %v)", key, got[key], n, got)
		}
	}
}
