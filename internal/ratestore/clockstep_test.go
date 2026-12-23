package ratestore

import (
	"net/netip"
	"testing"
	"time"
)

// A clock is set back when somebody corrects it, or when a virtual
// machine resumes. The window an address was in then lies in the future;
// it must not stand still, counting everything into one, until the clock
// has caught up with it.
func TestAClockSetBackDoesNotFreezeTheWindow(t *testing.T) {
	const window = 10 * time.Second
	noon := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	ip := netip.MustParseAddr("198.51.100.7")
	s := NewMemoryRateStore(window, time.Hour, time.Hour)
	defer s.Close()
	for range 100 {
		s.RecordRequest(ip, "", noon)
	}

	back := noon.Add(-time.Hour)
	if got := s.RecordRequest(ip, "", back); got.CurrWindowCount != 1 || got.PrevWindowCount != 0 {
		t.Errorf("the first request after the clock was set back is number %d (and %d before it), want a new window",
			got.CurrWindowCount, got.PrevWindowCount)
	}
	// One request a second for a minute is one a second, not sixty.
	var last WindowStats
	for i := range 60 {
		last = s.RecordRequest(ip, "", back.Add(time.Duration(i)*time.Second))
	}
	if last.EstimatedRate > 1.2 {
		t.Errorf("rate = %.1f a second for one request a second", last.EstimatedRate)
	}

	var c Counter
	for range 100 {
		c.Add(noon, window)
	}
	if !c.Idle(back, window) {
		t.Error("a window an hour ahead of the clock is not idle, so a table keeps its address for that hour")
	}
	if n := c.Add(back, window); n != 1 {
		t.Errorf("the beacon's counter holds %v after the clock was set back, want 1", n)
	}
}

// Requests reach the lock in another order than they read the clock. One
// that is a little behind belongs to the window that is open.
func TestARequestSlightlyBehindDoesNotEmptyTheWindow(t *testing.T) {
	noon := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	for _, window := range []time.Duration{100 * time.Millisecond, 10 * time.Second} {
		var c Counter
		for range 50 {
			c.Add(noon, window)
		}
		if n := c.Add(noon.Add(-300*time.Millisecond), window); n != 51 {
			t.Errorf("window %s: %v events after one 300 ms behind, want 51", window, n)
		}
		if c.Idle(noon.Add(-300*time.Millisecond), window) {
			t.Errorf("window %s: idle, seen from 300 ms behind", window)
		}
	}
}
