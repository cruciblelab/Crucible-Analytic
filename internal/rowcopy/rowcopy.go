// Package rowcopy writes a batch of rows with COPY, so that a row the
// database refuses costs only itself.
//
// # The defect it closes
//
// COPY is all or nothing, and both writers of this product put many
// visitors in one: the collector a flush interval, the beacon a batch. A
// value PostgreSQL will not take - a NUL, a byte that is not UTF-8, an
// index entry past 2704 bytes - therefore erased everybody else's rows
// with its own, and such values have reached a batch three times by three
// routes (a dataset's organisation name, a campaign value, a TLS hello's
// ALPN). Each was fixed where it entered. This is the other half: the
// fourth one will lose one row.
//
// # One transaction
//
// The rows that can be written are committed together or not at all, so a
// caller that has to try again knows what it is trying again: everything,
// or - when only the answer to COMMIT was lost - a transaction it can ask
// about (Landed).
package rowcopy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Table is where the rows go and what is in one.
type Table struct {
	Name    string
	Columns []string
}

// Result is what became of a batch that was committed.
type Result struct {
	// Written is how many rows are in the table.
	Written int64
	// Refused is how many the database would not take, and Reason the
	// first thing it said about them.
	Refused int
	Reason  error
}

// InDoubt is the error when the connection failed after COMMIT was sent
// and before its answer arrived: the rows are either all in the table or
// none is. Landed asks which.
type InDoubt struct {
	// Tx is the transaction's id, as txid_current gave it.
	Tx  int64
	Err error
}

func (e *InDoubt) Error() string {
	return fmt.Sprintf("commit sent and its answer lost (transaction %d): %v", e.Tx, e.Err)
}

func (e *InDoubt) Unwrap() error { return e.Err }

// Write copies n rows into table, row i being values(i).
//
// A nil error means the batch was committed and Result says what is in
// it. Any other error means no row was written, except *InDoubt.
func Write(ctx context.Context, pool *pgxpool.Pool, table Table, n int, values func(i int) []any) (Result, error) {
	if n == 0 {
		return Result{}, nil
	}
	res, err := inTransaction(ctx, pool, func(tx pgx.Tx) (Result, error) {
		written, err := copySpan(ctx, tx, table, span{0, n}, values)
		return Result{Written: written}, err
	})
	if err == nil || !refusesData(err) {
		return res, err
	}
	reason := err
	if n == 1 {
		return Result{Refused: 1, Reason: reason}, nil
	}
	// Somebody's row is not storable. Again from the start, this time
	// finding out whose - a separate pass so the ordinary flush, which is
	// every flush, pays for no savepoint.
	return inTransaction(ctx, pool, func(tx pgx.Tx) (Result, error) {
		res, err := isolate(ctx, tx, table, n, values)
		res.Reason = reason
		return res, err
	})
}

// inTransaction runs fn in one transaction and says whether it committed.
func inTransaction(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) (Result, error)) (Result, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	// After a commit this does nothing; before one it is what guarantees
	// "no row was written". Its own error changes nothing: a transaction
	// that cannot be rolled back is one whose connection is gone, and the
	// server rolls those back itself.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	res, err := fn(tx)
	if err != nil {
		return Result{}, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `SELECT txid_current()`).Scan(&id); err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		if rolledBack(err) {
			return Result{}, err
		}
		return Result{}, &InDoubt{Tx: id, Err: err}
	}
	return res, nil
}

// rolledBack reports whether a failed COMMIT certainly did not commit:
// the server said so, or the request never left.
//
// An error with severity FATAL is not the server's answer to the COMMIT.
// It is the server going away, and it can arrive with the answer already
// decided and not read.
func rolledBack(err error) bool {
	if errors.Is(err, pgx.ErrTxCommitRollback) || pgconn.SafeToRetry(err) {
		return true
	}
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.SeverityUnlocalized == "ERROR"
}

