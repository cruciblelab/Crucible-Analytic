//go:build integration

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/backup"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// TestTheShellCanRestoreAFileThisMachineHasNeverSeen.
//
// The button restores a row of the catalogue, and a machine that replaces
// a lost one has no catalogue: with the file in hand there was nothing to
// type. The binary is run as an operator runs it, because the flag, the
// configuration and the refusals only meet in main.
func TestTheShellCanRestoreAFileThisMachineHasNeverSeen(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	dir := t.TempDir()

	binary := filepath.Join(dir, "upgrader")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("building the upgrader: %v\n%s", err, out)
	}

	superuser := os.Getenv("CA_SUPERUSER_DSN")
	dsn := func(name string) string {
		base, query, _ := strings.Cut(superuser, "?")
		return base[:strings.LastIndex(base, "/")+1] + name + "?" + query
	}
	database := func(name string) *pgxpool.Pool {
		t.Helper()
		drop := func() {
			if _, err := admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`); err != nil {
				t.Errorf("dropping %s: %v", name, err)
			}
		}
		drop()
		if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(drop)
		pool, err := pgxpool.New(ctx, dsn(name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	const liveName, targetName = "ca_kabuk_canli", "ca_kabuk_hedef"
	live, target := database(liveName), database(targetName)
	for _, f := range schemaFiles() {
		if _, err := live.Exec(ctx, f.SQL); err != nil {
			t.Fatalf("%s: %v", f.Path, err)
		}
	}
	if _, err := live.Exec(ctx, `INSERT INTO panel_audit_log (actor_kind, actor_label, action, target)
		SELECT 'system', 'test', 'deneme', '' FROM generate_series(1, 3) AS g`); err != nil {
		t.Fatal(err)
	}
	file, err := backup.Writer{Pool: live, Dir: filepath.Join(dir, "yedek")}.
		Write(ctx, "baska-makine.tar.gz", []string{backup.SetPanel})
	if err != nil {
		t.Fatal(err)
	}

	run := func(restoreDSN, path string) (string, error) {
		t.Helper()
		config := filepath.Join(dir, "upgrader.toml")
		body := fmt.Sprintf("schema_admin_dsn = %q\n", dsn(liveName))
		if restoreDSN != "" {
			body += fmt.Sprintf("[backup]\nrestore_dsn = %q\n", restoreDSN)
		}
		if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(binary, "-config", config, "-restore", path).CombinedOutput()
		return string(out), err
	}
	rows := func(pool *pgxpool.Pool) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM panel_audit_log`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	out, err := run(dsn(targetName), file.Path)
	if err != nil {
		t.Fatalf("restoring into an empty database failed: %v\n%s", err, out)
	}
	if got := rows(target); got != 3 {
		t.Errorf("%d rows came back, want 3", got)
	}
	if !strings.Contains(out, "restored 3 rows into "+targetName) {
		t.Errorf("the screen does not say what came back:\n%s", out)
	}

	// The refusals are the button's own, and are asked here because this
	// is the other way to reach the code that empties a database.
	if out, err := run(dsn(liveName), file.Path); err == nil {
		t.Errorf("the live database was accepted as the target:\n%s", out)
	}
	if _, err := target.Exec(ctx, `DROP TABLE `+backup.RestoreMarker); err != nil {
		t.Fatal(err)
	}
	if out, err := run(dsn(targetName), file.Path); err == nil {
		t.Errorf("a database holding somebody's tables was accepted as the target:\n%s", out)
	}
	if out, err := run("", file.Path); err == nil || !strings.Contains(out, "restore_dsn") {
		t.Errorf("with no target configured it did not say which line is missing (%v):\n%s", err, out)
	}
	if got := rows(live); got != 3 {
		t.Errorf("the live database holds %d rows after the refusals, want 3", got)
	}
	if got := rows(target); got != 3 {
		t.Errorf("the refused target holds %d rows, want 3", got)
	}
}
