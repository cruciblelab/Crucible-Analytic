package storage

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
	"github.com/cruciblelab/crucible-analytic/internal/rowcopy"
)

// outageWriter is a database that can be taken away, or lose the answer
// to a commit. What it holds is what a table would.
type outageWriter struct {
	mu       sync.Mutex
	fail     func(call int) error // nil when the write goes in
	keep     bool                 // whether a write that failed went in all the same
	calls    []int                // rows per write that went in
	attempts int
	rows     map[string]int // how often each address is stored
	landed   func() (bool, error)
	givenUp  int
}

func (w *outageWriter) WriteRows(_ context.Context, rows []Row) (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.attempts++
	var err error
	if w.fail != nil {
		err = w.fail(w.attempts)
	}
	if err == nil || w.keep {
		if w.rows == nil {
			w.rows = map[string]int{}
		}
		for _, r := range rows {
			w.rows[r.IP.String()]++
		}
		w.calls = append(w.calls, len(rows))
	}
	return int64(len(rows)), err
}

func (w *outageWriter) Landed(context.Context, int64) (bool, error) { return w.landed() }
func (w *outageWriter) GaveUp(rows int)                             { w.givenUp += rows }

func (w *outageWriter) stored() (addresses, rows int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, n := range w.rows {
		rows += n
	}
	return len(w.rows), rows
}

// visitor is an address in a /24 of its own, since rows carry the /24.
func visitor(i int) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(11 + i>>16), byte(i >> 8), byte(i), 7})
}

func outageFlusher(t *testing.T, w RowWriter) (*Flusher, *ratestore.MemoryRateStore) {
	t.Helper()
	store := ratestore.NewMemoryRateStore(time.Minute, time.Hour, time.Hour)
	t.Cleanup(store.Close)
	return &Flusher{Store: store, SiteID: "kesinti", Writer: w, Interval: 10 * time.Millisecond}, store
}

// Somebody who made one request while the database was away is seen in no
// later interval. Their row is written when it is back.
func TestAFlushThatFailedIsCoveredByTheNext(t *testing.T) {
	down := errors.New("connection refused")
	w := &outageWriter{fail: func(call int) error {
		if call <= 5 {
			return down
		}
		return nil
	}}
	f, store := outageFlusher(t, w)
	for i := range 3 {
		store.RecordRequest(visitor(i), "ja4", time.Now())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); f.Run(ctx) }()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if n, _ := w.stored(); n == 3 {
			break
		}
	}
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	if addresses, rows := w.stored(); addresses != 3 || rows != 3 {
		t.Errorf("%d addresses in %d rows after the outage, want 3 in 3", addresses, rows)
	}
	if w.givenUp != 0 {
		t.Errorf("%d rows counted as lost, want none", w.givenUp)
	}
}

// The answer to a commit was lost. Whether the interval goes again is for
// the server to say, and until it has said nothing goes.
func TestAFlushWhoseCommitIsInDoubtIsNotRepeatedBeforeTheServerSaysSo(t *testing.T) {
	for _, committed := range []bool{true, false} {
		t.Run(fmt.Sprintf("committed=%v", committed), func(t *testing.T) {
			askable := false
			w := &outageWriter{keep: committed,
				fail: func(call int) error {
					if call == 1 {
						return fmt.Errorf("copy: %w", &rowcopy.InDoubt{Tx: 7, Err: errors.New("reset")})
					}
					return nil
				},
				landed: func() (bool, error) {
					if !askable {
						return false, errors.New("connection refused")
					}
					return committed, nil
				}}
			f, store := outageFlusher(t, w)
			t0 := time.Now()
			store.RecordRequest(visitor(1), "ja4", t0)
			since := f.flushOnce(context.Background(), time.Time{}, t0.Add(time.Second))

			store.RecordRequest(visitor(2), "ja4", t0.Add(2*time.Second))
			since = f.flushOnce(context.Background(), since, t0.Add(3*time.Second))
			if w.attempts != 1 {
				t.Fatalf("%d writes before the server could be asked, want 1", w.attempts)
			}
			askable = true
			since = f.flushOnce(context.Background(), since, t0.Add(4*time.Second))
			if addresses, rows := w.stored(); addresses != 2 || rows != 2 {
				t.Errorf("%d addresses in %d rows, want 2 in 2", addresses, rows)
			}
			if !since.Equal(t0.Add(4 * time.Second)) {
				t.Errorf("the next flush starts at %v, want at the end of this one", since)
			}
		})
	}
}

