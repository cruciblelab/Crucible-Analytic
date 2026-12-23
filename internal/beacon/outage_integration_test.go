//go:build integration

package beacon

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/testdb"
)

// outageFixture is a running writer whose database a test can take away.
type outageFixture struct {
	*Writer
	gate *testdb.Gate
	site string
	// reader looks at the table past the gate, as the API's role: the
	// beacon cannot read what it wrote.
	reader *pgxpool.Pool
	log    *syncBuffer
	stop   func()
}

func newOutageFixture(t *testing.T, site string, cfg WriterConfig) *outageFixture {
	t.Helper()
	testdb.CleanSite(t, testdb.Admin(t), site)
	f := &outageFixture{gate: testdb.NewGate(t), site: site, reader: testdb.Pool(t, testdb.Reader), log: &syncBuffer{}}
	dsn := f.gate.DSN(testdb.Beacon)
	f.gate.Open()
	cfg.Logger = slog.New(slog.NewTextHandler(f.log, nil))
	w, err := NewWriter(context.Background(), dsn, cfg)
	if err != nil {
		t.Fatal(err)
	}
	f.Writer = w
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	f.stop = func() { cancel(); <-done }
	t.Cleanup(func() { f.stop(); w.Close() })
	return f
}

func (f *outageFixture) send(t *testing.T, from, to int) {
	t.Helper()
	for i := from; i < to; i++ {
		if !f.Enqueue(testRow(f.site, fmt.Sprintf("/page-%d", i))) {
			t.Fatalf("event %d: the buffer is full", i)
		}
	}
}

// pages is how many rows and how many different pages are stored: a row
// written twice shows as the difference.
func (f *outageFixture) pages(t *testing.T) (rows, distinct int) {
	t.Helper()
	if err := f.reader.QueryRow(context.Background(),
		`SELECT count(*), count(DISTINCT path) FROM beacon_events WHERE site_id = $1`, f.site).Scan(&rows, &distinct); err != nil {
		t.Fatal(err)
	}
	return rows, distinct
}

func (f *outageFixture) waitFor(t *testing.T, want int) {
	t.Helper()
	var rows, distinct int
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if rows, distinct = f.pages(t); distinct >= want {
			break
		}
	}
	if rows != want || distinct != want {
		t.Errorf("%d rows of %d events stored, want all %d once\n%s", rows, distinct, want, f.log)
	}
}

// A database that restarts takes seconds, and the buffer holds hours of a
// small site. Every event that fits it is in the table afterwards, once.
func TestAShortOutageLosesNoEventTheBufferHasRoomFor(t *testing.T) {
	f := newOutageFixture(t, "beacon-outage-test", WriterConfig{BufferSize: 1000, BatchSize: 20, FlushInterval: 50 * time.Millisecond})
	f.send(t, 0, 5)
	f.waitFor(t, 5)

	f.gate.Close()
	f.send(t, 5, 105)
	time.Sleep(time.Second) // long enough for every one of them to have failed
	f.send(t, 105, 205)
	f.gate.Open()

	f.waitFor(t, 205)
	if written, dropped := f.Counters(); written != 205 || dropped != 0 {
		t.Errorf("counters: %d written, %d dropped; want 205 and none", written, dropped)
	}
	if !strings.Contains(f.log.String(), "written again") {
		t.Errorf("the log does not say the outage is over:\n%s", f.log)
	}
}

// The connection breaks under a COMMIT. To the writer it is the same
// error whether the server had carried it out or not; sending the batch
// again after the first would double every row in it.
func TestABatchWhoseCommitWasCutIsStoredOnce(t *testing.T) {
	for name, where := range map[string]int32{
		"the server had committed":        testdb.AfterCommit,
		"the server never saw the commit": testdb.BeforeCommit,
	} {
		t.Run(name, func(t *testing.T) {
			f := newOutageFixture(t, "beacon-cutcommit-test", WriterConfig{FlushInterval: 50 * time.Millisecond})
			f.gate.CutNextCommit(where)
			f.send(t, 0, 7)
			f.waitFor(t, 7)
			f.send(t, 7, 9)
			f.waitFor(t, 9)
			if written, dropped := f.Counters(); written != 9 || dropped != 0 {
				t.Errorf("counters: %d written, %d dropped; want 9 and none", written, dropped)
			}
		})
	}
}

// Bounded in memory and in age. What does not fit the buffer is dropped
// and counted; and a batch the database goes on failing for its own sake
// does not stand in front of the others for ever.
func TestAnOutageLongerThanTheBufferDropsWhatDoesNotFit(t *testing.T) {
	f := newOutageFixture(t, "beacon-longoutage-test", WriterConfig{BufferSize: 10, BatchSize: 5, FlushInterval: 20 * time.Millisecond})
	f.gate.Close()
	accepted := 0
	for i := range 200 {
		if f.Enqueue(testRow(f.site, fmt.Sprintf("/page-%d", i))) {
			accepted++
		}
		time.Sleep(time.Millisecond)
	}
	if accepted > 15 {
		t.Errorf("%d events held, want the buffer's 10 and one batch of 5 at most", accepted)
	}
	f.gate.Open()
	f.waitFor(t, accepted)
	if _, dropped := f.Counters(); dropped != uint64(200-accepted) {
		t.Errorf("%d dropped, want %d", dropped, 200-accepted)
	}
}

func TestABatchIsGivenUpAfterItsTime(t *testing.T) {
	const site = "beacon-giveup-test"
	// Through a role that may not insert: an error every try repeats.
	w := &Writer{pool: testdb.Pool(t, testdb.Reader), flushInterval: time.Millisecond, heldAtMost: 300 * time.Millisecond}

	batch := []Row{testRow(site, "/one"), testRow(site, "/two")}
	if got := w.flush(context.Background(), batch); len(got) != 2 {
		t.Fatalf("%d events kept after the first failure, want both", len(got))
	}
	if _, dropped := w.Counters(); dropped != 0 {
		t.Errorf("%d counted as dropped while they are still held", dropped)
	}
	time.Sleep(400 * time.Millisecond)
	if got := w.flush(context.Background(), batch); len(got) != 0 {
		t.Errorf("%d events still held past their time", len(got))
	}
	if _, dropped := w.Counters(); dropped != 2 {
		t.Errorf("%d counted as dropped, want 2", dropped)
	}
}

// Stopping during an outage loses what is held, and says how much. How
// long it may take is TestAWedgedDatabaseDoesNotHoldShutdownOpen's.
func TestStoppingDuringAnOutageCountsWhatIsLost(t *testing.T) {
	f := newOutageFixture(t, "beacon-stopoutage-test", WriterConfig{BufferSize: 1000, BatchSize: 10, FlushInterval: 20 * time.Millisecond})
	f.gate.Close()
	f.send(t, 0, 300)
	f.stop()
	if written, dropped := f.Counters(); written != 0 || dropped != 300 {
		t.Errorf("counters: %d written, %d dropped; want none and 300", written, dropped)
	}
}
