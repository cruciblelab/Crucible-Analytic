package beacon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cruciblelab/crucible-analytic/internal/logging"
	"github.com/cruciblelab/crucible-analytic/internal/resources"
	"github.com/cruciblelab/crucible-analytic/internal/rowcopy"
	"github.com/cruciblelab/crucible-analytic/internal/schemaver"
)

const tableName = "beacon_events"

// flushTimeout bounds a write that has been detached from cancellation.
//
// Ten seconds: the value the shutdown drain already used before this
// rule moved into flush, kept so a clean stop waits no longer than it
// used to. Detached is not unbounded - a database that has stopped
// answering must not hold shutdown open.
const flushTimeout = 10 * time.Second

// How a batch that could not be written is tried again: after the flush
// interval, then after twice as long each time up to retryAtMost, and not
// past heldAtMost.
//
// The last is for a batch that fails for its own sake in a way
// internal/rowcopy does not know. Until it is given up nothing behind it
// is written either, so the bound is the length of outage worth bridging
// rather than for ever.
const (
	retryAtMost = 30 * time.Second
	heldAtMost  = time.Hour
)

// The two columns holding something derived from the visitor's address.
//
// Named rather than spelled twice because the disclosure page has to say
// what they hold: a visitor reading `ip` in a list of stored fields
// reads "they keep my IP address", three paragraphs under a sentence
// saying the opposite. What is written is the masked address - see
// storedAddress - and the page glosses these two names for that reason.
//
// Constants so the writer and the page cannot disagree about which
// columns those are. A rename here that left the page behind would leave
// the gloss attached to a column that no longer exists, and the page
// would go back to printing `ip` bare; an invariant in this package
// checks both names are still in the list below.
const (
	colIP     = "ip"
	colIPHash = "ip_hash"
)

// columns must stay in sync with the field order Writer.flush encodes in
// and with schema.sql's column list.
var columns = []string{
	"time", "site_id", "visitor_id", "event_type", "event_name",
	"path", "query", "title", "referrer_host", "referrer_path",
	colIP, colIPHash, "browser", "os", "device", "is_bot_ua",
	"screen_w", "screen_h", "language", "country", "asn", "asn_org",
	"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content",
	"ref", "click_source", "click_id", "auto_reason",
}

// Writer buffers rows in memory and batch-writes them with COPY.
//
// Buffering is not an optimization here, it is what keeps the HTTP
// handler off the database entirely. Writing each event inline would
// put a network round trip on the critical path of a request a browser
// made while rendering a page, and would tie the beacon's availability
// to the database's - a database hiccup would turn into visible latency
// on customers' sites. Enqueue instead does a single non-blocking
// channel send and returns.
//
// A write that fails is tried again, and while it waits the buffer fills
// behind it: a database that restarts loses no event the buffer has room
// for. Nothing more is held than the buffer and the one batch.
//
// The consequence, stated plainly: events that are buffered when the
// process dies are lost. That is the right trade for analytics - a
// dropped pageview is a rounding error, whereas a page that renders
// slowly because a stats database is busy is a real problem - but it is
// a trade, not a free lunch. Run drains the buffer on shutdown, so only
// an actual crash loses anything.
type Writer struct {
	pool *pgxpool.Pool

	events chan Row
	// FlushInterval bounds how long a row waits in the buffer.
	flushInterval time.Duration
	// batchSize is how many rows force a flush before the interval is
	// up, so a burst does not sit in memory waiting on a timer.
	batchSize int

	dropped atomic.Uint64
	written atomic.Uint64
	logger  *slog.Logger
	// lines bounds, per kind, the lines about writes that went wrong.
	lines logging.Bounded

	// held is about the batch waiting to be tried again. Run's alone.
	held       heldBatch
	heldAtMost time.Duration
}

