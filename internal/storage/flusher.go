package storage

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cruciblelab/crucible-analytic/internal/privacy"
	"github.com/cruciblelab/crucible-analytic/internal/ratestore"
	"github.com/cruciblelab/crucible-analytic/internal/rowcopy"
	"github.com/cruciblelab/crucible-analytic/internal/scoring"
)

// RowWriter persists rows to durable storage. *Writer implements this;
// tests substitute a fake to exercise Flusher without a live database.
type RowWriter interface {
	WriteRows(ctx context.Context, rows []Row) (int64, error)
	// Landed says what became of a write that ended in *rowcopy.InDoubt.
	Landed(ctx context.Context, tx int64) (bool, error)
	// GaveUp counts rows that failed to be written and will not be tried
	// again.
	GaveUp(rows int)
}

// Flusher periodically snapshots a RateStore, scores each active IP,
// optionally enriches it with country/ASN, and writes the resulting rows
// via Writer.
type Flusher struct {
	Store ratestore.RateStore
	// SiteID identifies which site every row this flusher writes belongs
	// to - see config.SiteID and Row.SiteID.
	SiteID    string
	Writer    RowWriter
	KnownBots map[string]string
	Interval  time.Duration
	Logger    *slog.Logger
	// Resolver, if set, enriches each row with country/ASN. Left nil when
	// asn_lookup.enabled = false - see BuildRows.
	Resolver GeoResolver
	// KnownBotASNs feeds scoring.Score's ASN component. Left nil when
	// asn_lookup.apply_to_scoring = false (the default) - see BuildRows
	// and scoring.Score for why nil alone is enough to make it a no-op.
	//
	// Settable at construction and replaceable afterwards with
	// SetKnownBotASNs; the field is read once per flush, through the
	// atomic below, so a list arriving mid-flush applies to the next one
	// rather than to half of this one.
	KnownBotASNs map[int]struct{}

	// liveASNs holds the replacement, if SetKnownBotASNs was ever
	// called. Kept beside the field rather than replacing it so a caller
	// that only builds a Flusher and never changes it - every test, and
	// the collector before A5.2 - reads exactly as it did.
	liveASNs atomic.Pointer[map[int]struct{}]
	// IPMode decides how much of each address is written. The zero value
	// masks - see storage.RowOptions.
	//
	// Settable at construction and replaceable afterwards with SetIPMode,
	// through the atomic below, for the same reason KnownBotASNs is: the
	// field is read once per flush, so a mode arriving mid-flush applies
	// to the next batch rather than to half of this one. A batch written
	// half in each mode would be two key spaces inside one interval.
	IPMode privacy.IPMode
	// liveIPMode holds the replacement, if SetIPMode was ever called.
	liveIPMode atomic.Pointer[privacy.IPMode]
	// IPHashKey keys the token stored in full mode.
	IPHashKey []byte

	// Pause, when set, is this site's recording pause (PLAN §4, #3).
	// Nil is never paused, which is every test and every build before
	// the pause existed.
	Pause *Pause

	// StoreKeeps is how long Store remembers an address that makes no
	// request, which is how long a row can wait for the database. Zero is
	// for ever.
	StoreKeeps time.Duration

	// doubt is Run's alone.
	doubt *unanswered
}

// Pause is one site's recording pause: the span it covers, and how much it
// has held back.
//
// Its own value rather than fields on Flusher, because two parts of the
// collector need it and they start in the wrong order for sharing a
// Flusher: the heartbeat, which reports what was held back, starts
// before the flusher exists. Built first and handed to both, neither has
// to exist for the other to start.
//
// Applied at the write, not at the proxy. The site goes on being served
// and the rate windows go on being kept - they are what scoring and the
// limits read - and only the rows stop.
//
// # A span, not an end
//
// A flush writes one row per address seen since the last one, and a row
// belongs to the moment of the address's latest request - that is all the
// rate store keeps. So a pause is the span [From, Until), and a flush
// holds back the addresses last seen inside it, whenever the flush runs.
//
// The first version kept only the end and asked whether the flush itself
// ran paused. That moved both edges to the flush ticks: the flush after
// the end wrote every address last seen in the pause's final interval -
// visits made while paused, recorded (up to flush_interval_seconds of
// them, 10 by default) - and the first paused flush dropped the visits
// made before the pause in the interval it began in.
type Pause struct {
	mu          sync.Mutex
	from, until time.Time
	// ended is the spans before this one whose visits a flush has yet to
	// pass. Usually none; a pause that ended during a database outage is
	// here until the outage has too.
	ended []span
	held  atomic.Uint64
}

