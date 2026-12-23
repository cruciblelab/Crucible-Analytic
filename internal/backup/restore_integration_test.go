//go:build integration

// The restore, into a database that is really wiped and really rebuilt.
//
// Every check in this file is one that cannot be made without a second
// database: whether the wipe refuses the live one, whether the schema
// comes back, whether the rows arrive. The unit tests elsewhere in this
// package prove the file format; this proves the thing the file is for.
//
// *Hiçbir zaman denenmemiş bir yedek gönderilmiyor.*

package backup_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/backup"
	"github.com/cruciblelab/crucible-analytic/internal/schemafiles"
	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// quiet is a logger that writes nowhere.
//
// The restore logs a warning before it wipes anything, which is right in
// production and noise in a suite that wipes a scratch database forty
// times.
func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// schemaForRestore is internal/schemafiles in the shape the restore
// takes, the same conversion cmd/upgrader does.
func schemaForRestore() []backup.SchemaFile {
	out := make([]backup.SchemaFile, 0, len(schemafiles.InOrder))
	for _, f := range schemafiles.InOrder {
		out = append(out, backup.SchemaFile{Path: f.Path, SQL: f.SQL})
	}
	return out
}

// sideDatabase creates a scratch database owned by the connecting role
// and returns a pool on it.
//
// Created and dropped by the test rather than by the product, which is
// the arrangement the product ships: schema_admin holds no CREATEDB, and
// an operator makes this database once with a single statement. The
// suite stands in for that operator.
func sideDatabase(t *testing.T, name string) *pgxpool.Pool {
	t.Helper()
	admin := testdb.Admin(t)
	ctx := context.Background()

	drop := func() {
		// Terminated first: a pool left open would make DROP DATABASE
		// wait for it, and a cleanup that hangs is worse than one that
		// fails.
		if _, err := admin.Exec(ctx,
			`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`,
			name); err != nil {
			t.Logf("terminating connections to %s: %v", name, err)
		}
		if _, err := admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`); err != nil {
			t.Errorf("dropping %s: %v", name, err)
		}
	}
	drop()
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	t.Cleanup(drop)

	dsn := os.Getenv("CA_SUPERUSER_DSN")
	target, err := pgxpool.New(ctx, replaceDatabase(dsn, name))
	if err != nil {
		t.Fatalf("connecting to %s: %v", name, err)
	}
	t.Cleanup(target.Close)
	return target
}

// replaceDatabase swaps the database name in a DSN.
func replaceDatabase(dsn, name string) string {
	slash := strings.LastIndex(dsn, "/")
	if slash < 0 {
		return dsn
	}
	rest := ""
	if q := strings.Index(dsn[slash:], "?"); q >= 0 {
		rest = dsn[slash+q:]
	}
	return dsn[:slash+1] + name + rest
}

// takeBackup queues one and runs it, returning the catalogue row.
func takeBackup(t *testing.T, asks, answers *pgxpool.Pool, dir string) backup.Backup {
	t.Helper()
	ctx := context.Background()
	if _, err := backup.Ask(ctx, asks, backup.Actor{Kind: "user", Label: "test"}, "",
		[]string{backup.SetPanel}); err != nil {
		t.Fatal(err)
	}
	r := backup.Runner{Pool: answers, Dir: dir, Name: "test-upgrader",
		BinaryVersion: "v0.0.0-test", SchemaVersion: schemaver.Version}
	if _, err := r.RunOnce(ctx); err != nil {
		t.Fatalf("taking the backup this test restores: %v", err)
	}
	rows, err := backup.ListWithPaths(ctx, answers)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("the catalogue has %d rows after one backup", len(rows))
	}
	return rows[0]
}

// TestARealBackupRestoresIntoARealDatabase.
//
// The done-criterion PLAN.md set for this whole group: "F1b'nin bitmiş
// sayılma şartı gerçek bir geri yükleme: ayrı bir veritabanına, satır
// satır karşılaştırmalı."
func TestARealBackupRestoresIntoARealDatabase(t *testing.T) {
	asks, answers := backupQueue(t)
	ctx := context.Background()
	target := sideDatabase(t, "ca_restore_test")

	// Rows this test wrote, under a label no other suite uses.
	//
	// # Why not "the live table still holds at least what came back"
	//
	// Because that was the first version of this check and it was a
	// race, which CI found twice after passing here three times:
	//
	//	panel_users: 1 rows restored from a table that holds 0.
	//	The backup cannot contain more than was there
	//
	// The backup was correct. `go test ./...` runs packages in parallel
	// against one database, and another suite deleted its fixture user
	// between the dump and the count - so the live side shrank while the
	// restored side, taken from a file, did not.
	//
	// roundtrip_integration_test.go had already met this exact failure
	// and written down the answer; this file was the same mistake made
	// again three weeks later. A count nothing else writes is the only
	// count two goroutines cannot disagree about.
	const marker = "geri-yukleme-isareti"
	const seeded = 7
	if _, err := answers.Exec(ctx, `
		INSERT INTO panel_audit_log (actor_kind, actor_label, action, target)
		SELECT 'system', $1, 'yedek_testi', 'satir-' || g
		FROM generate_series(1, $2) AS g`, marker, seeded); err != nil {
		t.Fatalf("seeding the rows this test counts: %v", err)
	}
	t.Cleanup(func() {
		if _, err := answers.Exec(context.Background(),
			`DELETE FROM panel_audit_log WHERE actor_label = $1`, marker); err != nil {
			t.Errorf("clearing the seeded rows: %v", err)
		}
	})

	row := takeBackup(t, asks, answers, t.TempDir())

	report, err := backup.RestoreInto(ctx, answers, target, row.Path,
		schemaForRestore(), quiet())
	if err != nil {
		t.Fatalf("a backup this program just wrote did not restore: %v", err)
	}
	if report.Database != "ca_restore_test" {
		t.Errorf("the report names %q", report.Database)
	}
	if len(report.Tables) == 0 {
		t.Fatal("nothing was restored, and it reported success")
	}

	// What the report claims arrived, against what the target actually
	// holds. Two different places - a struct the restore built and a
	// database somebody else can count - so this one cannot race and
	// cannot agree with itself.
	for _, tbl := range report.Tables {
		var restored int64
		if err := target.QueryRow(ctx,
			fmt.Sprintf(`SELECT count(*) FROM %q`, tbl.Table)).Scan(&restored); err != nil {
			t.Fatalf("counting %s in the restored database: %v", tbl.Table, err)
		}
		if restored != tbl.Rows {
			t.Errorf("%s: the report says %d rows arrived and the database holds %d",
				tbl.Table, tbl.Rows, restored)
		}
	}

	// And the seven rows this test wrote, which say the numbers above
	// are of real rows rather than a consistent count of nothing.
	var mine int64
	if err := target.QueryRow(ctx,
		`SELECT count(*) FROM panel_audit_log WHERE actor_label = $1`,
		marker).Scan(&mine); err != nil {
		t.Fatal(err)
	}
	if mine != seeded {
		t.Errorf("%d rows were written before the backup and %d came out of it.\n"+
			"A restore that agreed with its own manifest about zero rows would "+
			"pass every check above", seeded, mine)
	}

	// And the marker, which is what makes a second restore possible.
	var markers int
	if err := target.QueryRow(ctx,
		`SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename=$1`,
		backup.RestoreMarker).Scan(&markers); err != nil {
		t.Fatal(err)
	}
	if markers != 1 {
		t.Errorf("the target carries %d markers; without one the next restore refuses it",
			markers)
	}

	// A second restore into the same database works, because the marker
	// says this feature owns it.
	if _, err := backup.RestoreInto(ctx, answers, target, row.Path,
		schemaForRestore(), quiet()); err != nil {
		t.Fatalf("a second restore into a database this feature already owns: %v", err)
	}
}

// TestARestoredDatabaseGivesOutIdentifiersNobodyHas.
//
// COPY writes the id column and does not move the sequence behind it. So
// a restored database held accounts 1 to 40 and was about to hand out 1:
// the first invitation accepted, the first audit row, the first API token
// all failed on "duplicate key", on the day somebody had just finished
// recovering from the loss. The row counts were right throughout.
//
// Every sequence of every restored table is asked rather than one, and
// the list comes out of the database, so a table that gains one later is
// covered.
func TestARestoredDatabaseGivesOutIdentifiersNobodyHas(t *testing.T) {
	ctx := context.Background()
	source := scratchDatabase(t, "ca_yedek_sayac_kaynak")
	target := sideDatabase(t, "ca_yedek_sayac_hedef")

	// One table with rows, and the rest with none.
	if _, err := source.Exec(ctx, `
		INSERT INTO panel_audit_log (actor_kind, actor_label, action, target)
		SELECT 'system', 'test', 'deneme', '' FROM generate_series(1, 40) AS g`); err != nil {
		t.Fatal(err)
	}
	res, err := backup.Writer{Pool: source, Dir: t.TempDir()}.
		Write(ctx, "yedek.tar.gz", []string{backup.SetAnalitik, backup.SetPanel})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.RestoreInto(ctx, source, target, res.Path, schemaForRestore(), quiet()); err != nil {
		t.Fatal(err)
	}

	rows, err := target.Query(ctx, `
		SELECT c.relname, a.attname, pg_get_serial_sequence(quote_ident(c.relname), a.attname)
		  FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
		 WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
		   AND a.attnum > 0 AND NOT a.attisdropped
		   AND pg_get_serial_sequence(quote_ident(c.relname), a.attname) IS NOT NULL
		   AND c.relname = ANY($1)`, backup.SortedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	type owned struct{ table, column, sequence string }
	var all []owned
	for rows.Next() {
		var o owned
		if err := rows.Scan(&o.table, &o.column, &o.sequence); err != nil {
			t.Fatal(err)
		}
		all = append(all, o)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(all) < 5 {
		t.Fatalf("only %v have a sequence; this measured almost nothing", all)
	}
	for _, o := range all {
		var highest, next int64
		if err := target.QueryRow(ctx, fmt.Sprintf(
			`SELECT COALESCE(max(%s), 0) FROM %s`, o.column, o.table)).Scan(&highest); err != nil {
			t.Fatal(err)
		}
		if err := target.QueryRow(ctx, `SELECT nextval($1::text::regclass)`, o.sequence).Scan(&next); err != nil {
			t.Fatal(err)
		}
		if next != highest+1 {
			t.Errorf("%s holds ids up to %d and the next one handed out is %d", o.table, highest, next)
		}
	}
}

// TestAnUnreadableFileLeavesTheLastRestoreAlone.
//
// The file used to be opened after the target had been emptied, so a
// mistyped path on the second try cost the restore that had worked.
func TestAnUnreadableFileLeavesTheLastRestoreAlone(t *testing.T) {
	ctx := context.Background()
	source := scratchDatabase(t, "ca_yedek_yanlis_kaynak")
	target := sideDatabase(t, "ca_yedek_yanlis_hedef")
	dir := t.TempDir()
	if _, err := source.Exec(ctx, `INSERT INTO panel_audit_log
		(actor_kind, actor_label, action, target) VALUES ('system', 'test', 'deneme', '')`); err != nil {
		t.Fatal(err)
	}
	res, err := backup.Writer{Pool: source, Dir: dir}.
		Write(ctx, "yedek.tar.gz", []string{backup.SetPanel})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.RestoreInto(ctx, source, target, res.Path, schemaForRestore(), quiet()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/bozuk.tar.gz", []byte("not an archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir + "/yok.tar.gz", dir + "/bozuk.tar.gz"} {
		if _, err := backup.RestoreInto(ctx, source, target, path, schemaForRestore(), quiet()); err == nil {
			t.Fatalf("%s was restored", path)
		}
		var kept int
		if err := target.QueryRow(ctx, `SELECT count(*) FROM panel_audit_log`).Scan(&kept); err != nil {
			t.Fatal(err)
		}
		if kept != 1 {
			t.Fatalf("%s could not be read, and the target was emptied for it", path)
		}
	}
}

// The refusal that matters more than the feature.
//
// Pointing restore_dsn at the live database would destroy everything
// this product holds, and it is a one-character mistake in a config
// file. Two things refuse it and this checks the one that produces the
// sentence.
func TestRestoringIntoTheLiveDatabaseIsRefused(t *testing.T) {
	_, answers := backupQueue(t)
	ctx := context.Background()

	_, err := backup.RestoreInto(ctx, answers, answers, "yok.tar.gz",
		schemaForRestore(), quiet())
	if err == nil {
		t.Fatal("a restore into the live database was allowed")
	}
	if !errors.Is(err, backup.ErrLiveDatabase) {
		t.Fatalf("got %v, want ErrLiveDatabase", err)
	}

	// And nothing was touched: the live database still has its tables.
	var tables int
	if err := answers.QueryRow(ctx,
		`SELECT count(*) FROM pg_tables WHERE schemaname='public'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables < 10 {
		t.Fatalf("the live database has %d tables left. This is the failure this whole "+
			"file exists to make impossible", tables)
	}
}

// And the check that is the enforcement: a database with somebody
// else's tables in it.
//
// Separate from the one above because it catches more - the live
// database is one case of "a database this feature does not own", and
// the others are every other real database on the machine.
func TestRestoringIntoADatabaseWithStrangersTablesIsRefused(t *testing.T) {
	_, answers := backupQueue(t)
	ctx := context.Background()
	target := sideDatabase(t, "ca_restore_notmine_test")

	if _, err := target.Exec(ctx,
		`CREATE TABLE baskasinin_tablosu (id int)`); err != nil {
		t.Fatal(err)
	}

	_, err := backup.RestoreInto(ctx, answers, target, "yok.tar.gz",
		schemaForRestore(), quiet())
	if !errors.Is(err, backup.ErrNotARestoreTarget) {
		t.Fatalf("got %v, want ErrNotARestoreTarget", err)
	}

	// Untouched.
	var there int
	if err := target.QueryRow(ctx,
		`SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename=$1`,
		"baskasinin_tablosu").Scan(&there); err != nil {
		t.Fatal(err)
	}
	if there != 1 {
		t.Error("a refused restore destroyed the table it refused to write over")
	}
}

// The whole chain, from the row somebody writes to the report on it.
func TestPressingRestoreProducesAReportOnTheRequest(t *testing.T) {
	asks, answers := backupQueue(t)
	ctx := context.Background()
	target := sideDatabase(t, "ca_restore_queue_test")

	row := takeBackup(t, asks, answers, t.TempDir())

	if _, err := backup.AskRestore(ctx, asks, backup.Actor{Kind: "user", Label: "test"}, "",
		row.ID); err != nil {
		t.Fatal(err)
	}
	r := backup.Runner{Pool: answers, Dir: t.TempDir(), Name: "test-upgrader",
		BinaryVersion: "v0.0.0-test", SchemaVersion: schemaver.Version,
		RestorePool: target, Schema: schemaForRestore()}
	if _, err := r.RunOnce(ctx); err != nil {
		t.Fatalf("the restore failed: %v", err)
	}

	latest, err := backup.Latest(ctx, answers)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != backup.StateSucceeded {
		t.Fatalf("the request is in state %q: %s", latest.State, latest.ErrorChain)
	}
	if latest.Work != backup.WorkRestore {
		t.Errorf("the row says work=%q", latest.Work)
	}
	// The report is the point. A restore that succeeded and said nothing
	// would leave somebody rehearsing a recovery with no numbers.
	if latest.Result == "" {
		t.Fatal("the request carries no result, so the page has nothing to show for it")
	}
	for _, want := range []string{"ca_restore_queue_test", "satır", "süre"} {
		if !strings.Contains(latest.Result, want) {
			t.Errorf("the result does not mention %q:\n%s", want, latest.Result)
		}
	}
}

// A deployment with no side database says so on the row, rather than
// waiting for an upgrader that can never serve it.
func TestWithoutASideDatabaseTheRequestFailsWithTheReason(t *testing.T) {
	asks, answers := backupQueue(t)
	ctx := context.Background()

	if _, err := backup.AskRestore(ctx, asks, backup.Actor{Kind: "user", Label: "test"}, "",
		1); err != nil {
		t.Fatal(err)
	}
	r := backup.Runner{Pool: answers, Dir: t.TempDir(), Name: "test-upgrader",
		BinaryVersion: "v0.0.0-test", SchemaVersion: schemaver.Version,
		Schema: schemaForRestore()}
	if _, err := r.RunOnce(ctx); err == nil {
		t.Fatal("a restore ran with nowhere to restore into")
	}

	latest, err := backup.Latest(ctx, answers)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != backup.StateFailed {
		t.Fatalf("the request is in state %q, want failed", latest.State)
	}
	if !strings.Contains(latest.ErrorChain, "restore_dsn") {
		t.Errorf("the row says %q and does not say what to do about it", latest.ErrorChain)
	}
}

// A secrets backup is not rows and there is nowhere to put it.
//
// # Why this is a sentence and not a crash
//
// The two kinds of backup sit in one list with the same buttons beside
// them, so pressing restore on the wrong row is a reasonable mistake
// rather than a strange one. Without this the attempt would wipe the
// side database, rebuild it, and then fail looking for a manifest that
// is not the shape it expects - destroying something for nothing and
// reporting a confusing reason.
//
// So it is refused before the wipe, and the refusal says what to do
// instead.
func TestRestoringASecretsBackupIsRefusedWithSomewhereElseToGo(t *testing.T) {
	asks, answers := backupQueue(t)
	ctx := context.Background()
	target := sideDatabase(t, "ca_restore_secrets_test")
	conf := secretsConfDir(t)

	if _, err := backup.Ask(ctx, asks, backup.Actor{Kind: "user", Label: "test"}, "",
		[]string{backup.SetSirlar}); err != nil {
		t.Fatal(err)
	}
	r := backup.Runner{Pool: answers, Dir: t.TempDir(), ConfDir: conf,
		Recipient: secretsRecipient(t), Name: "test-upgrader",
		BinaryVersion: "v0.0.0-test", SchemaVersion: schemaver.Version,
		RestorePool: target, Schema: schemaForRestore()}
	if _, err := r.RunOnce(ctx); err != nil {
		t.Fatalf("taking the secrets backup this test points at: %v", err)
	}
	rows, err := backup.ListWithPaths(ctx, answers)
	if err != nil {
		t.Fatal(err)
	}

	// The side database as it is before anything is asked of it, so the
	// assertion below is about this restore rather than about history.
	before := tableCount(t, target)

	if _, err := backup.AskRestore(ctx, asks, backup.Actor{Kind: "user", Label: "test"}, "",
		rows[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RunOnce(ctx); err == nil {
		t.Fatal("a secrets backup was restored into a database as if it were rows")
	}

	latest, err := backup.Latest(ctx, answers)
	if err != nil {
		t.Fatal(err)
	}
	if latest.State != backup.StateFailed {
		t.Fatalf("the request is in state %q, want failed", latest.State)
	}
	if !strings.Contains(latest.ErrorChain, "devpass -open") {
		t.Errorf("the row says %q and does not say where to go instead", latest.ErrorChain)
	}

	// And the side database was not wiped on the way to that refusal.
	if after := tableCount(t, target); after != before {
		t.Errorf("the side database had %d tables and now has %d: it was destroyed by a "+
			"request that was going to be refused anyway", before, after)
	}
}

// tableCount is how many tables the public schema holds.
func tableCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A restore with no schema to build is refused before anything is
// touched.
//
// Reachable only from a build whose wiring is wrong - cmd/upgrader
// supplies the list and TestTheRestoreSchemaIsTheWholeSchema checks it
// - and refused anyway, because the alternative is worse than an
// error. Without this the target is wiped, rebuilt as an empty
// database, and the first COPY fails looking for a table that was never
// created. The message would send somebody to look at their backup
// file, and their backup file is fine.
//
// Checked before the database is even named, so a build with this
// defect destroys nothing while it has it.
func TestARestoreWithNoSchemaIsRefusedBeforeAnythingIsTouched(t *testing.T) {
	_, answers := backupQueue(t)

	_, err := backup.RestoreInto(context.Background(), answers, answers, "yok.tar.gz",
		nil, quiet())
	if err == nil {
		t.Fatal("a restore ran with no schema to build the database from")
	}
	if !strings.Contains(err.Error(), "schema") {
		t.Errorf("the refusal does not say what is missing: %v", err)
	}
	// Refused before the live-database check, which is the only way to
	// tell that nothing about the target was consulted.
	if errors.Is(err, backup.ErrLiveDatabase) {
		t.Error("the schema check runs after the target is inspected; it has to be first, " +
			"or a build with this defect gets as far as looking at a database")
	}
}

// TestABackupTakenWhileTheDatabaseIsBeingWrittenStillRestores.
//
// # The defect this was written against
//
// Every table used to be copied on its own pooled connection, so the
// tables in one backup were read at seven different instants. A database
// somebody is using changes between them, and the file that comes out
// describes a state the database was never in.
//
// CI found it, twice, in a shape no unit test would have chosen:
//
//	restoring panel_audit_log: violates foreign key constraint
//	"panel_audit_log_actor_id_fkey"
//
// panel_users is copied first and panel_audit_log seventh. A user
// created between the two lands in the audit log's copy and not in the
// users' copy, and PostgreSQL refuses to build the result.
//
// # Why this test writes while it reads
//
// Because the defect is invisible to a quiet database, which is what
// every other test in this file uses. The backup was correct, its
// checksum was stable, and F1f's verification passed - row counts are
// exactly what stays consistent about an inconsistent file. Only a
// restore catches it, and only under a writer.
//
// It is probabilistic and says so. What makes it worth having is
// measured rather than assumed: with the snapshot removed it fails, and
// the failure is the sentence above.
//
// *Sessiz bir veritabanında alınan yedek, meşgul bir veritabanında
// alınabileceğini söylemez.*
// # And why it takes the accounts lock
//
// The writer below creates real accounts on the shared database, which
// makes this the third package to write panel_users - and the only one
// that was not taking the lock that guards how many of them exist.
//
// Two of this product's behaviours are decided by that count being
// zero: the first-run page, and whether a developer access link
// auto-approves. Both are asserted by suites in internal/panel and
// internal/panel/web, which take turns with each other and had no way
// to know about a third writer.
//
// It cost a red main on 2026-09-07:
//
//	--- FAIL: TestStore_RealDB_BootstrapLinkDiesWhenAnAccountAppears
//	    expected an auto-approved request, got {... AutoApproved:false}
//
// - a test in another package, failing on a row this one wrote.
func TestABackupTakenWhileTheDatabaseIsBeingWrittenStillRestores(t *testing.T) {
	asks, answers := backupQueue(t)
	ctx := context.Background()
	testdb.Lock(t, answers, testdb.AccountsLock)
	target := sideDatabase(t, "ca_restore_busy_test")

	const prefix = "yazarken-"
	t.Cleanup(func() {
		bg := context.Background()
		if _, err := answers.Exec(bg,
			`DELETE FROM panel_audit_log WHERE actor_label LIKE $1`, prefix+"%"); err != nil {
			t.Errorf("clearing the seeded audit rows: %v", err)
		}
		if _, err := answers.Exec(bg,
			`DELETE FROM panel_users WHERE email LIKE $1`, prefix+"%"); err != nil {
			t.Errorf("clearing the seeded users: %v", err)
		}
	})

	// A writer doing the one thing that makes two tables disagree:
	// creating a user and, in the same breath, a log row that points at
	// it. Nothing here is exotic - it is what the panel does on every
	// invitation.
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			var id int64
			if err := answers.QueryRow(context.Background(), `
				INSERT INTO panel_users (email, password_hash)
				VALUES ($1, 'x') RETURNING id`,
				fmt.Sprintf("%s%d-%d@ornek.test", prefix, time.Now().UnixNano(), i),
			).Scan(&id); err != nil {
				return // the test is finishing, or the cleanup already ran
			}
			if _, err := answers.Exec(context.Background(), `
				INSERT INTO panel_audit_log (actor_kind, actor_id, actor_label, action)
				VALUES ('user', $1, $2, 'yazarken_testi')`,
				id, prefix+"kullanici"); err != nil {
				return
			}
		}
	}()

	// Several backups, because one may happen to fall in a quiet gap.
	// Each is restored on its own: a file that cannot be restored is the
	// failure, whichever of them it is.
	var restored int
	for i := range 6 {
		// Back to one row in the catalogue before each, because
		// takeBackup asserts that a backup produced exactly one - which
		// is the right assertion for it and means this loop has to put
		// the starting point back itself.
		clear(t, asks, answers)
		row := takeBackup(t, asks, answers, t.TempDir())
		if _, err := backup.RestoreInto(ctx, answers, target, row.Path,
			schemaForRestore(), quiet()); err != nil {
			close(stop)
			<-done
			t.Fatalf("backup %d of 6, taken while the database was being written, "+
				"does not restore: %v\n"+
				"The file was written, its checksum is stable and verification "+
				"passes. Every check this package has short of a restore says it "+
				"is a good backup", i+1, err)
		}
		restored++
	}
	close(stop)
	<-done

	if restored != 6 {
		t.Fatalf("only %d backups were restored", restored)
	}
}

// TestATableIsRestoredAfterEverythingItPointsAt.
//
// # Why this is worth a test rather than a comment
//
// A restore COPYs the tables in the order the manifest lists them, which
// is the order the sets declare. Foreign keys are checked per row as it
// arrives, so a child restored before its parent fails - and it fails on
// the customer's machine, on the day they needed the backup.
//
// Today the order is right. It is right by accident: panel_users happens
// to be written first in sets.go because it reads well there, not
// because anybody chose it against this constraint. A table added in the
// wrong place, or a foreign key added between two existing tables, turns
// every backup this product takes into one that cannot be restored, and
// nothing else in the suite would say so.
//
// The order is read from the sets and the keys from the database, so
// this needs neither list to be maintained.
//
// *Kazayla doğru olan bir sıra, sıra değildir.*
func TestATableIsRestoredAfterEverythingItPointsAt(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t, testdb.SchemaAdmin)

	position := map[string]int{}
	for _, set := range backup.Sets {
		if set.Secrets {
			continue
		}
		tables, err := backup.TablesFor([]string{set.Name})
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range tables {
			if _, seen := position[table]; !seen {
				position[table] = len(position)
			}
		}
	}
	if len(position) == 0 {
		t.Fatal("no tables are in any set, so this test compared nothing")
	}

	rows, err := pool.Query(ctx, `
		SELECT tc.table_name, ccu.table_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.constraint_column_usage ccu
		  ON tc.constraint_name = ccu.constraint_name
		 AND tc.table_schema = ccu.table_schema
		WHERE tc.constraint_type = 'FOREIGN KEY'
		  AND tc.table_schema = 'public'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var checked int
	for rows.Next() {
		var child, parent string
		if err := rows.Scan(&child, &parent); err != nil {
			t.Fatal(err)
		}
		childAt, inChild := position[child]
		parentAt, inParent := position[parent]
		switch {
		case !inChild:
			// The child is not backed up, so its keys are nobody's
			// problem here.
			continue
		case !inParent:
			t.Errorf("%s is in a backup set and points at %s, which is in none.\n"+
				"Restoring the child into an empty database has nothing to "+
				"satisfy the key against", child, parent)
			continue
		case child == parent:
			// Self-referential, so ordering cannot help and PostgreSQL
			// checks it within the one COPY.
			continue
		}
		checked++
		if parentAt >= childAt {
			t.Errorf("%s is restored at position %d and points at %s at position %d.\n"+
				"The rows arrive before the ones they reference, so the COPY "+
				"fails and the backup cannot be restored at all. Move %s earlier "+
				"in internal/backup/sets.go",
				child, childAt, parent, parentAt, parent)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no foreign key between two backed-up tables was found, so this " +
			"test passed by looking at nothing. panel_audit_log.actor_id " +
			"references panel_users and both are in the panel set")
	}
	t.Logf("%d foreign keys between backed-up tables, all in order", checked)
}