// heldBatch is what is known of a batch that could not be written. The
// zero value is that there is none.
type heldBatch struct {
	failures    int
	since, next time.Time
	// doubt is the transaction whose COMMIT was sent and whose answer was
	// lost, or 0. The batch is not sent again before the server has said
	// that it did not carry it out: rows sent twice are visits nobody
	// made, and nothing in the table could tell them from real ones.
	doubt int64
}

// WriterConfig configures a Writer. Zero values get sensible defaults.
type WriterConfig struct {
	// BufferSize is how many rows may be waiting at once. Past this,
	// Enqueue drops - see Enqueue.
	BufferSize int
	// BatchSize is the number of buffered rows that triggers an
	// immediate flush.
	BatchSize int
	// FlushInterval is the longest a row waits before being written.
	FlushInterval time.Duration
	Logger        *slog.Logger
}

func (c WriterConfig) withDefaults() WriterConfig {
	if c.BufferSize <= 0 {
		// Enough to ride out a database stall of 10k events, small
		// enough that a wedged database cannot turn into unbounded
		// memory growth.
		//
		// What that costs, measured rather than estimated (2026-09-29,
		// the real binary with the table locked, NOTES §B3d-2): a full
		// 10k buffer took the process from 24 to 34 MB, and every
		// further 10k about 13 MB - some 1.3 KB a buffered row, not the
		// "few hundred bytes" this comment used to say. So a buffer is
		// memory the process must have, and it is sized with the
		// process's memory limit in mind, not only the stall it rides out.
		c.BufferSize = 10_000
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 500
	}
	if c.FlushInterval <= 0 {
		// Short, because the buffer is the only thing between an event
		// and durability; a long interval widens the window in which a
		// crash loses data for no real gain.
		c.FlushInterval = 2 * time.Second
	}
	if c.BatchSize > c.BufferSize {
		c.BatchSize = c.BufferSize
	}
	return c
}