type span struct{ from, until time.Time }

func (s span) holds(seen time.Time) bool { return !seen.Before(s.from) && seen.Before(s.until) }

// SetUntil applies the pause setting as read at now: paused until end, or
// recording if end is not after now (the zero time included).
//
// The span begins when a pause is first applied, not when it was pressed:
// this process cannot know a moment it had not heard of, and a visit it
// served before hearing was served while recording. Lifting the pause
// ends the span at now; an end that simply passes ends it there.
func (p *Pause) SetUntil(end, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	inForce := now.Before(p.until)
	switch {
	case end.After(now) && inForce:
		p.until = end // moved, the same pause
	case end.After(now):
		if p.until.After(p.from) {
			p.ended = append(p.ended, span{p.from, p.until})
		}
		p.from, p.until = now, end
	case inForce:
		p.until = now // lifted
	}
	// Otherwise nothing was in force and nothing is: the last span stays
	// as it ended, so a flush that has not yet passed it still holds it.
}

// StartedInto applies the first pause setting a process hears of: paused
// until end since before the process began, or not at all if end is the
// zero time.
//
// For the span between starting and hearing, which is nothing when the
// database is there and as long as its outage when it is not. Whatever
// was served in it is still unwritten, and the panel has said since
// before it was served that it should not be written.
func (p *Pause) StartedInto(end time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.from, p.until = time.Time{}, end
}

// Holds reports whether a row last seen at seen belongs to the pause.
func (p *Pause) Holds(seen time.Time) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.ended {
		if s.holds(seen) {
			return true
		}
	}
	return span{p.from, p.until}.holds(seen)
}

// outside is the snapshots the pause does not hold.
func (p *Pause) outside(snapshots []ratestore.Snapshot) []ratestore.Snapshot {
	if p == nil {
		return snapshots
	}
	out := make([]ratestore.Snapshot, 0, len(snapshots))
	for _, snap := range snapshots {
		if !p.Holds(snap.LastSeen) {
			out = append(out, snap)
		}
	}
	return out
}

// count adds rows kept out of the table. Once their flush is through, not
// when it is tried: an outage tries many times.
func (p *Pause) count(held int) {
	if p != nil && held > 0 {
		p.held.Add(uint64(held))
	}
}

// writtenUpTo forgets the ended spans no later flush will ask about.
func (p *Pause) writtenUpTo(t time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ended = slices.DeleteFunc(p.ended, func(s span) bool { return !s.until.After(t) })
}

// Held is how many rows the pause has kept out of the table since start.
func (p *Pause) Held() uint64 {
	if p == nil {
		return 0
	}
	return p.held.Load()
}

// SetIPMode swaps how much of each address is written, while the
// collector runs.
//
// The beacon's server has had this since A6 and this did not exist, so
// privacy.ip_storage reached one writer of the crossover join and not
// the other - see collector.PrivacyConfig.Live for what that cost.
//
// No validation here: the caller resolves the mode through Live, which
// admits only the two declared values, and privacy.ParseIPMode maps
// anything else to masked. A setter that re-checked would be a second
// place for that decision to live.
func (f *Flusher) SetIPMode(mode privacy.IPMode) { f.liveIPMode.Store(&mode) }

// ipMode is the mode in force: whatever SetIPMode last published, or the
// field the Flusher was built with.
func (f *Flusher) ipMode() privacy.IPMode {
	if live := f.liveIPMode.Load(); live != nil {
		return *live
	}
	return f.IPMode
}

