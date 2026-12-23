package backup

import (
	"archive/tar"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgxQuerier is the read surface these helpers need, so each can be
// handed either the pool or the snapshot's transaction. Narrow on
// purpose: a helper that took a *pgxpool.Pool could not be given a
// transaction, and that is how the tables came to be read at seven
// different instants.
type pgxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ManifestName is the entry every backup carries first.
const ManifestName = "manifest.json"

// Manifest is what the file says about itself.
//
// The last entry in the archive rather than the first: it carries row
// counts, and those are only known once the rows have gone by. See
// Write.
type Manifest struct {
	// TakenAt is when the copy started, from the database's clock.
	//
	// The database's, for the reason Doorbell.Since gives: every other
	// timestamp in this product comes from there, and one that did not
	// would be comparable with none of them.
	TakenAt time.Time `json:"alindi"`

	// Sets is what was asked for, and Tables is what that resolved to.
	// Both, because the sets are the customer's words and the tables are
	// the file's contents, and a set that gains a table later must not
	// make an old file look incomplete.
	Sets   []string `json:"kumeler"`
	Tables []Table  `json:"tablolar"`

	// BinaryVersion and SchemaVersion are what produced it.
	//
	// The schema version is the one a restore has to agree with. The
	// binary version is what an operator recognises, and is the only
	// thing in here that answers "which release was this machine
	// running".
	BinaryVersion string `json:"surum"`
	SchemaVersion int    `json:"sema_surumu"`
}

// Table is one table's entry.
type Table struct {
	Name string `json:"ad"`
	// Columns in the order the COPY data has them.
	//
	// Named rather than implied by SELECT *, so a restore can write
	// `COPY t (a, b, c) FROM STDIN` and land the right values in the
	// right places even after a column is added to the table. Without
	// this, a file taken before an ALTER TABLE restores every value one
	// column to the left, silently, into a table whose types happen to
	// accept them.
	Columns []string `json:"sutunlar"`
	// Rows is what was copied, for a restore to check against.
	Rows int64 `json:"satir"`
	// Bytes is the uncompressed COPY data.
	Bytes int64 `json:"bayt"`
}

// Result is what Write produced.
type Result struct {
	Path   string
	Bytes  int64
	SHA256 string
	// Device is the kernel's number for the filesystem the file landed
	// on, and zero when it could not be read. See panel_backups.device
	// for why the panel needs it and why it is a number.
	Device int64

	// The catalogue row, which both kinds of backup fill in.
	//
	// Here rather than read off Manifest, because a secrets backup has
	// no Manifest - it writes a SecretsManifest, which has no tables
	// and no row counts. Record builds panel_backups from these four,
	// so it does not have to know which of the two artifacts it is
	// recording.
	TakenAt       time.Time
	Sets          []string
	BinaryVersion string
	SchemaVersion int

	// Manifest is a data backup's own account of itself, and is the
	// zero value for a secrets file.
	Manifest Manifest
}

// Writer produces a backup file.
type Writer struct {
	Pool *pgxpool.Pool
	// Dir is where the file goes. Created 0700 if missing.
	Dir string
	// BinaryVersion is stamped into the manifest.
	BinaryVersion string
	// SchemaVersion likewise.
	SchemaVersion int
}

// Write copies the named tables into a new file and returns what it
// made.
//
// # Written to a temporary name and renamed
//
// A backup interrupted half way - the process killed, the disk full,
// the machine rebooted - leaves a file that is a valid gzip stream, has
// a plausible size, and is missing its last table. Nothing about it
// looks wrong. Under the final name it would sit in the catalogue as a
// backup somebody could rely on.
//
// So the bytes go to `.<name>.tmp` and the file only takes its real name
// after the last table is written, the stream is flushed, and the data
// is on the disk. A crash leaves a dot file that no listing counts and
// the next run removes.
func (w Writer) Write(ctx context.Context, name string, sets []string) (Result, error) {
	tables, err := TablesFor(sets)
	if err != nil {
		return Result{}, err
	}

	// One connection, one snapshot, every table.
	//
	// # The defect this replaces
	//
	// Each table used to be copied on its own pooled connection, in its
	// own implicit transaction. Every table was therefore read at a
	// different instant, and a database somebody is using changes
	// between them. CI found what that produces:
	//
	//	restoring panel_audit_log: insert or update on table
	//	"panel_audit_log" violates foreign key constraint
	//	"panel_audit_log_actor_id_fkey"
	//
	// The audit log was read while a user existed and panel_users was
	// read after that user was deleted. Neither read was wrong. The file
	// they produced together describes a database that never existed,
	// and PostgreSQL refuses to build it.
	//
	// What makes this the worst shape of defect in this package: the
	// backup is written, its checksum is stable, and verification passes
	// - F1f counts rows and rows are exactly what is consistent about
	// it. The only thing that catches it is putting the rows back, which
	// is what F1g exists to do and what found this.
	//
	// # The cost, which is real and accepted
	//
	// A repeatable-read transaction held for the length of the dump
	// keeps a snapshot alive, so vacuum cannot reclaim rows updated
	// while it runs. pg_dump does exactly this and for exactly this
	// reason: there is no consistent dump without one.
	//
	// Read-only, so the transaction is rolled back rather than
	// committed. Nothing in it can have changed anything, and a rollback
	// has no failure worth reporting over the file that was written.
	conn, err := w.Pool.Acquire(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("backup: taking a connection for the snapshot: %w", err)
	}
	defer conn.Release()
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return Result{}, fmt.Errorf("backup: opening the snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	takenAt, err := databaseNow(ctx, tx)
	if err != nil {
		return Result{}, err
	}

	manifest := Manifest{
		TakenAt:       takenAt,
		Sets:          Normalise(sets),
		BinaryVersion: w.BinaryVersion,
		SchemaVersion: w.SchemaVersion,
	}

	// Everything about *being a file* - the mode, the temporary name,
	// the checksum, the fsync, the refusal to overwrite - is in
	// container. What is here is what makes this file a data backup.
	out, err := container(w.Dir, name, func(tw *tar.Writer) error {
		// The tables first, the manifest last.
		//
		// The manifest carries each table's row count, and a row count
		// is only known after the rows have gone by. tar cannot rewrite
		// an entry, so the choice is: write the manifest first without
		// the counts, or write it last and have a reader scan for it.
		//
		// Last. The counts are what a restore checks itself against,
		// and a manifest that omitted them would leave "did everything
		// arrive" unanswerable - which is the question the whole file
		// exists to be able to answer.
		for _, table := range tables {
			entry, err := copyTable(ctx, tw, conn, tx, table)
			if err != nil {
				return err
			}
			manifest.Tables = append(manifest.Tables, entry)
		}
		body, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return fmt.Errorf("backup: writing the manifest: %w", err)
		}
		return writeEntry(tw, ManifestName, body)
	})
	if err != nil {
		return Result{}, err
	}
	out.TakenAt = manifest.TakenAt
	out.Sets = manifest.Sets
	out.BinaryVersion = manifest.BinaryVersion
	out.SchemaVersion = manifest.SchemaVersion
	out.Manifest = manifest
	return out, nil
}

// copyTable streams one table into the archive.
//
// Through COPY rather than pg_dump, and the difference is not stylistic:
// see the package comment. COPY is an ordinary query, so a hypertable
// answers it with the rows in its chunks; pg_dump's --table filter does
// not follow chunks and produces an empty file.
// Both the column list and the rows come off the snapshot, so a column
// added while the dump runs cannot appear in one table's header and not
// in the data beside it.
func copyTable(ctx context.Context, tw *tar.Writer, conn *pgxpool.Conn,
	tx pgx.Tx, table string) (Table, error) {

	cols, err := columnsOf(ctx, tx, table)
	if err != nil {
		return Table{}, err
	}
	if len(cols) == 0 {
		return Table{}, fmt.Errorf("backup: %s has no columns, so it is not a table this "+
			"database has", table)
	}

	// The table is read twice: once to learn how long it is, once into the
	// archive. tar wants the size in the header before the body.
	//
	// The whole table used to be held in memory in between, which took
	// 393 MB for 600 000 rows. A temporary file would bound that and cost
	// the uncompressed table in disk, on the disk this package goes to
	// some length not to fill. The snapshot is what makes reading twice
	// correct: both passes see the same rows, so they come to the same
	// number of bytes - and if they ever did not, tar refuses an entry
	// that is longer or shorter than its header and the backup fails.
	//
	// The snapshot's own connection, not one from the pool. CopyTo is on
	// the underlying connection and has to be the one the transaction is
	// open on - a COPY on any other connection reads a different
	// instant, which is the whole defect this function was changed to
	// close.
	sql := fmt.Sprintf("COPY (SELECT %s FROM %s) TO STDOUT",
		quoteAll(cols), pgx.Identifier{table}.Sanitize())
	size := countingWriter{w: io.Discard}
	if _, err := conn.Conn().PgConn().CopyTo(ctx, &size, sql); err != nil {
		return Table{}, fmt.Errorf("backup: measuring %s: %w", table, err)
	}
	if err := writeHeader(tw, "data/"+table+".copy", size.n); err != nil {
		return Table{}, err
	}
	tag, err := conn.Conn().PgConn().CopyTo(ctx, tw, sql)
	if err != nil {
		return Table{}, fmt.Errorf("backup: copying %s: %w", table, err)
	}
	return Table{
		Name:    table,
		Columns: cols,
		Rows:    tag.RowsAffected(),
		Bytes:   size.n,
	}, nil
}

// columnsOf reads a table's columns in their declared order.
func columnsOf(ctx context.Context, q pgxQuerier, table string) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT column_name
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = $1
		ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, fmt.Errorf("backup: reading the columns of %s: %w", table, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("backup: reading the columns of %s: %w", table, err)
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// databaseNow reads the clock the rest of this product is timed by.
func databaseNow(ctx context.Context, q pgxQuerier) (time.Time, error) {
	var at time.Time
	if err := q.QueryRow(ctx, `SELECT now()`).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("backup: reading the database's clock: %w", err)
	}
	return at, nil
}

func writeHeader(tw *tar.Writer, name string, size int64) error {
	if err := tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o600,
		Size: size,
		// A fixed time rather than now: two backups of the same data
		// should differ only where the data differs, which is what makes
		// "did anything change" answerable by comparing checksums.
		ModTime: time.Unix(0, 0).UTC(),
		Format:  tar.FormatPAX,
	}); err != nil {
		return fmt.Errorf("backup: writing the header for %s: %w", name, err)
	}
	return nil
}