// NewWriter opens a connection pool to databaseURL and verifies it is
// reachable. It does not create or migrate the schema - apply
// schema.sql once, separately, exactly as with the collector's writer.
func NewWriter(ctx context.Context, databaseURL string, cfg WriterConfig) (*Writer, error) {
	cfg = cfg.withDefaults()

	pool, err := resources.Open(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("beacon: create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("beacon: ping database: %w", err)
	}
	// Same reason as the collector's: Ping answers a different question
	// from the one that decides whether writes land. See
	// internal/schemaver.
	if err := schemaver.RequireColumns(ctx, pool, tableName, columns); err != nil {
		pool.Close()
		return nil, fmt.Errorf("beacon: %w", err)
	}

	return &Writer{
		pool:          pool,
		events:        make(chan Row, cfg.BufferSize),
		flushInterval: cfg.FlushInterval,
		batchSize:     cfg.BatchSize,
		logger:        cfg.Logger,
		heldAtMost:    heldAtMost,
	}, nil
}

func (w *Writer) log() *slog.Logger {
	if w.logger != nil {
		return w.logger
	}
	return slog.Default()
}

// Enqueue buffers a row, reporting false if the buffer is full.
//
// It never blocks. Blocking would push backpressure from the database
// all the way out to a visitor's browser, which is exactly backwards:
// the site is the thing that matters and the analytics event is the
// thing that does not. When the buffer is full, something is already
// badly wrong (the database is down or hopelessly behind), and the
// least harmful response is to lose events and say so in the logs.
func (w *Writer) Enqueue(row Row) bool {
	select {
	case w.events <- row:
		return true
	default:
		w.dropped.Add(1)
		return false
	}
}

// Counters reports rows successfully written and rows dropped for lack
// of buffer space.
func (w *Writer) Counters() (written, dropped uint64) {
	return w.written.Load(), w.dropped.Load()
}

// Run consumes the buffer until ctx is cancelled, then drains whatever
// is left and performs one final write, so a clean shutdown loses
// nothing. It returns when that drain is done.
//
// "Loses nothing" covers two things and used to cover one. The rows
// still in the buffer are drained below; the batch that was *already
// going out* when the cancel landed is covered by flush, which detaches
// from cancellation - see the comment there and
// TestAWriteAlreadyGoingOutIsNotAbandonedOnShutdown. Until that fix this
// sentence was half true, and the half that was false cost up to
// batchSize events on every clean stop.
func (w *Writer) Run(ctx context.Context) {
	ticker := time.NewTicker(w.flushInterval)
	defer ticker.Stop()

	batch := make([]Row, 0, w.batchSize)
	lastDropped := uint64(0)

	for {
		// While a batch waits to be tried again nothing is taken out of
		// the buffer behind it: the buffer is the bound on what an outage
		// can hold in memory.
		events := w.events
		if w.held.failures > 0 {
			events = nil
		}
		select {
		case <-ctx.Done():
			w.drain(ctx, batch)
			return

		case row := <-events:
			batch = append(batch, row)
			if len(batch) >= w.batchSize {
				batch = w.flush(ctx, batch)
			}

		case now := <-ticker.C:
			if !now.Before(w.held.next) {
				batch = w.flush(ctx, batch)
			}

			// Drops are reported here rather than per-event so a
			// sustained outage produces one line per interval instead
			// of one per lost event - a log that floods during an
			// incident is a log nobody can read during an incident.
			if dropped := w.dropped.Load(); dropped != lastDropped {
				w.log().Warn("beacon: events dropped, buffer full",
					"dropped_total", dropped, "since_last_report", dropped-lastDropped)
				lastDropped = dropped
			}
		}
	}
}

// drain writes everything already buffered, for a process that is
// stopping. All of it inside one flushTimeout: during an outage a full
// buffer is many batches, and a timeout for each would outlast the time a
// service manager gives a unit to stop.
func (w *Writer) drain(ctx context.Context, batch []Row) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	lost, reason := 0, error(nil)
	for {
		for more := true; more && len(batch) < max(w.batchSize, 1); {
			// Without blocking: no new arrival can keep shutdown going.
			select {
			case row := <-w.events:
				batch = append(batch, row)
			default:
				more = false
			}
		}
		if len(batch) == 0 {
			break
		}
		if err := w.write(ctx, batch); err != nil {
			lost, reason = lost+len(batch), err
		}
		batch, w.held = batch[:0], heldBatch{}
	}
	if lost > 0 {
		w.dropped.Add(uint64(lost))
		w.log().Error("beacon: stopping with events the database did not take", "rows", lost, "err", reason)
	}
}

// flush writes batch and returns the batch to continue with: an empty one,
// or the same one when it could not be written and is to be tried again.
// The empty one reuses batch's array, so steady-state flushing does no
// further allocation.
func (w *Writer) flush(ctx context.Context, batch []Row) []Row {
	if len(batch) == 0 {
		return batch
	}
	// A write that has started finishes.
	//
	// Cancellation stops new work; it must not abort a COPY that is
	// already going out: that would leave its rows to a drain that has
	// seconds. Measured before this line existed:
	// a cancel landing during the COPY discarded the whole batch, up to
	// batchSize events on every clean stop - and Run's own contract says
	// a clean shutdown loses nothing.
	//
	// Found by a CI flake (run 357 red, run 358 green, same commit) and
	// pinned by TestAWriteAlreadyGoingOutIsNotAbandonedOnShutdown, which
	// reaches the losing interleaving on purpose rather than by racing.
	//
	// Bounded, because detached is not the same as unbounded: a database
	// that has stopped answering must not hold shutdown open for longer
	// than the drain was already willing to wait.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()

	if err := w.write(writeCtx, batch); err != nil {
		return w.hold(batch, err)
	}
	if w.held.failures > 0 {
		w.log().Info("beacon: events are written again",
			"after", time.Since(w.held.since).Round(time.Second), "failures", w.held.failures)
		w.held = heldBatch{}
	}
	return batch[:0]
}

