package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// lineBuffer is a buffer two goroutines may write to: the caller's and
// the timer's.
type lineBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lineBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lineBuffer) lines(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(b.buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("line is not JSON: %v\n%s", err, l)
		}
		out = append(out, m)
	}
	return out
}

// waitLines waits for n lines rather than sleeping a fixed time.
func (b *lineBuffer) waitLines(t *testing.T, n int) []map[string]any {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		got := b.lines(t)
		if len(got) >= n || time.Now().After(deadline) {
			return got
		}
	}
}

// A flood of one kind writes the first few lines and one line with how
// many there were, and the count is exact.
func TestAFloodOfOneKindWritesAFewLinesAndItsExactSize(t *testing.T) {
	out := &lineBuffer{}
	logger := slog.New(slog.NewJSONHandler(out, nil))
	b := &Bounded{Window: 200 * time.Millisecond}

	const senders, each = 8, 5000
	var wg sync.WaitGroup
	for range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				if b.Allow(logger, slog.LevelWarn, CategoryRejected, "malformed") {
					logger.Warn("refused")
				}
			}
		}()
	}
	wg.Wait()
	time.Sleep(300 * time.Millisecond) // past the last window

	var written, suppressed int
	for _, l := range out.lines(t) {
		if l["msg"] == "refused" {
			written++
			continue
		}
		if l["kind"] != "malformed" || l["level"] != "WARN" || l[CategoryKey] != string(CategoryRejected) {
			t.Errorf("the count line does not say which kind, at its level, in its category: %v", l)
		}
		suppressed += int(l["suppressed"].(float64))
	}
	if written+suppressed != senders*each {
		t.Errorf("%d written + %d counted = %d, want the %d that happened", written, suppressed, written+suppressed, senders*each)
	}
	// The flood may straddle a few windows on a slow machine; every
	// window is worth BoundedLines lines and one count.
	if n := len(out.lines(t)); n > 5*(BoundedLines+1) {
		t.Errorf("%d lines for one flood", n)
	}
	if suppressed == 0 {
		t.Error("nothing was held back, so nothing was measured")
	}
}

// The count arrives although nothing of the kind happens again.
func TestTheCountIsWrittenWithoutAnotherRequest(t *testing.T) {
	out := &lineBuffer{}
	logger := slog.New(slog.NewJSONHandler(out, nil))
	b := &Bounded{Lines: 1, Window: 50 * time.Millisecond}
	for range 3 {
		b.Allow(logger, slog.LevelWarn, CategoryApp, "k")
	}
	got := out.waitLines(t, 1)
	if len(got) != 1 || got[0]["suppressed"] != float64(2) {
		t.Fatalf("lines = %v, want one line counting 2", got)
	}
}

// One kind's flood does not silence another, and the next window writes
// again.
func TestKindsAreCountedApartAndTheNextWindowWritesAgain(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&lineBuffer{}, nil))
	b := &Bounded{Lines: 1, Window: 50 * time.Millisecond}
	allow := func(kind string) bool { return b.Allow(logger, slog.LevelWarn, CategoryApp, kind) }

	if !allow("a") || allow("a") {
		t.Fatal("kind a: want the first line written and the second not")
	}
	if !allow("b") {
		t.Error("kind b was silenced by kind a")
	}
	for deadline := time.Now().Add(5 * time.Second); !allow("b"); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("kind b never wrote again after its window")
		}
	}
}

// A level nobody writes is neither written nor counted: the debug line
// that fires on every request of a misconfigured deployment must not
// leave a WARN-sized trace of itself at INFO.
func TestALevelThatIsOffIsNotCounted(t *testing.T) {
	out := &lineBuffer{}
	logger := slog.New(slog.NewJSONHandler(out, nil)) // INFO
	b := &Bounded{Lines: 1, Window: 20 * time.Millisecond}
	for range 10 {
		if b.Allow(logger, slog.LevelDebug, CategorySecurity, "d") {
			t.Fatal("a line below the level was allowed")
		}
	}
	time.Sleep(60 * time.Millisecond)
	if got := out.lines(t); len(got) != 0 {
		t.Errorf("lines = %v, want none", got)
	}
}

// net/http's own lines are bounded, and a flood of handshakes does not
// hide a panic.
func TestTheHTTPErrorLogIsBoundedByKind(t *testing.T) {
	out := &lineBuffer{}
	logger := slog.New(slog.NewJSONHandler(out, nil))
	l := (&Bounded{Window: time.Hour}).HTTPErrorLog(logger, slog.LevelWarn)
	for range 1000 {
		l.Printf("http: TLS handshake error from 203.0.113.5:4000: EOF")
	}
	l.Printf("http: panic serving 203.0.113.5:4000: boom")

	var handshakes, panics int
	for _, m := range out.lines(t) {
		switch msg := m["msg"].(string); {
		case strings.HasPrefix(msg, "http: TLS handshake"):
			handshakes++
		case strings.HasPrefix(msg, "http: panic"):
			panics++
			if m["level"] != "ERROR" {
				t.Errorf("a panic was written at %v", m["level"])
			}
		}
	}
	if handshakes != BoundedLines || panics != 1 {
		t.Errorf("%d handshake lines and %d panic lines, want %d and 1", handshakes, panics, BoundedLines)
	}
}

// The panel's logger: a repeated warning or error is bounded under its
// own message, what is not a complaint is left alone, and the lines of an
// operation - a logger with attributes of its own - are all written.
func TestByMessageBoundsComplaintsAndLeavesAnOperationsLinesAlone(t *testing.T) {
	out := &lineBuffer{}
	b := &Bounded{Window: 100 * time.Millisecond}
	l := b.ByMessage(slog.New(slog.NewJSONHandler(out, nil)))
	const each = 50
	for range each {
		l.Error("one", In(CategoryAuth))
		l.Warn("two")
		l.Info("three")
		l.With("operation", 7).Warn("four")
	}
	time.Sleep(200 * time.Millisecond)

	got := map[string]int{}
	for _, m := range out.lines(t) {
		if kind, ok := m["kind"].(string); ok {
			got["count of "+kind] += int(m["suppressed"].(float64))
			if want := map[string]any{"one": string(CategoryAuth), "two": string(CategoryApp)}[kind]; m[CategoryKey] != want {
				t.Errorf("the count of %q is in %v, want its own category %v", kind, m[CategoryKey], want)
			}
			continue
		}
		got[m["msg"].(string)]++
	}
	for what, want := range map[string]int{
		"one": BoundedLines, "count of one": each - BoundedLines,
		"two": BoundedLines, "count of two": each - BoundedLines,
		"three": each, "four": each,
	} {
		if got[what] != want {
			t.Errorf("%s: %d, want %d", what, got[what], want)
		}
	}
}

// What a client chose is cut well below what a line may hold.
func TestAClaimedValueIsShort(t *testing.T) {
	long := strings.Repeat("x", 5000)
	for name, attrs := range map[string][]any{
		"Trust":    Trust(CategorySecurity, long, VerdictRejected, "r"),
		"Attempt":  Attempt(long, VerdictRejected, "r", "p"),
		"Rejected": Rejected(long, "r"),
	} {
		for _, a := range attrs {
			if a := a.(slog.Attr); a.Key == KeyClaim && len(a.Value.String()) > maxClaimedLen+len("…") {
				t.Errorf("%s writes %d bytes of a claim", name, len(a.Value.String()))
			}
		}
	}
}
