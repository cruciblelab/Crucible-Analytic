package logging

import (
	"context"
	"log"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// A line somebody else can cause, written a bounded number of times.
//
// A log line per refused request is a disk that fills at whatever speed
// the sender likes: measured on the beacon, 108,516 refused posts in five
// seconds wrote 34 MB, and the full disk is the customer's, with their
// database and their website on it. The first few lines of a minute say
// everything the next hundred thousand would, except how many there were
// - so those are counted and the count is one more line.
//
// Every line a stranger can cause per request, connection or handshake
// goes through here: the beacon's refusals, both proxies, the panel's
// access log, and what net/http itself writes (HTTPErrorLog).

const (
	// BoundedLines is how many lines of one kind are written in a window.
	BoundedLines = 5
	// BoundedWindow is the window.
	BoundedWindow = time.Minute
)

// Bounded counts lines by kind. The zero value is ready and safe for
// concurrent use.
//
// A kind is a name from the code, never a value from a request: the table
// holds one entry per kind in use, and a kind a client could choose would
// be a table a client could grow.
type Bounded struct {
	// Lines overrides BoundedLines; zero or less means the default.
	Lines int
	// Window overrides BoundedWindow; zero or less means the default.
	Window time.Duration

	mu    sync.Mutex
	kinds map[string]*boundedKind
}

type boundedKind struct {
	started time.Time
	written int
	held    uint64
}

// Allow reports whether to write a line of this kind now.
//
// When the answer is no the line is counted, and the count is written to
// logger as one line - at the same level and in the same category - when
// the window closes. That line comes by itself: a flood that stops leaves
// its size in the log without needing another request to flush it out.
//
// A level the logger does not write is neither allowed nor counted.
func (b *Bounded) Allow(logger *slog.Logger, level slog.Level, category Category, kind string) bool {
	if !logger.Enabled(context.Background(), level) {
		return false
	}
	lines, window := b.Lines, b.Window
	if lines <= 0 {
		lines = BoundedLines
	}
	if window <= 0 {
		window = BoundedWindow
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.kinds == nil {
		b.kinds = map[string]*boundedKind{}
	}
	k := b.kinds[kind]
	// time.Since reads the monotonic clock, so a stepped system clock
	// neither holds a window open nor closes it early.
	if k == nil || (k.held == 0 && time.Since(k.started) >= window) {
		k = &boundedKind{started: time.Now()}
		b.kinds[kind] = k
	}
	if k.written < lines {
		k.written++
		return true
	}
	k.held++
	if k.held == 1 {
		time.AfterFunc(window-time.Since(k.started), func() {
			// A log line about log lines must never be what ends a
			// process that stands in front of somebody's website.
			defer func() { _ = recover() }()
			b.mu.Lock()
			held := k.held
			delete(b.kinds, kind)
			b.mu.Unlock()
			logger.Log(context.Background(), level, "more lines like these were not written, only counted",
				In(category), "kind", kind, "suppressed", held, "within", window.String())
		})
	}
	return false
}

// HTTPErrorLog is an http.Server's or a ReverseProxy's ErrorLog, bounded.
//
// net/http writes a line for things the other end does - a TLS handshake
// that was not one, a proxied request the visitor abandoned - and left to
// itself it writes one per connection, with the visitor's address in it,
// through the default logger. Kinds are the beginnings of net/http's own
// messages, so a handshake flood does not hide a panic.
//
// A recovered panic is a defect of this program and not weather, so it is
// an ERROR whatever level the rest is written at.
func (b *Bounded) HTTPErrorLog(logger *slog.Logger, level slog.Level) *log.Logger {
	return slog.NewLogLogger(&httpErrorHandler{Handler: logger.Handler(), logger: logger, bounded: b}, level)
}

type httpErrorHandler struct {
	slog.Handler
	logger  *slog.Logger
	bounded *Bounded
}

const httpPanicKind = "http: panic serving"

// httpErrorKinds are the messages net/http and httputil begin a line with
// that have to be counted apart. Anything else shares one kind.
var httpErrorKinds = []string{
	"http: TLS handshake error",
	"http: proxy error",
	httpPanicKind,
	"http: Accept error",
	"httputil: ",
}

// Enabled leaves the question to Handle: the level is not known until the
// message is read.
func (h *httpErrorHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *httpErrorHandler) Handle(ctx context.Context, r slog.Record) error {
	kind := "http: other"
	for _, k := range httpErrorKinds {
		if strings.HasPrefix(r.Message, k) {
			kind = strings.TrimSpace(k)
			break
		}
	}
	if kind == httpPanicKind {
		r.Level = slog.LevelError
	}
	if !h.bounded.Allow(h.logger, r.Level, CategoryApp, kind) {
		return nil
	}
	return h.Handler.Handle(ctx, r)
}

// ByMessage is logger with its warnings and errors bounded, one kind for
// each message. For a server where the lines a stranger can repeat are in
// too many places to bound one at a time: the panel, whose every page
// writes an ERROR while the database is away.
//
// The messages have to be constants of the code, as kinds do.
//
// A logger derived from it with With is not bounded. In the panel those
// are the lines of one operation somebody signed in to start, and an
// operation's trace with a line missing is worse than none.
func (b *Bounded) ByMessage(logger *slog.Logger) *slog.Logger {
	return slog.New(&byMessageHandler{Handler: logger.Handler(), logger: logger, bounded: b})
}

type byMessageHandler struct {
	slog.Handler
	logger  *slog.Logger
	bounded *Bounded
}

func (h *byMessageHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn {
		category := CategoryApp
		r.Attrs(func(a slog.Attr) bool {
			if a.Key != CategoryKey {
				return true
			}
			category = Category(a.Value.String())
			return false
		})
		if !h.bounded.Allow(h.logger, r.Level, category, r.Message) {
			return nil
		}
	}
	return h.Handler.Handle(ctx, r)
}