func writeEntry(tw *tar.Writer, name string, body []byte) error {
	if err := writeHeader(tw, name, int64(len(body))); err != nil {
		return err
	}
	if _, err := tw.Write(body); err != nil {
		return fmt.Errorf("backup: writing %s: %w", name, err)
	}
	return nil
}

// syncDir makes the rename itself durable.
//
// Without it the file's contents survive a power cut and its name does
// not, which leaves the bytes on the disk under a dot file nothing
// looks at.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("backup: opening %s to flush it: %w", dir, err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("backup: flushing %s: %w", dir, err)
	}
	return nil
}

// countingWriter counts what went through it, which is the file's size
// without asking the filesystem afterwards.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// quoteAll is a column list for a COPY, every name quoted by the driver.
//
// When a backup is written the names come from the database's own catalogue.
// When one is read they come out of the file, which is somebody else's word
// for them - and the table name beside them too.
func quoteAll(names []string) string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, pgx.Identifier{n}.Sanitize())
	}
	return strings.Join(out, ", ")
}

// SortedTableNames is every table any set names, for the invariant that
// checks nothing was left unplaced.
func SortedTableNames() []string {
	var out []string
	for _, s := range Sets {
		out = append(out, s.Tables...)
	}
	sort.Strings(out)
	return out
}
