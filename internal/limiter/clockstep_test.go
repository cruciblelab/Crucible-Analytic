package limiter

import (
	"testing"
	"time"
)

// With fail_closed a full window that never ends is a site that answers
// nobody. A clock set back by an hour left it full for that hour.
func TestAClockSetBackDoesNotKeepTheRateLimitFull(t *testing.T) {
	noon := time.Date(2026, 5, 6, 12, 0, 0, 0, time.UTC)
	c := newGlobalRateCounter(time.Second)
	for range 1000 {
		c.record(noon)
	}
	back := noon.Add(-time.Hour)
	if r := c.rate(back); r != 0 {
		t.Errorf("rate = %v an hour before the window it was counted in, want 0", r)
	}
	c.record(back)
	if r := c.rate(back); r != 1 {
		t.Errorf("rate = %v after one request, want 1", r)
	}

	// Not a set clock: a request that waited for the lock.
	c = newGlobalRateCounter(time.Second)
	for range 1000 {
		c.record(noon)
	}
	c.record(noon.Add(-300 * time.Millisecond))
	if r := c.rate(noon); r != 1001 {
		t.Errorf("rate = %v, want 1001: a request slightly behind emptied the window", r)
	}
}
