//go:build integration

package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/schemafiles"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// installedDatabase is a database of this test's own, built the way
// release/install.sh builds one. Its own, because a running collector
// writes more than rows: a retention policy, a heartbeat, a rollup.
func installedDatabase(t *testing.T, name string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	server := testdb.Admin(t)
	drop := `DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`
	for _, sql := range []string{drop, `CREATE DATABASE ` + name} {
		if _, err := server.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		if _, err := server.Exec(context.Background(), drop); err != nil {
			t.Errorf("%s: %v", drop, err)
		}
	})

	dsn, err := url.Parse(os.Getenv("CA_SUPERUSER_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + name
	db, err := pgxpool.New(ctx, dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	roles := strings.Join(testdb.AllRoles, ", ")
	grants, err := os.ReadFile(filepath.Join("..", "..", "release", "sql", "grants.sql"))
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS timescaledb`,
		`GRANT CONNECT ON DATABASE ` + name + ` TO ` + roles,
		`GRANT USAGE ON SCHEMA public TO ` + roles,
		`GRANT CREATE ON SCHEMA public TO schema_admin`,
	}
	for _, f := range schemafiles.InOrder {
		statements = append(statements, f.SQL)
	}
	for _, sql := range append(statements, string(grants)) {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatalf("%.80s: %v", sql, err)
		}
	}
	return db
}

// eventually asks until want or gives up.
func eventually(t *testing.T, p *process, what string, want int, ask func() int) {
	t.Helper()
	var got int
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if got = ask(); got == want {
			return
		}
	}
	t.Fatalf("%s: %d, want %d\n%s", what, got, want, p.out)
}

func count(t *testing.T, db *pgxpool.Pool, sql string) func() int {
	return func() int {
		t.Helper()
		var n int
		if err := db.QueryRow(context.Background(), sql).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
}

// A collector started while the database is down begins to record when it
// comes back, by itself, and what it writes first already follows the
// panel: the file here asks for whole addresses and the panel chose
// masked ones.
func TestRecordingStartsWhenTheDatabaseComesBack(t *testing.T) {
	db := installedDatabase(t, "ca_collector_outage")
	if _, err := db.Exec(context.Background(), `INSERT INTO panel_settings (scope, site_id, key, value)
		VALUES ('global', '', 'privacy.ip_storage', '"masked"')`); err != nil {
		t.Fatal(err)
	}
	database, listen := testdb.NewGate(t), freeAddr(t)
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.Addr+"/ca_collector_outage",
		"[privacy]\nip_storage = \"full\"\nip_hash_key = \""+strings.Repeat("0123456789abcdef", 4)+"\"\n")
	if err := visit(t, listen, 10*time.Second); err != nil {
		t.Fatalf("the site is not served: %v\n%s", err, p.out)
	}
	beats := count(t, db, `SELECT count(*) FROM service_heartbeat`)
	if n := beats(); n != 0 {
		t.Errorf("%d heartbeats from a collector that records nothing", n)
	}

	database.Open()
	eventually(t, p, "rows for the visit made while the database was down", 1,
		count(t, db, `SELECT count(*) FROM traffic_snapshots`))
	if n := count(t, db, `SELECT count(*) FROM traffic_snapshots WHERE ip_hash IS NOT NULL`)(); n != 0 {
		t.Errorf("the first row after the outage followed the file and not the panel: it holds a token of the whole address")
	}
	eventually(t, p, "heartbeats", 1, beats)
}

// A pause that was in force during the outage holds the visits of the
// outage, though the collector heard of it only afterwards.
func TestAPauseHeardOfLateStillHolds(t *testing.T) {
	db := installedDatabase(t, "ca_collector_pause")
	if _, err := db.Exec(context.Background(), `INSERT INTO panel_settings (scope, site_id, key, value)
		VALUES ('site', 'process-test', 'collection.paused_until', to_jsonb($1::text))`,
		time.Now().Add(time.Hour).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	database, listen := testdb.NewGate(t), freeAddr(t)
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.Addr+"/ca_collector_pause", "")
	if err := visit(t, listen, 10*time.Second); err != nil {
		t.Fatalf("the site is not served: %v\n%s", err, p.out)
	}
	database.Open()
	eventually(t, p, "heartbeats", 1, count(t, db, `SELECT count(*) FROM service_heartbeat`))
	time.Sleep(3 * time.Second) // three flush intervals
	if n := count(t, db, `SELECT count(*) FROM traffic_snapshots`)(); n != 0 {
		t.Errorf("%d rows for visits made while the site was paused", n)
	}
}

// A schema that is behind this build is an outage of the measurements too:
// the site is served, the log names the column, and recording starts when
// the upgrade has added it.
func TestASchemaThatIsBehindIsWaitedFor(t *testing.T) {
	db := installedDatabase(t, "ca_collector_schema")
	ctx := context.Background()
	if _, err := db.Exec(ctx, `ALTER TABLE traffic_snapshots RENAME COLUMN asn_org TO not_yet`); err != nil {
		t.Fatal(err)
	}
	database, listen := testdb.NewGate(t), freeAddr(t)
	database.Open()
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.Addr+"/ca_collector_schema", "")
	if err := visit(t, listen, 10*time.Second); err != nil {
		t.Fatalf("the site is not served: %v\n%s", err, p.out)
	}
	eventually(t, p, "lines naming the missing column", 1, func() int {
		if log := p.out.String(); strings.Contains(log, "NOTHING IS BEING RECORDED") && strings.Contains(log, "asn_org") {
			return 1
		}
		return 0
	})
	// The database is there, so a heartbeat could be written - and would
	// tell an upgrade that this binary came back working.
	if n := count(t, db, `SELECT count(*) FROM service_heartbeat`)(); n != 0 {
		t.Errorf("%d heartbeats from a collector that records nothing", n)
	}
	if _, err := db.Exec(ctx, `ALTER TABLE traffic_snapshots RENAME COLUMN not_yet TO asn_org`); err != nil {
		t.Fatal(err)
	}
	eventually(t, p, "rows", 1, count(t, db, `SELECT count(*) FROM traffic_snapshots`))
}

// Two sites on one database, this one keeping its visits for 30 days and
// the other for a year. The table's policy drops chunks with both sites'
// rows in them, so a collector that set it to its own figure deleted the
// other customer's visits. A third site's collector is gone; what it last
// said about its visits still holds. What this collector said before its
// file was shortened does not, and neither does another program's row.
func TestAShorterRetentionLeavesTheOtherSitesVisits(t *testing.T) {
	ctx := context.Background()
	// This suite's database is its own; the lock is the rule for every
	// test that writes this table (internal/invariants).
	testdb.Lock(t, testdb.Admin(t), testdb.HeartbeatLock)
	db := installedDatabase(t, "ca_collector_retention")
	for _, sql := range []string{
		`INSERT INTO service_heartbeat (service, version, started_at, beat_at, config) VALUES
			('collector@uzun', 'x', now() - interval '1 day', now(),
			 '{"program": "collector", "values": {"retention.days": "365"}}'),
			('collector@gitti', 'x', now() - interval '99 days', now() - interval '50 days',
			 '{"program": "collector", "values": {"retention.days": "45"}}'),
			('collector@process-test', 'x', now() - interval '1 day', now() - interval '1 minute',
			 '{"program": "collector", "values": {"retention.days": "700"}}'),
			('beacon_writer', 'x', now() - interval '1 day', now(), '{}')`,
		`SELECT add_retention_policy('traffic_snapshots', interval '730 days')`,
		`INSERT INTO traffic_snapshots (time, ip, site_id, ja4, prev_window_count, curr_window_count, request_rate, bot_score)
			SELECT now() - make_interval(days => d), '203.0.113.0', s, 't13d', 0, 1, 1, 0
			FROM unnest(ARRAY[2, 40, 60]) d, unnest(ARRAY['process-test', 'uzun', 'gitti']) s`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	database, listen := testdb.NewGate(t), freeAddr(t)
	database.Open()
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.Addr+"/ca_collector_retention",
		"[retention]\ndays = 30\n")

	old := func(name string) func() int {
		return count(t, db, `SELECT count(*) FROM traffic_snapshots WHERE time < now() - interval '1 day' AND site_id = '`+name+`'`)
	}
	eventually(t, p, "the site that keeps 30 days", 1, old("process-test"))
	eventually(t, p, "the site that kept 45 days and is gone", 2, old("gitti"))
	eventually(t, p, "the table's policy, in days", 365, count(t, db, `
		SELECT COALESCE(sum(extract(epoch FROM (config->>'drop_after')::interval) / 86400), 0)::int
		FROM timescaledb_information.jobs
		WHERE proc_name = 'policy_retention' AND hypertable_name = 'traffic_snapshots'`))
	// What the policy's own schedule would do a moment later.
	if _, err := db.Exec(ctx, `DO $$ DECLARE j integer; BEGIN
		SELECT job_id INTO STRICT j FROM timescaledb_information.jobs
		WHERE proc_name = 'policy_retention' AND hypertable_name = 'traffic_snapshots';
		CALL run_job(j); END $$`); err != nil {
		t.Fatal(err)
	}
	if n := old("uzun")(); n != 3 {
		t.Errorf("%d of 3 visits are left of the site that keeps a year", n)
	}
	// And it tells the others its own figure.
	eventually(t, p, "its own 30 days in its row", 1, count(t, db, `SELECT count(*) FROM service_heartbeat
		WHERE service = 'collector@process-test' AND config->'values'->>'retention.days' = '30'`))
}
