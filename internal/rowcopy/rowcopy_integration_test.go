//go:build integration

package rowcopy

import (
	"bytes"
	"context"
	"errors"
	"math"
	"net"
	"strings"
	"sync/atomic"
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

// cuttingProxy stands between the client and the real server and cuts the
// connection around COMMIT: after the server has carried it out and
// before the client hears so, or before the server sees it.
func cuttingProxy(t *testing.T, afterCommit bool) *pgxpool.Pool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", "127.0.0.1:5432")
			if err != nil {
				client.Close()
				return
			}
			var committing atomic.Bool
			go func() {
				defer client.Close()
				buf := make([]byte, 64<<10)
				for {
					n, err := server.Read(buf)
					if committing.Load() {
						return // the answer to COMMIT, never delivered
					}
					if n > 0 {
						client.Write(buf[:n])
					}
					if err != nil {
						return
					}
				}
			}()
			go func() {
				defer server.Close()
				buf := make([]byte, 64<<10)
				for {
					n, err := client.Read(buf)
					if bytes.Contains(buf[:n], []byte("commit\x00")) {
						committing.Store(true)
						if !afterCommit {
							client.Close()
							return
						}
					}
					if n > 0 {
						server.Write(buf[:n])
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	pool, err := resources.Open(context.Background(),
		"postgres://beacon_writer:beacon_writer@"+ln.Addr().String()+"/analytics?sslmode=disable")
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
		name        string
		afterCommit bool
		rows        int
	}{
		{"the server had committed", true, 2},
		{"the server never saw the commit", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const site = "rowcopy-indoubt"
			testdb.CleanSite(t, testdb.Admin(t), site)

			_, err := write(context.Background(), cuttingProxy(t, tc.afterCommit), site, make([]event, 2))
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
			if landed != tc.afterCommit {
				t.Errorf("Landed = %v, want %v", landed, tc.afterCommit)
			}
			if n := stored(t, site); n != tc.rows {
				t.Errorf("%d rows in the table, want %d", n, tc.rows)
			}
		})
	}
}
