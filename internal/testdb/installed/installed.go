//go:build integration

// Package installed gives a test a database of its own, built the way
// release/install.sh builds one. Apart from testdb because it reads every
// package's schema, and those packages' own tests import testdb.
package installed

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/schemafiles"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// Database creates it and returns a pool on it as the superuser. For a test
// that runs a whole service, or that needs a deployment nobody has an
// account on yet: neither can share the suite's database.
func Database(t *testing.T, name string) *pgxpool.Pool {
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
	db, err := resources.Open(ctx, dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	roles := strings.Join(testdb.AllRoles, ", ")
	_, here, _, _ := runtime.Caller(0)
	grants, err := os.ReadFile(filepath.Join(filepath.Dir(here), "..", "..", "..", "release", "sql", "grants.sql"))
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
