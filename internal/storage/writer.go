package storage

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/rowcopy"
	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
)

const tableName = "traffic_snapshots"

// columns must stay in sync with the field order WriteRows encodes in and
// with schema.sql's column list.
var columns = []string{
	"time", "site_id", "ip", "ip_hash", "ja4", "prev_window_count", "curr_window_count",
	"request_rate", "bot_score", "is_known_bot_ja4",
	"country", "asn", "asn_org", "is_known_bot_asn",
}

// Writer persists Rows to TimescaleDB using COPY, which for the batch
// sizes this collector produces per flush (one row per active IP per
// interval, not per request) is dramatically faster than row-by-row
// INSERTs.
type Writer struct {
	pool *pgxpool.Pool

	// Logger receives the line about rows the database refused; nil means
	// slog.Default().
	Logger *slog.Logger
	// refusals bounds that line: a flood of refused rows is a flood of
	// flushes with refused rows in them.
	refusals logging.Bounded

	// Counters, for the health page.
	//
	// Added for B4, which asks the question no liveness check answers:
	// is the collector still writing? A process that is up and has
	// failed every write since Tuesday looks perfectly healthy to
	// anything that only asks whether it is running.
	//
	// Rows rather than batches, because a batch is an implementation
	// detail of the flush interval and a row is what a customer's
	// numbers are made of.
	written atomic.Uint64
	failed  atomic.Uint64
}

// OpenWriter prepares a Writer for databaseURL without asking whether the
// database answers: the only error is a databaseURL that cannot be read.
// Nothing may be written until Check has succeeded.
//
// Apart from Check because the collector serves the customer's site
// whether or not there is a database (collector.AwaitStorage).
func OpenWriter(ctx context.Context, databaseURL string) (*Writer, error) {
	pool, err := resources.Open(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("storage: create pool: %w", err)
	}
	return &Writer{pool: pool}, nil
}

// NewWriter is OpenWriter and Check in one, for a caller that has nothing
// to do without the database. Neither creates or migrates the schema -
// apply schema.sql once, separately, before running the collector.
func NewWriter(ctx context.Context, databaseURL string) (*Writer, error) {
	w, err := OpenWriter(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := w.Check(ctx); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

// Check asks whether this Writer's rows can be written: the database
// answers, and its table has the columns this build names.
func (w *Writer) Check(ctx context.Context) error {
	if err := w.pool.Ping(ctx); err != nil {
		return fmt.Errorf("storage: ping database: %w", err)
	}
	// Ping proved the database answers. It proved nothing about the
	// shape of this table, and the difference costs rows: measured, a
	// collector missing one column starts, reports healthy, and drops
	// every batch it is handed. See internal/schemaver.
	if err := schemaver.RequireColumns(ctx, w.pool, tableName, columns); err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	return nil
}

// WriteRows batch-inserts rows via COPY and returns how many were written.
//
// Rows the database refuses for what they hold are left out, counted as
// failed and logged, and the rest are written: fewer than len(rows) with
// a nil error means that. With an error, no row was written, except with
// *rowcopy.InDoubt: Landed says then. Nothing is counted as failed for an
// error, because the caller may write the rows again; see GaveUp.
func (w *Writer) WriteRows(ctx context.Context, rows []Row) (int64, error) {
	res, err := rowcopy.Write(ctx, w.pool, rowcopy.Table{Name: tableName, Columns: columns}, len(rows), func(i int) []any {
		r := rows[i]
		return []any{
			r.Time, r.SiteID, r.storedIP(), r.storedIPHash(), r.JA4, r.PrevWindowCount, r.CurrWindowCount,
			r.RequestRate, r.BotScore, r.IsKnownBotJA4,
			r.Country, r.ASN, r.ASNName, r.IsKnownBotASN,
		}
	})
	if err != nil {
		return 0, fmt.Errorf("storage: copy rows: %w", err)
	}
	if res.Refused > 0 {
		w.failed.Add(uint64(res.Refused))
		if w.refusals.Allow(w.logger(), slog.LevelError, logging.CategoryError, "storage: rows refused") {
			w.logger().Error("the database refused some rows for what they hold; the rest of the flush was written",
				"rows", res.Refused, "written", res.Written, "err", res.Reason)
		}
	}
	// Guarded rather than asserted: a count of rows is never negative,
	// and a comparison is cheaper than a comment promising that stays
	// true.
	if res.Written > 0 {
		w.written.Add(uint64(res.Written))
	}
	return res.Written, nil
}

func (w *Writer) logger() *slog.Logger {
	if w.Logger != nil {
		return w.Logger
	}
	return slog.Default()
}

// Landed says whether the write that ended in *rowcopy.InDoubt with this
// transaction is in the table.
func (w *Writer) Landed(ctx context.Context, tx int64) (bool, error) {
	return rowcopy.Landed(ctx, w.pool, tx)
}

// GaveUp counts rows whose write failed and that will not be tried again.
func (w *Writer) GaveUp(rows int) { w.failed.Add(uint64(rows)) }

// Counters reports rows written and rows lost to a failed write, since
// the process started.
func (w *Writer) Counters() (written, failed uint64) {
	return w.written.Load(), w.failed.Load()
}

// Close releases the connection pool. Safe to call once.
// Pool exposes the connection pool for work that is not row writing -
// today, installing this table's retention policy. Deliberately narrow:
// the caller gets the pool, not a second writer.
func (w *Writer) Pool() *pgxpool.Pool { return w.pool }

func (w *Writer) Close() {
	w.pool.Close()
}
