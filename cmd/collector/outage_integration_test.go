//go:build integration

package main

import (
	"context"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// gate stands between the collector and the database server. Closed, it
// refuses connections and drops the ones it had, as a server that is down
// does.
type gate struct {
	t    *testing.T
	addr string

	mu    sync.Mutex
	ln    net.Listener
	conns []net.Conn
}

func newGate(t *testing.T) *gate {
	g := &gate{t: t, addr: freeAddr(t)}
	t.Cleanup(g.close)
	return g
}

func (g *gate) open() {
	g.t.Helper()
	ln, err := net.Listen("tcp", g.addr)
	if err != nil {
		g.t.Fatal(err)
	}
	g.mu.Lock()
	g.ln = ln
	g.mu.Unlock()
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", "127.0.0.1:5432")
			if err != nil {
				client.Close()
				continue
			}
			g.mu.Lock()
			g.conns = append(g.conns, client, server)
			g.mu.Unlock()
			go func() { io.Copy(server, client); server.Close() }()
			go func() { io.Copy(client, server); client.Close() }()
		}
	}()
}

func (g *gate) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ln != nil {
		g.ln.Close()
		g.ln = nil
	}
	for _, c := range g.conns {
		c.Close()
	}
	g.conns = nil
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
	database, listen := newGate(t), freeAddr(t)
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.addr+"/ca_collector_outage",
		"[privacy]\nip_storage = \"full\"\nip_hash_key = \""+strings.Repeat("0123456789abcdef", 4)+"\"\n")
	if err := visit(t, listen, 10*time.Second); err != nil {
		t.Fatalf("the site is not served: %v\n%s", err, p.out)
	}
	beats := count(t, db, `SELECT count(*) FROM service_heartbeat`)
	if n := beats(); n != 0 {
		t.Errorf("%d heartbeats from a collector that records nothing", n)
	}

	database.open()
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
	database, listen := newGate(t), freeAddr(t)
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.addr+"/ca_collector_pause", "")
	if err := visit(t, listen, 10*time.Second); err != nil {
		t.Fatalf("the site is not served: %v\n%s", err, p.out)
	}
	database.open()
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
	database, listen := newGate(t), freeAddr(t)
	database.open()
	p := startCollector(t, listen, site(t), "postgres://collector:collector@"+database.addr+"/ca_collector_schema", "")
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