// hold keeps a batch that could not be written, or gives it up if it has
// been tried for heldAtMost.
func (w *Writer) hold(batch []Row, reason error) []Row {
	now := time.Now()
	if w.held.failures == 0 {
		w.held.since = now
	}
	if now.Sub(w.held.since) >= w.heldAtMost {
		w.log().Error("beacon: write failed, batch dropped",
			"err", reason, "rows", len(batch), "failures", w.held.failures+1)
		w.dropped.Add(uint64(len(batch)))
		w.held = heldBatch{}
		return batch[:0]
	}
	wait := w.flushInterval
	for range w.held.failures {
		if wait *= 2; wait >= retryAtMost {
			break
		}
	}
	w.held.failures++
	w.held.next = now.Add(min(wait, max(retryAtMost, w.flushInterval)))
	if w.lines.Allow(w.log(), slog.LevelError, logging.CategoryError, "beacon: write failed") {
		w.log().Error("beacon: write failed; the events are kept and tried again",
			"err", reason, "rows", len(batch), "failures", w.held.failures)
	}
	return batch
}

// write puts batch in the table, once: if an earlier try of the same batch
// ended with its COMMIT unanswered, the server is asked about that first.
func (w *Writer) write(ctx context.Context, batch []Row) error {
	if w.held.doubt != 0 {
		landed, err := rowcopy.Landed(ctx, w.pool, w.held.doubt)
		if err != nil {
			return fmt.Errorf("beacon: ask about an unanswered commit: %w", err)
		}
		w.held.doubt = 0
		if landed {
			w.written.Add(uint64(len(batch)))
			return nil
		}
	}
	n, err := w.WriteRows(ctx, batch)
	if err != nil {
		var doubt *rowcopy.InDoubt
		if errors.As(err, &doubt) {
			w.held.doubt = doubt.Tx
		}
		return err
	}
	w.written.Add(uint64(n))
	return nil
}

// WriteRows batch-inserts rows via COPY and returns how many were
// written. Exported so integration tests can write directly without
// going through the buffer.
//
// Rows the database refuses for what they hold are left out, counted as
// dropped and logged, and the rest are written - see internal/rowcopy.
func (w *Writer) WriteRows(ctx context.Context, rows []Row) (int64, error) {
	res, err := rowcopy.Write(ctx, w.pool, rowcopy.Table{Name: tableName, Columns: columns}, len(rows), func(i int) []any {
		r := rows[i]
		return []any{
			r.Time, r.SiteID, r.VisitorID, r.EventType, r.EventName,
			r.Path, r.Query, r.Title, r.ReferrerHost, r.ReferrerPath,
			r.storedIP(), r.storedIPHash(), r.Browser, r.OS, r.Device, r.IsBotUA,
			r.ScreenW, r.ScreenH, r.Language, r.Country, r.ASN, r.ASNOrg,
			r.Campaign.Source, r.Campaign.Medium, r.Campaign.Name,
			r.Campaign.Term, r.Campaign.Content, r.Campaign.Ref,
			r.Campaign.ClickIDSource, r.Campaign.ClickID, r.storedAutoReason(),
		}
	})
	if err != nil {
		return 0, fmt.Errorf("beacon: copy rows: %w", err)
	}
	if res.Refused > 0 {
		w.dropped.Add(uint64(res.Refused))
		if w.lines.Allow(w.log(), slog.LevelError, logging.CategoryError, "beacon: rows refused") {
			w.log().Error("beacon: the database refused some events for what they hold; the rest of the batch was written",
				"rows", res.Refused, "written", res.Written, "err", res.Reason)
		}
	}
	return res.Written, nil
}

// Pool exposes the connection pool so a service can read settings
// through the same one rather than opening a second.
//
// Sharing is deliberate: a second pool would double this process's
// connection footprint on a database that is also serving the collector,
// and settings are read once a minute - there is nothing to isolate.
func (w *Writer) Pool() *pgxpool.Pool { return w.pool }

// Close releases the connection pool. Call after Run has returned, so
// the shutdown drain still has a working connection.
func (w *Writer) Close() {
	w.pool.Close()
}