// SetKnownBotASNs replaces the scoring signal while the collector runs.
//
// The one list in this system that answers "that network is hammering
// us, mark it" without an SSH session. A nil or empty map turns the
// signal off, which is what apply_to_scoring = false means: scoring.Score
// never matches against an empty map, so nothing else has to know.
//
// The map is not copied. Callers build a fresh one and hand it over
// rather than mutating one already published - a map being written while
// BuildRows reads it is a data race no atomic pointer can fix.
func (f *Flusher) SetKnownBotASNs(asns map[int]struct{}) {
	f.liveASNs.Store(&asns)
}

// knownBotASNs is the list in force: whatever SetKnownBotASNs last
// published, or the field it was built with.
func (f *Flusher) knownBotASNs() map[int]struct{} {
	if live := f.liveASNs.Load(); live != nil {
		return *live
	}
	return f.KnownBotASNs
}

// IdentityScore is what this collector's scoring says about ip and ja4
// without the request rate: scoring.Result.Identity, asked at the moment
// of one request (W2).
//
// It reads the very inputs a flush reads - the known-bot fingerprints,
// the resolver's ASN and the live known-bot ASN list - so the verdict the
// full proxy signs onto a forwarded request and the components this
// flusher later writes for the same address are one rule, not two that
// agree today. The rate is left out on purpose; see Identity for what it
// cost when it was not.
func (f *Flusher) IdentityScore(ip netip.Addr, ja4 string) int {
	var asn int
	if f.Resolver != nil {
		asn = f.Resolver.Resolve(ip).ASN
	}
	return scoring.Score(0, ja4, f.KnownBots, asn, f.knownBotASNs()).Identity()
}

// flushTimeout bounds a write that has been detached from cancellation.
//
// Five seconds: the value Run's shutdown branch used before this rule
// moved into flushOnce, kept so a clean stop waits no longer than it
// used to. Detached is not unbounded - a database that has stopped
// answering must not hold shutdown open past what systemd allows.
const flushTimeout = 5 * time.Second

// Run flushes every f.Interval until ctx is cancelled, then performs one
// best-effort final flush (bounded to 5s) so the last partial interval's
// activity isn't silently dropped on shutdown.
//
// A flush that failed leaves lastFlush where it was, so the next one
// covers its interval as well: a database that restarts costs nothing as
// long as it is back before the rate store forgets the addresses.
func (f *Flusher) Run(ctx context.Context) {
	ticker := time.NewTicker(f.Interval)
	defer ticker.Stop()

	// Zero value, not time.Now(): seeding with "now" would make the very
	// first flush's since-filter exclude anything RecordRequest happened
	// to record in the brief window between process startup and this
	// call - a real, if narrow, race between the proxy and flusher
	// goroutines starting up. Starting from the zero time means the first
	// flush always captures everything tracked so far.
	var lastFlush time.Time
	for {
		select {
		case <-ctx.Done():
			// No fresh context built here: flushOnce detaches from
			// cancellation itself, for both call sites. The ticker path
			// needed the same thing and did not have it - see the
			// comment in flushOnce.
			f.flushOnce(ctx, lastFlush, time.Now())
			return
		case <-ticker.C:
			lastFlush = f.flushOnce(ctx, lastFlush, time.Now())
		}
	}
}

// rowsPerWrite is how many addresses go into one write. A flush that has
// to cover an outage has many intervals' worth, and each write has
// flushTimeout: in one piece it could fail every time and be larger every
// time.
const rowsPerWrite = 10_000

// unanswered is a write whose COMMIT was sent and whose answer was lost.
type unanswered struct {
	tx int64
	// upTo is where the next flush starts if it did go in, and held what
	// a pause kept out of it.
	upTo time.Time
	held int
}

