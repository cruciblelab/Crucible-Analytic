package collector

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

var quick = awaiting{first: time.Microsecond, max: time.Millisecond, remindEvery: time.Hour, checkWithin: time.Second}

// script answers check from a list, then succeeds.
func script(errs ...error) func(context.Context) error {
	return func(context.Context) error {
		if len(errs) == 0 {
			return nil
		}
		err := errs[0]
		errs = errs[1:]
		return err
	}
}

func repeat(n int, err error) []error {
	out := make([]error, n)
	for i := range out {
		out[i] = err
	}
	return out
}

// Said when it begins and when the reason changes, not at every try: the
// loop runs for as long as the database is away.
func TestAwaitStorage_SaysEachReasonOnce(t *testing.T) {
	var log bytes.Buffer
	away := &pgconn.PgError{Code: "57P03", Message: "the database system is starting up"}
	errs := append(repeat(40, errors.New("schemaver: missing column")), repeat(40, away)...)
	if !quick.run(context.Background(), script(errs...), slog.New(slog.NewTextHandler(&log, nil))) {
		t.Fatal("gave up")
	}
	if n := strings.Count(log.String(), "NOTHING IS BEING RECORDED"); n != 2 {
		t.Errorf("said %d times, want once for each of the two reasons:\n%s", n, log.String())
	}
	if !strings.Contains(log.String(), "recording has started") {
		t.Errorf("the end was not said:\n%s", log.String())
	}
}

// And again while it lasts, so that a line somebody scrolled past is not
// the only one.
func TestAwaitStorage_RemindsWhileItLasts(t *testing.T) {
	var log bytes.Buffer
	often := quick
	often.remindEvery = 0
	often.run(context.Background(), script(repeat(3, errors.New("x"))...), slog.New(slog.NewTextHandler(&log, nil)))
	if n := strings.Count(log.String(), "NOTHING IS BEING RECORDED"); n != 3 {
		t.Errorf("said %d times, want 3", n)
	}
}

// A database that was there all along is not worth a line.
func TestAwaitStorage_IsSilentWhenNothingWasWrong(t *testing.T) {
	var log bytes.Buffer
	if !quick.run(context.Background(), script(), slog.New(slog.NewTextHandler(&log, nil))) || log.Len() != 0 {
		t.Errorf("logged %q", log.String())
	}
}

// A shutdown does not wait for the database.
func TestAwaitStorage_EndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	slow := awaiting{first: time.Hour, max: time.Hour, remindEvery: time.Hour, checkWithin: time.Hour}
	done := make(chan bool, 1)
	go func() {
		done <- slow.run(ctx, func(context.Context) error { cancel(); return errors.New("x") },
			slog.New(slog.DiscardHandler))
	}()
	select {
	case ok := <-done:
		if ok {
			t.Error("reported a database it never reached")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting")
	}
}

// Rows wait for the panel's settings as well as for the table: the
// address mode and the pause are among them. A role that may not read
// them runs on its file and records.
func TestReadyToRecord_WaitsForTheSettingsToo(t *testing.T) {
	ok := func(context.Context) error { return nil }
	fails := func(err error) func(context.Context) error {
		return func(context.Context) error { return err }
	}
	gone := errors.New("connection reset")
	for _, tc := range []struct {
		name               string
		writable, settings func(context.Context) error
		ready              bool
	}{
		{"both", ok, ok, true},
		{"no table", fails(gone), ok, false},
		{"settings not read", ok, fails(gone), false},
		{"the server is going down", ok, fails(&pgconn.PgError{Code: "57P01"}), false},
		{"no grant on the settings", ok, fails(&pgconn.PgError{Code: "42501"}), true},
		{"no settings table", ok, fails(&pgconn.PgError{Code: "42P01"}), true},
	} {
		if got := ReadyToRecord(tc.writable, tc.settings)(context.Background()) == nil; got != tc.ready {
			t.Errorf("%s: ready = %v, want %v", tc.name, got, tc.ready)
		}
	}
}
