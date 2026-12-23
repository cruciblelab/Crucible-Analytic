//go:build integration

package rowcopy

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// The beacon's table through the beacon's role: a real hypertable with
// real indexes, and a role that may insert and nothing else.
var events = Table{Name: "beacon_events",
	Columns: []string{"time", "site_id", "visitor_id", "event_type", "title", "screen_w"}}

type event struct {
	title  string
	screen int64
}

func write(ctx context.Context, pool *pgxpool.Pool, site string, evs []event) (Result, error) {
	return Write(ctx, pool, events, len(evs), func(i int) []any {
		return []any{time.Now(), site, "v", "pageview", evs[i].title, evs[i].screen}
	})
}

func stored(t *testing.T, site string) int {
	t.Helper()
	var n int
	if err := testdb.Pool(t, testdb.Reader).QueryRow(context.Background(),
		`SELECT count(*) FROM beacon_events WHERE site_id = $1`, site).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Every kind of refusal this package knows, one of each in one batch:
// bytes the column cannot hold, and a number pgx cannot encode for it -
// which the server reports as a cancelled COPY, not as bad data.
func TestEveryRefusedRowIsFoundAndTheRestAreWritten(t *testing.T) {
	const site = "rowcopy-refused"
	testdb.CleanSite(t, testdb.Admin(t), site)
	evs := make([]event, 37)
	evs[3].title = "a\x00b"
	evs[4].title = "a\xffb"
	evs[36].screen = math.MaxInt32 + 1

	res, err := write(context.Background(), testdb.Pool(t, testdb.Beacon), site, evs)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if res.Written != 34 || res.Refused != 3 || res.Reason == nil {
		t.Errorf("Result = %+v, want 34 written, 3 refused and a reason", res)
	}
	if n := stored(t, site); n != 34 {
		t.Errorf("%d rows in the table, want 34", n)
	}
}

// A batch of nothing but refused rows ends in time, and what could be
// written before the time ran out is.
//
// Halving costs two COPYs a refused row, and a sender who can make one
// such row can make a batch of them. The writer behind this has a queue
// filling up while it waits.
func TestABatchOfRefusedRowsDoesNotOutliveItsDeadline(t *testing.T) {
	const site = "rowcopy-flood"
	testdb.CleanSite(t, testdb.Admin(t), site)
	evs := make([]event, 40_000)
	for i := range evs {
		evs[i].title = "\xff"
	}
	// The first half is fine: the widest span, so it goes in first.
	for i := range len(evs) / 2 {
		evs[i].title = "ok"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	start := time.Now()
	res, err := write(ctx, testdb.Pool(t, testdb.Beacon), site, evs)
	if err != nil {
		t.Fatalf("after %v: %v\nthe whole batch is lost, the good half with it", time.Since(start), err)
	}
	if res.Written != 20_000 || res.Refused != 20_000 {
		t.Errorf("Result = %d written, %d refused; want 20000 of each", res.Written, res.Refused)
	}
	if n := stored(t, site); n != 20_000 {
		t.Errorf("%d rows in the table, want 20000", n)
	}
}

// A failure that is true of every row is reported once, whole, and is
// never answered by splitting.
func TestAFailureThatIsNotAboutTheRowsIsReturned(t *testing.T) {
	pool := testdb.Pool(t, testdb.Reader) // may not insert
	res, err := write(context.Background(), pool, "rowcopy-none", make([]event, 8))
	if err == nil || res.Refused != 0 || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("Result = %+v, err = %v; want the permission error and nothing refused", res, err)
	}
}

// throughGate is a pool whose first COMMIT is cut at where.
func throughGate(t *testing.T, where int32) *pgxpool.Pool {
	t.Helper()
	gate := testdb.NewGate(t)
	gate.CutNextCommit(where)
	dsn := gate.DSN(testdb.Beacon)
	gate.Open()
	pool, err := resources.Open(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// A commit whose answer was lost is said to be in doubt, and the server
// remembers what became of it.
//
// Both ways round, because to the client they are the same broken
// connection: writing the batch again after the first doubles every row
// in it, and not writing it again after the second loses it.
func TestALostCommitAnswerIsInDoubtAndTheServerSettlesIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		cut  int32
		rows int
	}{
		{"the server had committed", testdb.AfterCommit, 2},
		{"the server never saw the commit", testdb.BeforeCommit, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const site = "rowcopy-indoubt"
			testdb.CleanSite(t, testdb.Admin(t), site)

			_, err := write(context.Background(), throughGate(t, tc.cut), site, make([]event, 2))
			var doubt *InDoubt
			if !errors.As(err, &doubt) {
				t.Fatalf("err = %v, want *InDoubt", err)
			}
			// The server notices a dropped client when it next reads from
			// it, so the answer may be "in progress" for a moment.
			pool := testdb.Pool(t, testdb.Beacon)
			var landed bool
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if landed, err = Landed(context.Background(), pool, doubt.Tx); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("nobody could say: %v", err)
				}
			}
			if want := tc.cut == testdb.AfterCommit; landed != want {
				t.Errorf("Landed = %v, want %v", landed, want)
			}
			if n := stored(t, site); n != tc.rows {
				t.Errorf("%d rows in the table, want %d", n, tc.rows)
			}
		})
	}
}

// A server restored from before the transaction has not got its rows. It
// answers with an error, and taken for "not yet" that would hold the
// batch for ever.
func TestATransactionTheServerNeverHadDidNotLand(t *testing.T) {
	landed, err := Landed(context.Background(), testdb.Pool(t, testdb.Beacon), 1<<40+1000)
	if err != nil || landed {
		t.Errorf("Landed = %v, %v; want a plain no", landed, err)
	}
}