// Landed asks what became of an in-doubt transaction. It reports true
// when its rows are in the table, false when they are not and never will
// be, and an error when nobody can say yet.
//
// A server that has never given out that id - restored from before it, or
// crashed before any of it reached the disk - says so with an error of its
// own, and that is a no.
func Landed(ctx context.Context, pool *pgxpool.Pool, tx int64) (bool, error) {
	var status *string
	if err := pool.QueryRow(ctx, `SELECT txid_status($1)`, tx).Scan(&status); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "22023" { // "transaction ID ... is in the future"
			return false, nil
		}
		return false, err
	}
	switch {
	case status == nil:
		// Hundreds of millions of transactions ago. Nobody will ever be
		// able to say, so this answers with the mistake that costs less:
		// rows missing rather than rows counted twice.
		return true, nil
	case *status == "committed":
		return true, nil
	case *status == "aborted":
		return false, nil
	}
	return false, fmt.Errorf("transaction %d is %s", tx, *status)
}

type span struct{ from, to int }

func copySpan(ctx context.Context, tx pgx.Tx, table Table, s span, values func(i int) []any) (int64, error) {
	return tx.CopyFrom(ctx, pgx.Identifier{table.Name}, table.Columns,
		pgx.CopyFromSlice(s.to-s.from, func(i int) ([]any, error) { return values(s.from + i), nil }))
}

// isolateShare is how much of the time a write may take that isolating
// refused rows may use, as a divisor. The rest is for the commit.
const isolateShare = 2

// isolate writes everything the database takes out of n rows it has just
// refused together, halving a refused span until the refused rows are
// alone.
//
// Widest spans first, so most of a batch is in after a handful of COPYs
// and the time runs out - if it does - on the smallest pieces. It does
// run out when it has to: a batch of nothing but refused rows costs two
// COPYs a row, and the write behind this one is waiting. What is left
// then is refused with the rest: every span in the queue is half of one
// the database refused.
func isolate(ctx context.Context, tx pgx.Tx, table Table, n int, values func(i int) []any) (Result, error) {
	var until time.Time
	if deadline, ok := ctx.Deadline(); ok {
		until = time.Now().Add(time.Until(deadline) / isolateShare)
	}
	var res Result
	for queue := halves(span{0, n}); len(queue) > 0; {
		s := queue[0]
		queue = queue[1:]
		if !until.IsZero() && time.Now().After(until) {
			res.Refused += s.to - s.from
			continue
		}
		if _, err := tx.Exec(ctx, `SAVEPOINT piece`); err != nil {
			return Result{}, err
		}
		written, err := copySpan(ctx, tx, table, s, values)
		if err == nil {
			res.Written += written
			if _, err := tx.Exec(ctx, `RELEASE SAVEPOINT piece`); err != nil {
				return Result{}, err
			}
			continue
		}
		if !refusesData(err) {
			return Result{}, err
		}
		// Released as well as rolled back to: a savepoint left standing
		// would hold the next one inside it, one level deeper per refusal.
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT piece; RELEASE SAVEPOINT piece`); err != nil {
			return Result{}, err
		}
		if s.to-s.from == 1 {
			res.Refused++
			continue
		}
		queue = append(queue, halves(s)...)
	}
	return res, nil
}

func halves(s span) []span {
	mid := s.from + (s.to-s.from)/2
	return []span{{s.from, mid}, {mid, s.to}}
}

// refusesData reports whether a COPY failed because of what a row holds,
// so that the same batch without that row would go in.
//
//   - Class 22, data exception: bytes that are not UTF-8, a NUL, a number
//     out of range. Class 23: a constraint.
//   - 54000, program limit exceeded: an index entry too large for its
//     page, which is a long value and not a server out of anything.
//   - A value pgx could not encode for its column. The server never sees
//     it; it reports the COPY as abandoned and quotes pgx's words, which
//     are the same in every locale because they are ours.
//
// Everything else - no connection, no permission, no table, no space - is
// true of every row alike, and splitting would only say it many times.
func refusesData(err error) bool {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.SeverityUnlocalized != "ERROR" {
		return false
	}
	switch {
	case strings.HasPrefix(pg.Code, "22"), strings.HasPrefix(pg.Code, "23"), pg.Code == "54000":
		return true
	case pg.Code == "57014":
		return strings.Contains(pg.Message, "unable to encode")
	}
	return false
}