// What a longer outage leaves to write is many intervals' worth, and a
// write has seconds. In one piece it could fail every time and grow; in
// pieces, each one that goes in stays in.
func TestALargeFlushGoesInPiecesAndKeepsTheOnesWritten(t *testing.T) {
	const visitors = 2*rowsPerWrite + 500
	w := &outageWriter{fail: func(call int) error {
		if call == 2 {
			return context.DeadlineExceeded
		}
		return nil
	}}
	f, store := outageFlusher(t, w)
	t0 := time.Now()
	for i := range visitors {
		// Many at one moment, so a piece's edge falls between equals.
		store.RecordRequest(visitor(i), "ja4", t0.Add(time.Duration(i/300)*time.Millisecond))
	}
	since := f.flushOnce(context.Background(), time.Time{}, t0.Add(time.Minute))
	first, _ := w.stored()
	if first < rowsPerWrite || first > rowsPerWrite+300 {
		t.Fatalf("%d addresses stored by the write that went in, want about %d", first, rowsPerWrite)
	}
	f.flushOnce(context.Background(), since, t0.Add(2*time.Minute))
	if addresses, rows := w.stored(); addresses != visitors || rows != visitors {
		t.Errorf("%d addresses in %d rows, want %d in as many", addresses, rows, visitors)
	}
	for _, n := range w.calls {
		if n > rowsPerWrite+300 {
			t.Errorf("a write of %d rows", n)
		}
	}
}

// The store forgets an address after a while, and then its row is lost.
// It is counted when that is decided, once - a failed write alone has
// lost nothing.
func TestRowsAreCountedAsLostWhenTheyCanNoLongerBeWritten(t *testing.T) {
	w := &outageWriter{fail: func(int) error { return errors.New("connection refused") }}
	f, store := outageFlusher(t, w)
	f.StoreKeeps, f.Interval = 5*time.Minute, 10*time.Second
	t0 := time.Now()
	store.RecordRequest(visitor(1), "ja4", t0)
	store.RecordRequest(visitor(2), "ja4", t0.Add(time.Minute))
	var since time.Time
	for _, step := range []struct {
		at      time.Duration
		givenUp int
	}{{time.Minute, 0}, {4 * time.Minute, 0}, {295 * time.Second, 1}, {5 * time.Minute, 1}, {6 * time.Minute, 2}, {7 * time.Minute, 2}} {
		since = f.flushOnce(context.Background(), since, t0.Add(step.at))
		if w.givenUp != step.givenUp {
			t.Errorf("after %v: %d rows counted as lost, want %d", step.at, w.givenUp, step.givenUp)
		}
	}

	// And at the end everything that is left.
	store.RecordRequest(visitor(3), "ja4", t0.Add(7*time.Minute))
	stopping, cancel := context.WithCancel(context.Background())
	cancel()
	f.flushOnce(stopping, since, t0.Add(8*time.Minute))
	if w.givenUp != 3 {
		t.Errorf("%d rows counted as lost after stopping, want 3", w.givenUp)
	}
}

// A pause ended and another began, all while nothing could be written.
// What was seen in the first is as unwritten as before, and as unwanted.
func TestAPauseThatEndedInsideAnOutageIsStillHonoured(t *testing.T) {
	failing := true
	w := &outageWriter{fail: func(int) error {
		if failing {
			return errors.New("connection refused")
		}
		return nil
	}}
	f, store := outageFlusher(t, w)
	f.Pause = &Pause{}
	t0 := time.Now()
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

	store.RecordRequest(visitor(1), "ja4", at(0))
	f.Pause.SetUntil(at(3600), at(10))
	store.RecordRequest(visitor(2), "ja4", at(20)) // paused
	f.Pause.SetUntil(time.Time{}, at(30))
	store.RecordRequest(visitor(3), "ja4", at(40))
	f.Pause.SetUntil(at(3600), at(50))
	store.RecordRequest(visitor(4), "ja4", at(60)) // paused again

	since := f.flushOnce(context.Background(), time.Time{}, at(70))
	since = f.flushOnce(context.Background(), since, at(80))
	failing = false
	f.flushOnce(context.Background(), since, at(90))
	if addresses, rows := w.stored(); addresses != 2 || rows != 2 {
		t.Errorf("%d addresses in %d rows, want the 2 seen outside the pauses", addresses, rows)
	}
	if held := f.Pause.Held(); held != 2 {
		t.Errorf("%d rows counted as held, want 2: once each however often the flush was tried", held)
	}
}