// flushOnce writes a row for every address last seen since since, and
// returns where the next flush has to start: at now when everything is
// written, at the first address that is not when it is not. The rate store
// is not drained by being read, so an interval that failed is read again.
//
// With ctx already cancelled it is the last flush, and what it cannot
// write is lost, and counted.
func (f *Flusher) flushOnce(ctx context.Context, since, now time.Time) time.Time {
	snapshots := f.Store.Snapshot(since, now)
	sort.Slice(snapshots, func(i, j int) bool { return snapshots[i].LastSeen.Before(snapshots[j].LastSeen) })

	// A write that has started finishes.
	//
	// Cancellation stops new work; it must not abort a write already going
	// out, whose rows would then wait for a last flush that has seconds.
	// Between two writes it does stop this flush, and the last one goes on
	// from where it got to.
	//
	// Bounded, because detached is not unbounded: five seconds a write,
	// and five seconds for the whole of the last flush, so a clean stop
	// waits no longer than it used to.
	last, detached := ctx.Err() != nil, context.WithoutCancel(ctx)
	if last {
		var cancel context.CancelFunc
		detached, cancel = context.WithTimeout(detached, flushTimeout)
		defer cancel()
	}

	if f.doubt != nil {
		landed, err := f.settle(detached)
		if err != nil {
			return f.failed(snapshots, since, now, last, err)
		}
		if landed {
			since = later(since, f.doubt.upTo)
			f.Pause.count(f.doubt.held)
		}
		f.doubt = nil
		snapshots = snapshots[sort.Search(len(snapshots), func(i int) bool { return !snapshots[i].LastSeen.Before(since) }):]
	}

	var written int64
	for len(snapshots) > 0 {
		if !last && ctx.Err() != nil {
			return since
		}
		// Whole moments: the next flush is told where to start by time.
		n := min(rowsPerWrite, len(snapshots))
		for n < len(snapshots) && snapshots[n].LastSeen.Equal(snapshots[n-1].LastSeen) {
			n++
		}
		upTo := now
		if n < len(snapshots) {
			upTo = snapshots[n].LastSeen
		}
		// What was last seen while paused is not recorded, now or later -
		// see Pause for why the address's latest request decides.
		record := f.Pause.outside(snapshots[:n])
		if held := n - len(record); held > 0 {
			f.logger().Debug("rows held: recording is paused", "rows", held)
		}
		count, err := f.write(detached, record, now)
		if err != nil {
			var doubt *rowcopy.InDoubt
			if errors.As(err, &doubt) {
				f.doubt = &unanswered{tx: doubt.Tx, upTo: upTo, held: n - len(record)}
			}
			return f.failed(snapshots, since, now, last, err)
		}
		f.Pause.count(n - len(record))
		written += count
		since, snapshots = upTo, snapshots[n:]
	}
	if written > 0 {
		f.logger().Info("flush complete", "rows", written)
	}
	f.Pause.writtenUpTo(now)
	return now
}

func (f *Flusher) write(ctx context.Context, snapshots []ratestore.Snapshot, now time.Time) (int64, error) {
	if len(snapshots) == 0 {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()
	return f.Writer.WriteRows(ctx, BuildRows(snapshots, now, RowOptions{
		SiteID:       f.SiteID,
		KnownBots:    f.KnownBots,
		KnownBotASNs: f.knownBotASNs(),
		Resolver:     f.Resolver,
		IPMode:       f.ipMode(),
		IPHashKey:    f.IPHashKey,
	}))
}

// settle asks the server about the unanswered write. Writing its interval
// again unasked could store every address in it twice.
func (f *Flusher) settle(ctx context.Context) (landed bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()
	return f.Writer.Landed(ctx, f.doubt.tx)
}

// failed says that snapshots are not written, and returns where the next
// flush starts: at since, or later for the ones that will be gone from the
// store by then. Those are lost, and counted as that.
func (f *Flusher) failed(snapshots []ratestore.Snapshot, since, now time.Time, last bool, err error) time.Time {
	lost := snapshots
	if !last {
		keepFrom := since
		if f.StoreKeeps > 0 {
			// The next try is an interval away and may be decided a
			// timeout later.
			keepFrom = later(since, now.Add(f.Interval+flushTimeout-f.StoreKeeps))
		}
		lost = snapshots[:sort.Search(len(snapshots), func(i int) bool { return !snapshots[i].LastSeen.Before(keepFrom) })]
		since = keepFrom
	}
	n := len(f.Pause.outside(lost))
	if n > 0 {
		f.Writer.GaveUp(n)
	}
	f.logger().Error("flush failed", "err", err, "attempted_rows", len(snapshots), "lost", n)
	return since
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func (f *Flusher) logger() *slog.Logger {
	if f.Logger != nil {
		return f.Logger
	}
	return slog.Default()
}
