package collector

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// AwaitStorage waits until the database can be written to, and reports
// whether it can: false means ctx ended first.
//
// The collector stands in front of the customer's website, so a database
// that is away must cost the measurements and nothing else. It used to be
// checked once, before the listener opened, and a failure ended the
// process - a database restarting took the site down with it, and five
// tries later systemd stopped trying. Now the site is served from the
// first moment and this runs beside it.
//
// Which makes the silence the danger instead, so it is said as an ERROR:
// when the check first fails, whenever the reason changes, and every
// remindEvery while it lasts.
//
// check is ReadyToRecord's.
func AwaitStorage(ctx context.Context, check func(context.Context) error, logger *slog.Logger) bool {
	return awaiting{first: time.Second, max: 30 * time.Second, remindEvery: 5 * time.Minute,
		checkWithin: 10 * time.Second}.run(ctx, check, logger)
}

// ReadyToRecord is the check AwaitStorage repeats: writable, the
// database answers and its table has the columns this build writes; and
// settings, the panel's settings have been read since.
//
// The second half is about privacy. How much of an address is stored, and
// whether the site is paused, are in the database that was away; rows
// written before reading them would follow the file, and a deployment
// that chose "masked" in the panel would store whole addresses until the
// next poll.
//
// A settings table this role may not read, or that is not there, counts as
// read: that is a deployment that runs on its file, and it records.
func ReadyToRecord(writable, settings func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := writable(ctx); err != nil {
			return err
		}
		err := settings(ctx)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "42501" || pg.Code == "42P01") {
			return nil
		}
		return err
	}
}

// awaiting is AwaitStorage's timing, apart so a test need not live
// through it.
type awaiting struct {
	first, max  time.Duration // between checks, doubling
	remindEvery time.Duration
	checkWithin time.Duration // one check; a host that drops packets never answers
}

func (a awaiting) run(ctx context.Context, check func(context.Context) error, logger *slog.Logger) bool {
	var (
		began, said time.Time
		reason      string
		wait        = a.first
	)
	for {
		checkCtx, cancel := context.WithTimeout(ctx, a.checkWithin)
		err := check(checkCtx)
		cancel()
		if ctx.Err() != nil {
			return false
		}
		if err == nil {
			if !began.IsZero() {
				// Warn, though it is good news: the panel shows WARN and
				// above, and this line is what explains the hole in the
				// numbers.
				logger.Warn("the database can be used again and recording has started; "+
					"most of what was served meanwhile was not recorded",
					"took", time.Since(began).Round(time.Second))
			}
			return true
		}
		now := time.Now()
		if began.IsZero() {
			began = now
		}
		if r := reasonOf(err); r != reason || now.Sub(said) >= a.remindEvery {
			reason, said = r, now
			logger.Error("NOTHING IS BEING RECORDED: the database cannot be used. "+
				"The site is served as usual and this is tried again until it works",
				"err", err, "stale_for", now.Sub(began).Round(time.Second))
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
		wait = min(wait*2, a.max)
	}
}

// reasonOf names what is wrong, so that a change can be told from the same
// trouble worded differently - an error's text carries addresses and
// port numbers that move by themselves.
func reasonOf(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	var connect *pgconn.ConnectError
	if errors.As(err, &connect) || errors.Is(err, context.DeadlineExceeded) {
		return "unreachable"
	}
	return "schema"
}
