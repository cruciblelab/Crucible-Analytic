package beacon

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/heartbeat"
	"github.com/cruciblelab/crucible-analytic/internal/logging"
)

// syncBuffer is a buffer the handler and a timer may both write to.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Refusing a request is free for whoever sends it, so the log must not
// cost the server a line for each: 108,516 posts in five seconds wrote
// 34 MB to the disk the customer's database is on. The counters stay
// exact, and one reason's flood does not hide another.
func TestAFloodOfRefusalsDoesNotFillTheLog(t *testing.T) {
	const posts = 2000
	out := &syncBuffer{}
	s := newTestServer(t, &fakeSink{})
	s.Logger = slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	claims := func(r *http.Request) { r.Header.Set("X-Forwarded-For", "198.51.100."+strings.Repeat("7", 3000)) }

	for range posts {
		post(t, s, `{"site":`, claims)
	}
	post(t, s, `{"site":"acme","type":"click","url":"/"}`)
	for range posts {
		post(t, s, `{"site":"`+strings.Repeat("x", 3000)+`","type":"pageview","url":"/"}`)
	}

	log := out.String()
	for what, want := range map[string]int{
		`claimed="malformed event"`: logging.BoundedLines,
		"identity claim refused":    logging.BoundedLines,
		"forwarding header ignored": logging.BoundedLines,
		"click":                     1,
	} {
		if n := strings.Count(log, what); n != want {
			t.Errorf("%d lines saying %q, want %d", n, what, want)
		}
	}
	if len(log) > 64<<10 {
		t.Errorf("%d bytes of log for %d refused posts; a client chose how much disk they cost", len(log), 2*posts)
	}
	got := s.RejectionCounters()
	if got[heartbeat.CounterRejectedMalformed] != posts || got[heartbeat.CounterRejectedUnknownSite] != posts ||
		got[heartbeat.CounterRejectedInvalid] != 1 {
		t.Errorf("counters = %v, want %d malformed, %d unknown site and 1 invalid", got, posts, posts)
	}
}
